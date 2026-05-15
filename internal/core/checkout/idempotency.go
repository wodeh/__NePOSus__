package checkout

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const (
	idempotencyKeyPrefix = "idempotency:"
	idempotencyKeyTTL    = 24 * time.Hour
)

// ErrIdempotencyKeyExists is returned when a duplicate idempotency key is detected.
var ErrIdempotencyKeyExists = errors.New("duplicate idempotency key: request already processed")

// ErrIdempotencyKeyLocked is returned when another request is currently processing the same key.
var ErrIdempotencyKeyLocked = errors.New("idempotency key is being processed by another request")

// IdempotencyStore handles idempotency key storage and retrieval.
type IdempotencyStore interface {
	// CheckAndSet attempts to set the key if it doesn't exist. Returns true if newly set.
	CheckAndSet(ctx context.Context, key string, value *IdempotencyEntry) (bool, error)
	// Get retrieves an existing idempotency entry.
	Get(ctx context.Context, key string) (*IdempotencyEntry, error)
	// Lock acquires a distributed lock for processing.
	Lock(ctx context.Context, key string) (bool, error)
	// Unlock releases the distributed lock.
	Unlock(ctx context.Context, key string) error
	// Update updates an existing idempotency entry with the response.
	Update(ctx context.Context, key string, value *IdempotencyEntry) error
	// Delete removes an idempotency key (primarily for testing).
	Delete(ctx context.Context, key string) error
}

// IdempotencyEntry stores the result of a processed request.
type IdempotencyEntry struct {
	Key         string          `json:"key"`
	Status      string          `json:"status"`       // processing, completed, failed
	RequestHash string          `json:"request_hash"` // hash of the request body
	Response    json.RawMessage `json:"response,omitempty"`
	TenantID    string          `json:"tenant_id"`
	CreatedAt   time.Time       `json:"created_at"`
	CompletedAt *time.Time      `json:"completed_at,omitempty"`
	ExpiresAt   time.Time       `json:"expires_at"`
}

// RedisIdempotencyStore implements IdempotencyStore using Redis.
type RedisIdempotencyStore struct {
	redis  *redis.Client
	logger *zap.Logger
	lockTTL time.Duration
}

// NewRedisIdempotencyStore creates a new Redis-based idempotency store.
func NewRedisIdempotencyStore(redisClient *redis.Client, logger *zap.Logger) *RedisIdempotencyStore {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &RedisIdempotencyStore{
		redis:   redisClient,
		logger:  logger,
		lockTTL: 30 * time.Second,
	}
}

// CheckAndSet attempts to set the idempotency key if it doesn't exist.
// Returns true if the key was newly created, false if it already exists.
func (s *RedisIdempotencyStore) CheckAndSet(ctx context.Context, key string, value *IdempotencyEntry) (bool, error) {
	if key == "" {
		return false, errors.New("idempotency key cannot be empty")
	}

	redisKey := idempotencyKeyPrefix + key
	lockKey := redisKey + ":lock"

	// Try to acquire lock first
	lockAcquired, err := s.Lock(ctx, key)
	if err != nil {
		return false, fmt.Errorf("failed to acquire lock: %w", err)
	}
	if !lockAcquired {
		// Another request is processing this key
		return false, ErrIdempotencyKeyLocked
	}
	defer func() {
		if err := s.Unlock(ctx, key); err != nil {
			s.logger.Warn("failed to release idempotency lock", zap.Error(err))
		}
	}()

	// Check if key already exists
	exists, err := s.redis.Exists(ctx, redisKey).Result()
	if err != nil {
		return false, fmt.Errorf("failed to check key existence: %w", err)
	}

	if exists > 0 {
		// Key exists - check its status
		entry, err := s.Get(ctx, key)
		if err != nil {
			return false, fmt.Errorf("failed to get existing entry: %w", err)
		}

		switch entry.Status {
		case "processing":
			return false, ErrIdempotencyKeyLocked
		case "completed":
			return false, ErrIdempotencyKeyExists
		case "failed":
			// Previous attempt failed - allow retry by deleting and re-creating
			if err := s.redis.Del(ctx, redisKey).Err(); err != nil {
				return false, fmt.Errorf("failed to clear failed entry: %w", err)
			}
			// Fall through to create new entry
		default:
			return false, ErrIdempotencyKeyExists
		}
	}

	// Create new entry
	value.CreatedAt = time.Now().UTC()
	value.ExpiresAt = time.Now().UTC().Add(idempotencyKeyTTL)
	if value.Status == "" {
		value.Status = "processing"
	}

	data, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("failed to marshal idempotency entry: %w", err)
	}

	if err := s.redis.Set(ctx, redisKey, string(data), idempotencyKeyTTL).Err(); err != nil {
		return false, fmt.Errorf("failed to store idempotency entry: %w", err)
	}

	s.logger.Debug("idempotency key created",
		zap.String("key", key),
		zap.String("status", value.Status),
	)

	return true, nil
}

// Get retrieves an existing idempotency entry from Redis.
func (s *RedisIdempotencyStore) Get(ctx context.Context, key string) (*IdempotencyEntry, error) {
	if key == "" {
		return nil, errors.New("idempotency key cannot be empty")
	}

	redisKey := idempotencyKeyPrefix + key
	data, err := s.redis.Get(ctx, redisKey).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, errors.New("idempotency key not found")
		}
		return nil, fmt.Errorf("failed to get idempotency entry: %w", err)
	}

	var entry IdempotencyEntry
	if err := json.Unmarshal([]byte(data), &entry); err != nil {
		return nil, fmt.Errorf("failed to unmarshal idempotency entry: %w", err)
	}

	return &entry, nil
}

