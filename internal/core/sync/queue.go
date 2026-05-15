// Package sync provides offline synchronization queue and conflict resolution.
package sync

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	_ "github.com/mattn/go-sqlite3" // SQLite driver
)

// QueueService defines the interface for sync queue management.
type QueueService interface {
	Enqueue(ctx context.Context, item QueueItem) error
	Dequeue(ctx context.Context, limit int) ([]QueueItem, error)
	MarkProcessing(ctx context.Context, id string) error
	MarkCompleted(ctx context.Context, id string) error
	MarkFailed(ctx context.Context, id string, errMsg string) error
	GetPendingCount(ctx context.Context) (int64, error)
	GetFailedItems(ctx context.Context, limit int) ([]QueueItem, error)
	PurgeCompleted(ctx context.Context, olderThan time.Duration) (int64, error)
	Update(ctx context.Context, item QueueItem) error
	GetByID(ctx context.Context, id string) (*QueueItem, error)
}

// SQLiteQueue implements QueueService using SQLite for offline persistence.
type SQLiteQueue struct {
	mu     sync.RWMutex
	db     *sql.DB
	logger *zap.Logger
}

// NewSQLiteQueue creates a new SQLite-backed sync queue.
func NewSQLiteQueue(dbPath string, logger *zap.Logger) (*SQLiteQueue, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open SQLite database: %w", err)
	}

	// Enable WAL mode for better concurrency
	if _, err := db.Exec("PRAGMA journal_mode=WAL;"); err != nil {
		logger.Warn("failed to enable WAL mode", zap.Error(err))
	}

	queue := &SQLiteQueue{
		db:     db,
		logger: logger.With(zap.String("component", "sync_queue")),
	}

	if err := queue.createTables(); err != nil {
		return nil, fmt.Errorf("failed to create tables: %w", err)
	}

	return queue, nil
}

// createTables creates the required SQLite tables.
func (q *SQLiteQueue) createTables() error {
	schema := `
	CREATE TABLE IF NOT EXISTS sync_queue (
		id              TEXT PRIMARY KEY,
		tenant_id       TEXT NOT NULL,
		entity_type     TEXT NOT NULL,
		entity_id       TEXT NOT NULL,
		operation       TEXT NOT NULL,
		payload         TEXT NOT NULL,
		status          TEXT NOT NULL DEFAULT 'pending',
		retry_count     INTEGER NOT NULL DEFAULT 0,
		max_retries     INTEGER NOT NULL DEFAULT 5,
		next_retry_at   INTEGER,
		error_message   TEXT,
		processed_at    INTEGER,
		created_at      INTEGER NOT NULL,
		idempotency_key TEXT NOT NULL UNIQUE,
		priority        INTEGER NOT NULL DEFAULT 10
	);

	CREATE INDEX IF NOT EXISTS idx_sync_queue_status ON sync_queue(status);
	CREATE INDEX IF NOT EXISTS idx_sync_queue_priority ON sync_queue(priority, created_at);
	CREATE INDEX IF NOT EXISTS idx_sync_queue_tenant ON sync_queue(tenant_id);
	CREATE INDEX IF NOT EXISTS idx_sync_queue_entity ON sync_queue(entity_type, entity_id);

	CREATE TABLE IF NOT EXISTS dead_letter_queue (
		id              TEXT PRIMARY KEY,
		tenant_id       TEXT NOT NULL,
		entity_type     TEXT NOT NULL,
		entity_id       TEXT NOT NULL,
		operation       TEXT NOT NULL,
		payload         TEXT NOT NULL,
		status          TEXT NOT NULL,
		retry_count     INTEGER NOT NULL,
		max_retries     INTEGER NOT NULL,
		error_message   TEXT,
		created_at      INTEGER NOT NULL,
		failed_at       INTEGER NOT NULL
	);
	`

	_, err := q.db.Exec(schema)
	if err != nil {
		return fmt.Errorf("failed to create schema: %w", err)
	}

	q.logger.Info("sync queue tables created")
	return nil
}

