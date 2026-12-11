package services

import (
	"context"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	cc "fairchild-admin-panel-be/internal/constants"
	interfaces "fairchild-admin-panel-be/internal/interfaces"
	audit_models "fairchild-admin-panel-be/internal/models/audit"
	models "fairchild-admin-panel-be/internal/models/giftchecks"
	portal_models "fairchild-admin-panel-be/internal/models/portal"
	"fairchild-admin-panel-be/internal/utils"
)

// Only regular and associate members can claim a gift check, and only while
// their ledger account is open (not closed or disapproved).
var (
	eligibleCategories = []string{"regular", "associate"}
	closedStatuses     = []string{"closed", "disapproved"}
)

type GiftChecksService struct {
	repo      interfaces.GiftChecksRepositoryInterface
	index     interfaces.LedgerIndexInterface
	names     interfaces.LedgerNamesInterface
	passwords interfaces.PasswordConfirmerInterface
}

func NewGiftChecksService(
	repo interfaces.GiftChecksRepositoryInterface,
	index interfaces.LedgerIndexInterface,
	names interfaces.LedgerNamesInterface,
	passwords interfaces.PasswordConfirmerInterface,
) *GiftChecksService {
	return &GiftChecksService{repo: repo, index: index, names: names, passwords: passwords}
}

// Reset deletes every claim, so everyone is back to not yet claimed, once
// the admin's own password checks out (a wrong one is recorded and counts
// toward the login lockout, like turning the election on or off). The audit
// log keeps who claimed what.
func (s *GiftChecksService) Reset(ctx context.Context, req *models.ResetRequest, actor audit_models.Actor, userAgent string) (*models.ResetResult, error) {
	if err := s.passwords.ConfirmPassword(ctx, actor.UserPanelID, req.Password, actor.IP, userAgent); err != nil {
		return nil, err
	}
	cleared, err := s.repo.ClearClaims(ctx, actor.Log(cc.AUDIT_RESET_GIFT_CHECK_CLAIMS, ""))
	if err != nil {
		return nil, err
	}
	return &models.ResetResult{Cleared: cleared}, nil
}

// Lookup reads a scanned code without claiming anything, so staff can check
// that the scanner works before the line starts. The outcome is "found" or
// "unknown_code"; the member shows whether they can claim and have claimed.
func (s *GiftChecksService) Lookup(ctx context.Context, code string) (*models.ScanResult, error) {
	m, _, err := s.findScanned(ctx, code)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return &models.ScanResult{Outcome: models.OutcomeUnknownCode, Message: unknownCodeMessage}, nil
	}
	index, err := s.index.LedgerIndex(ctx)
	if err != nil {
		return nil, err
	}
	claims, err := s.repo.Claims(ctx, claimYear())
	if err != nil {
		return nil, err
	}
	list, err := s.loadList(ctx)
	if err != nil {
		return nil, err
	}
	row := describe(*m, index, claims, list)
	s.nameFromLedger(ctx, &row)

	msg := "Scanner works. Nothing was claimed."
	switch {
	case row.Claimed:
		msg = "Scanner works. This member has already claimed."
	case !row.Eligible:
		msg = "Scanner works. " + row.IneligibleReason + "."
	}
	return &models.ScanResult{Outcome: models.OutcomeFound, Member: &row, Message: msg}, nil
}

// claimYear is the year a claim counts for, in Asia/Manila - the same rule
// as the election token claims.
func claimYear() int {
	return time.Now().In(utils.ManilaTZ).Year()
}

// eligibility picks the member's ledger record and says whether it can
// claim. A member number can be on several ledgers: an open regular or
// associate record wins (the one matching the portal account's client id
// first), else the first record is shown with why it doesn't qualify.
func eligibility(links []portal_models.LedgerLink, clientID string) (link portal_models.LedgerLink, eligible bool, reason string) {
	if len(links) == 0 {
		return portal_models.LedgerLink{}, false, "Not on any branch ledger"
	}
	var found *portal_models.LedgerLink
	for i := range links {
		l := links[i]
		if !slices.Contains(eligibleCategories, l.Category) || slices.Contains(closedStatuses, l.Status) {
			continue
		}
		if clientID != "" && clientID == strconv.FormatInt(l.ClientID, 10) {
			return l, true, ""
		}
		if found == nil {
			found = &links[i]
		}
	}
	if found != nil {
		return *found, true, ""
	}

	link = links[0]
	switch {
	case link.Category == "":
		return link, false, "Not a regular or associate member"
	case !slices.Contains(eligibleCategories, link.Category):
		return link, false, "Not a regular or associate member (" + link.Category + ")"
	default:
		return link, false, "Ledger account " + link.Status
	}
}

