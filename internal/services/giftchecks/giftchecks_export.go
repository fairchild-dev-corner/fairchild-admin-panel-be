package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	models "fairchild-admin-panel-be/internal/models/giftchecks"
	"fairchild-admin-panel-be/internal/utils"
)

var (
	exportHeaders = []string{
		"Member ID", "Name", "Type", "Branch", "Gift check", "Can claim", "Reason it can't claim",
		"Claimed at", "Claimed by", "How", "Portal account",
	}
	exportWidths = []float64{14, 34, 12, 10, 16, 11, 40, 18, 24, 10, 16}
)

// Export is every member whose gift check status matches status (all,
// claimed, unclaimed, ineligible or noqr - the same tabs as the list) as an .xlsx
// workbook by member number, with who claimed and when. It returns the
// file's bytes and a suggested file name.
func (s *GiftChecksService) Export(ctx context.Context, status string) ([]byte, string, error) {
	members, err := s.repo.ListMembers(ctx, "")
	if err != nil {
		return nil, "", err
	}
	claims, err := s.repo.Claims(ctx, claimYear())
	if err != nil {
		return nil, "", err
	}
	index, err := s.index.LedgerIndex(ctx)
	if err != nil {
		return nil, "", err
	}
	list, err := s.loadList(ctx)
	if err != nil {
		return nil, "", err
	}

	picked := make([]models.GiftCheckMember, 0, len(members))
	for _, m := range members {
		if row := describe(m, index, claims, list); inTab(status, row) {
			picked = append(picked, row)
		}
	}
	if status == models.TabNoQR {
		if picked, err = s.withoutQR(ctx, index, list, ""); err != nil {
			return nil, "", err
		}
	}
	named := make([]*models.GiftCheckMember, len(picked))
	for i := range picked {
		named[i] = &picked[i]
	}
	s.fillNames(ctx, named)

	rows := make([][]any, len(picked))
	for i, row := range picked {
		rows[i] = exportRow(row)
	}

	file, err := utils.BuildXLSX("Gift checks", exportHeaders, exportWidths, rows)
	if err != nil {
		return nil, "", err
	}
	return file, exportFileName(status), nil
}

func exportRow(m models.GiftCheckMember) []any {
	gift, canClaim, reason := "Not yet claimed", "Yes", ""
	switch {
	case m.NoQR:
		gift, canClaim, reason = "No QR code", "No", "No QR code on file, so the ID can't be scanned"
	case m.Claimed:
		gift = "Claimed"
	case !m.Eligible:
		gift, canClaim, reason = "Can't claim", "No", m.IneligibleReason
	}
	if m.Claimed && !m.Eligible {
		canClaim, reason = "No", m.IneligibleReason
	}

	claimedAt := ""
	if m.ClaimedAt != nil {
		claimedAt = m.ClaimedAt.In(utils.ManilaTZ).Format("2006-01-02 15:04")
	}
	how := map[string]string{models.MethodScan: "Scan", models.MethodManual: "By hand"}[m.ClaimMethod]
	return []any{
		m.MemberNo, m.Name, titleCase(m.Category), branchLabel(m.Branch), gift, canClaim, reason,
		claimedAt, m.ClaimedBy, how, titleCase(strings.ReplaceAll(m.AccountStatus, "_", " ")),
	}
}

// titleCase: "regular" -> "Regular"; "" stays empty.
func titleCase(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// branchLabel: "knowles" -> "Knowles", "tiic" -> "TIIC"; "" (not on a ledger)
// stays empty.
func branchLabel(branch string) string {
	if branch == "tiic" {
		return "TIIC"
	}
	return titleCase(branch)
}

// exportFileName: "gift-checks-claimed-2026-12-05.xlsx".
func exportFileName(status string) string {
	if status == "" {
		status = models.TabAll
	}
	return fmt.Sprintf("gift-checks-%s-%s.xlsx", status, time.Now().In(utils.ManilaTZ).Format("2006-01-02"))
}