// Enqueue adds a new item to the sync queue.
// Implements idempotency: if an item with the same idempotency key already exists,
// it is not added again.
func (q *SQLiteQueue) Enqueue(ctx context.Context, item QueueItem) error {
	if item.ID == "" {
		return fmt.Errorf("item ID is required")
	}
	if item.TenantID == "" {
		return fmt.Errorf("tenant ID is required")
	}
	if item.EntityType == "" {
		return fmt.Errorf("entity type is required")
	}
	if !item.Operation.Valid() {
		return fmt.Errorf("invalid operation: %s", item.Operation)
	}
	if item.IdempotencyKey == "" {
		item.IdempotencyKey = item.ID
	}
	if item.MaxRetries <= 0 {
		item.MaxRetries = 5
	}
	if item.Priority <= 0 {
		item.Priority = EntityTypePriority(item.EntityType)
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}

	// Default status
	if !item.Status.Valid() {
		item.Status = StatusPending
	}

	payloadJSON, err := json.Marshal(item.Payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	var nextRetryAt *int64
	if item.NextRetryAt != nil {
		ts := item.NextRetryAt.Unix()
		nextRetryAt = &ts
	}

	createdAt := item.CreatedAt.Unix()

	_, err = q.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO sync_queue
		(id, tenant_id, entity_type, entity_id, operation, payload, status,
		 retry_count, max_retries, next_retry_at, error_message, processed_at,
		 created_at, idempotency_key, priority)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, item.ID, item.TenantID, item.EntityType, item.EntityID, string(item.Operation),
		string(payloadJSON), string(item.Status), item.RetryCount, item.MaxRetries,
		nextRetryAt, nil, nil, createdAt, item.IdempotencyKey, item.Priority)

	if err != nil {
		return fmt.Errorf("failed to enqueue item: %w", err)
	}

	q.logger.Debug("item enqueued",
		zap.String("id", item.ID),
		zap.String("entity_type", item.EntityType),
		zap.String("operation", string(item.Operation)),
		zap.Int("priority", item.Priority),
	)

	return nil
}

// Dequeue retrieves up to limit pending items from the queue, ordered by priority.
func (q *SQLiteQueue) Dequeue(ctx context.Context, limit int) ([]QueueItem, error) {
	if limit <= 0 {
		limit = 50
	}

	now := time.Now().UTC().Unix()

	rows, err := q.db.QueryContext(ctx, `
		SELECT id, tenant_id, entity_type, entity_id, operation, payload, status,
		       retry_count, max_retries, next_retry_at, error_message, processed_at,
		       created_at, idempotency_key, priority
		FROM sync_queue
		WHERE status = 'pending'
		  AND (next_retry_at IS NULL OR next_retry_at <= ?)
		ORDER BY priority ASC, created_at ASC
		LIMIT ?
	`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to dequeue items: %w", err)
	}
	defer rows.Close()

	return q.scanItems(rows)
}

// MarkProcessing sets an item's status to processing.
func (q *SQLiteQueue) MarkProcessing(ctx context.Context, id string) error {
	_, err := q.db.ExecContext(ctx, `
		UPDATE sync_queue
		SET status = 'processing'
		WHERE id = ?
	`, id)
	if err != nil {
		return fmt.Errorf("failed to mark item processing: %w", err)
	}

	q.logger.Debug("item marked processing", zap.String("id", id))
	return nil
}

// MarkCompleted sets an item's status to completed with processed timestamp.
func (q *SQLiteQueue) MarkCompleted(ctx context.Context, id string) error {
	now := time.Now().UTC().Unix()

	_, err := q.db.ExecContext(ctx, `
		UPDATE sync_queue
		SET status = 'completed', processed_at = ?, error_message = NULL
		WHERE id = ?
	`, now, id)
	if err != nil {
		return fmt.Errorf("failed to mark item completed: %w", err)
	}

	q.logger.Debug("item marked completed", zap.String("id", id))
	return nil
}