// describe builds a member's row from their QR record, ledger records and
// the claims on record this year.
func describe(m models.QRMember, index map[string][]portal_models.LedgerLink, claims map[string]models.Claim, list map[string]models.ListEntry) models.GiftCheckMember {
	link, eligible, reason := eligibility(index[m.MemberNo], m.ClientID)
	listed, onList := list[listKey(m.MemberNo)]
	if list != nil {
		// A GC list overrules the ledger: whoever is on it can claim.
		eligible, reason = onList, ""
		if !onList {
			reason = reasonNotOnList
		}
	}
	row := models.GiftCheckMember{
		MemberNo: m.MemberNo, Name: m.Name, AccountStatus: m.AccountStatus,
		Branch: link.Branch, Category: link.Category, LedgerStatus: link.Status,
		Eligible: eligible, IneligibleReason: reason,
	}
	if row.Name == "" {
		row.Name = listed.Name
	}
	if c, ok := claims[m.MemberNo]; ok {
		setClaimed(&row, c)
	}
	return row
}

func setClaimed(row *models.GiftCheckMember, c models.Claim) {
	at := c.ClaimedAt
	row.Claimed, row.ClaimedAt, row.ClaimedBy, row.ClaimMethod = true, &at, c.ClaimedBy, c.Method
}

