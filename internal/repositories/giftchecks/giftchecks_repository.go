package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	audit_models "fairchild-admin-panel-be/internal/models/audit"
	models "fairchild-admin-panel-be/internal/models/giftchecks"
	audit_repo "fairchild-admin-panel-be/internal/repositories/audit"
	"fairchild-admin-panel-be/internal/utils"
	"fairchild-admin-panel-be/pkg/database"
)

/**
* GiftChecksRepository
* @Description: Gift check claims (`gift_check_claims`, owned by this
* service) for the members in `member_qr_code` (the old portal's table of
* the QR code on each member's ID, read only), with names from fairchild_be's
* `users` (read only). Branch ledgers are never joined here: a member's type
* comes from the ledger index in the service.
**/
type GiftChecksRepository struct {
	DB *sql.DB
}

func NewGiftChecksRepository(db *sql.DB) *GiftChecksRepository {
	return &GiftChecksRepository{DB: db}
}

// qrMembers joins member_qr_code (utf8mb4_general_ci) to the live portal
// account with that member number. users.member_id is utf8mb4_0900_ai_ci, so
// the join states its collation.
const qrMembers = `
FROM member_qr_code q
LEFT JOIN users u ON TRIM(u.member_id) COLLATE utf8mb4_general_ci = q.m_id
                 AND u.status <> 'deleted' AND u.deleted_at IS NULL`

const qrMemberColumns = `
SELECT q.m_id, COALESCE(TRIM(CONCAT_WS(' ', u.first_name, u.middle_name, u.last_name, u.suffix)), ''),
       COALESCE(u.status, ''), COALESCE(TRIM(u.user_client_id), '')`

func scanQRMember(row interface{ Scan(...any) error }) (models.QRMember, error) {
	var m models.QRMember
	err := row.Scan(&m.MemberNo, &m.Name, &m.AccountStatus, &m.ClientID)
	return m, err
}

func (r *GiftChecksRepository) ListMembers(ctx context.Context, search string) ([]models.QRMember, error) {
	// The old table has a blank row (no member number, no code); skip it.
	where, args := ` WHERE q.m_id <> '' AND q.m_qr <> ''`, []any(nil)
	if search != "" {
		like := "%" + utils.EscapeLike(search) + "%"
		// Also the company id and the name on the RFID card list, which name members
		// who have no portal account.
		where += ` AND (q.m_id LIKE ? OR CONCAT_WS(' ', u.first_name, u.middle_name, u.last_name, u.suffix) LIKE ?
		          OR q.m_id IN (SELECT member_no FROM member_rfid_cards WHERE company_id LIKE ? OR listed_name LIKE ?))`
		args = []any{like, like, like, like}
	}
	rows, err := r.DB.QueryContext(ctx, qrMemberColumns+qrMembers+where+` ORDER BY q.m_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := make([]models.QRMember, 0, 16384)
	for rows.Next() {
		m, err := scanQRMember(rows)
		if err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

func (r *GiftChecksRepository) FindMemberByCodes(ctx context.Context, codes []string) (*models.QRMember, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	args := make([]any, len(codes))
	for i, c := range codes {
		args[i] = c
	}
	m, err := scanQRMember(r.DB.QueryRowContext(ctx,
		qrMemberColumns+qrMembers+` WHERE q.m_qr <> '' AND q.m_qr IN (?`+strings.Repeat(", ?", len(codes)-1)+`) ORDER BY q.id LIMIT 1`,
		args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *GiftChecksRepository) FindMember(ctx context.Context, memberNo string) (*models.QRMember, error) {
	m, err := scanQRMember(r.DB.QueryRowContext(ctx,
		qrMemberColumns+qrMembers+` WHERE q.m_id = ? LIMIT 1`, memberNo))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *GiftChecksRepository) Claims(ctx context.Context, year int) (map[string]models.Claim, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT member_no, branch, category, method, claimed_by, claimed_at
		 FROM gift_check_claims WHERE claim_year = ?`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	claims := map[string]models.Claim{}
	for rows.Next() {
		var c models.Claim
		if err := rows.Scan(&c.MemberNo, &c.Branch, &c.Category, &c.Method, &c.ClaimedBy, &c.ClaimedAt); err != nil {
			return nil, err
		}
		claims[c.MemberNo] = c
	}
	return claims, rows.Err()
}

// AddClaim relies on the unique (claim_year, member_no) key, so two counters
// scanning the same member at once can't both claim.
func (r *GiftChecksRepository) AddClaim(ctx context.Context, c models.NewClaim, audit *audit_models.AuditLog) (bool, *models.Claim, error) {
	var added bool
	var existing *models.Claim
	err := database.WithTx(ctx, r.DB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT IGNORE INTO gift_check_claims (claim_year, member_no, branch, category, method, claimed_by_id, claimed_by)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			c.Year, c.MemberNo, c.Branch, c.Category, c.Method, c.ClaimerID, utils.Truncate(c.Claimer, 200))
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			var prev models.Claim
			err := tx.QueryRowContext(ctx,
				`SELECT member_no, branch, category, method, claimed_by, claimed_at
				 FROM gift_check_claims WHERE claim_year = ? AND member_no = ?`, c.Year, c.MemberNo).
				Scan(&prev.MemberNo, &prev.Branch, &prev.Category, &prev.Method, &prev.ClaimedBy, &prev.ClaimedAt)
			if err != nil {
				return err
			}
			existing = &prev
			return nil
		}
		added = true
		return audit_repo.InsertAuditLogTx(ctx, tx, audit)
	})
	return added, existing, err
}

