package audit

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newTestLogger() *zap.Logger {
	logger, _ := zap.NewDevelopment()
	return logger
}

func TestAuditService_LogChange(t *testing.T) {
	logger := newTestLogger()
	svc := NewAuditService(logger)
	ctx := t.Context()

	log := AuditLog{
		ID:          "log-1",
		TenantID:    "tenant-1",
		TableName:   "transactions",
		RecordID:    "tx-1",
		Action:      ActionCreate,
		OldValues:   map[string]interface{}{},
		NewValues:   map[string]interface{}{"total": 100.0},
		PerformedBy: "user-1",
		IPAddress:   "192.168.1.1",
		SessionID:   "session-1",
	}

	err := svc.LogChange(ctx, log)
	require.NoError(t, err)

	// Verify log was stored
	logs, err := svc.GetAuditLogs(ctx, "tenant-1", 10)
	require.NoError(t, err)
	assert.Len(t, logs, 1)
	assert.Equal(t, "tx-1", logs[0].RecordID)
	assert.Equal(t, "user-1", logs[0].PerformedBy)

	// Test validation errors
	invalidLog := AuditLog{TableName: "test", RecordID: "r1", Action: ActionCreate}
	err = svc.LogChange(ctx, invalidLog)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "tenant ID")
}

func TestAuditService_LogTransaction(t *testing.T) {
	logger := newTestLogger()
	svc := NewAuditService(logger)
	ctx := t.Context()

	tx := TransactionSnapshot{
		TransactionID: "tx-1",
		TenantID:      "tenant-1",
		Before:        map[string]interface{}{"status": "open"},
		After:         map[string]interface{}{"status": "completed"},
		ItemsAdded:    []map[string]interface{}{{"sku": "ITEM-1"}},
		Payments:      []map[string]interface{}{{"method": "cash"}},
		PerformedBy:   "user-1",
		Action:        ActionUpdate,
	}

	err := svc.LogTransaction(ctx, tx)
	require.NoError(t, err)

	// Verify
	logs, err := svc.GetAuditLogs(ctx, "tenant-1", 10)
	require.NoError(t, err)
	assert.Len(t, logs, 1)
	assert.Equal(t, "transactions", logs[0].TableName)

	// Validation errors
	invalidTx := TransactionSnapshot{TenantID: "t1", Action: ActionCreate}
	err = svc.LogTransaction(ctx, invalidTx)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "transaction ID")
}

func TestAuditService_GetAuditTrail(t *testing.T) {
	logger := newTestLogger()
	svc := NewAuditService(logger)
	ctx := t.Context()

	// Add multiple logs for the same record
	for i := 0; i < 3; i++ {
		action := ActionUpdate
		if i == 0 {
			action = ActionCreate
		}
		log := AuditLog{
			ID:        fmt.Sprintf("log-%d", i),
			TenantID:  "tenant-1",
			TableName: "products",
			RecordID:  "product-1",
			Action:    action,
			NewValues: map[string]interface{}{"price": float64(10 * (i + 1))},
			PerformedBy: "user-1",
			PerformedAt: time.Now().UTC().Add(time.Duration(i) * time.Second),
		}
		err := svc.LogChange(ctx, log)
		require.NoError(t, err)
	}

	// Get audit trail
	trail, err := svc.GetAuditTrail(ctx, "products", "product-1")
	require.NoError(t, err)
	assert.Len(t, trail, 3)
	assert.Equal(t, ActionCreate, trail[0].Action)
	assert.Equal(t, ActionUpdate, trail[1].Action)
	assert.Equal(t, ActionUpdate, trail[2].Action)

	// No matching records
	trail, err = svc.GetAuditTrail(ctx, "nonexistent", "x")
	require.NoError(t, err)
	assert.Len(t, trail, 0)

	// Validation errors
	_, err = svc.GetAuditTrail(ctx, "", "id")
	assert.Error(t, err)
	_, err = svc.GetAuditTrail(ctx, "table", "")
	assert.Error(t, err)
}

