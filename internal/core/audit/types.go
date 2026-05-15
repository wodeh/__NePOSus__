// Package audit provides immutable audit logging and SHA-256 chained ledger functionality.
package audit

import (
	"time"
)

// AuditAction represents the type of operation being audited.
type AuditAction string

const (
	ActionCreate AuditAction = "create"
	ActionUpdate AuditAction = "update"
	ActionDelete AuditAction = "delete"
	ActionVoid   AuditAction = "void"
	ActionRefund AuditAction = "refund"
)

// AuditLog represents a single audit log entry capturing a change to a database record.
type AuditLog struct {
	ID          string
	TenantID    string
	TableName   string
	RecordID    string
	Action      AuditAction
	OldValues   map[string]interface{}
	NewValues   map[string]interface{}
	PerformedBy string
	PerformedAt time.Time
	IPAddress   string
	SessionID   string
}

// LedgerEntry represents a single entry in the immutable SHA-256 chained ledger.
type LedgerEntry struct {
	ID           string
	TenantID     string
	EntryType    string
	EntryHash    string // SHA-256 hex-encoded hash
	PreviousHash string // SHA-256 hex-encoded hash of the previous entry
	Data         map[string]interface{}
	SignedAt     time.Time
	Signature    string
}

// TransactionSnapshot captures the full state of a transaction before and after changes.
type TransactionSnapshot struct {
	TransactionID string
	TenantID      string
	Before        map[string]interface{}
	After         map[string]interface{}
	ItemsAdded    []map[string]interface{}
	ItemsRemoved  []map[string]interface{}
	Payments      []map[string]interface{}
	PerformedBy   string
	PerformedAt   time.Time
	Action        AuditAction
}

// Valid returns true if the AuditAction is a recognized action.
func (a AuditAction) Valid() bool {
	switch a {
	case ActionCreate, ActionUpdate, ActionDelete, ActionVoid, ActionRefund:
		return true
	default:
		return false
	}
}

// String returns the string representation of the AuditAction.
func (a AuditAction) String() string {
	return string(a)
}