// List pages the members with a QR code: every one, or those who claimed, who
// can still claim, or who can't. Counts cover the search.
func (s *GiftChecksService) List(ctx context.Context, q models.GiftCheckListQuery) (*models.GiftCheckPage, error) {
	year := claimYear()
	members, err := s.repo.ListMembers(ctx, strings.TrimSpace(q.Search))
	if err != nil {
		return nil, err
	}
	claims, err := s.repo.Claims(ctx, year)
	if err != nil {
		return nil, err
	}
	index, err := s.index.LedgerIndex(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.loadList(ctx)
	if err != nil {
		return nil, err
	}

	page := &models.GiftCheckPage{Page: q.Page, PageSize: q.PageSize, Year: year}
	rows := make([]models.GiftCheckMember, 0, len(members))
	for _, m := range members {
		row := describe(m, index, claims, list)
		page.Counts.All++
		switch {
		case row.Claimed:
			page.Counts.Claimed++
		case row.Eligible:
			page.Counts.Unclaimed++
		default:
			page.Counts.Ineligible++
		}
		if inTab(q.Status, row) {
			rows = append(rows, row)
		}
	}

	// Members who qualify but have no QR code: counted for the tile, and
	// listed on their own tab.
	noQR, err := s.withoutQR(ctx, index, list, strings.TrimSpace(q.Search))
	if err != nil {
		return nil, err
	}
	page.Counts.NoQR = len(noQR)
	if q.Status == models.TabNoQR {
		rows = noQR
	}

	page.Total = len(rows)
	if lastPage := max(1, (page.Total+q.PageSize-1)/q.PageSize); page.Page > lastPage {
		page.Page = lastPage
	}
	from := min(len(rows), (page.Page-1)*q.PageSize)
	page.Items = rows[from:min(len(rows), from+q.PageSize)]
	if page.Items == nil {
		page.Items = []models.GiftCheckMember{}
	}
	named := make([]*models.GiftCheckMember, len(page.Items))
	for i := range page.Items {
		named[i] = &page.Items[i]
	}
	s.fillNames(ctx, named)
	s.fillCompanyIDs(ctx, named)
	return page, nil
}

// withoutQR lists the members who can claim but have no QR code - the ones on
// the GC list, or without one the regular and associate members with an open
// ledger account - that is, no row in member_qr_code (no row in member_qr_code), by member number,
// optionally limited to member numbers containing search. They qualify for a
// gift check but their ID can't be scanned. Member numbers are compared
// ignoring case and leading zeros. Names are filled in later, for the page shown.
func (s *GiftChecksService) withoutQR(ctx context.Context, index map[string][]portal_models.LedgerLink, list map[string]models.ListEntry, search string) ([]models.GiftCheckMember, error) {
	nos, err := s.repo.QRMemberNos(ctx)
	if err != nil {
		return nil, err
	}
	have := make(map[string]bool, len(nos))
	for _, no := range nos {
		have[listKey(no)] = true
	}

	needle := strings.ToLower(search)
	var rows []models.GiftCheckMember
	// The company id is searchable too.
	var companies map[string]string
	if needle != "" {
		companies, _ = s.companyIDs(ctx)
	}
	matches := func(no, name string) bool {
		return needle == "" || strings.Contains(strings.ToLower(no), needle) || strings.Contains(strings.ToLower(name), needle) ||
			strings.Contains(strings.ToLower(companies[listKey(no)]), needle)
	}

	// With a GC list, the members on it who have no QR code - whether or not
	// the ledger knows them.
	if list != nil {
		byKey := make(map[string][]portal_models.LedgerLink, len(index))
		for no, links := range index {
			byKey[listKey(no)] = append(byKey[listKey(no)], links...)
		}
		for key, e := range list {
			if have[key] {
				continue
			}
			if !matches(e.MemberNo, e.Name) {
				continue
			}
			link, _, _ := eligibility(byKey[key], "")
			rows = append(rows, models.GiftCheckMember{
				MemberNo: e.MemberNo, Name: e.Name, Branch: link.Branch, Category: link.Category, LedgerStatus: link.Status,
				Eligible: true, NoQR: true,
			})
		}
		slices.SortFunc(rows, func(a, b models.GiftCheckMember) int { return strings.Compare(a.MemberNo, b.MemberNo) })
		return rows, nil
	}

	for no, links := range index {
		if no == "" || have[listKey(no)] {
			continue
		}
		if !matches(no, "") {
			continue
		}
		link, eligible, _ := eligibility(links, "")
		if !eligible {
			continue
		}
		rows = append(rows, models.GiftCheckMember{
			MemberNo: no, Branch: link.Branch, Category: link.Category, LedgerStatus: link.Status,
			Eligible: true, NoQR: true,
		})
	}
	slices.SortFunc(rows, func(a, b models.GiftCheckMember) int { return strings.Compare(a.MemberNo, b.MemberNo) })
	return rows, nil
}

func inTab(tab string, row models.GiftCheckMember) bool {
	switch tab {
	case models.TabNoQR:
		return false // those members aren't on the QR list; see withoutQR
	case models.TabClaimed:
		return row.Claimed
	case models.TabUnclaimed:
		return !row.Claimed && row.Eligible
	case models.TabIneligible:
		return !row.Claimed && !row.Eligible
	}
	return true
}

// fillNames names the members who have no portal account from their branch
// ledger, one query per branch however many there are. A failed lookup
// leaves the names blank.
func (s *GiftChecksService) fillNames(ctx context.Context, rows []*models.GiftCheckMember) {
	byBranch := map[string][]string{}
	for _, row := range rows {
		if row.Name == "" && row.Branch != "" {
			byBranch[row.Branch] = append(byBranch[row.Branch], row.MemberNo)
		}
	}
	for branch, memberNos := range byBranch {
		names, err := s.names.NamesByMemberNos(ctx, branch, memberNos)
		if err != nil {
			continue
		}
		for _, row := range rows {
			if row.Name == "" && row.Branch == branch {
				row.Name = names[row.MemberNo]
			}
		}
	}
}

// nameFromLedger is fillNames for one member.
func (s *GiftChecksService) nameFromLedger(ctx context.Context, row *models.GiftCheckMember) {
	s.fillNames(ctx, []*models.GiftCheckMember{row})
}

// codeCandidates are the stored forms a scanned value can take. The QR holds
// the code hex-encoded (as member_qr_code.m_qr stores it); a person may also
// type the plain code, which is hex-encoded to match.
func codeCandidates(raw string) []string {
	code := strings.TrimSpace(raw)
	if code == "" {
		return nil
	}
	var out []string
	if _, err := hex.DecodeString(code); err == nil {
		out = append(out, strings.ToLower(code))
	}
	if enc := hex.EncodeToString([]byte(code)); !slices.Contains(out, enc) {
		out = append(out, enc)
	}
	return out
}

const unknownCodeMessage = "This code isn't on any member's ID or RFID card."

// findScanned finds the member a scanned value belongs to: an RFID card (the
// card number or its bytes, see rfidCandidates), else the QR code on their ID.
// viaRFID says which one matched.
func (s *GiftChecksService) findScanned(ctx context.Context, code string) (m *models.QRMember, viaRFID bool, err error) {
	if cards, hexes := rfidCandidates(code); len(cards)+len(hexes) > 0 {
		if m, err = s.repo.FindMemberByRFID(ctx, cards, hexes); err != nil || m != nil {
			return m, m != nil, err
		}
	}
	m, err = s.repo.FindMemberByCodes(ctx, codeCandidates(code))
	return m, false, err
}

// targetOf is what an audit entry shows for a member: number and name.
func targetOf(memberNo, name string) string {
	if name == "" {
		return memberNo
	}
	return memberNo + " - " + name
}

// claimOutcome is what happened when a claim was tried. A refused claim
// (not eligible, already claimed) is audited and is not an error.
type claimOutcome struct {
	member         models.GiftCheckMember
	alreadyClaimed bool
	notEligible    bool
}

// Scan claims the gift check for the member whose QR code was scanned. The
// outcome says what happened; refused scans (already claimed, not eligible,
// unknown code) are audited too, so repeated attempts show in the log.
func (s *GiftChecksService) Scan(ctx context.Context, code string, actor audit_models.Actor) (*models.ScanResult, error) {
	m, viaRFID, err := s.findScanned(ctx, code)
	if err != nil {
		return nil, err
	}
	if m == nil {
		shown := utils.Truncate(strings.TrimSpace(code), 60)
		if err := s.repo.RecordAudit(ctx, actor.Log(cc.AUDIT_BLOCKED_GIFT_CHECK_CLAIM, "Unknown QR or RFID code "+shown)); err != nil {
			return nil, err
		}
		return &models.ScanResult{Outcome: models.OutcomeUnknownCode, Message: unknownCodeMessage}, nil
	}

	action := cc.AUDIT_CLAIMED_GIFT_CHECK_BY_SCAN
	if viaRFID {
		action = cc.AUDIT_CLAIMED_GIFT_CHECK_BY_RFID
	}
	out, err := s.claim(ctx, *m, models.MethodScan, action, actor)
	if err != nil {
		return nil, err
	}
	switch {
	case out.notEligible:
		return &models.ScanResult{Outcome: models.OutcomeNotEligible, Member: &out.member, Message: out.member.IneligibleReason + "."}, nil
	case out.alreadyClaimed:
		when := out.member.ClaimedAt.In(utils.ManilaTZ).Format("Jan 2, 2006 3:04 PM")
		return &models.ScanResult{Outcome: models.OutcomeAlreadyClaimed, Member: &out.member,
			Message: "Already claimed on " + when + " (" + out.member.ClaimedBy + ")."}, nil
	}
	return &models.ScanResult{Outcome: models.OutcomeClaimed, Member: &out.member, Message: "Gift check claimed."}, nil
}

// Claim marks a member's gift check claimed by hand (e.g. the QR code won't
// scan). A member who has already claimed is returned as they are.
func (s *GiftChecksService) Claim(ctx context.Context, memberNo string, actor audit_models.Actor) (*models.GiftCheckMember, error) {
	m, err := s.repo.FindMember(ctx, strings.TrimSpace(memberNo))
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, cc.ErrGiftCheckMemberNotFound
	}
	out, err := s.claim(ctx, *m, models.MethodManual, cc.AUDIT_CLAIMED_GIFT_CHECK, actor)
	if err != nil {
		return nil, err
	}
	if out.notEligible {
		return nil, cc.ErrGiftCheckNotEligible
	}
	return &out.member, nil
}