// MarkFailed increments retry count, sets error message, and schedules next retry.
// If max retries is reached, moves item to dead letter queue.
func (q *SQLiteQueue) MarkFailed(ctx context.Context, id string, errMsg string) error {
	// Get current item state
	item, err := q.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get item for failure update: %w", err)
	}

	newRetryCount := item.RetryCount + 1

	if newRetryCount >= item.MaxRetries {
		// Move to dead letter queue
		if err := q.moveToDeadLetter(ctx, item, errMsg); err != nil {
			return fmt.Errorf("failed to move item to dead letter queue: %w", err)
		}

		// Delete from main queue
		_, err = q.db.ExecContext(ctx, `DELETE FROM sync_queue WHERE id = ?`, id)
		if err != nil {
			return fmt.Errorf("failed to remove failed item from queue: %w", err)
		}

		q.logger.Warn("item moved to dead letter queue",
			zap.String("id", id),
			zap.Int("retry_count", newRetryCount),
		)
		return nil
	}

	// Calculate next retry time with exponential backoff: 5s * 2^retryCount
	nextRetryDelay := time.Duration(5*(1<<newRetryCount)) * time.Second
	if nextRetryDelay > 30*time.Minute {
		nextRetryDelay = 30 * time.Minute // Cap at 30 minutes
	}
	nextRetryAt := time.Now().UTC().Add(nextRetryDelay)

	_, err = q.db.ExecContext(ctx, `
		UPDATE sync_queue
		SET status = 'failed',
		    retry_count = ?,
		    error_message = ?,
		    next_retry_at = ?
		WHERE id = ?
	`, newRetryCount, errMsg, nextRetryAt.Unix(), id)
	if err != nil {
		return fmt.Errorf("failed to mark item failed: %w", err)
	}

	q.logger.Debug("item marked failed",
		zap.String("id", id),
		zap.Int("retry_count", newRetryCount),
		zap.Time("next_retry", nextRetryAt),
	)

	return nil
}

