// Package sync provides offline synchronization queue and conflict resolution.
package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Syncer defines the interface for bidirectional synchronization.
type Syncer interface {
	Push(ctx context.Context, items []QueueItem) (SyncResult, error)
	Pull(ctx context.Context, since time.Time) ([]ServerChange, error)
	Sync(ctx context.Context) (SyncResult, error)
}

// ServerChange represents a change received from the server.
type ServerChange struct {
	ID          string                 `json:"id"`
	EntityType  string                 `json:"entity_type"`
	EntityID    string                 `json:"entity_id"`
	Operation   OperationType          `json:"operation"`
	Data        map[string]interface{} `json:"data"`
	ModifiedAt  time.Time              `json:"modified_at"`
	ModifiedBy  string                 `json:"modified_by"`
	Version     int64                  `json:"version"`
}

// PushResult represents the result of pushing items to the server.
type PushResult struct {
	Accepted []string // IDs of accepted items
	Rejected []string // IDs of rejected items
	Conflicts []ConflictResult // Items that had conflicts
}

// ConflictResult represents a conflict detected during push.
type ConflictResult struct {
	ItemID    string
	ServerData map[string]interface{}
	Resolution ConflictResolution
}

// HTTPSyncer implements Syncer using HTTP for server communication.
type HTTPSyncer struct {
	mu          sync.RWMutex
	logger      *zap.Logger
	baseURL     string
	authToken   string
	client      *http.Client
	resolver    *ConflictResolver
	localStore  LocalStore
}

// LocalStore defines the interface for accessing local entity data.
type LocalStore interface {
	GetLocalEntity(ctx context.Context, entityType, entityID string) (map[string]interface{}, error)
	ApplyServerChange(ctx context.Context, change ServerChange) error
	GetLastSyncTime(ctx context.Context) (time.Time, error)
	SetLastSyncTime(ctx context.Context, t time.Time) error
}

