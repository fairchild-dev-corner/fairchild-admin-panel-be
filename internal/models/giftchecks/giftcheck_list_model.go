package models

// Limits of a GC list upload.
const (
	MaxListBytes = 25 << 20
	MaxListRows  = 50000
)

// ListEntry is one member on the GC list: the badge number as the file wrote
// it, the name and the geographical group.
type ListEntry struct {
	MemberNo string `json:"memberNo" validate:"required,max=50"`
	Name     string `json:"name,omitempty" validate:"max=255"`
	Group    string `json:"group,omitempty" validate:"max=255"`
}

// ListRow is a row of the uploaded file: ListEntry and where it was.
type ListRow struct {
	Row      int    `json:"row"`
	MemberNo string `json:"memberNo"`
	Name     string `json:"name,omitempty"`
	Group    string `json:"group,omitempty"`
}

// ListCheck is POST /admin/gift-checks/list/check: what the uploaded file
// holds and what saving it would change, before anything is saved. Members
// are saved on confirm.
type ListCheck struct {
	FileName   string      `json:"fileName"`
	Rows       int         `json:"rows"`
	Members    []ListEntry `json:"members"`
	Duplicates []ListRow   `json:"duplicates"`
	// Rows with a name but no badge number.
	Blank int `json:"blank"`
	// Of Members: how many have a QR code on their ID, and how many don't
	// (they're on the No QR code tab and can only be claimed by hand).
	WithQR    int `json:"withQR"`
	WithoutQR int `json:"withoutQR"`
	// Of Members without a QR code: how many are on no branch ledger either,
	// which usually means a wrong badge number.
	Unknown int `json:"unknown"`
	// Members who already claimed this year but aren't on this file. They
	// keep their claim but can't claim again after an undo.
	ClaimedRemoved []ListEntry `json:"claimedRemoved"`
	// The list this upload would replace.
	CurrentCount int `json:"currentCount"`
}

// SaveListRequest is the body of PUT /admin/gift-checks/list: the members the
// check found, confirmed by the admin.
type SaveListRequest struct {
	FileName string      `json:"fileName"`
	Members  []ListEntry `json:"members" validate:"required,min=1,max=50000,dive"`
}

// ListSummary is GET /admin/gift-checks/list: the current list and its last
// upload (empty fields when nothing was uploaded).
type ListSummary struct {
	Count      int    `json:"count"`
	FileName   string `json:"fileName,omitempty"`
	UploadedAt string `json:"uploadedAt,omitempty"`
	UploadedBy string `json:"uploadedBy,omitempty"`
	// The list was cleared by an admin (see the service's ClearList): it is
	// empty and nobody can claim, unlike no list at all, which falls back to the
	// ledger rule. Uploading a list ends it.
	Cleared bool `json:"cleared"`
}
