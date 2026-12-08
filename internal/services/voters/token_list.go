package services

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"

	cc "fairchild-admin-panel-be/internal/constants"
	audit_models "fairchild-admin-panel-be/internal/models/audit"
	models "fairchild-admin-panel-be/internal/models/voters"
)

// The election token list is who receives tokens and how much. It is apart
// from the voters' master list: uploading one never changes the other, and a
// member needn't be a voter to be on it.

// parseTokenList reads an uploaded token file's first worksheet (or a CSV):
// a member ID column ("Badge", "Member ID", ...), an optional name and the
// ATTENDANCE, COMPLETE SURVEY and LUCKY PICK PRIZE columns. A Category
// column, if there is one, is ignored. Repeats of a member ID go to
// duplicates (the first row is kept).
func parseTokenList(fileName string, data []byte) (rows, duplicates []models.MasterListRow, blank int, err error) {
	sheets, err := readWorkbook(fileName, data)
	if err != nil {
		return nil, nil, 0, err
	}
	read, bad, blank, err := parseSheet(sheets[0], "")
	if err != nil {
		return nil, nil, 0, err
	}
	// Rows whose category couldn't be read still carry tokens.
	read = append(read, bad...)
	slices.SortStableFunc(read, func(a, b models.MasterListRow) int { return a.Row - b.Row })

	rows, duplicates = []models.MasterListRow{}, []models.MasterListRow{}
	seen := map[string]bool{}
	for _, r := range read {
		key := strings.ToUpper(r.MemberNo)
		if seen[key] {
			duplicates = append(duplicates, r)
			continue
		}
		seen[key] = true
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		return nil, nil, 0, invalid("%s has no member IDs under the \"Badge\", \"Member ID\" or \"Reference ID\" column", fileName)
	}
	if len(rows) > models.MaxMasterListRows {
		return nil, nil, 0, invalid("A token list can have up to %d members", models.MaxMasterListRows)
	}
	return rows, duplicates, blank, nil
}

// matchTokenRows splits rows into members with a portal account (one each),
// rows with none, and repeats.
func matchTokenRows(idx accountIndex, rows []models.MasterListRow) (members []models.TokenListMember, notFound, duplicates []models.MasterListRow) {
	members, notFound, duplicates = []models.TokenListMember{}, []models.MasterListRow{}, []models.MasterListRow{}
	seen := map[int64]bool{}
	var missing []string
	for _, r := range rows {
		a, ok := idx.find(r.MemberNo)
		if !ok {
			key := strings.ToUpper(r.MemberNo)
			if slices.Contains(missing, key) {
				duplicates = append(duplicates, r)
			} else {
				missing = append(missing, key)
				notFound = append(notFound, r)
			}
			continue
		}
		if seen[a.UserID] {
			duplicates = append(duplicates, r)
			continue
		}
		seen[a.UserID] = true
		members = append(members, models.TokenListMember{
			MemberNo: a.MemberNo, ListedName: r.Name, AccountName: a.Name, Status: a.Status,
			Tokens: r.Tokens, UserID: a.UserID,
		})
	}
	return members, notFound, duplicates
}

func (s *VotersService) TokenListSummary(ctx context.Context) (*models.TokenListSummary, error) {
	return s.repo.TokenListSummary(ctx)
}

// CheckTokenList reads an uploaded token file and reports which members have
// a portal account and what they're owed, without saving anything.
func (s *VotersService) CheckTokenList(ctx context.Context, fileName string, file io.Reader) (*models.TokenListCheck, error) {
	if err := s.requireElectionOn(ctx); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, models.MaxMasterListBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > models.MaxMasterListBytes {
		return nil, invalid("The file is too large (up to %d MB)", models.MaxMasterListBytes>>20)
	}

	rows, fileDuplicates, blank, err := parseTokenList(fileName, data)
	if err != nil {
		return nil, err
	}
	accounts, err := s.repo.LoadAccounts(ctx)
	if err != nil {
		return nil, err
	}
	summary, err := s.repo.TokenListSummary(ctx)
	if err != nil {
		return nil, err
	}
	members, notFound, duplicates := matchTokenRows(newAccountIndex(accounts), rows)

	check := &models.TokenListCheck{
		FileName: filepath.Base(fileName), Rows: len(rows) + len(fileDuplicates), Members: members, NotFound: notFound,
		Duplicates: append(append([]models.MasterListRow{}, fileDuplicates...), duplicates...),
		Blank:      blank, CurrentCount: summary.Count,
	}
	for _, m := range members {
		check.Attendance += m.Attendance
		check.Survey += m.Survey
		check.LuckyPick += m.LuckyPick
		if m.Attendance+m.Survey+m.LuckyPick <= 0 {
			check.NoTokens++
		}
	}
	check.Total = check.Attendance + check.Survey + check.LuckyPick
	return check, nil
}

// SaveTokenList replaces the token list with the confirmed members. They're
// matched to portal accounts again, so one removed since the check is left
// out. Who can vote is not touched.
func (s *VotersService) SaveTokenList(ctx context.Context, req *models.SaveTokenListRequest, actor audit_models.Actor) (*models.TokenListSummary, error) {
	if err := s.requireElectionOn(ctx); err != nil {
		return nil, err
	}
	if len(req.Members) == 0 {
		return nil, invalid("The token list has no members with a portal account")
	}
	if len(req.Members) > models.MaxMasterListRows {
		return nil, invalid("A token list can have up to %d members", models.MaxMasterListRows)
	}
	for _, r := range req.Members {
		if !validTokens(r.Tokens) {
			return nil, invalid("Member %s has a token amount outside 0 to %d", r.MemberNo, models.MaxToken)
		}
	}
	accounts, err := s.repo.LoadAccounts(ctx)
	if err != nil {
		return nil, err
	}
	members, _, _ := matchTokenRows(newAccountIndex(accounts), req.Members)
	if len(members) == 0 {
		return nil, invalid("None of these members has a portal account")
	}

	fileName := strings.TrimSpace(filepath.Base(req.FileName))
	if fileName == "." || len(fileName) > 255 {
		fileName = ""
	}
	if err := s.repo.ReplaceTokenList(ctx, fileName, members, actor.UserPanelID, actor.Name,
		actor.Log(cc.AUDIT_UPLOADED_TOKEN_LIST, "")); err != nil {
		return nil, err
	}
	return s.repo.TokenListSummary(ctx)
}