// Unclaim removes a member's claim this year, so they can claim again.
func (s *GiftChecksService) Unclaim(ctx context.Context, memberNo string, actor audit_models.Actor) (*models.GiftCheckMember, error) {
	m, err := s.repo.FindMember(ctx, strings.TrimSpace(memberNo))
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, cc.ErrGiftCheckMemberNotFound
	}
	year := claimYear()
	audit := actor.Log(cc.AUDIT_UNDID_GIFT_CHECK_CLAIM, targetOf(m.MemberNo, m.Name))
	if _, err := s.repo.RemoveClaim(ctx, year, m.MemberNo, audit); err != nil {
		return nil, err
	}
	index, err := s.index.LedgerIndex(ctx)
	if err != nil {
		return nil, err
	}
	claims, err := s.repo.Claims(ctx, year)
	if err != nil {
		return nil, err
	}
	list, err := s.loadList(ctx)
	if err != nil {
		return nil, err
	}
	row := describe(*m, index, claims, list)
	s.nameFromLedger(ctx, &row)
	return &row, nil
}

// claim checks eligibility against the ledger and records the claim.
func (s *GiftChecksService) claim(ctx context.Context, m models.QRMember, method, action string, actor audit_models.Actor) (*claimOutcome, error) {
	year := claimYear()
	index, err := s.index.LedgerIndex(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.loadList(ctx)
	if err != nil {
		return nil, err
	}
	row := describe(m, index, nil, list)
	s.nameFromLedger(ctx, &row)

	if !row.Eligible {
		reason := targetOf(row.MemberNo, row.Name) + " - " + row.IneligibleReason
		if err := s.repo.RecordAudit(ctx, actor.Log(cc.AUDIT_BLOCKED_GIFT_CHECK_CLAIM, reason)); err != nil {
			return nil, err
		}
		return &claimOutcome{member: row, notEligible: true}, nil
	}

	added, existing, err := s.repo.AddClaim(ctx, models.NewClaim{
		Year: year, MemberNo: m.MemberNo, Branch: row.Branch, Category: row.Category,
		Method: method, ClaimerID: actor.UserPanelID, Claimer: actor.Name,
	}, actor.Log(action, targetOf(row.MemberNo, row.Name)))
	if err != nil {
		return nil, err
	}
	if !added {
		setClaimed(&row, *existing)
		blocked := targetOf(row.MemberNo, row.Name) + " - already claimed"
		if err := s.repo.RecordAudit(ctx, actor.Log(cc.AUDIT_BLOCKED_GIFT_CHECK_CLAIM, blocked)); err != nil {
			return nil, err
		}
		return &claimOutcome{member: row, alreadyClaimed: true}, nil
	}
	setClaimed(&row, models.Claim{Method: method, ClaimedBy: actor.Name, ClaimedAt: time.Now()})
	return &claimOutcome{member: row}, nil
}

// QRCode returns the code on a member's printed ID so the panel can show it
// (for a lost or damaged ID, or to try a scan). The code is the credential
// that claims the gift check, so every view is audited with who looked.
func (s *GiftChecksService) QRCode(ctx context.Context, memberNo string, actor audit_models.Actor) (*models.QRCodeResult, error) {
	m, err := s.repo.FindMember(ctx, strings.TrimSpace(memberNo))
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, cc.ErrGiftCheckMemberNotFound
	}
	code, unix, found, err := s.repo.QRCode(ctx, m.MemberNo)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, cc.ErrGiftCheckMemberNotFound
	}

	year := claimYear()
	index, err := s.index.LedgerIndex(ctx)
	if err != nil {
		return nil, err
	}
	claims, err := s.repo.Claims(ctx, year)
	if err != nil {
		return nil, err
	}
	list, err := s.loadList(ctx)
	if err != nil {
		return nil, err
	}
	row := describe(*m, index, claims, list)
	s.nameFromLedger(ctx, &row)

	if err := s.repo.RecordAudit(ctx, actor.Log(cc.AUDIT_VIEWED_GIFT_CHECK_QR, targetOf(row.MemberNo, row.Name))); err != nil {
		return nil, err
	}

	res := &models.QRCodeResult{MemberNo: row.MemberNo, Name: row.Name, Code: code, Member: row}
	if raw, err := hex.DecodeString(code); err == nil && utf8.Valid(raw) {
		res.Text = string(raw)
	}
	if unix > 0 {
		at := time.Unix(unix, 0)
		res.GeneratedAt = &at
	}
	return res, nil
}

