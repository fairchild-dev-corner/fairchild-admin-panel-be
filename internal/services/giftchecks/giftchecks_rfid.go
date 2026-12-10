package services

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	cc "fairchild-admin-panel-be/internal/constants"
	audit_models "fairchild-admin-panel-be/internal/models/audit"
	models "fairchild-admin-panel-be/internal/models/giftchecks"
)

// RFID cards: an RFID reader types what it read like a keyboard, as the card
// number in digits ("436772268") or as the card's bytes in hex ("AC 9D 08 1A"
// or "1A089DAC"). The card file (Coop Members.xlsx) has both for each card,
// and the digits are the bytes read the other way round: AC 9D 08 1A is
// 0x1A089DAC = 436772268. Readers differ in which order they type, so a
// scan is matched in either.

var (
	cardHeader     = regexp.MustCompile(`(?i)^\s*card[\s_]*(no\.?|number|num|id)\s*$`)
	hexHeader      = regexp.MustCompile(`(?i)^\s*hex([\s_]*code)?\s*$`)
	companyHeader  = regexp.MustCompile(`(?i)^s*(emp(loyee)?[s_]*(no.?|number|id)?|company[s_]*(id|no.?|number))s*$`)
	cardNameHeader = regexp.MustCompile(`(?i)^\s*(name(\s*of\s*(the\s*)?(member|client))?|full\s*name|member'?s?\s*name)\s*$`)
	digitsOnly     = regexp.MustCompile(`^[0-9]+$`)
	hexOnly        = regexp.MustCompile(`^[0-9A-F]+$`)
	cardSeparators = strings.NewReplacer(" ", "", ":", "", "-", "", "\t", "")
)

// swap32 reverses the four bytes of n.
func swap32(n uint32) uint32 {
	return n>>24 | n>>8&0xff00 | n<<8&0xff0000 | n<<24
}

// reverseHexBytes reverses the byte order of an even-length hex string.
func reverseHexBytes(h string) string {
	var b strings.Builder
	for i := len(h) - 2; i >= 0; i -= 2 {
		b.WriteString(h[i : i+2])
	}
	return b.String()
}

// cleanHex is a hex code as stored: upper case, no spaces, colons, dashes or
// 0x. "" unless it is whole bytes of hex, 4 to 10 of them.
func cleanHex(raw string) string {
	h := strings.ToUpper(cardSeparators.Replace(strings.TrimSpace(raw)))
	h = strings.TrimPrefix(h, "0X")
	if len(h) < 8 || len(h) > 20 || len(h)%2 != 0 || !hexOnly.MatchString(h) {
		return ""
	}
	return h
}

// cleanCardNo is a card number as stored: digits without leading zeros, or ""
// when it isn't digits.
func cleanCardNo(raw string) string {
	d := strings.TrimSpace(raw)
	if !digitsOnly.MatchString(d) || len(d) > 20 {
		return ""
	}
	if d = strings.TrimLeft(d, "0"); d == "" {
		d = "0"
	}
	return d
}

// normalizeCard makes the stored card number and hex of a file row. A missing
// one is worked out from the other (4-byte cards only). ok is false when
// neither is readable, or the card number isn't one a 4-byte card can have.
func normalizeCard(cardRaw, hexRaw string) (cardNo, hexCode string, ok bool) {
	cardNo, hexCode = cleanCardNo(cardRaw), cleanHex(hexRaw)
	switch {
	case cardNo == "" && hexCode == "":
		return "", "", false
	case hexCode == "":
		n, err := strconv.ParseUint(cardNo, 10, 32)
		if err != nil {
			return "", "", false
		}
		hexCode = reverseHexBytes(fmt.Sprintf("%08X", n))
	case cardNo == "" && len(hexCode) == 8:
		n, _ := strconv.ParseUint(reverseHexBytes(hexCode), 16, 32)
		cardNo = strconv.FormatUint(n, 10)
	case cardNo == "":
		return "", "", false
	}
	return cardNo, hexCode, true
}

