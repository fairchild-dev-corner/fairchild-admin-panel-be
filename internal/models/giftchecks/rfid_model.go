package models

// Limits of an RFID card list upload.
const (
	MaxRFIDBytes = 5 << 20
	MaxRFIDRows  = 50000
)

// RFIDEntry is one RFID card and whose it is: the badge number, the name as
// the file wrote it, the card number (digits) and the card's bytes (hex,
// upper case, no spaces).
type RFIDEntry struct {
	MemberNo string `json:"memberNo" validate:"required,max=50"`
	Name     string `json:"name,omitempty" validate:"max=255"`
	// The company (employee) id from the file's "Empno" column, e.g. "A-00149".
	CompanyID string `json:"companyId,omitempty" validate:"max=50"`
	CardNo    string `json:"cardNo" validate:"required,max=20"`
	Hex       string `json:"hex" validate:"required,max=20"`
}

// RFIDRow is a row of the uploaded file that wasn't used: where it was, what
// it held and why.
type RFIDRow struct {
	Row      int    `json:"row"`
	MemberNo string `json:"memberNo"`
	Name     string `json:"name,omitempty"`
	CardNo   string `json:"cardNo,omitempty"`
	Reason   string `json:"reason"`
}

// RFIDCheck is POST /admin/gift-checks/rfid/check: what the uploaded file
// holds, before anything is saved. Cards are saved on confirm.
type RFIDCheck struct {
	FileName string      `json:"fileName"`
	Rows     int         `json:"rows"`
	Cards    []RFIDEntry `json:"cards"`
	// Distinct badge numbers among Cards.
	Members int `json:"members"`
	// Rows left out: a card or badge number that repeats, or a card that
	// can't be read.
	Skipped []RFIDRow `json:"skipped"`
	// Rows with a name but no badge number.
	Blank int `json:"blank"`
	// Of Cards: how many belong to a badge number on no branch ledger, which
	// usually means a wrong badge number.
	Unknown int `json:"unknown"`
	// The list this upload would replace.
	CurrentCount int `json:"currentCount"`
}

// SaveRFIDRequest is the body of PUT /admin/gift-checks/rfid: the cards the
// check found, confirmed by the admin.
type SaveRFIDRequest struct {
	FileName string      `json:"fileName"`
	Cards    []RFIDEntry `json:"cards" validate:"required,min=1,max=50000,dive"`
}

// RFIDSummary is GET /admin/gift-checks/rfid: the current cards and the last
// upload (empty fields when nothing was uploaded).
type RFIDSummary struct {
	Count      int    `json:"count"`
	Members    int    `json:"members"`
	FileName   string `json:"fileName,omitempty"`
	UploadedAt string `json:"uploadedAt,omitempty"`
	UploadedBy string `json:"uploadedBy,omitempty"`
}
