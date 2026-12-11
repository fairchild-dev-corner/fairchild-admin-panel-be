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

// listChunk is how many rows go in one INSERT.
const listChunk = 500

// ListEntries reads the whole GC list, by member key.
func (r *GiftChecksRepository) ListEntries(ctx context.Context) (map[string]models.ListEntry, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT member_key, member_no, listed_name, geographic_group FROM gift_check_list`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]models.ListEntry, 8192)
	for rows.Next() {
		var key string
		var e models.ListEntry
		if err := rows.Scan(&key, &e.MemberNo, &e.Name, &e.Group); err != nil {
			return nil, err
		}
		out[key] = e
	}
	return out, rows.Err()
}

// ListSummary describes the current list and its last upload.
func (r *GiftChecksRepository) ListSummary(ctx context.Context) (*models.ListSummary, error) {
	var s models.ListSummary
	if err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM gift_check_list`).Scan(&s.Count); err != nil {
		return nil, err
	}
	var at time.Time
	var lastCount int
	err := r.DB.QueryRowContext(ctx,
		`SELECT COALESCE(file_name, ''), uploaded_by_name, uploaded_at, member_count
		 FROM gift_check_list_uploads ORDER BY id DESC LIMIT 1`,
	).Scan(&s.FileName, &s.UploadedBy, &at, &lastCount)
	if errors.Is(err, sql.ErrNoRows) {
		return &s, nil
	}
	if err != nil {
		return nil, err
	}
	s.UploadedAt = at.UTC().Format(time.RFC3339)
	// The latest upload has no members: the list was cleared.
	s.Cleared = s.Count == 0 && lastCount == 0
	return &s, nil
}

// ReplaceList swaps the whole list for members (keys[i] is members[i]'s
// member key), logs the upload and audits it, all in one transaction.
func (r *GiftChecksRepository) ReplaceList(ctx context.Context, fileName string, keys []string, members []models.ListEntry, byID int64, by string, audit *audit_models.AuditLog) error {
	return database.WithTx(ctx, r.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM gift_check_list`); err != nil {
			return err
		}
		for start := 0; start < len(members); start += listChunk {
			end := min(len(members), start+listChunk)
			args := make([]any, 0, (end-start)*4)
			for i := start; i < end; i++ {
				m := members[i]
				args = append(args, keys[i], m.MemberNo, utils.Truncate(m.Name, 255), utils.Truncate(m.Group, 255))
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO gift_check_list (member_key, member_no, listed_name, geographic_group) VALUES (?, ?, ?, ?)`+
					strings.Repeat(", (?, ?, ?, ?)", end-start-1),
				args...); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO gift_check_list_uploads (file_name, member_count, uploaded_by_user_panel_id, uploaded_by_name)
			 VALUES (?, ?, ?, ?)`,
			utils.NullIfEmpty(fileName), len(members), byID, utils.Truncate(by, 255)); err != nil {
			return err
		}
		audit.Target = utils.Truncate(fileName, 100)
		return audit_repo.InsertAuditLogTx(ctx, tx, audit)
	})
}
