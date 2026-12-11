package services

import (
	"bytes"
	"strings"

	"context"
	"encoding/hex"
	"github.com/xuri/excelize/v2"
	"slices"
	"testing"
	"time"

	cc "fairchild-admin-panel-be/internal/constants"
	audit_models "fairchild-admin-panel-be/internal/models/audit"
	models "fairchild-admin-panel-be/internal/models/giftchecks"
	portal_models "fairchild-admin-panel-be/internal/models/portal"
)

type fakeRepo struct {
	members  map[string]models.QRMember // member no -> member
	codes    map[string]string          // stored code -> member no
	claims   map[string]models.Claim
	audits   []audit_models.AuditLog
	periodOn bool
	list     map[string]models.ListEntry // the GC list by member key; nil = none uploaded
	cards    []models.RFIDEntry          // the RFID card list
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		members: map[string]models.QRMember{
			"005920":  {MemberNo: "005920", Name: "Michelle Alaba"},
			"010118":  {MemberNo: "010118", Name: "Joseph Arias"},
			"005920B": {MemberNo: "005920B", Name: "Reinhard Alaba"},
			"X1":      {MemberNo: "X1"},
		},
		codes: map[string]string{
			"45486c6b71553975": "005920", // EHlkqU9u
			"454868686f55786d": "010118",
			"4548":             "005920B",
			"6567":             "X1",
		},
		claims: map[string]models.Claim{},
	}
}

func (f *fakeRepo) ListMembers(_ context.Context, search string) ([]models.QRMember, error) {
	var out []models.QRMember
	for _, m := range f.members {
		if search == "" || m.MemberNo == search {
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b models.QRMember) int {
		if a.MemberNo < b.MemberNo {
			return -1
		}
		return 1
	})
	return out, nil
}

func (f *fakeRepo) FindMemberByCodes(_ context.Context, codes []string) (*models.QRMember, error) {
	for _, c := range codes {
		if no, ok := f.codes[c]; ok {
			m := f.members[no]
			return &m, nil
		}
	}
	return nil, nil
}

func (f *fakeRepo) FindMember(_ context.Context, no string) (*models.QRMember, error) {
	if m, ok := f.members[no]; ok {
		return &m, nil
	}
	return nil, nil
}

func (f *fakeRepo) Claims(context.Context, int) (map[string]models.Claim, error) {
	return f.claims, nil
}

func (f *fakeRepo) AddClaim(_ context.Context, c models.NewClaim, audit *audit_models.AuditLog) (bool, *models.Claim, error) {
	if prev, ok := f.claims[c.MemberNo]; ok {
		return false, &prev, nil
	}
	f.claims[c.MemberNo] = models.Claim{MemberNo: c.MemberNo, Branch: c.Branch, Category: c.Category,
		Method: c.Method, ClaimedBy: c.Claimer, ClaimedAt: time.Now()}
	f.audits = append(f.audits, *audit)
	return true, nil, nil
}

func (f *fakeRepo) RemoveClaim(_ context.Context, _ int, no string, audit *audit_models.AuditLog) (bool, error) {
	if _, ok := f.claims[no]; !ok {
		return false, nil
	}
	delete(f.claims, no)
	f.audits = append(f.audits, *audit)
	return true, nil
}

func (f *fakeRepo) RecordAudit(_ context.Context, audit *audit_models.AuditLog) error {
	f.audits = append(f.audits, *audit)
	return nil
}

type fakeIndex map[string][]portal_models.LedgerLink

func (i fakeIndex) LedgerIndex(context.Context) (map[string][]portal_models.LedgerLink, error) {
	return i, nil
}

// fakeLedger names only X1, and counts its queries to show they are bulk.
type fakeLedger struct{ queries *int }

func (f fakeLedger) NamesByMemberNos(_ context.Context, _ string, nos []string) (map[string]string, error) {
	*f.queries++
	names := map[string]string{}
	for _, no := range nos {
		switch no {
		case "X1":
			names[no] = "Ledger Only"
		case "N1":
			names[no] = "No Qr Member"
		}
	}
	return names, nil
}

var actor = audit_models.Actor{UserPanelID: 7, Name: "Staff One", IP: "10.0.0.1"}

