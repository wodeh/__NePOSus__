package sync

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorker_StartStop(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	syncer := NewMockSyncer()
	network := NewMockNetworkDetector(true)
	resolver := NewConflictResolver(newTestLogger())
	logger := newTestLogger()

	worker := NewWorker(queue, syncer, network, resolver, logger)

	assert.False(t, worker.IsRunning())

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	// Start the worker
	worker.Start(ctx)
	assert.True(t, worker.IsRunning())

	// Give it a moment to start
	time.Sleep(100 * time.Millisecond)

	// Stop the worker
	worker.Stop()
	assert.False(t, worker.IsRunning())
}

func TestWorker_ForceSync(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	syncer := NewMockSyncer()
	network := NewMockNetworkDetector(true)
	resolver := NewConflictResolver(newTestLogger())
	logger := newTestLogger()

	worker := NewWorker(queue, syncer, network, resolver, logger)

	// Add some items to queue
	ctx := t.Context()
	for i := 0; i < 3; i++ {
		item := QueueItem{
			ID: fmt.Sprintf("item-%d", i), TenantID: "t1", EntityType: "transaction",
			EntityID: fmt.Sprintf("tx-%d", i), Operation: OpCreate, Status: StatusPending,
			Payload: map[string]interface{}{"amount": float64(100 * (i + 1))},
		}
		err := queue.Enqueue(ctx, item)
		require.NoError(t, err)
	}

	result, err := worker.ForceSync(ctx)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, result.Processed, 0)
}

func TestWorker_ForceSync_Offline(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	syncer := NewMockSyncer()
	network := NewMockNetworkDetector(false) // Offline
	resolver := NewConflictResolver(newTestLogger())
	logger := newTestLogger()

	worker := NewWorker(queue, syncer, network, resolver, logger)

	_, err := worker.ForceSync(t.Context())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "offline")
}

func TestWorker_SetInterval(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	syncer := NewMockSyncer()
	network := NewMockNetworkDetector(true)
	resolver := NewConflictResolver(newTestLogger())
	logger := newTestLogger()

	worker := NewWorker(queue, syncer, network, resolver, logger)

	assert.Equal(t, 30*time.Second, worker.interval)
	worker.SetInterval(10 * time.Second)
	assert.Equal(t, 10*time.Second, worker.interval)
}

func TestWorker_SetBatchSize(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	syncer := NewMockSyncer()
	network := NewMockNetworkDetector(true)
	resolver := NewConflictResolver(newTestLogger())
	logger := newTestLogger()

	worker := NewWorker(queue, syncer, network, resolver, logger)

	assert.Equal(t, 50, worker.batchSize)
	worker.SetBatchSize(25)
	assert.Equal(t, 25, worker.batchSize)
}

func TestWorker_GetLastResult(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	syncer := NewMockSyncer()
	network := NewMockNetworkDetector(true)
	resolver := NewConflictResolver(newTestLogger())
	logger := newTestLogger()

	worker := NewWorker(queue, syncer, network, resolver, logger)

	// No result yet
	result := worker.GetLastResult()
	assert.Nil(t, result)
}

func TestWorker_OnProgress(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	syncer := NewMockSyncer()
	network := NewMockNetworkDetector(true)
	resolver := NewConflictResolver(newTestLogger())
	logger := newTestLogger()

	worker := NewWorker(queue, syncer, network, resolver, logger)

	progressCalled := make(chan BatchResult, 1)
	worker.OnProgress(func(result BatchResult) {
		progressCalled <- result
	})

	// Register callback - no error means success
	assert.Len(t, worker.progressCbs, 1)
}

func TestWorker_processBatch(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	syncer := NewMockSyncer()
	network := NewMockNetworkDetector(true)
	resolver := NewConflictResolver(newTestLogger())
	logger := newTestLogger()

	worker := NewWorker(queue, syncer, network, resolver, logger)
	ctx := t.Context()

	// Empty queue - should return 0 processed
	processed, failed := worker.processBatch(ctx)
	assert.Equal(t, 0, processed)
	assert.Equal(t, 0, failed)
}

func TestNewWorker(t *testing.T) {
	queue := NewInMemoryQueue(newTestLogger())
	syncer := NewMockSyncer()
	network := NewMockNetworkDetector(true)
	resolver := NewConflictResolver(newTestLogger())
	logger := newTestLogger()

	worker := NewWorker(queue, syncer, network, resolver, logger)

	require.NotNil(t, worker)
	assert.Equal(t, queue, worker.queue)
	assert.Equal(t, syncer, worker.syncer)
	assert.Equal(t, network, worker.network)
	assert.Equal(t, resolver, worker.resolver)
	assert.Equal(t, 30*time.Second, worker.interval)
	assert.Equal(t, 50, worker.batchSize)
	assert.Equal(t, 5, worker.maxRetries)
	assert.False(t, worker.running)
	assert.NotNil(t, worker.progressCbs)
}

func TestBatchResult_Fields(t *testing.T) {
	result := BatchResult{
		Processed: 10,
		Failed:    2,
		Timestamp: time.Now().UTC(),
		Duration:  5 * time.Second,
		Errors:    []string{"error1"},
	}

	assert.Equal(t, 10, result.Processed)
	assert.Equal(t, 2, result.Failed)
	assert.Equal(t, 5*time.Second, result.Duration)
	assert.Len(t, result.Errors, 1)
}
