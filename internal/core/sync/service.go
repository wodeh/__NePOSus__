package sync

import (
	"context"
	"time"
)

// Priority represents sync item priority.
type Priority int

const (
	PriorityTransactions Priority = 1
	PriorityInventory    Priority = 2
	PriorityLogs         Priority = 3
)

// SyncItem represents a single item in the sync queue.
type SyncItem struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	DeviceID    string    `json:"device_id"`
	Action      string    `json:"action"`
	EntityType  string    `json:"entity_type"`
	EntityID    string    `json:"entity_id"`
	Payload     string    `json:"payload"`
	Priority    Priority  `json:"priority"`
	Status      string    `json:"status"`
	RetryCount  int       `json:"retry_count"`
	ErrorMsg    string    `json:"error_msg,omitempty"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	SyncedAt    *time.Time `json:"synced_at,omitempty"`
}

// QueueStats contains sync queue statistics.
type QueueStats struct {
	Total       int64     `json:"total"`
	Pending     int64     `json:"pending"`
	Processing  int64     `json:"processing"`
	Completed   int64     `json:"completed"`
	Failed      int64     `json:"failed"`
	Retrying    int64     `json:"retrying"`
	LastSyncAt  *time.Time `json:"last_sync_at,omitempty"`
}

// QueueService handles sync queue operations.
type QueueService interface {
	Enqueue(ctx context.Context, tenantID string, item SyncItem) (*SyncItem, error)
	Dequeue(ctx context.Context, tenantID string, limit int) ([]SyncItem, error)
	GetQueue(ctx context.Context, tenantID string, status string, page, pageSize int) ([]SyncItem, int64, error)
	GetQueueStats(ctx context.Context, tenantID string) (*QueueStats, error)
	ProcessItem(ctx context.Context, tenantID, itemID string) error
	RetryItem(ctx context.Context, tenantID, itemID string) error
	GetFailedItems(ctx context.Context, tenantID string, page, pageSize int) ([]SyncItem, int64, error)
}

// WorkerService handles background sync operations.
type WorkerService interface {
	Start(ctx context.Context) error
	Stop() error
	GetStatus() WorkerStatus
}

// WorkerStatus represents the sync worker status.
type WorkerStatus struct {
	Running       bool      `json:"running"`
	Processed     int64     `json:"processed"`
	Failed        int64     `json:"failed"`
	CurrentBatch  int64     `json:"current_batch"`
	LastRunAt     *time.Time `json:"last_run_at,omitempty"`
}