func newService(repo *fakeRepo) *GiftChecksService {
	index := fakeIndex{
		"005920":  {{MemberNo: "005920", ClientID: 3486, Branch: "main", Category: "regular", Status: "active"}},
		"010118":  {{MemberNo: "010118", ClientID: 15358, Branch: "main", Category: "associate", Status: "dormant"}},
		"005920B": {{MemberNo: "005920B", ClientID: 3488, Branch: "main", Category: "kiddie", Status: "active"}},
		"X1":      {{MemberNo: "X1", ClientID: 1, Branch: "main", Category: "regular", Status: "active"}},
		// On the ledger without a QR code: only N1 qualifies. x1 is X1 in another case, so it has one.
		"N1": {{MemberNo: "N1", ClientID: 9, Branch: "main", Category: "associate", Status: "dormant"}},
		"K1": {{MemberNo: "K1", ClientID: 10, Branch: "main", Category: "kiddie", Status: "active"}},
		"C1": {{MemberNo: "C1", ClientID: 11, Branch: "main", Category: "regular", Status: "closed"}},
		"x1": {{MemberNo: "x1", ClientID: 1, Branch: "main", Category: "regular", Status: "active"}},
	}
	return NewGiftChecksService(repo, index, fakeLedger{queries: new(int)}, &fakePasswords{})
}

func TestEligibility(t *testing.T) {
	link := func(cat, status string, id int64, branch string) portal_models.LedgerLink {
		return portal_models.LedgerLink{Category: cat, Status: status, ClientID: id, Branch: branch}
	}
	tests := []struct {
		name     string
		links    []portal_models.LedgerLink
		clientID string
		eligible bool
		branch   string
		reason   string
	}{
		{"regular", []portal_models.LedgerLink{link("regular", "active", 1, "main")}, "", true, "main", ""},
		{"associate dormant still counts", []portal_models.LedgerLink{link("associate", "dormant", 1, "tiic")}, "", true, "tiic", ""},
		{"kiddie", []portal_models.LedgerLink{link("kiddie", "active", 1, "main")}, "", false, "main", "Not a regular or associate member (kiddie)"},
		{"closed regular", []portal_models.LedgerLink{link("regular", "closed", 1, "main")}, "", false, "main", "Ledger account closed"},
		{"disapproved regular", []portal_models.LedgerLink{link("regular", "disapproved", 1, "main")}, "", false, "main", "Ledger account disapproved"},
		{"no category", []portal_models.LedgerLink{link("", "active", 1, "main")}, "", false, "main", "Not a regular or associate member"},
		{"not on a ledger", nil, "", false, "", "Not on any branch ledger"},
		{"open record wins over a closed one", []portal_models.LedgerLink{
			link("regular", "closed", 1, "main"), link("associate", "active", 2, "knowles")}, "", true, "knowles", ""},
		{"client id picks between open records", []portal_models.LedgerLink{
			link("regular", "active", 1, "main"), link("regular", "active", 2, "knowles")}, "2", true, "knowles", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, ok, reason := eligibility(tt.links, tt.clientID)
			if ok != tt.eligible || l.Branch != tt.branch || reason != tt.reason {
				t.Errorf("got eligible=%v branch=%q reason=%q, want %v %q %q", ok, l.Branch, reason, tt.eligible, tt.branch, tt.reason)
			}
		})
	}
}

func TestCodeCandidates(t *testing.T) {
	tests := []struct {
		raw  string
		want []string
	}{
		// The hex form first, then the text hex-encoded in case it is a plain code.
		{"45486c6b71553975", []string{"45486c6b71553975", hex.EncodeToString([]byte("45486c6b71553975"))}},
		{"  45486C6B71553975\r\n", []string{"45486c6b71553975", hex.EncodeToString([]byte("45486C6B71553975"))}},
		{"EHlkqU9u", []string{"45486c6b71553975"}},
		{"", nil},
	}
	for _, tt := range tests {
		got := codeCandidates(tt.raw)
		if !slices.Equal(got, tt.want) {
			t.Errorf("codeCandidates(%q) = %v, want %v", tt.raw, got, tt.want)
		}
	}
}