func TestAuditService_Ledger(t *testing.T) {
	logger := newTestLogger()
	svc := NewAuditService(logger)
	ctx := t.Context()

	// Append first entry
	entry1, err := svc.AppendLedger(ctx, "tenant-1", "transaction", map[string]interface{}{
		"tx_id":  "tx-1",
		"amount": 100.0,
	})
	require.NoError(t, err)
	assert.Equal(t, "genesis", entry1.PreviousHash)
	assert.NotEmpty(t, entry1.EntryHash)
	assert.NotEmpty(t, entry1.Signature)

	// Append second entry
	entry2, err := svc.AppendLedger(ctx, "tenant-1", "transaction", map[string]interface{}{
		"tx_id":  "tx-2",
		"amount": 200.0,
	})
	require.NoError(t, err)
	assert.Equal(t, entry1.EntryHash, entry2.PreviousHash)

	// Verify ledger
	valid, count, err := svc.VerifyLedger(ctx, "tenant-1")
	require.NoError(t, err)
	assert.True(t, valid)
	assert.Equal(t, int64(2), count)

	// Get entries
	entries, err := svc.GetLedgerEntries(ctx, "tenant-1", 10)
	require.NoError(t, err)
	assert.Len(t, entries, 2)
}

func TestAuditService_VerifyLedger_Empty(t *testing.T) {
	logger := newTestLogger()
	svc := NewAuditService(logger)
	ctx := t.Context()

	valid, count, err := svc.VerifyLedger(ctx, "tenant-empty")
	require.NoError(t, err)
	assert.True(t, valid)
	assert.Equal(t, int64(0), count)
}

func TestAuditService_VerifyLedger_MultipleTenants(t *testing.T) {
	logger := newTestLogger()
	svc := NewAuditService(logger)
	ctx := t.Context()

	// Add entries for tenant-1
	_, err := svc.AppendLedger(ctx, "tenant-1", "tx", map[string]interface{}{"amount": 100.0})
	require.NoError(t, err)
	_, err = svc.AppendLedger(ctx, "tenant-1", "tx", map[string]interface{}{"amount": 200.0})
	require.NoError(t, err)

	// Add entries for tenant-2
	_, err = svc.AppendLedger(ctx, "tenant-2", "tx", map[string]interface{}{"amount": 50.0})
	require.NoError(t, err)

	// Verify tenant-1
	valid, count, err := svc.VerifyLedger(ctx, "tenant-1")
	require.NoError(t, err)
	assert.True(t, valid)
	assert.Equal(t, int64(2), count)

	// Verify tenant-2
	valid, count, err = svc.VerifyLedger(ctx, "tenant-2")
	require.NoError(t, err)
	assert.True(t, valid)
	assert.Equal(t, int64(1), count)

	// Get entries for tenant-1
	entries, err := svc.GetLedgerEntries(ctx, "tenant-1", 10)
	require.NoError(t, err)
	assert.Len(t, entries, 2)

	// Get entries for tenant-2
	entries, err = svc.GetLedgerEntries(ctx, "tenant-2", 10)
	require.NoError(t, err)
	assert.Len(t, entries, 1)

	// Get entries for non-existent tenant
	entries, err = svc.GetLedgerEntries(ctx, "tenant-3", 10)
	require.NoError(t, err)
	assert.Len(t, entries, 0)
}

func TestAuditService_GetLedgerEntries_Limit(t *testing.T) {
	logger := newTestLogger()
	svc := NewAuditService(logger)
	ctx := t.Context()

	// Add 5 entries
	for i := 0; i < 5; i++ {
		_, err := svc.AppendLedger(ctx, "tenant-1", "tx", map[string]interface{}{"seq": i})
		require.NoError(t, err)
		time.Sleep(2 * time.Millisecond)
	}

	// Get with limit of 3
	entries, err := svc.GetLedgerEntries(ctx, "tenant-1", 3)
	require.NoError(t, err)
	assert.Len(t, entries, 3)

	// Entries should be returned most-recent first
	assert.Equal(t, float64(4), entries[0].Data["seq"])
	assert.Equal(t, float64(3), entries[1].Data["seq"])
	assert.Equal(t, float64(2), entries[2].Data["seq"])
}

