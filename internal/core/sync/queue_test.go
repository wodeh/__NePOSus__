package sync

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInMemoryQueue_Enqueue(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	ctx := t.Context()

	item := QueueItem{
		ID:         "item-1",
		TenantID:   "tenant-1",
		EntityType: "transaction",
		EntityID:   "tx-1",
		Operation:  OpCreate,
		Payload:    map[string]interface{}{"amount": 100.0},
	}

	err := queue.Enqueue(ctx, item)
	require.NoError(t, err)

	// Missing ID should fail
	invalidItem := QueueItem{TenantID: "t1", EntityType: "tx", EntityID: "1", Operation: OpCreate}
	err = queue.Enqueue(ctx, invalidItem)
	assert.Error(t, err)
}

func TestInMemoryQueue_Dequeue(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	ctx := t.Context()

	// Enqueue multiple items with different priorities
	items := []QueueItem{
		{ID: "item-1", TenantID: "t1", EntityType: "log", EntityID: "1", Operation: OpCreate, Status: StatusPending, Priority: 6},
		{ID: "item-2", TenantID: "t1", EntityType: "transaction", EntityID: "2", Operation: OpCreate, Status: StatusPending, Priority: 1},
		{ID: "item-3", TenantID: "t1", EntityType: "inventory_adjustment", EntityID: "3", Operation: OpUpdate, Status: StatusPending, Priority: 2},
	}
	for _, item := range items {
		err := queue.Enqueue(ctx, item)
		require.NoError(t, err)
	}

	// Dequeue - should get highest priority (lowest number) first
	result, err := queue.Dequeue(ctx, 10)
	require.NoError(t, err)
	require.Len(t, result, 3)
	assert.Equal(t, "item-2", result[0].ID) // Priority 1 (transaction)
	assert.Equal(t, "item-3", result[1].ID) // Priority 2 (inventory)
	assert.Equal(t, "item-1", result[2].ID) // Priority 6 (log)
}

func TestInMemoryQueue_MarkProcessing(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	ctx := t.Context()

	item := QueueItem{
		ID: "item-1", TenantID: "t1", EntityType: "tx", EntityID: "1",
		Operation: OpCreate, Status: StatusPending,
	}
	err := queue.Enqueue(ctx, item)
	require.NoError(t, err)

	err = queue.MarkProcessing(ctx, "item-1")
	require.NoError(t, err)

	retrieved, err := queue.GetByID(ctx, "item-1")
	require.NoError(t, err)
	assert.Equal(t, StatusProcessing, retrieved.Status)

	// Non-existent item
	err = queue.MarkProcessing(ctx, "non-existent")
	assert.Error(t, err)
}

func TestInMemoryQueue_MarkCompleted(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	ctx := t.Context()

	item := QueueItem{
		ID: "item-1", TenantID: "t1", EntityType: "tx", EntityID: "1",
		Operation: OpCreate, Status: StatusPending,
	}
	err := queue.Enqueue(ctx, item)
	require.NoError(t, err)

	err = queue.MarkCompleted(ctx, "item-1")
	require.NoError(t, err)

	retrieved, err := queue.GetByID(ctx, "item-1")
	require.NoError(t, err)
	assert.Equal(t, StatusCompleted, retrieved.Status)
	assert.NotNil(t, retrieved.ProcessedAt)
}

func TestInMemoryQueue_MarkFailed(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	ctx := t.Context()

	item := QueueItem{
		ID: "item-1", TenantID: "t1", EntityType: "tx", EntityID: "1",
		Operation: OpCreate, Status: StatusPending, MaxRetries: 5,
	}
	err := queue.Enqueue(ctx, item)
	require.NoError(t, err)

	// First failure
	err = queue.MarkFailed(ctx, "item-1", "connection timeout")
	require.NoError(t, err)

	retrieved, err := queue.GetByID(ctx, "item-1")
	require.NoError(t, err)
	assert.Equal(t, StatusFailed, retrieved.Status)
	assert.Equal(t, 1, retrieved.RetryCount)
	assert.Equal(t, "connection timeout", *retrieved.ErrorMessage)
	assert.NotNil(t, retrieved.NextRetryAt)

	// Should not be in dequeue until retry time passes
	pending, err := queue.Dequeue(ctx, 10)
	require.NoError(t, err)
	assert.Len(t, pending, 0) // Failed items not returned by Dequeue
}

func TestInMemoryQueue_MarkFailed_MaxRetries(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	ctx := t.Context()

	item := QueueItem{
		ID: "item-1", TenantID: "t1", EntityType: "tx", EntityID: "1",
		Operation: OpCreate, Status: StatusPending, MaxRetries: 3,
	}
	err := queue.Enqueue(ctx, item)
	require.NoError(t, err)

	// Fail 3 times (max retries)
	for i := 0; i < 3; i++ {
		err = queue.MarkFailed(ctx, "item-1", "error")
		require.NoError(t, err)
	}

	// Item should be dead lettered
	retrieved, err := queue.GetByID(ctx, "item-1")
	require.NoError(t, err)
	assert.Equal(t, StatusDeadLetter, retrieved.Status)
}