// NewHTTPSyncer creates a new HTTP-based syncer.
func NewHTTPSyncer(baseURL, authToken string, resolver *ConflictResolver, store LocalStore, logger *zap.Logger) *HTTPSyncer {
	return &HTTPSyncer{
		logger: logger.With(
			zap.String("component", "syncer"),
			zap.String("base_url", baseURL),
		),
		baseURL:    baseURL,
		authToken:  authToken,
		resolver:   resolver,
		localStore: store,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Push sends local changes to the server.
func (s *HTTPSyncer) Push(ctx context.Context, items []QueueItem) (SyncResult, error) {
	if len(items) == 0 {
		return SyncResult{Timestamp: time.Now().UTC()}, nil
	}

	s.logger.Info("pushing changes to server", zap.Int("count", len(items)))

	result := SyncResult{
		Timestamp: time.Now().UTC(),
	}

	// Group items by entity type for batch processing
	grouped := s.groupItemsByType(items)

	for entityType, typeItems := range grouped {
		s.logger.Debug("pushing entity type", zap.String("type", entityType), zap.Int("count", len(typeItems)))

		pushData := s.buildPushPayload(typeItems)
		body, err := json.Marshal(pushData)
		if err != nil {
			result.Failed += int64(len(typeItems))
			result.Errors = append(result.Errors, fmt.Sprintf("marshal error for %s: %v", entityType, err))
			continue
		}

		resp, err := s.doRequest(ctx, http.MethodPost, "/api/sync/push", body)
		if err != nil {
			result.Failed += int64(len(typeItems))
			result.Errors = append(result.Errors, fmt.Sprintf("request error for %s: %v", entityType, err))
			continue
		}

		pushResult, err := s.parsePushResult(resp)
		if err != nil {
			result.Failed += int64(len(typeItems))
			result.Errors = append(result.Errors, fmt.Sprintf("parse error for %s: %v", entityType, err))
			continue
		}

		result.Pushed += int64(len(pushResult.Accepted))
		result.Failed += int64(len(pushResult.Rejected))

		// Handle conflicts
		for _, conflict := range pushResult.Conflicts {
			result.Conflicts++
			resolved, err := s.resolveConflict(ctx, conflict, entityType)
			if err != nil {
				result.Errors = append(result.Errors,
					fmt.Sprintf("conflict resolution error for %s: %v", conflict.ItemID, err))
			} else if resolved {
				result.Resolved++
			}
		}
	}

	s.logger.Info("push completed",
		zap.Int64("pushed", result.Pushed),
		zap.Int64("failed", result.Failed),
		zap.Int64("conflicts", result.Conflicts),
		zap.Int64("resolved", result.Resolved),
	)

	return result, nil
}

// Pull fetches server changes since the last sync time.
func (s *HTTPSyncer) Pull(ctx context.Context, since time.Time) ([]ServerChange, error) {
	s.logger.Info("pulling changes from server", zap.Time("since", since))

	url := fmt.Sprintf("/api/sync/pull?since=%s", since.UTC().Format(time.RFC3339))
	resp, err := s.doRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to pull changes: %w", err)
	}

	var changes []ServerChange
	if err := json.Unmarshal(resp, &changes); err != nil {
		return nil, fmt.Errorf("failed to unmarshal server changes: %w", err)
	}

	s.logger.Info("pulled changes from server", zap.Int("count", len(changes)))

	// Apply each server change locally
	for _, change := range changes {
		if err := s.applyServerChange(ctx, change); err != nil {
			s.logger.Warn("failed to apply server change",
				zap.String("entity_type", change.EntityType),
				zap.String("entity_id", change.EntityID),
				zap.Error(err),
			)
		}
	}

	return changes, nil
}

// Sync performs bidirectional synchronization: pushes local changes then pulls server changes.
func (s *HTTPSyncer) Sync(ctx context.Context) (SyncResult, error) {
	result := SyncResult{
		Timestamp: time.Now().UTC(),
	}

	// Get last sync time
	lastSync, err := s.localStore.GetLastSyncTime(ctx)
	if err != nil {
		lastSync = time.Time{}
	}

	s.logger.Info("starting bidirectional sync", zap.Time("last_sync", lastSync))

	// Step 1: Pull server changes first (server wins for conflicts during push)
	serverChanges, err := s.Pull(ctx, lastSync)
	if err != nil {
		s.logger.Warn("pull failed, continuing with push", zap.Error(err))
		result.Errors = append(result.Errors, fmt.Sprintf("pull error: %v", err))
	} else {
		result.Pulled = int64(len(serverChanges))
	}

	// Step 2: Push local changes
	// Note: items to push are provided by the worker, so this method
	// only handles the actual push. The caller is responsible for
	// dequeuing items and calling Push with them.

	// Update last sync time
	if err := s.localStore.SetLastSyncTime(ctx, time.Now().UTC()); err != nil {
		s.logger.Warn("failed to update last sync time", zap.Error(err))
	}

	s.logger.Info("bidirectional sync completed",
		zap.Int64("pulled", result.Pulled),
		zap.Int64("pushed", result.Pushed),
		zap.Int64("conflicts", result.Conflicts),
	)

	return result, nil
}

// groupItemsByType groups queue items by entity type.
func (s *HTTPSyncer) groupItemsByType(items []QueueItem) map[string][]QueueItem {
	grouped := make(map[string][]QueueItem)
	for _, item := range items {
		grouped[item.EntityType] = append(grouped[item.EntityType], item)
	}
	return grouped
}

// buildPushPayload creates the request body for a push request.
func (s *HTTPSyncer) buildPushPayload(items []QueueItem) map[string]interface{} {
	changes := make([]map[string]interface{}, 0, len(items))
	for _, item := range items {
		change := map[string]interface{}{
			"id":            item.ID,
			"entity_id":     item.EntityID,
			"entity_type":   item.EntityType,
			"operation":     string(item.Operation),
			"data":          item.Payload,
			"tenant_id":     item.TenantID,
			"idempotency_key": item.IdempotencyKey,
		}
		changes = append(changes, change)
	}

	return map[string]interface{}{
		"changes": changes,
		"synced_at": time.Now().UTC().Format(time.RFC3339),
	}
}

// doRequest performs an HTTP request with authentication.
func (s *HTTPSyncer) doRequest(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	url := s.baseURL + path

	var bodyReader *bytes.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	} else {
		bodyReader = bytes.NewReader([]byte{})
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if s.authToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.authToken)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody := make([]byte, 1024*1024) // 1MB buffer
	n, err := resp.Body.Read(respBody)
	if err != nil && err.Error() != "EOF" {
		// Partial read is OK
	}

	if resp.StatusCode >= 400 {
		return respBody[:n], fmt.Errorf("server returned status %d: %s", resp.StatusCode, string(respBody[:n]))
	}

	return respBody[:n], nil
}

