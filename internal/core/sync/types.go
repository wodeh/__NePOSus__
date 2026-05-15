// Package sync provides offline synchronization queue and conflict resolution.
package sync

import (
	"time"
)

// OperationType represents the type of CRUD operation.
type OperationType string

const (
	OpCreate OperationType = "create"
	OpUpdate OperationType = "update"
	OpDelete OperationType = "delete"
)

// QueueStatus represents the status of a sync queue item.
type QueueStatus string

const (
	StatusPending    QueueStatus = "pending"
	StatusProcessing QueueStatus = "processing"
	StatusFailed     QueueStatus = "failed"
	StatusCompleted  QueueStatus = "completed"
	StatusDeadLetter QueueStatus = "dead_letter"
)

// ConflictStrategy defines how to resolve sync conflicts.
type ConflictStrategy string

const (
	StrategyLastWriteWins ConflictStrategy = "last_write_wins"
	StrategyServerWins    ConflictStrategy = "server_wins"
	StrategyClientWins    ConflictStrategy = "client_wins"
	StrategyMerge         ConflictStrategy = "merge"
)

// QueueItem represents a single operation in the sync queue.
type QueueItem struct {
	ID             string
	TenantID       string
	EntityType     string // transaction, inventory_adjustment, etc.
	EntityID       string
	Operation      OperationType
	Payload        map[string]interface{}
	Status         QueueStatus
	RetryCount     int
	MaxRetries     int
	NextRetryAt    *time.Time
	ErrorMessage   *string
	ProcessedAt    *time.Time
	CreatedAt      time.Time
	IdempotencyKey string
	Priority       int // 1=transactions, 2=inventory, 6=logs
}

// ConflictResolution holds the result of a conflict resolution.
type ConflictResolution struct {
	Strategy ConflictStrategy
	Winner   string           // "local", "server", or "merged"
	Merged   map[string]interface{}
	Fields   []ConflictField  // field-level conflict details
}

// ConflictField describes a single field-level conflict.
type ConflictField struct {
	Field      string
	LocalValue interface{}
	ServerValue interface{}
	Resolution string // "local", "server", "merged"
}

// SyncResult represents the result of a sync operation.
type SyncResult struct {
	Pushed       int64
	Pulled       int64
	Conflicts    int64
	Resolved     int64
	Failed       int64
	Timestamp    time.Time
	Errors       []string
}

// Valid returns true if the OperationType is recognized.
func (o OperationType) Valid() bool {
	switch o {
	case OpCreate, OpUpdate, OpDelete:
		return true
	default:
		return false
	}
}

// String returns the string representation of the OperationType.
func (o OperationType) String() string {
	return string(o)
}

// Valid returns true if the QueueStatus is recognized.
func (q QueueStatus) Valid() bool {
	switch q {
	case StatusPending, StatusProcessing, StatusFailed, StatusCompleted, StatusDeadLetter:
		return true
	default:
		return false
	}
}

// String returns the string representation of the QueueStatus.
func (q QueueStatus) String() string {
	return string(q)
}

// Valid returns true if the ConflictStrategy is recognized.
func (c ConflictStrategy) Valid() bool {
	switch c {
	case StrategyLastWriteWins, StrategyServerWins, StrategyClientWins, StrategyMerge:
		return true
	default:
		return false
	}
}

// String returns the string representation of the ConflictStrategy.
func (c ConflictStrategy) String() string {
	return string(c)
}

// EntityTypePriority returns the sync priority for an entity type.
// Lower numbers = higher priority.
func EntityTypePriority(entityType string) int {
	switch entityType {
	case "transaction":
		return 1
	case "inventory_adjustment":
		return 2
	case "customer":
		return 3
	case "employee_shift":
		return 4
	case "product":
		return 5
	case "log":
		return 6
	default:
		return 10
	}
}
