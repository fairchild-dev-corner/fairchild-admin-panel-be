package services

import (
	"context"
	"slices"
	"strings"
	"testing"

	cc "fairchild-admin-panel-be/internal/constants"
	audit_models "fairchild-admin-panel-be/internal/models/audit"
	models "fairchild-admin-panel-be/internal/models/giftchecks"
)

func (f *fakeRepo) FindMemberByRFID(_ context.Context, cards, hexes []string) (*models.QRMember, error) {
	for _, c := range f.cards {
		if slices.Contains(cards, c.CardNo) || slices.Contains(hexes, c.Hex) {
			if m, ok := f.members[c.MemberNo]; ok {
				return &m, nil
			}
			return &models.QRMember{MemberNo: c.MemberNo, Name: c.Name}, nil
		}
	}
	return nil, nil
}

func (f *fakeRepo) RFIDSummary(context.Context) (*models.RFIDSummary, error) {
	return &models.RFIDSummary{Count: len(f.cards)}, nil
}

func (f *fakeRepo) ReplaceRFID(_ context.Context, _ string, cards []models.RFIDEntry, _ int64, _ string, audit *audit_models.AuditLog) error {
	f.cards = cards
	f.audits = append(f.audits, *audit)
	return nil
}

func TestNormalizeCard(t *testing.T) {
	for _, tc := range []struct {
		card, hex       string
		wantCard, wantH string
		ok              bool
	}{
		{"436772268", "AC 9D 08 1A", "436772268", "AC9D081A", true},
		{"436772268", "", "436772268", "AC9D081A", true},   // hex worked out from the number
		{"", "ac:9d:08:1a", "436772268", "AC9D081A", true}, // number worked out from the hex
		{"0436772268", "0xAC9D081A", "436772268", "AC9D081A", true},
		{"3042629205", "55 D6 5A B5", "3042629205", "55D65AB5", true},
		{"", "", "", "", false},
		{"abc", "", "", "", false},
		{"99999999999", "", "", "", false}, // more than 4 bytes
	} {
		card, hex, ok := normalizeCard(tc.card, tc.hex)
		if ok != tc.ok || card != tc.wantCard || hex != tc.wantH {
			t.Errorf("normalizeCard(%q, %q) = %q %q %v", tc.card, tc.hex, card, hex, ok)
		}
	}
}

func TestRFIDCandidates(t *testing.T) {
	cards, hexes := rfidCandidates("436772268")
	if !slices.Contains(cards, "436772268") || !slices.Contains(cards, "2895972378") { // 0xAC9D081A
		t.Errorf("digits: %v %v", cards, hexes)
	}
	// Either byte order of the hex finds the card.
	for _, in := range []string{"AC 9D 08 1A", "ac9d081a", "1A089DAC", "0x1a089dac"} {
		cards, hexes := rfidCandidates(in)
		if !slices.Contains(cards, "436772268") || !slices.Contains(hexes, "AC9D081A") {
			t.Errorf("%q: cards %v hexes %v", in, cards, hexes)
		}
	}
	// A QR code or a member number is not a card.
	for _, in := range []string{"", "45486c6b71553975", "K001517", strings.Repeat("A", 30)} {
		if cards, hexes := rfidCandidates(in); len(cards)+len(hexes) != 0 {
			t.Errorf("%q: cards %v hexes %v", in, cards, hexes)
		}
	}
}

const coopCSV = "No.,Badge No.,Empno,Name of Client,card_no,HEX_CODE\n" +
	"1,K001517,A-00149,\"Aban, Sherlyn G.\",436772268,AC 9D 08 1A\n" +
	"2,2712,A-04084,\"Abanto, Cricelyn T.\",737506756,C4 75 F5 2B\n" +
	"3,K000371,A-00007,\"Abelgas, Oliver Z.\",436772268,AC 9D 08 1A\n" + // same card again
	"4,K000823,A-00790,\"Abella, Sonrisa M.\",,\n" + // no card
	"5,,,\"No Badge\",111111111,00 00 00 00\n"

func TestParseRFID(t *testing.T) {
	cards, skipped, blank, err := parseRFID("Coop Members.csv", []byte(coopCSV))
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) == 2 && (cards[0].CompanyID != "A-00149" || cards[1].CompanyID != "A-04084") {
		t.Errorf("company ids: %+v", cards)
	}
	if len(cards) != 2 || cards[0].MemberNo != "K001517" || cards[0].Hex != "AC9D081A" || cards[0].Name != "Aban, Sherlyn G." {
		t.Errorf("cards: %+v", cards)
	}
	if cards[1].MemberNo != "002712" || cards[1].CardNo != "737506756" {
		t.Errorf("badge numbers are padded like the ledgers: %+v", cards[1])
	}
	if len(skipped) != 2 || skipped[0].Row != 4 || skipped[1].Row != 5 {
		t.Errorf("skipped: %+v", skipped)
	}
	if blank != 1 {
		t.Errorf("blank = %d", blank)
	}

	if _, _, _, err := parseRFID("x.csv", []byte("Badge No,Name\nK1,A\n")); err == nil {
		t.Error("a file without a card column should be refused")
	}
	if _, _, _, err := parseRFID("x.csv", []byte("Name,card_no\nA,1\n")); err == nil {
		t.Error("a file without a badge column should be refused")
	}
}