// Lock acquires a distributed lock for an idempotency key.
func (s *RedisIdempotencyStore) Lock(ctx context.Context, key string) (bool, error) {
	lockKey := idempotencyKeyPrefix + key + ":lock"
	acquired, err := s.redis.SetNX(ctx, lockKey, "1", s.lockTTL).Result()
	if err != nil {
		return false, fmt.Errorf("failed to acquire lock: %w", err)
	}
	return acquired, nil
}

// Unlock releases the distributed lock for an idempotency key.
func (s *RedisIdempotencyStore) Unlock(ctx context.Context, key string) error {
	lockKey := idempotencyKeyPrefix + key + ":lock"
	if err := s.redis.Del(ctx, lockKey).Err(); err != nil {
		return fmt.Errorf("failed to release lock: %w", err)
	}
	return nil
}

// Update updates an existing idempotency entry with the processing result.
func (s *RedisIdempotencyStore) Update(ctx context.Context, key string, value *IdempotencyEntry) error {
	if key == "" {
		return errors.New("idempotency key cannot be empty")
	}

	redisKey := idempotencyKeyPrefix + key

	now := time.Now().UTC()
	value.CompletedAt = &now

	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("failed to marshal idempotency entry: %w", err)
	}

	// Extend TTL when updating to ensure completed entries are retained
	if err := s.redis.Set(ctx, redisKey, string(data), idempotencyKeyTTL).Err(); err != nil {
		return fmt.Errorf("failed to update idempotency entry: %w", err)
	}

	s.logger.Debug("idempotency key updated",
		zap.String("key", key),
		zap.String("status", value.Status),
	)

	return nil
}

// Delete removes an idempotency key from Redis.
func (s *RedisIdempotencyStore) Delete(ctx context.Context, key string) error {
	if key == "" {
		return errors.New("idempotency key cannot be empty")
	}

	redisKey := idempotencyKeyPrefix + key
	lockKey := redisKey + ":lock"

	pipe := s.redis.Pipeline()
	pipe.Del(ctx, redisKey)
	pipe.Del(ctx, lockKey)
	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to delete idempotency key: %w", err)
	}

	return nil
}

// IdempotencyService provides high-level idempotency handling.
type IdempotencyService struct {
	store  IdempotencyStore
	logger *zap.Logger
}

// NewIdempotencyService creates a new IdempotencyService.
func NewIdempotencyService(store IdempotencyStore, logger *zap.Logger) *IdempotencyService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &IdempotencyService{
		store:  store,
		logger: logger,
	}
}

// Process executes a function with idempotency protection.
// If the key already exists with a completed result, it returns the cached response.
// If the key is being processed by another request, it returns ErrIdempotencyKeyLocked.
func (s *IdempotencyService) Process(ctx context.Context, key, tenantID, requestHash string, fn func() (interface{}, error)) (interface{}, error) {
	if key == "" {
		return nil, errors.New("idempotency key is required")
	}

	// Attempt to create the idempotency entry
	entry := &IdempotencyEntry{
		Key:         key,
		Status:      "processing",
		RequestHash: requestHash,
		TenantID:    tenantID,
	}

	created, err := s.store.CheckAndSet(ctx, key, entry)
	if err != nil {
		// If the key already exists, check if it has a completed response
		if errors.Is(err, ErrIdempotencyKeyExists) {
			existingEntry, getErr := s.store.Get(ctx, key)
			if getErr == nil && existingEntry.Status == "completed" && existingEntry.Response != nil {
				s.logger.Debug("returning cached idempotency response", zap.String("key", key))
				return existingEntry.Response, nil
			}
			return nil, err
		}
		if errors.Is(err, ErrIdempotencyKeyLocked) {
			return nil, err
		}
		return nil, fmt.Errorf("idempotency check failed: %w", err)
	}

	if !created {
		// Key already existed and we got a cached response or error above
		return nil, ErrIdempotencyKeyExists
	}

	// Execute the actual function
	result, fnErr := fn()

	// Update the entry with the result
	if fnErr != nil {
		entry.Status = "failed"
		errorJSON, _ := json.Marshal(map[string]string{"error": fnErr.Error()})
		entry.Response = errorJSON
		if updateErr := s.store.Update(ctx, key, entry); updateErr != nil {
			s.logger.Error("failed to update idempotency entry with error",
				zap.String("key", key), zap.Error(updateErr))
		}
		return nil, fnErr
	}

	// Success - store the response
	entry.Status = "completed"
	responseJSON, err := json.Marshal(result)
	if err != nil {
		s.logger.Error("failed to marshal response for idempotency cache",
			zap.String("key", key), zap.Error(err))
		responseJSON = []byte("{}")
	}
	entry.Response = responseJSON

	if err := s.store.Update(ctx, key, entry); err != nil {
		s.logger.Error("failed to update idempotency entry with success",
			zap.String("key", key), zap.Error(err))
		// Don't fail the request because caching failed
	}

	return result, nil
}

// GetEntry retrieves an existing idempotency entry.
func (s *IdempotencyService) GetEntry(ctx context.Context, key string) (*IdempotencyEntry, error) {
	return s.store.Get(ctx, key)
}

// CleanupExpired removes expired idempotency keys.
// Note: Redis handles TTL expiration automatically.
func (s *IdempotencyService) CleanupExpired(ctx context.Context) error {
	s.logger.Debug("idempotency cleanup - Redis handles TTL expiration automatically")
	return nil
}
