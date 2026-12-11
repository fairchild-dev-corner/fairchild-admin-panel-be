package cc

const (
	// Auth
	SUCCESS_LOGOUT = "logged out successfully"
	// Audit log actions
	AUDIT_APPROVED_LOAN_APPLICATION       = "Approved loan application"
	AUDIT_REJECTED_LOAN_APPLICATION       = "Rejected loan application"
	AUDIT_EMAILED_LOAN_APPLICANT          = "Emailed loan applicant"
	AUDIT_TEXTED_LOAN_APPLICANT           = "Texted loan applicant"
	AUDIT_ADDED_LOAN_APPLICATION_NOTE     = "Added note to loan application"
	AUDIT_EDITED_LOAN_APPLICATION_NOTE    = "Edited note on loan application"
	AUDIT_DELETED_LOAN_APPLICATION_NOTE   = "Deleted note from loan application"
	AUDIT_APPROVED_MEMBERSHIP_APPLICATION = "Approved membership application"
	AUDIT_REJECTED_MEMBERSHIP_APPLICATION = "Rejected membership application"
	AUDIT_ADDED_MEMBERSHIP_APPLICATION    = "Added membership application"
	AUDIT_ADDED_MEMBER                    = "Added member"
	AUDIT_UPDATED_MEMBER                  = "Updated member"
	AUDIT_DELETED_MEMBER                  = "Deleted member"
	AUDIT_ADDED_PORTAL_ACCOUNT            = "Added portal account"
	AUDIT_UPDATED_PORTAL_CONTACT          = "Updated portal account contact"
	AUDIT_CHANGED_PORTAL_STATUS           = "Changed portal account status to "
	AUDIT_REMOVED_PORTAL_ACCOUNT          = "Removed portal account"
	AUDIT_APPROVED_ACCOUNT_CLAIM          = "Approved account claim"
	AUDIT_REJECTED_ACCOUNT_CLAIM          = "Rejected account claim"
	AUDIT_DELETED_ACCOUNT_CLAIM           = "Deleted account claim"
	AUDIT_UNLOCKED_MEMBER_ACCOUNT         = "Unlocked member account"
	AUDIT_STARTED_BLAST                   = "Started SMS/email blast"
	AUDIT_CANCELLED_BLAST                 = "Cancelled SMS/email blast"
	AUDIT_SENT_TEST_BLAST                 = "Sent test SMS/email blast"
	AUDIT_DELETED_BLAST                   = "Deleted SMS/email blast"
	AUDIT_DELETED_ALL_BLASTS              = "Deleted all finished SMS/email blasts"
	AUDIT_UPLOADED_MASTER_LIST            = "Uploaded voters' master list"
	AUDIT_UPLOADED_TOKEN_LIST             = "Uploaded election token list"
	AUDIT_TURNED_ELECTION_ON              = "Turned election on"
	AUDIT_TURNED_ELECTION_OFF             = "Turned election off"
	AUDIT_RESET_MASTER_LIST               = "Reset voters' master list (everyone non-voting)"
	AUDIT_SET_MEMBER_VOTING               = "Set member as voting"
	AUDIT_SET_MEMBER_NON_VOTING           = "Set member as non-voting"
	AUDIT_SET_MEMBER_INELIGIBLE           = "Set member as ineligible"
	AUDIT_MARKED_TOKENS_CLAIMED           = "Marked election tokens claimed"
	AUDIT_UNDID_TOKEN_CLAIM               = "Undid election token claim"
	AUDIT_RESET_TOKEN_CLAIMS              = "Reset election token claims"
	AUDIT_UPDATED_OWN_PROFILE             = "Updated own profile"
	AUDIT_CHANGED_OWN_PASSWORD            = "Changed own password"
	AUDIT_EMAILED_CONTACT_REPLY           = "Emailed reply to contact message"
	AUDIT_TEXTED_CONTACT_REPLY            = "Texted reply to contact message"
	AUDIT_ENABLED_MAINTENANCE_MODE        = "Enabled maintenance mode"
	AUDIT_SCHEDULED_MAINTENANCE_MODE      = "Scheduled maintenance mode"
	AUDIT_DISABLED_MAINTENANCE_MODE       = "Disabled maintenance mode"
	AUDIT_UPDATED_MAINTENANCE_MESSAGE     = "Updated maintenance message"
	AUDIT_ADDED_PANEL_USER                = "Added panel user"
	AUDIT_UPDATED_USER_CAPABILITIES       = "Updated user capabilities"
	AUDIT_CHANGED_PANEL_USER_ROLE         = "Changed panel user role"
	AUDIT_SUSPENDED_PANEL_USER            = "Suspended panel user"
	AUDIT_REACTIVATED_PANEL_USER          = "Reactivated panel user"
	AUDIT_CLAIMED_GIFT_CHECK              = "Claimed gift check"
	AUDIT_CLAIMED_GIFT_CHECK_BY_SCAN      = "Claimed gift check by QR scan"
	AUDIT_UNDID_GIFT_CHECK_CLAIM          = "Undid gift check claim"
	AUDIT_BLOCKED_GIFT_CHECK_CLAIM        = "Blocked gift check claim"
	AUDIT_RESET_GIFT_CHECK_CLAIMS         = "Reset gift check claims"
	AUDIT_VIEWED_GIFT_CHECK_QR            = "Viewed gift check QR code"
	AUDIT_TURNED_GIFT_CHECK_ON            = "Turned gift check period on"
	AUDIT_TURNED_GIFT_CHECK_OFF           = "Turned gift check period off"
	AUDIT_UPLOADED_GIFT_CHECK_LIST        = "Uploaded gift check list"
	AUDIT_CLEARED_GIFT_CHECK_LIST         = "Cleared gift check list"
	AUDIT_CLAIMED_GIFT_CHECK_BY_RFID      = "Claimed gift check by RFID scan"
	AUDIT_UPLOADED_RFID_CARDS             = "Uploaded RFID card list"
)

