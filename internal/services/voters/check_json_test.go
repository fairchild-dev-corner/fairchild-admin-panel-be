package services

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	models "fairchild-admin-panel-be/internal/models/voters"
)

type checkRepo struct{ electionRepo }

func (checkRepo) LoadAccounts(context.Context) ([]models.AccountRef, error) {
	return []models.AccountRef{{MemberNo: "000696", UserID: 1, Name: "A"}}, nil
}
func (checkRepo) Summary(context.Context) (*models.MasterListSummary, error) {
	return &models.MasterListSummary{}, nil
}

// A single-sheet upload with no repeats must still send [] (not null) for the
// lists the panel reads .length on.
func TestCheckMasterListEncodesEmptyListsAsArrays(t *testing.T) {
	s := NewVotersService(checkRepo{electionRepo{enabled: true}}, nil, nil)
	check, err := s.CheckMasterList(context.Background(), "list.csv", strings.NewReader("Badge,Name\n696,A\n"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(check)
	for _, key := range []string{"duplicates", "conflicts", "notFound", "members", "invalidCategory"} {
		if strings.Contains(string(b), `"`+key+`":null`) {
			t.Errorf("%s encoded as null: %s", key, b)
		}
	}
}