func TestAuditService_GetTenantLedgerHash(t *testing.T) {
	logger := newTestLogger()
	svc := NewAuditService(logger)
	ctx := t.Context()

	// No entries yet
	hash := svc.GetTenantLedgerHash("tenant-1")
	assert.Empty(t, hash)

	// Add entry
	entry, err := svc.AppendLedger(ctx, "tenant-1", "tx", map[string]interface{}{"amount": 100.0})
	require.NoError(t, err)

	hash = svc.GetTenantLedgerHash("tenant-1")
	assert.Equal(t, entry.EntryHash, hash)
}

func TestAuditService_ValidateAuditLog(t *testing.T) {
	logger := newTestLogger()
	svc := NewAuditService(logger)
	ctx := t.Context()

	// Missing table name
	log := AuditLog{RecordID: "r1", Action: ActionCreate, TenantID: "t1"}
	err := svc.LogChange(ctx, log)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "table name")

	// Missing record ID
	log = AuditLog{TableName: "test", Action: ActionCreate, TenantID: "t1"}
	err = svc.LogChange(ctx, log)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "record ID")

	// Invalid action
	log = AuditLog{TableName: "test", RecordID: "r1", Action: "invalid", TenantID: "t1"}
	err = svc.LogChange(ctx, log)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "action")

	// Missing tenant
	log = AuditLog{TableName: "test", RecordID: "r1", Action: ActionCreate}
	err = svc.LogChange(ctx, log)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "tenant ID")
}

func TestAuditService_SignEntry(t *testing.T) {
	logger := newTestLogger()
	svc := NewAuditService(logger)
	ctx := t.Context()

	entry, err := svc.AppendLedger(ctx, "tenant-1", "tx", map[string]interface{}{"test": "data"})
	require.NoError(t, err)
	assert.NotEmpty(t, entry.Signature)
	assert.Len(t, entry.Signature, 64) // SHA-256 hex

	// Signatures should be deterministic for same inputs
	hash := entry.EntryHash
	sig1 := signEntryHelper(hash, "tenant-1", entry.SignedAt)
	sig2 := signEntryHelper(hash, "tenant-1", entry.SignedAt)
	assert.Equal(t, sig1, sig2)

	// Different tenant should produce different signature
	sig3 := signEntryHelper(hash, "tenant-2", entry.SignedAt)
	assert.NotEqual(t, sig1, sig3)
}

func signEntryHelper(hash, tenantID string, signedAt time.Time) string {
	svc := NewAuditService(zap.NewNop())
	return svc.signEntry(hash, tenantID, signedAt)
}

func TestAuditService_ConcurrentAccess(t *testing.T) {
	logger := newTestLogger()
	svc := NewAuditService(logger)
	ctx := t.Context()

	done := make(chan struct{})

	// Start multiple goroutines appending to ledger
	for i := 0; i < 10; i++ {
		go func(n int) {
			defer func() {
				done <- struct{}{}
			}()
			for j := 0; j < 10; j++ {
				tn := n
				_, err := svc.AppendLedger(ctx, fmt.Sprintf("tenant-%d", tn), "tx",
					map[string]interface{}{"seq": j})
				if err != nil {
					t.Logf("append error: %v", err)
				}
			}
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < 10; i++ {
		<-done
	}

	// Verify all entries are present
	for i := 0; i < 10; i++ {
		valid, count, err := svc.VerifyLedger(ctx, fmt.Sprintf("tenant-%d", i))
		require.NoError(t, err)
		assert.True(t, valid, "tenant-%d ledger should be valid", i)
		assert.Equal(t, int64(10), count, "tenant-%d should have 10 entries", i)
	}
}

// ConcurrentAppend is a helper for concurrent tests
type ConcurrentAppend struct{}