// moveToDeadLetter moves an item to the dead letter queue.
func (q *SQLiteQueue) moveToDeadLetter(ctx context.Context, item *QueueItem, errMsg string) error {
	payloadJSON, err := json.Marshal(item.Payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	_, err = q.db.ExecContext(ctx, `
		INSERT INTO dead_letter_queue
		(id, tenant_id, entity_type, entity_id, operation, payload, status,
		 retry_count, max_retries, error_message, created_at, failed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, item.ID, item.TenantID, item.EntityType, item.EntityID, string(item.Operation),
		string(payloadJSON), string(StatusDeadLetter), item.RetryCount, item.MaxRetries,
		errMsg, item.CreatedAt.Unix(), time.Now().UTC().Unix())

	if err != nil {
		return fmt.Errorf("failed to insert into dead letter queue: %w", err)
	}

	return nil
}

// GetPendingCount returns the number of pending items in the queue.
func (q *SQLiteQueue) GetPendingCount(ctx context.Context) (int64, error) {
	var count int64
	err := q.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sync_queue WHERE status = 'pending'
	`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to get pending count: %w", err)
	}
	return count, nil
}

// GetFailedItems returns failed items that can be retried.
func (q *SQLiteQueue) GetFailedItems(ctx context.Context, limit int) ([]QueueItem, error) {
	if limit <= 0 {
		limit = 50
	}

	now := time.Now().UTC().Unix()

	rows, err := q.db.QueryContext(ctx, `
		SELECT id, tenant_id, entity_type, entity_id, operation, payload, status,
		       retry_count, max_retries, next_retry_at, error_message, processed_at,
		       created_at, idempotency_key, priority
		FROM sync_queue
		WHERE status = 'failed'
		  AND next_retry_at <= ?
		ORDER BY priority ASC, created_at ASC
		LIMIT ?
	`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get failed items: %w", err)
	}
	defer rows.Close()

	return q.scanItems(rows)
}

// PurgeCompleted removes completed items older than the specified duration.
func (q *SQLiteQueue) PurgeCompleted(ctx context.Context, olderThan time.Duration) (int64, error) {
	cutoff := time.Now().UTC().Add(-olderThan).Unix()

	result, err := q.db.ExecContext(ctx, `
		DELETE FROM sync_queue
		WHERE status = 'completed' AND processed_at < ?
	`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("failed to purge completed items: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("failed to get affected rows: %w", err)
	}

	q.logger.Info("purged completed items", zap.Int64("count", affected))
	return affected, nil
}

// Update updates an existing queue item.
func (q *SQLiteQueue) Update(ctx context.Context, item QueueItem) error {
	payloadJSON, err := json.Marshal(item.Payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	var nextRetryAt *int64
	if item.NextRetryAt != nil {
		ts := item.NextRetryAt.Unix()
		nextRetryAt = &ts
	}

	var processedAt *int64
	if item.ProcessedAt != nil {
		ts := item.ProcessedAt.Unix()
		processedAt = &ts
	}

	_, err = q.db.ExecContext(ctx, `
		UPDATE sync_queue
		SET tenant_id = ?, entity_type = ?, entity_id = ?, operation = ?,
		    payload = ?, status = ?, retry_count = ?, max_retries = ?,
		    next_retry_at = ?, error_message = ?, processed_at = ?,
		    priority = ?
		WHERE id = ?
	`, item.TenantID, item.EntityType, item.EntityID, string(item.Operation),
		string(payloadJSON), string(item.Status), item.RetryCount, item.MaxRetries,
		nextRetryAt, item.ErrorMessage, processedAt, item.Priority, item.ID)

	if err != nil {
		return fmt.Errorf("failed to update item: %w", err)
	}

	return nil
}

// GetByID retrieves a queue item by ID.
func (q *SQLiteQueue) GetByID(ctx context.Context, id string) (*QueueItem, error) {
	row := q.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, entity_type, entity_id, operation, payload, status,
		       retry_count, max_retries, next_retry_at, error_message, processed_at,
		       created_at, idempotency_key, priority
		FROM sync_queue
		WHERE id = ?
	`, id)

	items, err := q.scanItemsRow(row)
	if err != nil {
		return nil, fmt.Errorf("failed to get item: %w", err)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("item not found: %s", id)
	}

	return &items[0], nil
}

// scanItems scans multiple rows into QueueItem structs.
func (q *SQLiteQueue) scanItems(rows *sql.Rows) ([]QueueItem, error) {
	var items []QueueItem

	for rows.Next() {
		item, err := q.scanSingleItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row iteration error: %w", err)
	}

	return items, nil
}

// scanItemsRow scans a single row query result.
func (q *SQLiteQueue) scanItemsRow(row *sql.Row) ([]QueueItem, error) {
	item, err := q.scanSingleItemRow(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return []QueueItem{item}, nil
}

// scanSingleItem scans a single row from a Rows cursor.
func (q *SQLiteQueue) scanSingleItem(rows *sql.Rows) (QueueItem, error) {
	var item QueueItem
	var payloadJSON string
	var opStr, statusStr string
	var nextRetryAtUnix sql.NullInt64
	var errorMsg sql.NullString
	var processedAtUnix sql.NullInt64
	var createdAtUnix int64

	err := rows.Scan(
		&item.ID, &item.TenantID, &item.EntityType, &item.EntityID,
		&opStr, &payloadJSON, &statusStr,
		&item.RetryCount, &item.MaxRetries, &nextRetryAtUnix, &errorMsg, &processedAtUnix,
		&createdAtUnix, &item.IdempotencyKey, &item.Priority,
	)
	if err != nil {
		return QueueItem{}, fmt.Errorf("failed to scan row: %w", err)
	}

	item.Operation = OperationType(opStr)
	item.Status = QueueStatus(statusStr)
	item.CreatedAt = time.Unix(createdAtUnix, 0).UTC()

	if nextRetryAtUnix.Valid {
		t := time.Unix(nextRetryAtUnix.Int64, 0).UTC()
		item.NextRetryAt = &t
	}
	if errorMsg.Valid {
		item.ErrorMessage = &errorMsg.String
	}
	if processedAtUnix.Valid {
		t := time.Unix(processedAtUnix.Int64, 0).UTC()
		item.ProcessedAt = &t
	}

	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(payloadJSON), &payload); err != nil {
		q.logger.Warn("failed to unmarshal payload", zap.Error(err))
		payload = make(map[string]interface{})
	}
	item.Payload = payload

	return item, nil
}

// scanSingleItemRow scans a single row from a Row query.
func (q *SQLiteQueue) scanSingleItemRow(row *sql.Row) (QueueItem, error) {
	var item QueueItem
	var payloadJSON string
	var opStr, statusStr string
	var nextRetryAtUnix sql.NullInt64
	var errorMsg sql.NullString
	var processedAtUnix sql.NullInt64
	var createdAtUnix int64

	err := row.Scan(
		&item.ID, &item.TenantID, &item.EntityType, &item.EntityID,
		&opStr, &payloadJSON, &statusStr,
		&item.RetryCount, &item.MaxRetries, &nextRetryAtUnix, &errorMsg, &processedAtUnix,
		&createdAtUnix, &item.IdempotencyKey, &item.Priority,
	)
	if err != nil {
		return QueueItem{}, err
	}

	item.Operation = OperationType(opStr)
	item.Status = QueueStatus(statusStr)
	item.CreatedAt = time.Unix(createdAtUnix, 0).UTC()

	if nextRetryAtUnix.Valid {
		t := time.Unix(nextRetryAtUnix.Int64, 0).UTC()
		item.NextRetryAt = &t
	}
	if errorMsg.Valid {
		item.ErrorMessage = &errorMsg.String
	}
	if processedAtUnix.Valid {
		t := time.Unix(processedAtUnix.Int64, 0).UTC()
		item.ProcessedAt = &t
	}

	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(payloadJSON), &payload); err != nil {
		q.logger.Warn("failed to unmarshal payload", zap.Error(err))
		payload = make(map[string]interface{})
	}
	item.Payload = payload

	return item, nil
}

// Close closes the database connection.
func (q *SQLiteQueue) Close() error {
	return q.db.Close()
}

// InMemoryQueue is a non-persistent queue implementation for testing.
type InMemoryQueue struct {
	mu     sync.RWMutex
	items  map[string]QueueItem
	logger *zap.Logger
}

// NewInMemoryQueue creates a new in-memory queue for testing.
func NewInMemoryQueue(logger *zap.Logger) *InMemoryQueue {
	return &InMemoryQueue{
		items:  make(map[string]QueueItem),
		logger: logger.With(zap.String("component", "in_memory_queue")),
	}
}

// Enqueue adds an item to the in-memory queue.
func (q *InMemoryQueue) Enqueue(ctx context.Context, item QueueItem) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if item.ID == "" {
		return fmt.Errorf("item ID is required")
	}
	if item.Status == "" {
		item.Status = StatusPending
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	if item.Priority <= 0 {
		item.Priority = EntityTypePriority(item.EntityType)
	}
	if item.MaxRetries <= 0 {
		item.MaxRetries = 5
	}

	q.items[item.ID] = item
	return nil
}

// Dequeue retrieves pending items from the in-memory queue.
func (q *InMemoryQueue) Dequeue(ctx context.Context, limit int) ([]QueueItem, error) {
	q.mu.RLock()
	defer q.mu.RUnlock()

	var pending []QueueItem
	for _, item := range q.items {
		if item.Status == StatusPending {
			pending = append(pending, item)
		}
	}

	// Sort by priority, then by created_at
	for i := 0; i < len(pending)-1; i++ {
		for j := i + 1; j < len(pending); j++ {
			if pending[j].Priority < pending[i].Priority ||
				(pending[j].Priority == pending[i].Priority &&
					pending[j].CreatedAt.Before(pending[i].CreatedAt)) {
				pending[i], pending[j] = pending[j], pending[i]
			}
		}
	}

	if limit > 0 && len(pending) > limit {
		pending = pending[:limit]
	}

	return pending, nil
}

// MarkProcessing sets an item's status to processing.
func (q *InMemoryQueue) MarkProcessing(ctx context.Context, id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	item, exists := q.items[id]
	if !exists {
		return fmt.Errorf("item not found: %s", id)
	}
	item.Status = StatusProcessing
	q.items[id] = item
	return nil
}

// MarkCompleted sets an item's status to completed.
func (q *InMemoryQueue) MarkCompleted(ctx context.Context, id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	item, exists := q.items[id]
	if !exists {
		return fmt.Errorf("item not found: %s", id)
	}
	item.Status = StatusCompleted
	now := time.Now().UTC()
	item.ProcessedAt = &now
	q.items[id] = item
	return nil
}

// MarkFailed sets an item's status to failed with retry tracking.
func (q *InMemoryQueue) MarkFailed(ctx context.Context, id string, errMsg string) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	item, exists := q.items[id]
	if !exists {
		return fmt.Errorf("item not found: %s", id)
	}

	item.RetryCount++
	item.ErrorMessage = &errMsg

	if item.RetryCount >= item.MaxRetries {
		item.Status = StatusDeadLetter
		q.items[id] = item
		return nil
	}

	nextRetry := time.Now().UTC().Add(time.Duration(5*(1<<item.RetryCount)) * time.Second)
	item.NextRetryAt = &nextRetry
	item.Status = StatusFailed
	q.items[id] = item
	return nil
}

// GetPendingCount returns the number of pending items.
func (q *InMemoryQueue) GetPendingCount(ctx context.Context) (int64, error) {
	q.mu.RLock()
	defer q.mu.RUnlock()

	var count int64
	for _, item := range q.items {
		if item.Status == StatusPending {
			count++
		}
	}
	return count, nil
}

// GetFailedItems returns failed items.
func (q *InMemoryQueue) GetFailedItems(ctx context.Context, limit int) ([]QueueItem, error) {
	q.mu.RLock()
	defer q.mu.RUnlock()

	var failed []QueueItem
	for _, item := range q.items {
		if item.Status == StatusFailed {
			failed = append(failed, item)
		}
	}
	if limit > 0 && len(failed) > limit {
		failed = failed[:limit]
	}
	return failed, nil
}

// PurgeCompleted removes completed items older than the specified duration.
func (q *InMemoryQueue) PurgeCompleted(ctx context.Context, olderThan time.Duration) (int64, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	cutoff := time.Now().UTC().Add(-olderThan)
	var count int64
	for id, item := range q.items {
		if item.Status == StatusCompleted && item.ProcessedAt != nil && item.ProcessedAt.Before(cutoff) {
			delete(q.items, id)
			count++
		}
	}
	return count, nil
}

// Update updates an existing item.
func (q *InMemoryQueue) Update(ctx context.Context, item QueueItem) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.items[item.ID] = item
	return nil
}

// GetByID retrieves an item by ID.
func (q *InMemoryQueue) GetByID(ctx context.Context, id string) (*QueueItem, error) {
	q.mu.RLock()
	defer q.mu.RUnlock()

	item, exists := q.items[id]
	if !exists {
		return nil, fmt.Errorf("item not found: %s", id)
	}
	return &item, nil
}