// rfidCandidates are the stored forms a scanned value can take: card numbers
// (digits) and card bytes (hex). Nothing for a value that can't be a card,
// such as a QR code's long hex.
func rfidCandidates(raw string) (cards, hexes []string) {
	s := strings.ToUpper(cardSeparators.Replace(strings.TrimSpace(raw)))
	s = strings.TrimPrefix(s, "0X")
	if s == "" || len(s) > 10 {
		return nil, nil
	}
	addCard := func(n uint64) {
		for _, c := range []string{
			strconv.FormatUint(n, 10),
			strconv.FormatUint(uint64(swap32(uint32(n))), 10),
		} {
			if !containsString(cards, c) {
				cards = append(cards, c)
			}
		}
	}
	if digitsOnly.MatchString(s) && len(s) <= 10 {
		if n, err := strconv.ParseUint(s, 10, 32); err == nil {
			addCard(n)
		}
	}
	// Only 4-byte cards: the QR codes on IDs are longer hex strings, which must
	// never be taken for a card.
	if h := cleanHex(s); len(h) == 8 {
		hexes = append(hexes, h)
		if r := reverseHexBytes(h); r != h {
			hexes = append(hexes, r)
		}
		n, _ := strconv.ParseUint(h, 16, 32)
		addCard(n)
	}
	return cards, hexes
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// parseRFID reads the card file's first worksheet (or a CSV): a badge number
// column ("Badge No"), a "card_no" and/or "HEX_CODE" column and optionally a
// name. Rows that repeat a card, or can't be read, go to skipped (the first
// row is kept); rows with a name but no badge number are counted in blank.
func parseRFID(fileName string, data []byte) (cards []models.RFIDEntry, skipped []models.RFIDRow, blank int, err error) {
	sheet, err := readRows(fileName, data)
	if err != nil {
		return nil, nil, 0, err
	}

	header, idCol, nameCol, cardCol, hexCol, companyCol := -1, -1, -1, -1, -1, -1
	for i := 0; i < len(sheet) && i < headerScanRows && header < 0; i++ {
		for c, v := range sheet[i] {
			if badgeHeader.MatchString(v) {
				header, idCol = i, c
				break
			}
		}
	}
	if header < 0 {
		return nil, nil, 0, invalid(`%s has no "Badge No" column`, fileName)
	}
	for c, v := range sheet[header] {
		switch {
		case nameCol < 0 && cardNameHeader.MatchString(v):
			nameCol = c
		case cardCol < 0 && cardHeader.MatchString(v):
			cardCol = c
		case hexCol < 0 && hexHeader.MatchString(v):
			hexCol = c
		case companyCol < 0 && companyHeader.MatchString(v):
			companyCol = c
		}
	}
	if cardCol < 0 && hexCol < 0 {
		return nil, nil, 0, invalid(`%s has no "card_no" or "HEX_CODE" column`, fileName)
	}

	cards, skipped = []models.RFIDEntry{}, []models.RFIDRow{}
	seenCard, seenHex := map[string]bool{}, map[string]bool{}
	for i := header + 1; i < len(sheet); i++ {
		no, name := cell(sheet[i], idCol), cell(sheet[i], nameCol)
		rawCard, rawHex := cell(sheet[i], cardCol), cell(sheet[i], hexCol)
		companyID := cell(sheet[i], companyCol)
		if len(companyID) > 50 {
			companyID = companyID[:50]
		}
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
		skip := func(reason string) {
			skipped = append(skipped, models.RFIDRow{Row: i + 1, MemberNo: no, Name: name, CardNo: rawCard, Reason: reason})
		}
		cardNo, hexCode, ok := normalizeCard(rawCard, rawHex)
		switch {
		case !ok:
			skip("Card number can't be read")
		case seenCard[cardNo] || seenHex[hexCode]:
			skip("This card is listed more than once")
		default:
			seenCard[cardNo], seenHex[hexCode] = true, true
			cards = append(cards, models.RFIDEntry{MemberNo: no, Name: name, CompanyID: companyID, CardNo: cardNo, Hex: hexCode})
			if len(cards) > models.MaxRFIDRows {
				return nil, nil, 0, invalid("The list can have up to %d cards", models.MaxRFIDRows)
			}
		}
	}
	if len(cards) == 0 {
		return nil, nil, 0, invalid("%s has no readable cards under its header row", fileName)
	}
	return cards, skipped, blank, nil
}

func (s *GiftChecksService) RFIDSummary(ctx context.Context) (*models.RFIDSummary, error) {
	return s.repo.RFIDSummary(ctx)
}

// CheckRFID reads an uploaded card file and reports what's on it, without
// saving anything.
func (s *GiftChecksService) CheckRFID(ctx context.Context, fileName string, file io.Reader) (*models.RFIDCheck, error) {
	data, err := io.ReadAll(io.LimitReader(file, models.MaxRFIDBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > models.MaxRFIDBytes {
		return nil, invalid("The file is too large (up to %d MB)", models.MaxRFIDBytes>>20)
	}
	cards, skipped, blank, err := parseRFID(fileName, data)
	if err != nil {
		return nil, err
	}
	index, err := s.index.LedgerIndex(ctx)
	if err != nil {
		return nil, err
	}
	onLedger := make(map[string]bool, len(index))
	for no := range index {
		onLedger[listKey(no)] = true
	}
	summary, err := s.repo.RFIDSummary(ctx)
	if err != nil {
		return nil, err
	}

	check := &models.RFIDCheck{
		FileName: filepath.Base(fileName), Rows: len(cards) + len(skipped), Cards: cards, Skipped: skipped,
		Blank: blank, CurrentCount: summary.Count,
	}
	members := map[string]bool{}
	for _, c := range cards {
		key := listKey(c.MemberNo)
		members[key] = true
		if !onLedger[key] {
			check.Unknown++
		}
	}
	check.Members = len(members)
	return check, nil
}

// SaveRFID replaces the card list with the confirmed cards.
func (s *GiftChecksService) SaveRFID(ctx context.Context, req *models.SaveRFIDRequest, actor audit_models.Actor) (*models.RFIDSummary, error) {
	if len(req.Cards) == 0 {
		return nil, invalid("The list has no cards")
	}
	if len(req.Cards) > models.MaxRFIDRows {
		return nil, invalid("The list can have up to %d cards", models.MaxRFIDRows)
	}

	seenCard, seenHex := map[string]bool{}, map[string]bool{}
	cards := make([]models.RFIDEntry, 0, len(req.Cards))
	for _, c := range req.Cards {
		cardNo, hexCode, ok := normalizeCard(c.CardNo, c.Hex)
		no := displayNo(c.MemberNo)
		if !ok || no == "" || seenCard[cardNo] || seenHex[hexCode] {
			continue
		}
		seenCard[cardNo], seenHex[hexCode] = true, true
		cards = append(cards, models.RFIDEntry{MemberNo: no, Name: strings.TrimSpace(c.Name), CompanyID: strings.TrimSpace(c.CompanyID), CardNo: cardNo, Hex: hexCode})
	}
	if len(cards) == 0 {
		return nil, invalid("The list has no readable cards")
	}

	fileName := strings.TrimSpace(filepath.Base(req.FileName))
	if fileName == "." || len(fileName) > 255 {
		fileName = ""
	}
	if err := s.repo.ReplaceRFID(ctx, fileName, cards, actor.UserPanelID, actor.Name,
		actor.Log(cc.AUDIT_UPLOADED_RFID_CARDS, "")); err != nil {
		return nil, err
	}
	return s.repo.RFIDSummary(ctx)
}

// companyIDs is the company id of each member on the RFID card list, by
// member key.
func (s *GiftChecksService) companyIDs(ctx context.Context) (map[string]string, error) {
	byNo, err := s.repo.RFIDCompanyIDs(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(byNo))
	for no, id := range byNo {
		out[listKey(no)] = id
	}
	return out, nil
}

// fillCompanyIDs sets each row's company id. A failed lookup leaves them blank.
func (s *GiftChecksService) fillCompanyIDs(ctx context.Context, rows []*models.GiftCheckMember) {
	ids, err := s.companyIDs(ctx)
	if err != nil {
		return
	}
	for _, row := range rows {
		row.CompanyID = ids[listKey(row.MemberNo)]
	}
}
