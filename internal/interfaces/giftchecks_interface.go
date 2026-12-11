package interfaces

import (
	"context"

	audit_models "fairchild-admin-panel-be/internal/models/audit"
	models "fairchild-admin-panel-be/internal/models/giftchecks"
	portal_models "fairchild-admin-panel-be/internal/models/portal"
)

// GiftChecksRepositoryInterface covers this service's `gift_check_claims`
// and the old portal's `member_qr_code` (read only), joined to fairchild_be's
// `users` (read only) for names.
type GiftChecksRepositoryInterface interface {
	GiftCheckListRepositoryInterface
	GiftCheckRFIDRepositoryInterface

	// Every member with a QR code whose member number or portal account name
	// contains search (all of them when empty), by member number.
	ListMembers(ctx context.Context, search string) ([]models.QRMember, error)
	// The member whose QR code is one of codes (the code as stored, in hex), or nil, nil.
	FindMemberByCodes(ctx context.Context, codes []string) (*models.QRMember, error)
	// Every member number that has a QR code (blank rows left out).
	QRMemberNos(ctx context.Context) ([]string, error)
	// The member with that member number, or nil, nil.
	FindMember(ctx context.Context, memberNo string) (*models.QRMember, error)
	// The claims made in year, the newest claim id and the newest GC list upload
	// id: what the live counts are keyed on.
	Pulse(ctx context.Context, year int) (claims int, lastClaimID, lastListID int64, err error)
	// Every claim recorded for year, by member number.
	Claims(ctx context.Context, year int) (map[string]models.Claim, error)
	// Records the claim and audits it in one transaction. false, with the
	// existing claim, when the member had already claimed that year (nothing
	// is audited then).
	AddClaim(ctx context.Context, c models.NewClaim, audit *audit_models.AuditLog) (bool, *models.Claim, error)
	// Removes the claim and audits it. false when there was none.
	RemoveClaim(ctx context.Context, year int, memberNo string, audit *audit_models.AuditLog) (bool, error)
	// The gift check period switch (`gift_check_control`, a single row; off when missing).
	GetControl(ctx context.Context) (*models.Control, error)
	SetControl(ctx context.Context, enabled bool, byID int64, by string, audit *audit_models.AuditLog) error
	// Deletes every claim, of every year; returns how many there were. Audited in the same transaction.
	ClearClaims(ctx context.Context, audit *audit_models.AuditLog) (int64, error)
	// The code printed as the member's QR (as stored, in hex) and when it was made; false when they have none.
	QRCode(ctx context.Context, memberNo string) (code string, generatedAt int64, found bool, err error)
	// Writes one audit entry that is not part of another change: a claim that
	// was refused (already claimed, not eligible, unknown code) or a QR code shown.
	RecordAudit(ctx context.Context, audit *audit_models.AuditLog) error
}

// LedgerIndexInterface is the member-number index of the branch ledgers
// (cached by the portal service).
type LedgerIndexInterface interface {
	LedgerIndex(ctx context.Context) (map[string][]portal_models.LedgerLink, error)
}

// LedgerNamesInterface names members from a branch ledger, for those with no
// portal account.
type LedgerNamesInterface interface {
	// The full name of each member number on one branch ledger, by member
	// number. A number that isn't on that ledger is left out.
	NamesByMemberNos(ctx context.Context, branch string, memberNos []string) (map[string]string, error)
}

// GiftCheckListRepositoryInterface is the GC list (`gift_check_list`, uploaded
// from an Excel file): who may claim a gift check. It is part of the gift
// checks repository.
type GiftCheckListRepositoryInterface interface {
	// Every member on the list, by member key (see the service's listKey).
	// Empty when no list was uploaded.
	ListEntries(ctx context.Context) (map[string]models.ListEntry, error)
	ListSummary(ctx context.Context) (*models.ListSummary, error)
	// Swaps the whole list for members and logs the upload, in one transaction.
	ReplaceList(ctx context.Context, fileName string, keys []string, members []models.ListEntry, byID int64, by string, audit *audit_models.AuditLog) error
}

// GiftCheckRFIDRepositoryInterface is the RFID card list (`member_rfid_cards`,
// uploaded from an Excel file): which card is whose. It is part of the gift
// checks repository.
type GiftCheckRFIDRepositoryInterface interface {
	// The member whose card number is one of cards (digits) or whose card
	// bytes are one of hexes (upper case hex, no spaces), or nil, nil. The
	// member needn't have a QR code.
	FindMemberByRFID(ctx context.Context, cards, hexes []string) (*models.QRMember, error)
	RFIDSummary(ctx context.Context) (*models.RFIDSummary, error)
	// Each member number's company id (the file's Empno), for those that have one.
	RFIDCompanyIDs(ctx context.Context) (map[string]string, error)
	// Swaps every card for cards and logs the upload, in one transaction.
	ReplaceRFID(ctx context.Context, fileName string, cards []models.RFIDEntry, byID int64, by string, audit *audit_models.AuditLog) error
}