func TestInMemoryQueue_GetPendingCount(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	ctx := t.Context()

	count, err := queue.GetPendingCount(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(0), count)

	// Add pending items
	for i := 0; i < 5; i++ {
		item := QueueItem{
			ID: fmt.Sprintf("item-%d", i), TenantID: "t1", EntityType: "tx",
			EntityID: fmt.Sprintf("tx-%d", i), Operation: OpCreate, Status: StatusPending,
		}
		err := queue.Enqueue(ctx, item)
		require.NoError(t, err)
	}

	count, err = queue.GetPendingCount(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(5), count)

	// Mark one as completed
	err = queue.MarkCompleted(ctx, "item-0")
	require.NoError(t, err)

	count, err = queue.GetPendingCount(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(4), count)
}

func TestInMemoryQueue_GetFailedItems(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	ctx := t.Context()

	// No failed items
	failed, err := queue.GetFailedItems(ctx, 10)
	require.NoError(t, err)
	assert.Len(t, failed, 0)

	// Add a failed item
	item := QueueItem{
		ID: "item-1", TenantID: "t1", EntityType: "tx", EntityID: "1",
		Operation: OpCreate, Status: StatusFailed, RetryCount: 1, MaxRetries: 5,
	}
	err := queue.Enqueue(ctx, item)
	require.NoError(t, err)

	failed, err = queue.GetFailedItems(ctx, 10)
	require.NoError(t, err)
	assert.Len(t, failed, 1)
	assert.Equal(t, "item-1", failed[0].ID)
}

func TestInMemoryQueue_PurgeCompleted(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	ctx := t.Context()

	now := time.Now().UTC()

	// Add completed item with old processed time
	oldItem := QueueItem{
		ID: "item-old", TenantID: "t1", EntityType: "tx", EntityID: "1",
		Operation: OpCreate, Status: StatusCompleted, CreatedAt: now,
	}
	err := queue.Enqueue(ctx, oldItem)
	require.NoError(t, err)
	// Simulate old processed_at
	queue.items["item-old"] = QueueItem{
		ID: "item-old", TenantID: "t1", EntityType: "tx", EntityID: "1",
		Operation: OpCreate, Status: StatusCompleted,
		ProcessedAt: &[]time.Time{now.Add(-2 * time.Hour)}[0], CreatedAt: now,
	}

	// Add recent completed item
	recentItem := QueueItem{
		ID: "item-recent", TenantID: "t1", EntityType: "tx", EntityID: "2",
		Operation: OpCreate, Status: StatusCompleted, CreatedAt: now,
	}
	err = queue.Enqueue(ctx, recentItem)
	require.NoError(t, err)
	queue.items["item-recent"] = QueueItem{
		ID: "item-recent", TenantID: "t1", EntityType: "tx", EntityID: "2",
		Operation: OpCreate, Status: StatusCompleted,
		ProcessedAt: &[]time.Time{now}[0], CreatedAt: now,
	}

	// Purge items older than 1 hour
	purged, err := queue.PurgeCompleted(ctx, 1*time.Hour)
	require.NoError(t, err)
	assert.Equal(t, int64(1), purged)

	// Old item should be gone
	_, err = queue.GetByID(ctx, "item-old")
	assert.Error(t, err)

	// Recent item should still exist
	retrieved, err := queue.GetByID(ctx, "item-recent")
	require.NoError(t, err)
	assert.Equal(t, "item-recent", retrieved.ID)
}

func TestInMemoryQueue_GetByID(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	ctx := t.Context()

	_, err := queue.GetByID(ctx, "non-existent")
	assert.Error(t, err)

	item := QueueItem{
		ID: "item-1", TenantID: "t1", EntityType: "tx", EntityID: "1",
		Operation: OpCreate, Status: StatusPending,
	}
	err := queue.Enqueue(ctx, item)
	require.NoError(t, err)

	retrieved, err := queue.GetByID(ctx, "item-1")
	require.NoError(t, err)
	assert.Equal(t, "item-1", retrieved.ID)
	assert.Equal(t, "t1", retrieved.TenantID)
	assert.Equal(t, StatusPending, retrieved.Status)
}

func TestInMemoryQueue_PriorityOrdering(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	ctx := t.Context()

	// Add items in random order with different entity types
	entities := []struct {
		id       string
		entityType string
	}{
		{"i6", "log"},          // Priority 6
		{"i1", "transaction"},   // Priority 1
		{"i2", "inventory_adjustment"}, // Priority 2
		{"i3", "customer"},      // Priority 3
		{"i4", "employee_shift"}, // Priority 4
		{"i5", "product"},       // Priority 5
	}

	for _, e := range entities {
		item := QueueItem{
			ID: e.id, TenantID: "t1", EntityType: e.entityType,
			EntityID: e.id, Operation: OpCreate, Status: StatusPending,
		}
		err := queue.Enqueue(ctx, item)
		require.NoError(t, err)
	}

	dequeued, err := queue.Dequeue(ctx, 10)
	require.NoError(t, err)
	require.Len(t, dequeued, 6)

	// Verify priority order
	assert.Equal(t, "transaction", dequeued[0].EntityType)
	assert.Equal(t, "inventory_adjustment", dequeued[1].EntityType)
	assert.Equal(t, "customer", dequeued[2].EntityType)
	assert.Equal(t, "employee_shift", dequeued[3].EntityType)
	assert.Equal(t, "product", dequeued[4].EntityType)
	assert.Equal(t, "log", dequeued[5].EntityType)
}

// queue_test package tests for InMemoryQueue
