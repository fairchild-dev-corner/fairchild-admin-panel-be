package services

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	cc "fairchild-admin-panel-be/internal/constants"
	audit_models "fairchild-admin-panel-be/internal/models/audit"
	models "fairchild-admin-panel-be/internal/models/giftchecks"

	"github.com/xuri/excelize/v2"
)

// The GC list is who may claim a gift check, uploaded as the distribution
// masterlist. While it has members, only they can claim; with none, the rule
// is the ledger's (regular or associate, account open).

// headerScanRows is how far down a sheet the header row may be (a title above
// it is common: the distribution masterlist has one).
const headerScanRows = 10

// reasonNotOnList is why a member with a QR code can't claim once a list is up.
const reasonNotOnList = "Not on the gift check list"

var (
	badgeHeader = regexp.MustCompile(`(?i)^\s*(badge(\s*(id|no\.?|number))?|member\s*(id|no\.?|number)|membership\s*(id|no\.?|number)|id(\s*(no\.?|number))?)\s*#?\.?\s*$`)
	nameHeader  = regexp.MustCompile(`(?i)^\s*(name(\s*of\s*(the\s*)?member)?|full\s*name|member'?s?\s*name)\s*$`)
	groupHeader = regexp.MustCompile(`(?i)^\s*(geographical?\s*group|group)\s*$`)
	allDigits   = regexp.MustCompile(`^\d+$`)
)

// listKey is what two badge numbers are compared by: case and leading zeros
// don't count, so "2712" in the file is the member "002712".
func listKey(memberNo string) string {
	no := strings.ToUpper(strings.TrimSpace(memberNo))
	if allDigits.MatchString(no) {
		if no = strings.TrimLeft(no, "0"); no == "" {
			no = "0"
		}
	}
	return no
}

// displayNo is a badge number as members are numbered in the ledgers: the
// all-digit ones have six digits ("2712" is "002712").
func displayNo(memberNo string) string {
	no := strings.ToUpper(strings.TrimSpace(memberNo))
	if allDigits.MatchString(no) && len(no) < 6 {
		return strings.Repeat("0", 6-len(no)) + no
	}
	return no
}

func invalid(format string, args ...any) error {
	return &cc.MasterListInputError{Msg: fmt.Sprintf(format, args...)}
}

// readRows returns an uploaded file's first worksheet (or a CSV) as text, the
// way Excel displays it.
func readRows(fileName string, data []byte) ([][]string, error) {
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".xlsx", ".xlsm":
		f, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			return nil, invalid("Couldn't read %s as an Excel file", fileName)
		}
		defer f.Close()
		names := f.GetSheetList()
		if len(names) == 0 {
			return nil, invalid("%s has no worksheets", fileName)
		}
		rows, err := f.GetRows(names[0])
		if err != nil {
			return nil, invalid("Couldn't read the first worksheet of %s", fileName)
		}
		return rows, nil
	case ".csv":
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
		r.FieldsPerRecord, r.LazyQuotes = -1, true
		rows, err := r.ReadAll()
		if err != nil {
			return nil, invalid("Couldn't read %s as a CSV file", fileName)
		}
		return rows, nil
	}
	return nil, invalid("Upload an Excel (.xlsx) or CSV file")
}

func cell(row []string, col int) string {
	if col < 0 || col >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[col])
}

// parseList reads the file's badge number column (a header like "Badge no" or
// "Member ID"), with the optional name and geographical group columns. Repeats
// of a badge number go to duplicates (the first row is kept); rows with a name
// but no number are counted in blank.
func parseList(fileName string, data []byte) (rows []models.ListEntry, duplicates []models.ListRow, blank int, err error) {
	sheet, err := readRows(fileName, data)
	if err != nil {
		return nil, nil, 0, err
	}

	header, idCol, nameCol, groupCol := -1, -1, -1, -1
	for i := 0; i < len(sheet) && i < headerScanRows && header < 0; i++ {
		for c, v := range sheet[i] {
			if badgeHeader.MatchString(v) {
				header, idCol = i, c
				break
			}
		}
	}
	if header < 0 {
		return nil, nil, 0, invalid(`%s has no "Badge no" or "Member ID" column`, fileName)
	}
	for c, v := range sheet[header] {
		switch {
		case nameCol < 0 && nameHeader.MatchString(v):
			nameCol = c
		case groupCol < 0 && groupHeader.MatchString(v):
			groupCol = c
		}
	}

	rows, duplicates = []models.ListEntry{}, []models.ListRow{}
	seen := map[string]bool{}
	for i := header + 1; i < len(sheet); i++ {
		no, name, group := cell(sheet[i], idCol), cell(sheet[i], nameCol), cell(sheet[i], groupCol)
		if no == "" {
			if name != "" {
				blank++
			}
			continue
		}
		if len(no) > 50 {
			return nil, nil, 0, invalid("Row %d has a badge number longer than 50 characters", i+1)
		}
		no = displayNo(no)
		key := listKey(no)
		if seen[key] {
			duplicates = append(duplicates, models.ListRow{Row: i + 1, MemberNo: no, Name: name, Group: group})
			continue
		}
		seen[key] = true
		rows = append(rows, models.ListEntry{MemberNo: no, Name: name, Group: group})
		if len(rows) > models.MaxListRows {
			return nil, nil, 0, invalid("The list can have up to %d members", models.MaxListRows)
		}
	}
	if len(rows) == 0 {
		return nil, nil, 0, invalid("%s has no badge numbers under its header row", fileName)
	}
	return rows, duplicates, blank, nil
}