// Control says whether the gift check period is on.
func (s *GiftChecksService) Control(ctx context.Context) (*models.Control, error) {
	return s.repo.GetControl(ctx)
}

// SetControl turns the gift check period on or off once the admin's own
// password checks out (a wrong one counts toward the login lockout). While
// it's on, eligible members see "Claim your Gift Check" on the member site.
func (s *GiftChecksService) SetControl(ctx context.Context, req *models.SetControlRequest, actor audit_models.Actor, userAgent string) (*models.Control, error) {
	if err := s.passwords.ConfirmPassword(ctx, actor.UserPanelID, req.Password, actor.IP, userAgent); err != nil {
		return nil, err
	}
	action := cc.AUDIT_TURNED_GIFT_CHECK_OFF
	if *req.Enabled {
		action = cc.AUDIT_TURNED_GIFT_CHECK_ON
	}
	if err := s.repo.SetControl(ctx, *req.Enabled, actor.UserPanelID, actor.Name, actor.Log(action, "")); err != nil {
		return nil, err
	}
	return s.repo.GetControl(ctx)
}

// Pulse is the fingerprint the panel polls to keep the counts live: it
// changes whenever a claim is made, undone or reset, or the GC list changes.
func (s *GiftChecksService) Pulse(ctx context.Context) (*models.Pulse, error) {
	year := claimYear()
	claims, lastClaim, lastList, err := s.repo.Pulse(ctx, year)
	if err != nil {
		return nil, err
	}
	return &models.Pulse{
		Version: strconv.Itoa(claims) + "." + strconv.FormatInt(lastClaim, 10) + "." + strconv.FormatInt(lastList, 10),
		Year:    year, Claimed: claims,
	}, nil
}
