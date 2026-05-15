// Package audit provides immutable audit logging and SHA-256 chained ledger functionality.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// SnapshotBuilder creates transaction snapshots for audit trail purposes.
type SnapshotBuilder struct {
	hasher *LedgerHasher
}

// NewSnapshotBuilder creates a new SnapshotBuilder instance.
func NewSnapshotBuilder() *SnapshotBuilder {
	return &SnapshotBuilder{
		hasher: NewLedgerHasher(),
	}
}

// CreateSnapshot builds a TransactionSnapshot from before/after states and operation details.
func (sb *SnapshotBuilder) CreateSnapshot(
	ctx context.Context,
	transactionID string,
	tenantID string,
	before map[string]interface{},
	after map[string]interface{},
	itemsAdded []map[string]interface{},
	itemsRemoved []map[string]interface{},
	payments []map[string]interface{},
	performedBy string,
	action AuditAction,
) (*TransactionSnapshot, error) {
	if transactionID == "" {
		return nil, fmt.Errorf("transaction ID is required")
	}
	if tenantID == "" {
		return nil, fmt.Errorf("tenant ID is required")
	}
	if !action.Valid() {
		return nil, fmt.Errorf("invalid audit action: %s", action)
	}

	snapshot := &TransactionSnapshot{
		TransactionID: transactionID,
		TenantID:      tenantID,
		Before:        deepCopyMap(before),
		After:         deepCopyMap(after),
		ItemsAdded:    deepCopySlice(itemsAdded),
		ItemsRemoved:  deepCopySlice(itemsRemoved),
		Payments:      deepCopySlice(payments),
		PerformedBy:   performedBy,
		PerformedAt:   time.Now().UTC(),
		Action:        action,
	}

	return snapshot, nil
}

// CreateChangeSnapshot builds a snapshot for a single record change (create/update/delete).
func (sb *SnapshotBuilder) CreateChangeSnapshot(
	ctx context.Context,
	recordID string,
	tenantID string,
	tableName string,
	oldValues map[string]interface{},
	newValues map[string]interface{},
	performedBy string,
	action AuditAction,
) (*AuditLog, error) {
	if recordID == "" {
		return nil, fmt.Errorf("record ID is required")
	}
	if tenantID == "" {
		return nil, fmt.Errorf("tenant ID is required")
	}
	if tableName == "" {
		return nil, fmt.Errorf("table name is required")
	}
	if !action.Valid() {
		return nil, fmt.Errorf("invalid audit action: %s", action)
	}

	return &AuditLog{
		ID:          generateEntryID(),
		TenantID:    tenantID,
		TableName:   tableName,
		RecordID:    recordID,
		Action:      action,
		OldValues:   deepCopyMap(oldValues),
		NewValues:   deepCopyMap(newValues),
		PerformedBy: performedBy,
		PerformedAt: time.Now().UTC(),
	}, nil
}

// ComputeSnapshotHash computes a SHA-256 hash of a transaction snapshot for integrity verification.
func (sb *SnapshotBuilder) ComputeSnapshotHash(snapshot *TransactionSnapshot) (string, error) {
	if snapshot == nil {
		return "", fmt.Errorf("snapshot is nil")
	}

	data := map[string]interface{}{
		"transaction_id": snapshot.TransactionID,
		"tenant_id":      snapshot.TenantID,
		"action":         string(snapshot.Action),
		"performed_by":   snapshot.PerformedBy,
		"performed_at":   snapshot.PerformedAt.UTC().Format(time.RFC3339Nano),
	}

	if len(snapshot.Before) > 0 {
		beforeJSON, err := json.Marshal(snapshot.Before)
		if err != nil {
			return "", fmt.Errorf("failed to marshal before state: %w", err)
		}
		data["before"] = string(beforeJSON)
	}

	if len(snapshot.After) > 0 {
		afterJSON, err := json.Marshal(snapshot.After)
		if err != nil {
			return "", fmt.Errorf("failed to marshal after state: %w", err)
		}
		data["after"] = string(afterJSON)
	}

	return sb.hasher.ComputeEntryHash("", data, snapshot.PerformedAt), nil
}

// ComputeAuditLogHash computes a SHA-256 hash of an audit log entry for integrity verification.
func (sb *SnapshotBuilder) ComputeAuditLogHash(log *AuditLog) (string, error) {
	if log == nil {
		return "", fmt.Errorf("audit log is nil")
	}

	data := map[string]interface{}{
		"record_id":    log.RecordID,
		"table_name":   log.TableName,
		"action":       string(log.Action),
		"performed_by": log.PerformedBy,
		"tenant_id":    log.TenantID,
		"performed_at": log.PerformedAt.UTC().Format(time.RFC3339Nano),
	}

	if len(log.OldValues) > 0 {
		oldJSON, err := json.Marshal(log.OldValues)
		if err != nil {
			return "", fmt.Errorf("failed to marshal old values: %w", err)
		}
		data["old_values"] = string(oldJSON)
	}

	if len(log.NewValues) > 0 {
		newJSON, err := json.Marshal(log.NewValues)
		if err != nil {
			return "", fmt.Errorf("failed to marshal new values: %w", err)
		}
		data["new_values"] = string(newJSON)
	}

	return sb.hasher.ComputeEntryHash("", data, log.PerformedAt), nil
}

// deepCopyMap creates a deep copy of a map[string]interface{}.
func deepCopyMap(m map[string]interface{}) map[string]interface{} {
	if m == nil {
		return nil
	}
	result := make(map[string]interface{}, len(m))
	for k, v := range m {
		result[k] = deepCopyValue(v)
	}
	return result
}

// deepCopySlice creates a deep copy of a slice of maps.
func deepCopySlice(s []map[string]interface{}) []map[string]interface{} {
	if s == nil {
		return nil
	}
	result := make([]map[string]interface{}, len(s))
	for i, m := range s {
		result[i] = deepCopyMap(m)
	}
	return result
}

// deepCopyValue performs a deep copy of an interface{} value.
func deepCopyValue(v interface{}) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		return deepCopyMap(val)
	case []interface{}:
		result := make([]interface{}, len(val))
		for i, item := range val {
			result[i] = deepCopyValue(item)
		}
		return result
	default:
		return val
	}
}
