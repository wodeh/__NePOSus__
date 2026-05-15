package sync

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestOperationType_Valid(t *testing.T) {
	assert.True(t, OpCreate.Valid())
	assert.True(t, OpUpdate.Valid())
	assert.True(t, OpDelete.Valid())
	assert.False(t, OperationType("invalid").Valid())
	assert.False(t, OperationType("").Valid())
}

func TestOperationType_String(t *testing.T) {
	assert.Equal(t, "create", OpCreate.String())
	assert.Equal(t, "update", OpUpdate.String())
	assert.Equal(t, "delete", OpDelete.String())
}

func TestQueueStatus_Valid(t *testing.T) {
	assert.True(t, StatusPending.Valid())
	assert.True(t, StatusProcessing.Valid())
	assert.True(t, StatusFailed.Valid())
	assert.True(t, StatusCompleted.Valid())
	assert.True(t, StatusDeadLetter.Valid())
	assert.False(t, QueueStatus("invalid").Valid())
	assert.False(t, QueueStatus("").Valid())
}

func TestQueueStatus_String(t *testing.T) {
	assert.Equal(t, "pending", StatusPending.String())
	assert.Equal(t, "completed", StatusCompleted.String())
}

func TestConflictStrategy_Valid(t *testing.T) {
	assert.True(t, StrategyLastWriteWins.Valid())
	assert.True(t, StrategyServerWins.Valid())
	assert.True(t, StrategyClientWins.Valid())
	assert.True(t, StrategyMerge.Valid())
	assert.False(t, ConflictStrategy("invalid").Valid())
	assert.False(t, ConflictStrategy("").Valid())
}

func TestConflictStrategy_String(t *testing.T) {
	assert.Equal(t, "last_write_wins", StrategyLastWriteWins.String())
	assert.Equal(t, "server_wins", StrategyServerWins.String())
	assert.Equal(t, "merge", StrategyMerge.String())
}

func TestEntityTypePriority(t *testing.T) {
	assert.Equal(t, 1, EntityTypePriority("transaction"))
	assert.Equal(t, 2, EntityTypePriority("inventory_adjustment"))
	assert.Equal(t, 3, EntityTypePriority("customer"))
	assert.Equal(t, 4, EntityTypePriority("employee_shift"))
	assert.Equal(t, 5, EntityTypePriority("product"))
	assert.Equal(t, 6, EntityTypePriority("log"))
	assert.Equal(t, 10, EntityTypePriority("unknown"))
}

func TestQueueItem_Fields(t *testing.T) {
	now := time.Now().UTC()
	nextRetry := now.Add(5 * time.Second)
	item := QueueItem{
		ID:             "item-1",
		TenantID:       "tenant-1",
		EntityType:     "transaction",
		EntityID:       "tx-1",
		Operation:      OpCreate,
		Payload:        map[string]interface{}{"amount": 100.0},
		Status:         StatusPending,
		RetryCount:     0,
		MaxRetries:     5,
		NextRetryAt:    &nextRetry,
		CreatedAt:      now,
		IdempotencyKey: "idem-1",
		Priority:       1,
	}

	assert.Equal(t, "item-1", item.ID)
	assert.Equal(t, "tenant-1", item.TenantID)
	assert.Equal(t, "transaction", item.EntityType)
	assert.Equal(t, "tx-1", item.EntityID)
	assert.Equal(t, OpCreate, item.Operation)
	assert.Equal(t, StatusPending, item.Status)
	assert.Equal(t, 1, item.Priority)
	assert.Equal(t, "idem-1", item.IdempotencyKey)
	assert.Equal(t, float64(100.0), item.Payload["amount"])
}

func TestConflictResolution_Fields(t *testing.T) {
	resolution := ConflictResolution{
		Strategy: StrategyLastWriteWins,
		Winner:   "server",
		Merged:   map[string]interface{}{"name": "Merged Product"},
		Fields: []ConflictField{
			{
				Field:       "price",
				LocalValue:  10.0,
				ServerValue: 12.0,
				Resolution:  "server",
			},
		},
	}

	assert.Equal(t, StrategyLastWriteWins, resolution.Strategy)
	assert.Equal(t, "server", resolution.Winner)
	assert.Equal(t, "Merged Product", resolution.Merged["name"])
	assert.Len(t, resolution.Fields, 1)
	assert.Equal(t, "price", resolution.Fields[0].Field)
	assert.Equal(t, 10.0, resolution.Fields[0].LocalValue)
	assert.Equal(t, 12.0, resolution.Fields[0].ServerValue)
}

func TestSyncResult_Fields(t *testing.T) {
	result := SyncResult{
		Pushed:    10,
		Pulled:    5,
		Conflicts: 2,
		Resolved:  2,
		Failed:    1,
		Timestamp: time.Now().UTC(),
		Errors:    []string{"error1"},
	}

	assert.Equal(t, int64(10), result.Pushed)
	assert.Equal(t, int64(5), result.Pulled)
	assert.Equal(t, int64(2), result.Conflicts)
	assert.Equal(t, int64(2), result.Resolved)
	assert.Equal(t, int64(1), result.Failed)
	assert.Len(t, result.Errors, 1)
}

func TestServerChange_Fields(t *testing.T) {
	change := ServerChange{
		ID:         "change-1",
		EntityType: "transaction",
		EntityID:   "tx-1",
		Operation:  OpCreate,
		Data:       map[string]interface{}{"amount": 100.0},
		ModifiedAt: time.Now().UTC(),
		ModifiedBy: "user-1",
		Version:    1,
	}

	assert.Equal(t, "change-1", change.ID)
	assert.Equal(t, "transaction", change.EntityType)
	assert.Equal(t, "tx-1", change.EntityID)
	assert.Equal(t, OpCreate, change.Operation)
	assert.Equal(t, "user-1", change.ModifiedBy)
	assert.Equal(t, int64(1), change.Version)
}

func TestDefaultStrategyForEntity(t *testing.T) {
	assert.Equal(t, StrategyServerWins, DefaultStrategyForEntity("transaction"))
	assert.Equal(t, StrategyServerWins, DefaultStrategyForEntity("payment"))
	assert.Equal(t, StrategyServerWins, DefaultStrategyForEntity("refund"))
	assert.Equal(t, StrategyMerge, DefaultStrategyForEntity("inventory_adjustment"))
	assert.Equal(t, StrategyMerge, DefaultStrategyForEntity("customer"))
	assert.Equal(t, StrategyLastWriteWins, DefaultStrategyForEntity("product"))
	assert.Equal(t, StrategyLastWriteWins, DefaultStrategyForEntity("unknown"))
}