func (r *GiftChecksRepository) RemoveClaim(ctx context.Context, year int, memberNo string, audit *audit_models.AuditLog) (bool, error) {
	var removed bool
	err := database.WithTx(ctx, r.DB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`DELETE FROM gift_check_claims WHERE claim_year = ? AND member_no = ?`, year, memberNo)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil || n == 0 {
			return err
		}
		removed = true
		return audit_repo.InsertAuditLogTx(ctx, tx, audit)
	})
	return removed, err
}

func (r *GiftChecksRepository) RecordAudit(ctx context.Context, audit *audit_models.AuditLog) error {
	return database.WithTx(ctx, r.DB, func(tx *sql.Tx) error {
		return audit_repo.InsertAuditLogTx(ctx, tx, audit)
	})
}

// ClearClaims deletes every claim, so members can claim again for the next
// gift check, and audits it in the same transaction. Returns how many were
// cleared.
func (r *GiftChecksRepository) ClearClaims(ctx context.Context, audit *audit_models.AuditLog) (int64, error) {
	var cleared int64
	err := database.WithTx(ctx, r.DB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM gift_check_claims`)
		if err != nil {
			return err
		}
		if cleared, err = res.RowsAffected(); err != nil {
			return err
		}
		audit.Target = fmt.Sprintf("%d claims cleared", cleared)
		return audit_repo.InsertAuditLogTx(ctx, tx, audit)
	})
	return cleared, err
}

// QRCode reads the code printed as the member's QR (member_qr_code.m_qr, in
// hex) and when it was generated (Unix seconds).
func (r *GiftChecksRepository) QRCode(ctx context.Context, memberNo string) (string, int64, bool, error) {
	var code string
	var generatedAt int64
	err := r.DB.QueryRowContext(ctx,
		`SELECT m_qr, qr_unix FROM member_qr_code WHERE m_id = ? AND m_qr <> '' LIMIT 1`, memberNo,
	).Scan(&code, &generatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, false, nil
	}
	if err != nil {
		return "", 0, false, err
	}
	return code, generatedAt, true, nil
}

// QRMemberNos lists every member number that has a QR code.
func (r *GiftChecksRepository) QRMemberNos(ctx context.Context) ([]string, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT m_id FROM member_qr_code WHERE m_id <> '' AND m_qr <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	nos := make([]string, 0, 16384)
	for rows.Next() {
		var no string
		if err := rows.Scan(&no); err != nil {
			return nil, err
		}
		nos = append(nos, no)
	}
	return nos, rows.Err()
}

// GetControl reads the gift check period switch; a missing row reads as off
// (the migration seeds it).
func (r *GiftChecksRepository) GetControl(ctx context.Context) (*models.Control, error) {
	var c models.Control
	var at time.Time
	err := r.DB.QueryRowContext(ctx,
		`SELECT enabled, COALESCE(updated_by_name, ''), updated_at FROM gift_check_control WHERE id = 1`,
	).Scan(&c.Enabled, &c.UpdatedBy, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return &c, nil
	}
	if err != nil {
		return nil, err
	}
	c.UpdatedAt = at.UTC().Format(time.RFC3339)
	return &c, nil
}

// SetControl turns the gift check period on or off and audits it in the same
// transaction.
func (r *GiftChecksRepository) SetControl(ctx context.Context, enabled bool, byID int64, by string, audit *audit_models.AuditLog) error {
	return database.WithTx(ctx, r.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO gift_check_control (id, enabled, updated_by_user_panel_id, updated_by_name) VALUES (1, ?, ?, ?)
			 ON DUPLICATE KEY UPDATE enabled = VALUES(enabled), updated_by_user_panel_id = VALUES(updated_by_user_panel_id),
			                         updated_by_name = VALUES(updated_by_name), updated_at = NOW()`,
			enabled, byID, utils.Truncate(by, 200)); err != nil {
			return err
		}
		audit.Target = "gift check period"
		return audit_repo.InsertAuditLogTx(ctx, tx, audit)
	})
}

// Pulse reads the numbers that change whenever a claim is added, removed or
// reset or the GC list is replaced, in two cheap indexed queries (no member
// is loaded): how many claims there are this year, the newest claim id, and the
// newest GC list upload id.
func (r *GiftChecksRepository) Pulse(ctx context.Context, year int) (claims int, lastClaimID, lastListID int64, err error) {
	if err = r.DB.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(MAX(id), 0) FROM gift_check_claims WHERE claim_year = ?`, year,
	).Scan(&claims, &lastClaimID); err != nil {
		return 0, 0, 0, err
	}
	err = r.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM gift_check_list_uploads`).Scan(&lastListID)
	return claims, lastClaimID, lastListID, err
}
