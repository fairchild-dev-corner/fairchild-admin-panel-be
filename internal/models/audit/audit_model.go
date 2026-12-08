package models

import "time"

// Actor is the authenticated panel user performing a mutation, built from
// RequirePanelAuth's context (middlewares.ActorFromContext) - never from the
// request body.
type Actor struct {
	UserPanelID int64
	Name        string
	IP          string
}

// Log builds the audit row for an action this actor performed on target.
func (a Actor) Log(action, target string) *AuditLog {
	return &AuditLog{
		UserPanelID: a.UserPanelID,
		ActorName:   a.Name,
		Action:      action,
		Target:      target,
		IPAddress:   a.IP,
	}
}

// AuditLog is one admin_audit_logs row to be written.
type AuditLog struct {
	UserPanelID int64
	ActorName   string
	Action      string
	Target      string
	IPAddress   string
}

// AuditLogEntry matches AuditLogEntry in the admin panel (src/models/admin.ts).
// IPAddress is only filled on the Election audit log.
type AuditLogEntry struct {
	ID        string    `json:"id"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	IPAddress string    `json:"ipAddress,omitempty"`
	At        time.Time `json:"at"`
}

// AuditLogQuery pages audit entries limited to Actions, optionally to one
// Action, and matching Search in the actor or target.
type AuditLogQuery struct {
	Actions  []string
	Action   string
	Search   string
	Page     int
	PageSize int
}

// ElectionAuditPage is GET /admin/election/audit-log, matching
// ElectionAuditPage in the panel. Actions are the filter's choices.
type ElectionAuditPage struct {
	Items    []AuditLogEntry `json:"items"`
	Total    int             `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"pageSize"`
	Actions  []string        `json:"actions"`
}

// GiftCheckAuditPage is GET /admin/gift-checks/audit-log, matching
// GiftCheckAuditPage in the panel. Actions are the filter's choices.
type GiftCheckAuditPage = ElectionAuditPage
