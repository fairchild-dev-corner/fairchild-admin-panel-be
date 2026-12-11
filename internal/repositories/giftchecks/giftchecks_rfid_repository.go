package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	audit_models "fairchild-admin-panel-be/internal/models/audit"
	models "fairchild-admin-panel-be/internal/models/giftchecks"
	audit_repo "fairchild-admin-panel-be/internal/repositories/audit"
	"fairchild-admin-panel-be/internal/utils"
	"fairchild-admin-panel-be/pkg/database"
)

// placeholders is "?, ?, ?" for n values, or a never-true list for none.
func placeholders(n int) string {
	if n == 0 {
		return "NULL"
	}
	return "?" + strings.Repeat(", ?", n-1)
}

// FindMemberByRFID is the member whose card number is one of cards or whose
// card bytes (hex) are one of hexes. The member needn't have a QR code: the
// name and ledger client id come from their portal account when they have one,
// else the name is the one on the card list.
func (r *GiftChecksRepository) FindMemberByRFID(ctx context.Context, cards, hexes []string) (*models.QRMember, error) {
	if len(cards)+len(hexes) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(cards)+len(hexes))
	for _, c := range cards {
		args = append(args, c)
	}
	for _, h := range hexes {
		args = append(args, h)
	}
	var m models.QRMember
	err := r.DB.QueryRowContext(ctx,
		`SELECT c.member_no,
		        COALESCE(NULLIF(TRIM(CONCAT_WS(' ', u.first_name, u.middle_name, u.last_name, u.suffix)), ''), c.listed_name),
		        COALESCE(u.status, ''), COALESCE(TRIM(u.user_client_id), '')
		 FROM member_rfid_cards c
		 LEFT JOIN users u ON TRIM(u.member_id) COLLATE utf8mb4_general_ci = c.member_no
		                  AND u.status <> 'deleted' AND u.deleted_at IS NULL
		 WHERE c.card_no IN (`+placeholders(len(cards))+`) OR c.hex_code IN (`+placeholders(len(hexes))+`)
		 ORDER BY c.id LIMIT 1`, args...,
	).Scan(&m.MemberNo, &m.Name, &m.AccountStatus, &m.ClientID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// RFIDSummary describes the current cards and the last upload.
func (r *GiftChecksRepository) RFIDSummary(ctx context.Context) (*models.RFIDSummary, error) {
	var s models.RFIDSummary
	if err := r.DB.QueryRowContext(ctx,
		`SELECT COUNT(*), COUNT(DISTINCT member_no) FROM member_rfid_cards`).Scan(&s.Count, &s.Members); err != nil {
		return nil, err
	}
	var at time.Time
	err := r.DB.QueryRowContext(ctx,
		`SELECT COALESCE(file_name, ''), uploaded_by_name, uploaded_at
		 FROM member_rfid_card_uploads ORDER BY id DESC LIMIT 1`,
	).Scan(&s.FileName, &s.UploadedBy, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return &s, nil
	}
	if err != nil {
		return nil, err
	}
	s.UploadedAt = at.UTC().Format(time.RFC3339)
	return &s, nil
}

// ReplaceRFID swaps every card for cards, logs the upload and audits it, all
// in one transaction.
func (r *GiftChecksRepository) ReplaceRFID(ctx context.Context, fileName string, cards []models.RFIDEntry, byID int64, by string, audit *audit_models.AuditLog) error {
	return database.WithTx(ctx, r.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM member_rfid_cards`); err != nil {
			return err
		}
		for start := 0; start < len(cards); start += listChunk {
			end := min(len(cards), start+listChunk)
			args := make([]any, 0, (end-start)*5)
			for _, c := range cards[start:end] {
				args = append(args, c.CardNo, c.Hex, c.MemberNo, utils.Truncate(c.CompanyID, 50), utils.Truncate(c.Name, 255))
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO member_rfid_cards (card_no, hex_code, member_no, company_id, listed_name) VALUES (?, ?, ?, ?, ?)`+
					strings.Repeat(", (?, ?, ?, ?, ?)", end-start-1),
				args...); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO member_rfid_card_uploads (file_name, card_count, uploaded_by_user_panel_id, uploaded_by_name)
			 VALUES (?, ?, ?, ?)`,
			utils.NullIfEmpty(fileName), len(cards), byID, utils.Truncate(by, 255)); err != nil {
			return err
		}
		audit.Target = utils.Truncate(fileName, 100)
		return audit_repo.InsertAuditLogTx(ctx, tx, audit)
	})
}

// RFIDCompanyIDs is each member number's company id from the card list (only
// those that have one).
func (r *GiftChecksRepository) RFIDCompanyIDs(ctx context.Context) (map[string]string, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT member_no, company_id FROM member_rfid_cards WHERE company_id <> '' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var no, company string
		if err := rows.Scan(&no, &company); err != nil {
			return nil, err
		}
		if _, ok := out[no]; !ok {
			out[no] = company
		}
	}
	return out, rows.Err()
}