// loadList is the GC list by member key, or nil while none was uploaded.
func (s *GiftChecksService) loadList(ctx context.Context) (map[string]models.ListEntry, error) {
	list, err := s.repo.ListEntries(ctx)
	if err != nil || len(list) > 0 {
		return list, err
	}
	// No members: either no list was ever uploaded (nil: the ledger rule
	// applies) or an admin cleared it (empty but not nil: nobody can claim).
	summary, err := s.repo.ListSummary(ctx)
	if err != nil {
		return nil, err
	}
	if summary.Cleared {
		return map[string]models.ListEntry{}, nil
	}
	return nil, nil
}

func (s *GiftChecksService) ListSummary(ctx context.Context) (*models.ListSummary, error) {
	return s.repo.ListSummary(ctx)
}

// CheckList reads an uploaded file and reports who is on it and what saving
// it would change, without saving anything.
func (s *GiftChecksService) CheckList(ctx context.Context, fileName string, file io.Reader) (*models.ListCheck, error) {
	data, err := io.ReadAll(io.LimitReader(file, models.MaxListBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > models.MaxListBytes {
		return nil, invalid("The file is too large (up to %d MB)", models.MaxListBytes>>20)
	}
	rows, duplicates, blank, err := parseList(fileName, data)
	if err != nil {
		return nil, err
	}

	qrNos, err := s.repo.QRMemberNos(ctx)
	if err != nil {
		return nil, err
	}
	hasQR := make(map[string]bool, len(qrNos))
	for _, no := range qrNos {
		hasQR[listKey(no)] = true
	}
	index, err := s.index.LedgerIndex(ctx)
	if err != nil {
		return nil, err
	}
	onLedger := make(map[string]bool, len(index))
	for no := range index {
		onLedger[listKey(no)] = true
	}
	summary, err := s.repo.ListSummary(ctx)
	if err != nil {
		return nil, err
	}
	claims, err := s.repo.Claims(ctx, claimYear())
	if err != nil {
		return nil, err
	}

	check := &models.ListCheck{
		FileName: filepath.Base(fileName), Rows: len(rows) + len(duplicates), Members: rows, Duplicates: duplicates,
		Blank: blank, ClaimedRemoved: []models.ListEntry{}, CurrentCount: summary.Count,
	}
	onFile := make(map[string]bool, len(rows))
	for _, r := range rows {
		key := listKey(r.MemberNo)
		onFile[key] = true
		switch {
		case hasQR[key]:
			check.WithQR++
		case onLedger[key]:
			check.WithoutQR++
		default:
			check.WithoutQR++
			check.Unknown++
		}
	}
	for no := range claims {
		if !onFile[listKey(no)] {
			check.ClaimedRemoved = append(check.ClaimedRemoved, models.ListEntry{MemberNo: no})
		}
	}
	return check, nil
}

// SaveList replaces the GC list with the confirmed members.
func (s *GiftChecksService) SaveList(ctx context.Context, req *models.SaveListRequest, actor audit_models.Actor) (*models.ListSummary, error) {
	if len(req.Members) == 0 {
		return nil, invalid("The list has no members")
	}
	if len(req.Members) > models.MaxListRows {
		return nil, invalid("The list can have up to %d members", models.MaxListRows)
	}

	seen := make(map[string]bool, len(req.Members))
	keys := make([]string, 0, len(req.Members))
	members := make([]models.ListEntry, 0, len(req.Members))
	for _, m := range req.Members {
		m.MemberNo, m.Name, m.Group = displayNo(m.MemberNo), strings.TrimSpace(m.Name), strings.TrimSpace(m.Group)
		key := listKey(m.MemberNo)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
		members = append(members, m)
	}

	fileName := strings.TrimSpace(filepath.Base(req.FileName))
	if fileName == "." || len(fileName) > 255 {
		fileName = ""
	}
	if err := s.repo.ReplaceList(ctx, fileName, keys, members, actor.UserPanelID, actor.Name,
		actor.Log(cc.AUDIT_UPLOADED_GIFT_CHECK_LIST, "")); err != nil {
		return nil, err
	}
	return s.repo.ListSummary(ctx)
}

// ClearList empties the GC list so that nobody can claim a gift check (every
// member shows "can't claim") until a new list is uploaded, once the admin's
// own password checks out (a wrong one counts toward the login lockout, like
// the other resets). Claims already made are kept.
func (s *GiftChecksService) ClearList(ctx context.Context, req *models.ResetRequest, actor audit_models.Actor, userAgent string) (*models.ListSummary, error) {
	if err := s.passwords.ConfirmPassword(ctx, actor.UserPanelID, req.Password, actor.IP, userAgent); err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceList(ctx, "", nil, nil, actor.UserPanelID, actor.Name,
		actor.Log(cc.AUDIT_CLEARED_GIFT_CHECK_LIST, "")); err != nil {
		return nil, err
	}
	return s.repo.ListSummary(ctx)
}