func TestScanClaimsOnceThenReportsAlreadyClaimed(t *testing.T) {
	repo := newFakeRepo()
	s := newService(repo)

	res, err := s.Scan(context.Background(), "45486c6b71553975", actor)
	if err != nil || res.Outcome != models.OutcomeClaimed {
		t.Fatalf("first scan = %+v, %v", res, err)
	}
	if res.Member.MemberNo != "005920" || !res.Member.Claimed || res.Member.ClaimedBy != "Staff One" {
		t.Errorf("claimed member = %+v", res.Member)
	}
	if len(repo.audits) != 1 || repo.audits[0].Action != cc.AUDIT_CLAIMED_GIFT_CHECK_BY_SCAN ||
		repo.audits[0].Target != "005920 - Michelle Alaba" || repo.audits[0].UserPanelID != 7 {
		t.Errorf("audit after first scan = %+v", repo.audits)
	}

	res, err = s.Scan(context.Background(), "EHlkqU9u", actor) // the plain code reads the same
	if err != nil || res.Outcome != models.OutcomeAlreadyClaimed {
		t.Fatalf("second scan = %+v, %v", res, err)
	}
	if len(repo.claims) != 1 {
		t.Errorf("claims = %d, want 1", len(repo.claims))
	}
	if n := len(repo.audits); n != 2 || repo.audits[1].Action != cc.AUDIT_BLOCKED_GIFT_CHECK_CLAIM {
		t.Errorf("a second scan must be audited as blocked: %+v", repo.audits)
	}
}

func TestScanRefusals(t *testing.T) {
	repo := newFakeRepo()
	s := newService(repo)

	res, err := s.Scan(context.Background(), "4548", actor) // 005920B, a kiddie
	if err != nil || res.Outcome != models.OutcomeNotEligible || res.Member.MemberNo != "005920B" {
		t.Fatalf("kiddie scan = %+v, %v", res, err)
	}
	if len(repo.claims) != 0 {
		t.Errorf("a kiddie must not claim: %v", repo.claims)
	}

	res, err = s.Scan(context.Background(), "ffff", actor)
	if err != nil || res.Outcome != models.OutcomeUnknownCode || res.Member != nil {
		t.Fatalf("unknown scan = %+v, %v", res, err)
	}
	if len(repo.audits) != 2 {
		t.Fatalf("both refused scans must be audited: %+v", repo.audits)
	}
	for _, a := range repo.audits {
		if a.Action != cc.AUDIT_BLOCKED_GIFT_CHECK_CLAIM {
			t.Errorf("audit = %+v", a)
		}
	}
}

func TestClaimAndUnclaim(t *testing.T) {
	repo := newFakeRepo()
	s := newService(repo)

	if _, err := s.Claim(context.Background(), "NOPE", actor); err != cc.ErrGiftCheckMemberNotFound {
		t.Errorf("unknown member = %v", err)
	}
	if _, err := s.Claim(context.Background(), "005920B", actor); err != cc.ErrGiftCheckNotEligible {
		t.Errorf("kiddie = %v", err)
	}

	m, err := s.Claim(context.Background(), "010118", actor)
	if err != nil || !m.Claimed || m.ClaimMethod != models.MethodManual {
		t.Fatalf("claim = %+v, %v", m, err)
	}
	if last := repo.audits[len(repo.audits)-1]; last.Action != cc.AUDIT_CLAIMED_GIFT_CHECK {
		t.Errorf("audit = %+v", last)
	}

	m, err = s.Unclaim(context.Background(), "010118", actor)
	if err != nil || m.Claimed {
		t.Fatalf("unclaim = %+v, %v", m, err)
	}
	if last := repo.audits[len(repo.audits)-1]; last.Action != cc.AUDIT_UNDID_GIFT_CHECK_CLAIM {
		t.Errorf("audit = %+v", last)
	}
	// Undoing a claim that isn't there changes and audits nothing.
	before := len(repo.audits)
	if _, err := s.Unclaim(context.Background(), "010118", actor); err != nil || len(repo.audits) != before {
		t.Errorf("second unclaim: err=%v audits %d -> %d", err, before, len(repo.audits))
	}
}

