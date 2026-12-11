package models

import "time"

// Tabs of GET /admin/gift-checks.
const (
	TabAll        = "all"
	TabClaimed    = "claimed"
	TabUnclaimed  = "unclaimed" // can claim and hasn't yet
	TabIneligible = "ineligible"
	// TabNoQR lists regular and associate members with an open ledger account
	// who have no QR code, so their ID can't be scanned. They are not in
	// member_qr_code, so they are in none of the other tabs.
	TabNoQR = "noqr"
)

var Tabs = []string{TabAll, TabClaimed, TabUnclaimed, TabIneligible, TabNoQR}

// Outcomes of a scan.
const (
	OutcomeClaimed        = "claimed"
	OutcomeAlreadyClaimed = "already_claimed"
	OutcomeNotEligible    = "not_eligible"
	OutcomeUnknownCode    = "unknown_code"
)

// Ways a claim is recorded (gift_check_claims.method).
const (
	MethodScan   = "scan"
	MethodManual = "manual"
)

// QRMember is a member with a QR code (member_qr_code), with the portal
// account's name and status when they have one. ClientID is the account's
// ledger client id, used to pick between ledgers.
type QRMember struct {
	MemberNo      string
	Name          string
	AccountStatus string
	ClientID      string
}

// Claim is one gift_check_claims row.
type Claim struct {
	MemberNo  string
	Branch    string
	Category  string
	Method    string
	ClaimedBy string
	ClaimedAt time.Time
}

// NewClaim is a claim to record.
type NewClaim struct {
	Year      int
	MemberNo  string
	Branch    string
	Category  string
	Method    string
	ClaimerID int64
	Claimer   string
}

// GiftCheckMember matches GiftCheckMember in the admin panel
// (src/models/admin.ts).
type GiftCheckMember struct {
	MemberNo         string     `json:"memberNo"`
	Name             string     `json:"name"`
	Branch           string     `json:"branch,omitempty"`
	Category         string     `json:"category,omitempty"`
	LedgerStatus     string     `json:"ledgerStatus,omitempty"`
	AccountStatus    string     `json:"accountStatus,omitempty"`
	Eligible         bool       `json:"eligible"`
	IneligibleReason string     `json:"ineligibleReason,omitempty"`
	Claimed          bool       `json:"claimed"`
	ClaimedAt        *time.Time `json:"claimedAt,omitempty"`
	ClaimedBy        string     `json:"claimedBy,omitempty"`
	ClaimMethod      string     `json:"claimMethod,omitempty"`
	// NoQR: the member has no QR code (see TabNoQR), so they are not on the QR list.
	NoQR bool `json:"noQR,omitempty"`
	// The company (employee) id from the RFID card list, when the member is on it.
	CompanyID string `json:"companyId,omitempty"`
}

// TabCounts count the members matching the search, per tab.
type TabCounts struct {
	All        int `json:"all"`
	Claimed    int `json:"claimed"`
	Unclaimed  int `json:"unclaimed"`
	Ineligible int `json:"ineligible"`
	NoQR       int `json:"noqr"`
}

// GiftCheckPage is GET /admin/gift-checks. Year is the claim year (Asia/Manila).
type GiftCheckPage struct {
	Items    []GiftCheckMember `json:"items"`
	Total    int               `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
	Year     int               `json:"year"`
	Counts   TabCounts         `json:"counts"`
}

// GiftCheckListQuery is GET /admin/gift-checks's filter.
type GiftCheckListQuery struct {
	Status   string
	Search   string
	Page     int
	PageSize int
}

// ScanRequest is POST /admin/gift-checks/scan - what the scanner typed.
type ScanRequest struct {
	Code string `json:"code" validate:"required,max=200"`
}

// ScanResult is the answer to a scan. Member is nil for an unknown code.
type ScanResult struct {
	Outcome string           `json:"outcome"`
	Message string           `json:"message"`
	Member  *GiftCheckMember `json:"member,omitempty"`
}

// SetClaimRequest is PUT /admin/gift-checks/:memberNo/claim.
type SetClaimRequest struct {
	Claimed *bool `json:"claimed" validate:"required"`
}

// OutcomeFound is the answer to a test scan (POST /admin/gift-checks/lookup)
// that matched a member; nothing is claimed.
const OutcomeFound = "found"

// ResetRequest is POST /admin/gift-checks/reset: every claim goes back to
// not yet claimed once the admin's own password checks out.
type ResetRequest struct {
	Password string `json:"password" validate:"required"`
}

// ResetResult says how many claims were cleared.
type ResetResult struct {
	Cleared int64 `json:"cleared"`
}

// QRCodeResult is POST /admin/gift-checks/:memberNo/qr: what the panel draws
// as the member's QR code. Code is the exact text on their printed ID's QR
// (hex, as the scanner reads it); Text is that code decoded, for people.
type QRCodeResult struct {
	MemberNo    string          `json:"memberNo"`
	Name        string          `json:"name"`
	Code        string          `json:"code"`
	Text        string          `json:"text,omitempty"`
	GeneratedAt *time.Time      `json:"generatedAt,omitempty"`
	Member      GiftCheckMember `json:"member"`
}

// Control is GET /admin/gift-checks/control: whether the gift check period is
// on. While it's off the member site doesn't offer "Claim your Gift Check".
type Control struct {
	Enabled   bool   `json:"enabled"`
	UpdatedAt string `json:"updatedAt"`
	UpdatedBy string `json:"updatedBy,omitempty"`
}

// SetControlRequest is the body of PUT /admin/gift-checks/control; the
// admin's own password confirms the change.
type SetControlRequest struct {
	Enabled  *bool  `json:"enabled" validate:"required"`
	Password string `json:"password" validate:"required"`
}

// Pulse is GET /admin/gift-checks/pulse: a cheap fingerprint of everything
// that changes the Gift Checks counts (claims made, undone or reset, and the
// GC list uploaded or cleared). The panel polls it every few seconds and
// reloads the page's numbers only when Version differs from the last one, so
// every device sees another device's scan without a reload.
type Pulse struct {
	Version string `json:"version"`
	Year    int    `json:"year"`
	Claimed int    `json:"claimed"`
}
