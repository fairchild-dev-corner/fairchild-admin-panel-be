package services

import (
	"context"
	"strings"
	"testing"

	audit_models "fairchild-admin-panel-be/internal/models/audit"
	models "fairchild-admin-panel-be/internal/models/voters"
)

type tokenRepo struct {
	checkRepo
	saved []models.TokenListMember
}

func (r *tokenRepo) LoadAccounts(context.Context) ([]models.AccountRef, error) {
	return []models.AccountRef{
		{MemberNo: "000696", UserID: 1, Name: "A"},
		{MemberNo: "K001198", UserID: 2, Name: "B"},
		{MemberNo: "3879", UserID: 3, Name: "C"},
	}, nil
}
func (r *tokenRepo) TokenListSummary(context.Context) (*models.TokenListSummary, error) {
	return &models.TokenListSummary{Count: 4}, nil
}
func (r *tokenRepo) ReplaceTokenList(_ context.Context, _ string, m []models.TokenListMember, _ int64, _ string, _ *audit_models.AuditLog) error {
	r.saved = m
	return nil
}

func TestCheckTokenListIgnoresCategoryAndMatchesBadges(t *testing.T) {
	s := NewVotersService(&tokenRepo{checkRepo: checkRepo{electionRepo{enabled: true}}}, nil, nil)
	csv := "BADGE,NAME,Category,ATTENDANCE,COMPLETE SURVEY,LUCKY PICK,LUCKY PICK PRIZE\n" +
		"696,A,non-voting,100,500,Not_Pick,\n" + // zeros dropped by Excel; category ignored
		"K001198,B,whatever,100,,Lucky_Winner,100\n" +
		"3879,C,,100,500,Not_Pick,\n" +
		"3879,C,,100,500,Not_Pick,\n" + // repeat
		"ZZZ999,Nobody,,100,500,Not_Pick,\n"
	check, err := s.CheckTokenList(context.Background(), "tokens.csv", strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	if len(check.Members) != 3 || len(check.NotFound) != 1 || len(check.Duplicates) != 1 {
		t.Fatalf("members=%d notFound=%d duplicates=%d", len(check.Members), len(check.NotFound), len(check.Duplicates))
	}
	if check.Attendance != 300 || check.Survey != 1000 || check.LuckyPick != 100 || check.Total != 1400 {
		t.Fatalf("totals %+v", check)
	}
	if check.CurrentCount != 4 {
		t.Fatalf("current %d", check.CurrentCount)
	}
}

func TestSaveTokenListNeverTouchesMasterList(t *testing.T) {
	repo := &tokenRepo{checkRepo: checkRepo{electionRepo{enabled: true}}}
	s := NewVotersService(repo, nil, nil)
	_, err := s.SaveTokenList(context.Background(), &models.SaveTokenListRequest{
		FileName: "tokens.xlsx",
		Members:  []models.MasterListRow{{MemberNo: "696", Tokens: models.Tokens{Attendance: 100}}},
	}, audit_models.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.saved) != 1 || repo.saved[0].UserID != 1 || repo.saved[0].Attendance != 100 {
		t.Fatalf("saved %+v", repo.saved)
	}
}