// GiftCheckAuditActions are the audit actions written from the Gift Checks
// page; Membership > Gift Check Controller lists only these. Add a new gift
// check action here too.
var GiftCheckAuditActions = []string{
	AUDIT_CLAIMED_GIFT_CHECK,
	AUDIT_CLAIMED_GIFT_CHECK_BY_SCAN,
	AUDIT_UNDID_GIFT_CHECK_CLAIM,
	AUDIT_BLOCKED_GIFT_CHECK_CLAIM,
	AUDIT_RESET_GIFT_CHECK_CLAIMS,
	AUDIT_VIEWED_GIFT_CHECK_QR,
	AUDIT_TURNED_GIFT_CHECK_ON,
	AUDIT_TURNED_GIFT_CHECK_OFF,
	AUDIT_UPLOADED_GIFT_CHECK_LIST,
	AUDIT_CLEARED_GIFT_CHECK_LIST,
	AUDIT_CLAIMED_GIFT_CHECK_BY_RFID,
	AUDIT_UPLOADED_RFID_CARDS,
}

// ElectionAuditActions are the audit actions written from the Election
// pages; Election > Audit Log lists only these. Add a new election action
// here too.
var ElectionAuditActions = []string{
	AUDIT_TURNED_ELECTION_ON,
	AUDIT_TURNED_ELECTION_OFF,
	AUDIT_UPLOADED_MASTER_LIST,
	AUDIT_UPLOADED_TOKEN_LIST,
	AUDIT_RESET_MASTER_LIST,
	AUDIT_SET_MEMBER_VOTING,
	AUDIT_SET_MEMBER_NON_VOTING,
	AUDIT_SET_MEMBER_INELIGIBLE,
	AUDIT_MARKED_TOKENS_CLAIMED,
	AUDIT_UNDID_TOKEN_CLAIM,
	AUDIT_RESET_TOKEN_CLAIMS,
}
