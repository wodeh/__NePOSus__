package audit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuditAction_Valid(t *testing.T) {
	tests := []struct {
		action AuditAction
		want   bool
	}{
		{ActionCreate, true},
		{ActionUpdate, true},
		{ActionDelete, true},
		{ActionVoid, true},
		{ActionRefund, true},
		{"invalid", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(string(tt.action), func(t *testing.T) {
			assert.Equal(t, tt.want, tt.action.Valid())
		})
	}
}

func TestAuditAction_String(t *testing.T) {
	assert.Equal(t, "create", ActionCreate.String())
	assert.Equal(t, "update", ActionUpdate.String())
	assert.Equal(t, "delete", ActionDelete.String())
}

func TestAuditLog_Fields(t *testing.T) {
	now := time.Now().UTC()
	log := AuditLog{
		ID:          "log-1",
		TenantID:    "tenant-1",
		TableName:   "transactions",
		RecordID:    "tx-1",
		Action:      ActionCreate,
		OldValues:   map[string]interface{}{"total": 0.0},
		NewValues:   map[string]interface{}{"total": 100.0},
		PerformedBy: "user-1",
		PerformedAt: now,
		IPAddress:   "192.168.1.1",
		SessionID:   "session-1",
	}

	assert.Equal(t, "log-1", log.ID)
	assert.Equal(t, "tenant-1", log.TenantID)
	assert.Equal(t, "transactions", log.TableName)
	assert.Equal(t, "tx-1", log.RecordID)
	assert.Equal(t, ActionCreate, log.Action)
	assert.Equal(t, "user-1", log.PerformedBy)
	assert.Equal(t, "192.168.1.1", log.IPAddress)
}

func TestLedgerEntry_Fields(t *testing.T) {
	now := time.Now().UTC()
	entry := LedgerEntry{
		ID:           "entry-1",
		TenantID:     "tenant-1",
		EntryType:    "transaction",
		EntryHash:    "abc123",
		PreviousHash: "genesis",
		Data:         map[string]interface{}{"amount": 50.0},
		SignedAt:     now,
		Signature:    "sig123",
	}

	assert.Equal(t, "entry-1", entry.ID)
	assert.Equal(t, "tenant-1", entry.TenantID)
	assert.Equal(t, "transaction", entry.EntryType)
	assert.Equal(t, "abc123", entry.EntryHash)
	assert.Equal(t, "genesis", entry.PreviousHash)
	assert.Equal(t, "sig123", entry.Signature)
	assert.NotNil(t, entry.Data)
}

func TestTransactionSnapshot_Fields(t *testing.T) {
	now := time.Now().UTC()
	snapshot := TransactionSnapshot{
		TransactionID: "tx-1",
		TenantID:      "tenant-1",
		Before:        map[string]interface{}{"status": "open"},
		After:         map[string]interface{}{"status": "completed"},
		ItemsAdded:    []map[string]interface{}{{"sku": "ITEM-1", "qty": 2}},
		ItemsRemoved:  []map[string]interface{}{},
		Payments:      []map[string]interface{}{{"method": "cash", "amount": 100.0}},
		PerformedBy:   "user-1",
		PerformedAt:   now,
		Action:        ActionUpdate,
	}

	assert.Equal(t, "tx-1", snapshot.TransactionID)
	assert.Equal(t, "tenant-1", snapshot.TenantID)
	assert.Equal(t, ActionUpdate, snapshot.Action)
	assert.Equal(t, "user-1", snapshot.PerformedBy)
	assert.Len(t, snapshot.ItemsAdded, 1)
	assert.Len(t, snapshot.Payments, 1)
}

func TestTransactionSnapshot_CreateValidation(t *testing.T) {
	builder := NewSnapshotBuilder()
	ctx := t.Context()
	now := time.Now().UTC()

	// Valid snapshot
	snapshot, err := builder.CreateSnapshot(
		ctx,
		"tx-1",
		"tenant-1",
		map[string]interface{}{"status": "open"},
		map[string]interface{}{"status": "completed"},
		nil,
		nil,
		nil,
		"user-1",
		ActionUpdate,
	)
	require.NoError(t, err)
	assert.Equal(t, "tx-1", snapshot.TransactionID)
	assert.Equal(t, "tenant-1", snapshot.TenantID)
	assert.Equal(t, ActionUpdate, snapshot.Action)
	assert.WithinDuration(t, now, snapshot.PerformedAt, 2*time.Second)

	// Missing transaction ID
	_, err = builder.CreateSnapshot(ctx, "", "tenant-1", nil, nil, nil, nil, nil, "user-1", ActionCreate)
	assert.Error(t, err)

	// Missing tenant ID
	_, err = builder.CreateSnapshot(ctx, "tx-1", "", nil, nil, nil, nil, nil, "user-1", ActionCreate)
	assert.Error(t, err)

	// Invalid action
	_, err = builder.CreateSnapshot(ctx, "tx-1", "tenant-1", nil, nil, nil, nil, nil, "user-1", "invalid")
	assert.Error(t, err)
}

func TestCreateChangeSnapshot(t *testing.T) {
	builder := NewSnapshotBuilder()
	ctx := t.Context()

	log, err := builder.CreateChangeSnapshot(
		ctx,
		"record-1",
		"tenant-1",
		"products",
		map[string]interface{}{"price": 10.0},
		map[string]interface{}{"price": 15.0},
		"user-1",
		ActionUpdate,
	)
	require.NoError(t, err)
	assert.Equal(t, "record-1", log.RecordID)
	assert.Equal(t, "tenant-1", log.TenantID)
	assert.Equal(t, "products", log.TableName)
	assert.Equal(t, ActionUpdate, log.Action)
	assert.Equal(t, "user-1", log.PerformedBy)
	assert.Equal(t, float64(10.0), log.OldValues["price"])
	assert.Equal(t, float64(15.0), log.NewValues["price"])

	// Missing record ID
	_, err = builder.CreateChangeSnapshot(ctx, "", "tenant-1", "products", nil, nil, "user-1", ActionCreate)
	assert.Error(t, err)

	// Missing table name
	_, err = builder.CreateChangeSnapshot(ctx, "record-1", "tenant-1", "", nil, nil, "user-1", ActionCreate)
	assert.Error(t, err)

	// Missing tenant ID
	_, err = builder.CreateChangeSnapshot(ctx, "record-1", "", "products", nil, nil, "user-1", ActionCreate)
	assert.Error(t, err)

	// Invalid action
	_, err = builder.CreateChangeSnapshot(ctx, "record-1", "tenant-1", "products", nil, nil, "user-1", "invalid")
	assert.Error(t, err)
}
