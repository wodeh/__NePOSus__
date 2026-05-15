// Package sync provides offline synchronization queue and conflict resolution.
package sync

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Worker handles background synchronization of queued items.
type Worker struct {
	mu       sync.RWMutex
	queue    QueueService
	syncer   Syncer
	network  NetworkDetector
	resolver *ConflictResolver
	logger   *zap.Logger
	interval time.Duration
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	running  bool

	// Progress reporting
	progressMu    sync.RWMutex
	lastResult    *BatchResult
	progressCbs   []func(BatchResult)

	// Configuration
	batchSize     int
	maxRetries    int
}

// BatchResult reports the outcome of a single batch processing run.
type BatchResult struct {
	Processed    int
	Failed       int
	Timestamp    time.Time
	Duration     time.Duration
	Errors       []string
}

// NewWorker creates a new sync worker.
func NewWorker(queue QueueService, syncer Syncer, network NetworkDetector, resolver *ConflictResolver, logger *zap.Logger) *Worker {
	return &Worker{
		queue:      queue,
		syncer:     syncer,
		network:    network,
		resolver:   resolver,
		logger:     logger.With(zap.String("component", "sync_worker")),
		interval:   30 * time.Second,
		batchSize:  50,
		maxRetries: 5,
		progressCbs: make([]func(BatchResult), 0),
	}
}

// Start begins the background sync worker using a ticker loop.
func (w *Worker) Start(ctx context.Context) {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		w.logger.Warn("sync worker already running")
		return
	}

	ctx, w.cancel = context.WithCancel(ctx)
	w.running = true
	w.mu.Unlock()

	w.wg.Add(1)
	go w.loop(ctx)

	w.logger.Info("sync worker started",
		zap.Duration("interval", w.interval),
		zap.Int("batch_size", w.batchSize),
	)
}

// Stop gracefully stops the sync worker.
func (w *Worker) Stop() {
	w.mu.Lock()
	if w.cancel != nil {
		w.cancel()
	}
	w.running = false
	w.mu.Unlock()

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		w.logger.Info("sync worker stopped")
	case <-time.After(10 * time.Second):
		w.logger.Warn("sync worker did not stop in time")
	}
}

// loop is the main worker loop that runs on a ticker.
func (w *Worker) loop(ctx context.Context) {
	defer w.wg.Done()

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	// Run immediately on start
	w.runOnce(ctx)

	for {
		select {
		case <-ctx.Done():
			w.logger.Info("sync worker loop stopped")
			return
		case <-ticker.C:
		}

		w.runOnce(ctx)
	}
}

// runOnce performs a single sync cycle.
func (w *Worker) runOnce(ctx context.Context) {
	start := time.Now()

	// Check network connectivity
	if !w.network.IsOnline() {
		w.logger.Debug("network offline, skipping sync cycle")
		return
	}

	w.logger.Debug("starting sync cycle")

	processed, failed := w.processBatch(ctx)

	duration := time.Since(start)

	result := BatchResult{
		Processed: processed,
		Failed:    failed,
		Timestamp: time.Now().UTC(),
		Duration:  duration,
	}

	w.progressMu.Lock()
	w.lastResult = &result
	progressCbs := make([]func(BatchResult), len(w.progressCbs))
	copy(progressCbs, w.progressCbs)
	w.progressMu.Unlock()

	// Report progress to callbacks
	for _, cb := range progressCbs {
		go cb(result)
	}

	w.logger.Info("sync cycle completed",
		zap.Int("processed", processed),
		zap.Int("failed", failed),
		zap.Duration("duration", duration),
	)
}