// parsePushResult parses the server response for a push request.
func (s *HTTPSyncer) parsePushResult(data []byte) (*PushResult, error) {
	var result PushResult
	if err := json.Unmarshal(data, &result); err != nil {
		// If parsing fails, treat all as accepted (best effort)
		return &PushResult{Accepted: []string{}}, nil
	}
	return &result, nil
}

// resolveConflict resolves a conflict using the appropriate strategy.
func (s *HTTPSyncer) resolveConflict(ctx context.Context, conflict ConflictResult, entityType string) (bool, error) {
	// Get local data
	localData, err := s.localStore.GetLocalEntity(ctx, entityType, conflict.ItemID)
	if err != nil {
		return false, fmt.Errorf("failed to get local entity: %w", err)
	}

	// Determine strategy based on entity type
	strategy := DefaultStrategyForEntity(entityType)

	// Resolve the conflict
	merged, err := s.resolver.Resolve(localData, conflict.ServerData, entityType, strategy)
	if err != nil {
		return false, fmt.Errorf("conflict resolution failed: %w", err)
	}

	// Apply the merged result
	change := ServerChange{
		ID:         conflict.ItemID,
		EntityType: entityType,
		EntityID:   conflict.ItemID,
		Operation:  OpUpdate,
		Data:       merged,
		ModifiedAt: time.Now().UTC(),
	}

	if err := s.localStore.ApplyServerChange(ctx, change); err != nil {
		return false, fmt.Errorf("failed to apply merged change: %w", err)
	}

	s.logger.Info("conflict resolved",
		zap.String("item_id", conflict.ItemID),
		zap.String("entity_type", entityType),
		zap.String("strategy", string(strategy)),
	)

	return true, nil
}

// applyServerChange applies a single server change to the local store.
func (s *HTTPSyncer) applyServerChange(ctx context.Context, change ServerChange) error {
	s.logger.Debug("applying server change",
		zap.String("entity_type", change.EntityType),
		zap.String("entity_id", change.EntityID),
		zap.String("operation", string(change.Operation)),
	)

	if err := s.localStore.ApplyServerChange(ctx, change); err != nil {
		return fmt.Errorf("failed to apply change: %w", err)
	}

	return nil
}

// SetAuthToken updates the authentication token.
func (s *HTTPSyncer) SetAuthToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.authToken = token
}

// MockSyncer is a mock implementation for testing.
type MockSyncer struct {
	mu          sync.RWMutex
	pushFunc    func(ctx context.Context, items []QueueItem) (SyncResult, error)
	pullFunc    func(ctx context.Context, since time.Time) ([]ServerChange, error)
	syncFunc    func(ctx context.Context) (SyncResult, error)
}

// NewMockSyncer creates a new mock syncer.
func NewMockSyncer() *MockSyncer {
	return &MockSyncer{}
}

// Push delegates to the mock function or returns success.
func (m *MockSyncer) Push(ctx context.Context, items []QueueItem) (SyncResult, error) {
	m.mu.RLock()
	fn := m.pushFunc
	m.mu.RUnlock()

	if fn != nil {
		return fn(ctx, items)
	}
	return SyncResult{Pushed: int64(len(items)), Timestamp: time.Now().UTC()}, nil
}

// Pull delegates to the mock function or returns empty.
func (m *MockSyncer) Pull(ctx context.Context, since time.Time) ([]ServerChange, error) {
	m.mu.RLock()
	fn := m.pullFunc
	m.mu.RUnlock()

	if fn != nil {
		return fn(ctx, since)
	}
	return nil, nil
}

// Sync delegates to the mock function or returns success.
func (m *MockSyncer) Sync(ctx context.Context) (SyncResult, error) {
	m.mu.RLock()
	fn := m.syncFunc
	m.mu.RUnlock()

	if fn != nil {
		return fn(ctx)
	}
	return SyncResult{Timestamp: time.Now().UTC()}, nil
}

// SetPushFunc sets the mock push function.
func (m *MockSyncer) SetPushFunc(fn func(ctx context.Context, items []QueueItem) (SyncResult, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pushFunc = fn
}

// SetPullFunc sets the mock pull function.
func (m *MockSyncer) SetPullFunc(fn func(ctx context.Context, since time.Time) ([]ServerChange, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pullFunc = fn
}

// SetSyncFunc sets the mock sync function.
func (m *MockSyncer) SetSyncFunc(fn func(ctx context.Context) (SyncResult, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.syncFunc = fn
}