func TestScanRFID(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	actor := audit_models.Actor{UserPanelID: 1, Name: "Counter"}
	ctx := context.Background()

	// N1 is on the ledger (associate, open) but has no QR code.
	if _, err := svc.SaveRFID(ctx, &models.SaveRFIDRequest{FileName: "Coop Members.xlsx", Cards: []models.RFIDEntry{
		{MemberNo: "N1", Name: "Nena One", CardNo: "436772268", Hex: "AC9D081A"},
		{MemberNo: "005920", CardNo: "737506756", Hex: "C475F52B"},
	}}, actor); err != nil {
		t.Fatal(err)
	}

	res, err := svc.Scan(ctx, "AC 9D 08 1A", actor)
	if err != nil || res.Outcome != models.OutcomeClaimed || res.Member.MemberNo != "N1" {
		t.Fatalf("hex scan: %+v %v", res, err)
	}
	if got := repo.audits[len(repo.audits)-1].Action; got != cc.AUDIT_CLAIMED_GIFT_CHECK_BY_RFID {
		t.Errorf("audit action = %q", got)
	}

	// The same card as digits, then in the other byte order: already claimed.
	for _, code := range []string{"436772268", "1A089DAC"} {
		if res, err = svc.Scan(ctx, code, actor); err != nil || res.Outcome != models.OutcomeAlreadyClaimed {
			t.Fatalf("%s: %+v %v", code, res, err)
		}
	}

	// A member with a QR code too, found by their card; the QR still works.
	if res, err = svc.Lookup(ctx, "737506756"); err != nil || res.Outcome != models.OutcomeFound || res.Member.MemberNo != "005920" || res.Member.Claimed {
		t.Fatalf("lookup: %+v %v", res, err)
	}
	if res, err = svc.Scan(ctx, "454868686f55786d", actor); err != nil || res.Outcome != models.OutcomeClaimed || res.Member.MemberNo != "010118" {
		t.Fatalf("QR scan: %+v %v", res, err)
	}
	if got := repo.audits[len(repo.audits)-1].Action; got != cc.AUDIT_CLAIMED_GIFT_CHECK_BY_SCAN {
		t.Errorf("QR audit action = %q", got)
	}

	if res, err = svc.Scan(ctx, "123456789", actor); err != nil || res.Outcome != models.OutcomeUnknownCode {
		t.Fatalf("unknown card: %+v %v", res, err)
	}
}

func TestCheckAndSaveRFID(t *testing.T) {
	svc := newService(newFakeRepo())
	check, err := svc.CheckRFID(context.Background(), "Coop Members.csv", strings.NewReader(coopCSV))
	if err != nil {
		t.Fatal(err)
	}
	if len(check.Cards) != 2 || check.Rows != 4 || check.Members != 2 || check.Unknown != 2 || len(check.Skipped) != 2 || check.Blank != 1 {
		t.Errorf("check: %+v", check)
	}
	if _, err := svc.SaveRFID(context.Background(), &models.SaveRFIDRequest{Cards: []models.RFIDEntry{{MemberNo: "K1", CardNo: "x"}}}, audit_models.Actor{}); err == nil {
		t.Error("a list with no readable card should be refused")
	}
}

func (f *fakeRepo) RFIDCompanyIDs(context.Context) (map[string]string, error) {
	out := map[string]string{}
	for _, c := range f.cards {
		if c.CompanyID != "" {
			out[c.MemberNo] = c.CompanyID
		}
	}
	return out, nil
}

func TestSearchByCompanyID(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	ctx := context.Background()
	// N1 is on the ledger without a QR code, so it is in the No QR code tab.
	repo.cards = []models.RFIDEntry{{MemberNo: "N1", Name: "Nena One", CompanyID: "A-00990", CardNo: "1", Hex: "00000001"}}

	for search, want := range map[string]int{"A-00990": 1, "a-009": 1, "N1": 1, "A-11111": 0} {
		page, err := svc.List(ctx, models.GiftCheckListQuery{Status: models.TabNoQR, Search: search, Page: 1, PageSize: 15})
		if err != nil || len(page.Items) != want {
			t.Fatalf("search %q: %d items, %v", search, len(page.Items), err)
		}
		if want == 1 && page.Items[0].CompanyID != "A-00990" {
			t.Errorf("search %q: company id %q", search, page.Items[0].CompanyID)
		}
	}
}

// Every claim, undo and list change moves the pulse the panel polls, and an
// idle page doesn't.
func TestPulseChangesWithClaimsAndList(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	ctx := context.Background()
	actor := audit_models.Actor{UserPanelID: 1, Name: "Counter"}

	version := func() string {
		p, err := svc.Pulse(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return p.Version
	}
	idle := version()
	if version() != idle {
		t.Error("an idle page must see the same version")
	}
	if _, err := svc.Scan(ctx, "45486c6b71553975", actor); err != nil {
		t.Fatal(err)
	}
	claimed := version()
	if claimed == idle {
		t.Error("a claim must change the version")
	}
	if _, err := svc.Unclaim(ctx, "005920", actor); err != nil {
		t.Fatal(err)
	}
	if version() == claimed {
		t.Error("an undone claim must change the version")
	}
}