func TestListTabsCountsAndLedgerNames(t *testing.T) {
	repo := newFakeRepo()
	s := newService(repo)
	if _, err := s.Claim(context.Background(), "005920", actor); err != nil {
		t.Fatal(err)
	}

	page, err := s.List(context.Background(), models.GiftCheckListQuery{Status: models.TabAll, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	// 005920 claimed; 010118 and X1 can claim; 005920B (kiddie) can't.
	if c := page.Counts; c.All != 4 || c.Claimed != 1 || c.Unclaimed != 2 || c.Ineligible != 1 {
		t.Errorf("counts = %+v", c)
	}
	for _, row := range page.Items {
		if row.MemberNo == "X1" && row.Name != "Ledger Only" {
			t.Errorf("a member with no portal account is named from the ledger, got %q", row.Name)
		}
	}

	for tab, want := range map[string][]string{
		models.TabClaimed:    {"005920"},
		models.TabUnclaimed:  {"010118", "X1"},
		models.TabIneligible: {"005920B"},
	} {
		page, err := s.List(context.Background(), models.GiftCheckListQuery{Status: tab, Page: 1, PageSize: 10})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, row := range page.Items {
			got = append(got, row.MemberNo)
		}
		if !slices.Equal(got, want) || page.Total != len(want) {
			t.Errorf("tab %s = %v (total %d), want %v", tab, got, page.Total, want)
		}
	}

	// Past the last page shows the last one.
	page, _ = s.List(context.Background(), models.GiftCheckListQuery{Status: models.TabAll, Page: 9, PageSize: 3})
	if page.Page != 2 || len(page.Items) != 1 {
		t.Errorf("page %d with %d items", page.Page, len(page.Items))
	}
}

func (f *fakeRepo) ClearClaims(_ context.Context, audit *audit_models.AuditLog) (int64, error) {
	n := int64(len(f.claims))
	f.claims = map[string]models.Claim{}
	f.audits = append(f.audits, *audit)
	return n, nil
}

type fakePasswords struct {
	right string
	err   error
	asked []string
}

func (p *fakePasswords) ConfirmPassword(_ context.Context, _ int64, password, _, _ string) error {
	p.asked = append(p.asked, password)
	if password != p.right {
		return p.err
	}
	return nil
}

func TestResetNeedsThePasswordAndClearsEveryClaim(t *testing.T) {
	repo := newFakeRepo()
	pw := &fakePasswords{right: "s3cret", err: cc.ErrPasswordIncorrect}
	s := newService(repo)
	s.passwords = pw
	for _, no := range []string{"005920", "010118"} {
		if _, err := s.Claim(context.Background(), no, actor); err != nil {
			t.Fatal(err)
		}
	}
	audited := len(repo.audits)

	if _, err := s.Reset(context.Background(), &models.ResetRequest{Password: "wrong"}, actor, "ua"); err != cc.ErrPasswordIncorrect {
		t.Fatalf("wrong password = %v", err)
	}
	if len(repo.claims) != 2 || len(repo.audits) != audited {
		t.Errorf("a wrong password must change nothing: claims=%d audits=%d", len(repo.claims), len(repo.audits))
	}

	res, err := s.Reset(context.Background(), &models.ResetRequest{Password: "s3cret"}, actor, "ua")
	if err != nil || res.Cleared != 2 {
		t.Fatalf("reset = %+v, %v", res, err)
	}
	if len(repo.claims) != 0 {
		t.Errorf("claims left: %v", repo.claims)
	}
	if last := repo.audits[len(repo.audits)-1]; last.Action != cc.AUDIT_RESET_GIFT_CHECK_CLAIMS || last.UserPanelID != 7 {
		t.Errorf("audit = %+v", last)
	}

	// Everyone can claim again.
	if m, err := s.Claim(context.Background(), "005920", actor); err != nil || !m.Claimed {
		t.Errorf("claim after reset = %+v, %v", m, err)
	}
}

func TestLookupReadsWithoutClaiming(t *testing.T) {
	repo := newFakeRepo()
	s := newService(repo)

	res, err := s.Lookup(context.Background(), "EHlkqU9u")
	if err != nil || res.Outcome != models.OutcomeFound || res.Member.MemberNo != "005920" || res.Member.Claimed {
		t.Fatalf("lookup = %+v, %v", res, err)
	}
	if len(repo.claims) != 0 || len(repo.audits) != 0 {
		t.Errorf("a test scan must claim and audit nothing: %v %v", repo.claims, repo.audits)
	}

	res, _ = s.Lookup(context.Background(), "ffff")
	if res.Outcome != models.OutcomeUnknownCode || res.Member != nil {
		t.Errorf("unknown = %+v", res)
	}

	// A kiddie is found, with why they can't claim.
	res, _ = s.Lookup(context.Background(), "4548")
	if res.Outcome != models.OutcomeFound || res.Member.Eligible {
		t.Errorf("kiddie = %+v", res)
	}
}

func TestExportHasOneRowPerMemberInTheTab(t *testing.T) {
	repo := newFakeRepo()
	s := newService(repo)
	if _, err := s.Claim(context.Background(), "005920", actor); err != nil {
		t.Fatal(err)
	}

	for tab, want := range map[string]int{
		models.TabAll: 4, models.TabClaimed: 1, models.TabUnclaimed: 2, models.TabIneligible: 1,
	} {
		file, name, err := s.Export(context.Background(), tab)
		if err != nil {
			t.Fatal(err)
		}
		f, err := excelize.OpenReader(bytes.NewReader(file))
		if err != nil {
			t.Fatalf("%s: not a workbook: %v", tab, err)
		}
		rows, _ := f.GetRows("Gift checks")
		f.Close()
		if len(rows) != want+1 { // header + members
			t.Errorf("%s: %d rows, want %d + header", tab, len(rows), want)
		}
		if !strings.HasPrefix(name, "gift-checks-"+tab+"-") || !strings.HasSuffix(name, ".xlsx") {
			t.Errorf("file name = %q", name)
		}
		if tab == models.TabClaimed && (rows[1][0] != "005920" || rows[1][4] != "Claimed" || rows[1][8] != "Staff One" || rows[1][9] != "By hand") {
			t.Errorf("claimed row = %v", rows[1])
		}
		if tab == models.TabIneligible && (rows[1][5] != "No" || !strings.Contains(rows[1][6], "kiddie")) {
			t.Errorf("ineligible row = %v", rows[1])
		}
	}
}

func (f *fakeRepo) QRCode(_ context.Context, no string) (string, int64, bool, error) {
	for code, m := range f.codes {
		if m == no {
			return code, 1715396289, true, nil
		}
	}
	return "", 0, false, nil
}

func TestQRCodeShowsTheStoredCodeAndIsAudited(t *testing.T) {
	repo := newFakeRepo()
	s := newService(repo)

	res, err := s.QRCode(context.Background(), "005920", actor)
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != "45486c6b71553975" || res.Text != "EHlkqU9u" || res.MemberNo != "005920" || res.Name != "Michelle Alaba" {
		t.Errorf("qr = %+v", res)
	}
	if res.GeneratedAt == nil || res.GeneratedAt.Unix() != 1715396289 {
		t.Errorf("generatedAt = %v", res.GeneratedAt)
	}
	if len(repo.audits) != 1 || repo.audits[0].Action != cc.AUDIT_VIEWED_GIFT_CHECK_QR ||
		repo.audits[0].Target != "005920 - Michelle Alaba" || repo.audits[0].UserPanelID != 7 {
		t.Errorf("a QR view must be audited with who looked: %+v", repo.audits)
	}
	if len(repo.claims) != 0 {
		t.Errorf("showing a QR must not claim: %v", repo.claims)
	}

	// A member number with no QR code, or no member at all, shows nothing and audits nothing.
	repo.audits = nil
	if _, err := s.QRCode(context.Background(), "NOPE", actor); err != cc.ErrGiftCheckMemberNotFound {
		t.Errorf("unknown member = %v", err)
	}
	delete(repo.codes, "6567") // X1's code
	if _, err := s.QRCode(context.Background(), "X1", actor); err != cc.ErrGiftCheckMemberNotFound {
		t.Errorf("member without a QR = %v", err)
	}
	if len(repo.audits) != 0 {
		t.Errorf("audits = %+v", repo.audits)
	}
}

func (f *fakeRepo) QRMemberNos(context.Context) ([]string, error) {
	var nos []string
	for _, no := range f.codes {
		nos = append(nos, no)
	}
	return nos, nil
}

func TestMembersWithoutAQRCodeAreCountedAndListedOnTheirOwnTab(t *testing.T) {
	s := newService(newFakeRepo())

	all, err := s.List(context.Background(), models.GiftCheckListQuery{Status: models.TabAll, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	// N1 qualifies. K1 (kiddie) and C1 (closed) don't, and x1 is X1, which has a QR code.
	if all.Counts.NoQR != 1 || all.Counts.All != 4 {
		t.Errorf("counts = %+v", all.Counts)
	}
	for _, row := range all.Items {
		if row.NoQR {
			t.Errorf("a member with no QR must not be in the All tab: %+v", row)
		}
	}

	tab, err := s.List(context.Background(), models.GiftCheckListQuery{Status: models.TabNoQR, Page: 1, PageSize: 10})
	if err != nil || tab.Total != 1 || len(tab.Items) != 1 {
		t.Fatalf("noqr tab = %+v, %v", tab, err)
	}
	row := tab.Items[0]
	if row.MemberNo != "N1" || !row.NoQR || row.Claimed || row.Name != "No Qr Member" || row.Category != "associate" || row.Branch != "main" {
		t.Errorf("row = %+v", row)
	}

	// The search narrows the list and the count (by member number).
	hit, _ := s.List(context.Background(), models.GiftCheckListQuery{Status: models.TabNoQR, Search: "n1", Page: 1, PageSize: 10})
	miss, _ := s.List(context.Background(), models.GiftCheckListQuery{Status: models.TabAll, Search: "005920", Page: 1, PageSize: 10})
	if hit.Total != 1 || miss.Counts.NoQR != 0 {
		t.Errorf("search: hit=%d missNoQR=%d", hit.Total, miss.Counts.NoQR)
	}
}

func TestExportOfMembersWithoutAQRCode(t *testing.T) {
	s := newService(newFakeRepo())
	file, name, err := s.Export(context.Background(), models.TabNoQR)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := f.GetRows("Gift checks")
	f.Close()
	if len(rows) != 2 || rows[1][0] != "N1" || rows[1][1] != "No Qr Member" || rows[1][4] != "No QR code" || rows[1][5] != "No" {
		t.Errorf("rows = %v", rows)
	}
	if !strings.HasPrefix(name, "gift-checks-noqr-") {
		t.Errorf("file name = %q", name)
	}
}

func (f *fakeRepo) GetControl(context.Context) (*models.Control, error) {
	return &models.Control{Enabled: f.periodOn}, nil
}

func (f *fakeRepo) SetControl(_ context.Context, enabled bool, _ int64, _ string, audit *audit_models.AuditLog) error {
	f.periodOn = enabled
	f.audits = append(f.audits, *audit)
	return nil
}

func TestTurningTheGiftCheckPeriodOnNeedsThePasswordAndIsAudited(t *testing.T) {
	repo := newFakeRepo()
	pw := &fakePasswords{right: "s3cret", err: cc.ErrPasswordIncorrect}
	s := newService(repo)
	s.passwords = pw
	on, off := true, false

	if _, err := s.SetControl(context.Background(), &models.SetControlRequest{Enabled: &on, Password: "wrong"}, actor, "ua"); err != cc.ErrPasswordIncorrect {
		t.Fatalf("wrong password = %v", err)
	}
	if repo.periodOn || len(repo.audits) != 0 {
		t.Errorf("a wrong password must change nothing: on=%v audits=%v", repo.periodOn, repo.audits)
	}

	c, err := s.SetControl(context.Background(), &models.SetControlRequest{Enabled: &on, Password: "s3cret"}, actor, "ua")
	if err != nil || !c.Enabled || !repo.periodOn {
		t.Fatalf("turn on = %+v, %v", c, err)
	}
	if last := repo.audits[len(repo.audits)-1]; last.Action != cc.AUDIT_TURNED_GIFT_CHECK_ON || last.UserPanelID != 7 {
		t.Errorf("audit = %+v", last)
	}

	c, err = s.SetControl(context.Background(), &models.SetControlRequest{Enabled: &off, Password: "s3cret"}, actor, "ua")
	if err != nil || c.Enabled {
		t.Fatalf("turn off = %+v, %v", c, err)
	}
	if last := repo.audits[len(repo.audits)-1]; last.Action != cc.AUDIT_TURNED_GIFT_CHECK_OFF {
		t.Errorf("audit = %+v", last)
	}
	if cur, _ := s.Control(context.Background()); cur.Enabled {
		t.Errorf("control = %+v", cur)
	}
}

func (f *fakeRepo) ListEntries(context.Context) (map[string]models.ListEntry, error) {
	return f.list, nil
}

func (f *fakeRepo) ListSummary(context.Context) (*models.ListSummary, error) {
	return &models.ListSummary{Count: len(f.list), Cleared: f.list != nil && len(f.list) == 0}, nil
}

func (f *fakeRepo) ReplaceList(_ context.Context, _ string, keys []string, members []models.ListEntry, _ int64, _ string, audit *audit_models.AuditLog) error {
	f.list = map[string]models.ListEntry{}
	for i, m := range members {
		f.list[keys[i]] = m
	}
	f.audits = append(f.audits, *audit)
	return nil
}

func (f *fakeRepo) Pulse(context.Context, int) (int, int64, int64, error) {
	return len(f.claims), int64(len(f.claims)) * 10, int64(len(f.list)), nil
}