// processBatch dequeues items, syncs them, and reports results.
// Returns (processed count, failed count).
func (w *Worker) processBatch(ctx context.Context) (processed, failed int) {
	// Dequeue pending items up to batch size
	items, err := w.queue.Dequeue(ctx, w.batchSize)
	if err != nil {
		w.logger.Error("failed to dequeue items", zap.Error(err))
		return 0, 0
	}

	if len(items) == 0 {
		w.logger.Debug("no pending items to process")
		return 0, 0
	}

	w.logger.Info("processing batch", zap.Int("count", len(items)))

	// Mark all items as processing
	for _, item := range items {
		if err := w.queue.MarkProcessing(ctx, item.ID); err != nil {
			w.logger.Warn("failed to mark item processing",
				zap.String("id", item.ID),
				zap.Error(err),
			)
		}
	}

	// Push items to server
	pushResult, err := w.syncer.Push(ctx, items)
	if err != nil {
		w.logger.Error("push failed", zap.Error(err))
		// Mark all as failed
		for _, item := range items {
			if markErr := w.queue.MarkFailed(ctx, item.ID, err.Error()); markErr != nil {
				w.logger.Warn("failed to mark item failed", zap.String("id", item.ID), zap.Error(markErr))
			}
			failed++
		}
		return 0, failed
	}

	// Process each item's result
	acceptedSet := make(map[string]bool)
	for _, id := range pushResult.Accepted {
		acceptedSet[id] = true
	}

	rejectedSet := make(map[string]bool)
	for _, id := range pushResult.Rejected {
		rejectedSet[id] = true
	}

	for _, item := range items {
		if acceptedSet[item.ID] {
			// Successfully synced
			if err := w.queue.MarkCompleted(ctx, item.ID); err != nil {
				w.logger.Warn("failed to mark item completed", zap.String("id", item.ID), zap.Error(err))
			}
			processed++
		} else if rejectedSet[item.ID] {
			// Server rejected - mark as failed
			if err := w.queue.MarkFailed(ctx, item.ID, "server rejected the change"); err != nil {
				w.logger.Warn("failed to mark item failed", zap.String("id", item.ID), zap.Error(err))
			}
			failed++
		} else {
			// Check if this item had a conflict
			conflictResolved := false
			for _, conflict := range pushResult.Conflicts {
				if conflict.ItemID == item.ID {
					conflictResolved = true
					break
				}
			}

			if conflictResolved {
				// Conflict was resolved - mark as completed
				if err := w.queue.MarkCompleted(ctx, item.ID); err != nil {
					w.logger.Warn("failed to mark conflict-resolved item completed", zap.String("id", item.ID), zap.Error(err))
				}
				processed++
			} else {
				// Unknown status - mark as failed for retry
				if err := w.queue.MarkFailed(ctx, item.ID, "unknown push result"); err != nil {
					w.logger.Warn("failed to mark item failed", zap.String("id", item.ID), zap.Error(err))
				}
				failed++
			}
		}
	}

	// After pushing local changes, pull server changes
	if _, err := w.syncer.Pull(ctx, time.Now().UTC().Add(-24*time.Hour)); err != nil {
		w.logger.Warn("pull after push failed", zap.Error(err))
	}

	return processed, failed
}

// GetLastResult returns the result of the most recent batch processing.
func (w *Worker) GetLastResult() *BatchResult {
	w.progressMu.RLock()
	defer w.progressMu.RUnlock()
	if w.lastResult == nil {
		return nil
	}
	result := *w.lastResult
	return &result
}

// OnProgress registers a callback for batch completion events.
func (w *Worker) OnProgress(callback func(BatchResult)) {
	w.progressMu.Lock()
	defer w.progressMu.Unlock()
	w.progressCbs = append(w.progressCbs, callback)
}

// SetInterval changes the sync interval at runtime.
func (w *Worker) SetInterval(interval time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.interval = interval
	w.logger.Info("sync interval updated", zap.Duration("interval", interval))
}

// SetBatchSize changes the batch size at runtime.
func (w *Worker) SetBatchSize(size int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.batchSize = size
	w.logger.Info("batch size updated", zap.Int("batch_size", size))
}

// IsRunning returns true if the worker is currently running.
func (w *Worker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

// ForceSync triggers an immediate sync cycle.
func (w *Worker) ForceSync(ctx context.Context) (BatchResult, error) {
	if !w.network.IsOnline() {
		return BatchResult{}, fmt.Errorf("network offline")
	}

	start := time.Now()
	processed, failed := w.processBatch(ctx)

	result := BatchResult{
		Processed: processed,
		Failed:    failed,
		Timestamp: time.Now().UTC(),
		Duration:  time.Since(start),
	}

	return result, nil
}
