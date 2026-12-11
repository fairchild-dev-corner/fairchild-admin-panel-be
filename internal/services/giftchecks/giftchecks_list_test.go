package services

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	cc "fairchild-admin-panel-be/internal/constants"
	audit_models "fairchild-admin-panel-be/internal/models/audit"
	models "fairchild-admin-panel-be/internal/models/giftchecks"

	"github.com/xuri/excelize/v2"
)

// masterlist builds a workbook shaped like the 2025 distribution masterlist:
// a title row, then Badge no / Name / Group starting in column B.
func masterlist(t *testing.T, rows [][]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetSheetRow(sheet, "B1", &[]any{"FCCMPC - MAIN DECEMBER 2025 GC DISTRIBUTION"})
	_ = f.SetSheetRow(sheet, "B2", &[]any{"NO", "Badge no", "Name of Member", "Geographical Group"})
	for i, r := range rows {
		cell, _ := excelize.CoordinatesToCellName(2, i+3)
		_ = f.SetSheetRow(sheet, cell, &r)
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseList(t *testing.T) {
	data := masterlist(t, [][]any{
		{1, "MZ2185", "Ababa, Mary Grace G.", "SELECTED MEZ EMPLOYEES"},
		{2, 2712, "Ababon, Ana Luisa B.", "FAIRCHILD SEMI-CONDUCTOR"},
		{3, "002712", "Same member again", "X"},
		{4, " s00623 ", "Abad", ""},
		{5, "", "No badge", ""},
	})
	rows, dups, blank, err := parseList("list.xlsx", data)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || len(dups) != 1 || blank != 1 {
		t.Fatalf("rows=%d dups=%d blank=%d", len(rows), len(dups), blank)
	}
	if rows[1].MemberNo != "002712" || rows[1].Group != "FAIRCHILD SEMI-CONDUCTOR" {
		t.Errorf("numeric badge not padded: %+v", rows[1])
	}
	if rows[2].MemberNo != "S00623" {
		t.Errorf("badge not trimmed and upper-cased: %q", rows[2].MemberNo)
	}
	if dups[0].Row != 5 || dups[0].MemberNo != "002712" {
		t.Errorf("duplicate = %+v", dups[0])
	}
}

func TestParseListErrors(t *testing.T) {
	if _, _, _, err := parseList("list.pdf", []byte("x")); err == nil {
		t.Error("a PDF was accepted")
	}
	if _, _, _, err := parseList("list.csv", []byte("Name,Group\nA,B\n")); err == nil || !strings.Contains(err.Error(), "Badge") {
		t.Errorf("a file with no badge column: %v", err)
	}
	if _, _, _, err := parseList("list.csv", []byte("Badge no,Name\n")); err == nil {
		t.Error("an empty list was accepted")
	}
	rows, _, _, err := parseList("list.csv", []byte("Badge no,Name of Member\n000123,Juan\n"))
	if err != nil || len(rows) != 1 || rows[0].Name != "Juan" {
		t.Errorf("csv: %+v, %v", rows, err)
	}
}

func TestListKey(t *testing.T) {
	for _, tt := range []struct{ a, b string }{{"2712", "002712"}, {"s00623", " S00623"}, {"0", "000"}} {
		if listKey(tt.a) != listKey(tt.b) {
			t.Errorf("%q and %q should match", tt.a, tt.b)
		}
	}
	if listKey("005920") == listKey("005920B") {
		t.Error("005920 and 005920B are different members")
	}
}

// With a GC list only the members on it can claim, whatever their ledger says.
func TestListDecidesEligibility(t *testing.T) {
	repo := newFakeRepo()
	s := newService(repo)

	// No list: the ledger rule. 005920B is a kiddie, so not eligible.
	res, err := s.Lookup(context.Background(), "EHlkqU9u")
	if err != nil || res.Member == nil || !res.Member.Eligible {
		t.Fatalf("without a list: %+v, %v", res, err)
	}

	repo.list = map[string]models.ListEntry{
		listKey("005920B"): {MemberNo: "005920B", Name: "Listed"},
		"N1":               {MemberNo: "N1", Name: "Listed No QR"},
	}
	res, _ = s.Lookup(context.Background(), "EHlkqU9u") // 005920, not on the list
	if res.Member.Eligible || res.Member.IneligibleReason != reasonNotOnList {
		t.Errorf("a member off the list can claim: %+v", res.Member)
	}
	out, err := s.Scan(context.Background(), "EHlkqU9u", actor)
	if err != nil || out.Outcome != models.OutcomeNotEligible {
		t.Errorf("scan off the list = %+v, %v", out, err)
	}
	// 005920B is a kiddie on the ledger but on the list, so it can claim.
	out, err = s.Scan(context.Background(), "4548", actor)
	if err != nil || out.Outcome != models.OutcomeClaimed {
		t.Errorf("scan on the list = %+v, %v", out, err)
	}

	page, err := s.List(context.Background(), models.GiftCheckListQuery{Status: models.TabNoQR, Page: 1, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if page.Counts.NoQR != 1 || len(page.Items) != 1 || page.Items[0].MemberNo != "N1" || page.Items[0].Name != "Listed No QR" {
		t.Errorf("no QR tab = %+v", page.Items)
	}
}

func TestCheckAndSaveList(t *testing.T) {
	repo := newFakeRepo()
	repo.claims["005920"] = models.Claim{MemberNo: "005920"}
	s := newService(repo)

	csv := "Badge no,Name of Member,Geographical Group\n010118,Joseph,A\n10118,Joseph again,A\nN1,No Qr,B\nZZ9,Nobody,C\n"
	check, err := s.CheckList(context.Background(), "gc.csv", strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	if len(check.Members) != 3 || len(check.Duplicates) != 1 {
		t.Fatalf("members=%d dups=%d", len(check.Members), len(check.Duplicates))
	}
	// 010118 has a QR code, N1 is on a ledger only, ZZ9 is known nowhere.
	if check.WithQR != 1 || check.WithoutQR != 2 || check.Unknown != 1 {
		t.Errorf("withQR=%d withoutQR=%d unknown=%d", check.WithQR, check.WithoutQR, check.Unknown)
	}
	if len(check.ClaimedRemoved) != 1 || check.ClaimedRemoved[0].MemberNo != "005920" {
		t.Errorf("claimed but removed = %+v", check.ClaimedRemoved)
	}
	if repo.list != nil {
		t.Error("checking saved the list")
	}

	sum, err := s.SaveList(context.Background(), &models.SaveListRequest{FileName: "gc.csv", Members: check.Members}, actor)
	if err != nil || sum.Count != 3 {
		t.Fatalf("save = %+v, %v", sum, err)
	}
	if len(repo.audits) == 0 || repo.audits[len(repo.audits)-1].Action != "Uploaded gift check list" {
		t.Errorf("audits = %+v", repo.audits)
	}
	if _, err := s.SaveList(context.Background(), &models.SaveListRequest{}, actor); err == nil {
		t.Error("saved an empty list")
	}
}

func TestCheckListTooLarge(t *testing.T) {
	big := strings.NewReader(strings.Repeat("x", models.MaxListBytes+1))
	if _, err := newService(newFakeRepo()).CheckList(context.Background(), "gc.csv", big); err == nil {
		t.Error("an oversized file was accepted")
	}
}

// An empty tab is an empty array in JSON, never null: the panel's table reads .length.
func TestEmptyTabHasNonNilItems(t *testing.T) {
	repo := newFakeRepo()
	repo.list = map[string]models.ListEntry{listKey("005920"): {MemberNo: "005920"}} // everyone else has a QR code or is off the list
	page, err := newService(repo).List(context.Background(), models.GiftCheckListQuery{Status: models.TabNoQR, Page: 1, PageSize: 15})
	if err != nil {
		t.Fatal(err)
	}
	if page.Items == nil {
		t.Error("Items is nil, which serialises as null")
	}
}

func TestClearListLeavesNobodyAbleToClaim(t *testing.T) {
	repo := newFakeRepo()
	pw := &fakePasswords{right: "secret", err: cc.ErrPasswordIncorrect}
	svc := newService(repo)
	svc.passwords = pw
	ctx := context.Background()
	actor := audit_models.Actor{UserPanelID: 1, Name: "Admin"}

	// With no list, 005920 (regular, open account) can claim by the ledger rule.
	if res, err := svc.Lookup(ctx, "45486c6b71553975"); err != nil || res.Member == nil || !res.Member.Eligible {
		t.Fatalf("before: %+v %v", res, err)
	}

	// A wrong password changes nothing.
	if _, err := svc.ClearList(ctx, &models.ResetRequest{Password: "nope"}, actor, "ua"); !errors.Is(err, cc.ErrPasswordIncorrect) {
		t.Fatalf("wrong password: %v", err)
	}
	if repo.list != nil {
		t.Fatal("a wrong password must not clear the list")
	}

	sum, err := svc.ClearList(ctx, &models.ResetRequest{Password: "secret"}, actor, "ua")
	if err != nil || !sum.Cleared || sum.Count != 0 {
		t.Fatalf("clear: %+v %v", sum, err)
	}
	if got := repo.audits[len(repo.audits)-1].Action; got != cc.AUDIT_CLEARED_GIFT_CHECK_LIST {
		t.Errorf("audit action = %q", got)
	}

	// Now nobody can claim, whatever their ledger type.
	res, err := svc.Scan(ctx, "45486c6b71553975", actor)
	if err != nil || res.Outcome != models.OutcomeNotEligible || res.Member.IneligibleReason != reasonNotOnList {
		t.Fatalf("after clear: %+v %v", res, err)
	}
	page, err := svc.List(ctx, models.GiftCheckListQuery{Status: models.TabAll, Page: 1, PageSize: 15})
	if err != nil || page.Counts.Unclaimed != 0 || page.Counts.NoQR != 0 || page.Counts.Ineligible != page.Counts.All {
		t.Fatalf("counts after clear: %+v %v", page.Counts, err)
	}

	// Uploading a list ends the cleared state.
	if _, err := svc.SaveList(ctx, &models.SaveListRequest{FileName: "x.csv", Members: []models.ListEntry{{MemberNo: "005920"}}}, actor); err != nil {
		t.Fatal(err)
	}
	if res, err = svc.Lookup(ctx, "45486c6b71553975"); err != nil || !res.Member.Eligible {
		t.Fatalf("after upload: %+v %v", res, err)
	}
}
