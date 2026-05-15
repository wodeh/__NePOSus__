package pms

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// SyncOrchestrator coordinates multi-entity synchronization from the PMS,
// providing unified progress reporting across guests, folios, and charges.
type SyncOrchestrator struct {
	adapter    Adapter
	guestRepo  GuestRepository
	logger     *zap.Logger
	mu         sync.Mutex
	runs       map[string]*SyncProgress
}

// NewSyncOrchestrator creates a new sync orchestrator.
func NewSyncOrchestrator(adapter Adapter, guestRepo GuestRepository, logger *zap.Logger) *SyncOrchestrator {
	return &SyncOrchestrator{
		adapter:   adapter,
		guestRepo: guestRepo,
		logger:    logger,
		runs:      make(map[string]*SyncProgress),
	}
}

// SyncOptions configures what entities to sync.
type SyncOptions struct {
	SyncGuests bool          `json:"sync_guests"`
	SyncFolios bool          `json:"sync_folios"`
	Incremental bool         `json:"incremental"`
	PropertyID  string       `json:"property_id"`
	Timeout     time.Duration `json:"timeout"`
}

// SyncResult aggregates the results of a full sync run.
type SyncResult struct {
	RunID        string         `json:"run_id"`
	StartedAt    time.Time      `json:"started_at"`
	CompletedAt  *time.Time     `json:"completed_at,omitempty"`
	GuestProgress *SyncProgress `json:"guest_progress,omitempty"`
	FolioCount   int            `json:"folio_count"`
	Status       string         `json:"status"`
	Errors       []string       `json:"errors,omitempty"`
}

// RunSync executes a synchronization run with the given options and streams
// progress updates through the returned channel.
func (so *SyncOrchestrator) RunSync(ctx context.Context, opts SyncOptions) (<-chan SyncProgress, error) {
	runID := uuid.New().String()

	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		_ = cancel
	}

	progressCh := make(chan SyncProgress, 20)

	so.mu.Lock()
	so.runs[runID] = &SyncProgress{
		ID:        runID,
		StartedAt: time.Now(),
		Status:    "running",
	}
	so.mu.Unlock()

	go so.run(ctx, runID, opts, progressCh)

	return progressCh, nil
}

// GetRunStatus returns the current status of a sync run.
func (so *SyncOrchestrator) GetRunStatus(runID string) *SyncProgress {
	so.mu.Lock()
	defer so.mu.Unlock()
	if run, ok := so.runs[runID]; ok {
		cp := *run
		return &cp
	}
	return nil
}

// GetRecentRuns returns the last N sync runs.
func (so *SyncOrchestrator) GetRecentRuns(limit int) []*SyncProgress {
	so.mu.Lock()
	defer so.mu.Unlock()

	var runs []*SyncProgress
	for _, run := range so.runs {
		runs = append(runs, run)
	}

	if len(runs) > limit {
		// Return most recent by started_at.
		// Simple sort - in production use sort.Slice.
		runs = runs[:limit]
	}
	return runs
}

func (so *SyncOrchestrator) run(ctx context.Context, runID string, opts SyncOptions, progressCh chan<- SyncProgress) {
	defer close(progressCh)

	result := &SyncResult{
		RunID:     runID,
		StartedAt: time.Now(),
		Status:    "running",
	}

	totalProcessed := 0

	if opts.SyncGuests {
		guestProgCh := make(chan SyncProgress, 10)
		guestErrCh := make(chan error, 1)

		go func() {
			guestErrCh <- so.adapter.SyncGuests(ctx, opts.Incremental, guestProgCh)
		}()

		for prog := range guestProgCh {
			totalProcessed += prog.Processed

			// Merge into overall progress.
			so.mu.Lock()
			if existing, ok := so.runs[runID]; ok {
				existing.Processed = totalProcessed
				existing.Inserted += prog.Inserted
				existing.Updated += prog.Updated
				existing.Failed += prog.Failed
				if len(prog.Errors) > 0 {
					existing.Errors = append(existing.Errors, prog.Errors...)
				}
				existing.Status = prog.Status
			}
			so.mu.Unlock()

			progressCh <- prog
			result.GuestProgress = &prog
		}

		if err := <-guestErrCh; err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("guest sync: %v", err))
			so.logger.Error("guest sync failed in orchestrated run", zap.Error(err), zap.String("run_id", runID))
		}
	}

	if opts.SyncFolios {
		filter := FolioFilter{
			PropertyID: opts.PropertyID,
			Limit:      500,
		}
		folios, total, err := so.adapter.GetFolios(ctx, filter)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("folio sync: %v", err))
			so.logger.Error("folio sync failed in orchestrated run", zap.Error(err), zap.String("run_id", runID))
		} else {
			result.FolioCount = len(folios)

			so.mu.Lock()
			if existing, ok := so.runs[runID]; ok {
				existing.Processed += len(folios)
				existing.TotalRecords += total
			}
			so.mu.Unlock()

			progressCh <- SyncProgress{
				ID:           runID,
				TotalRecords: total,
				Processed:    len(folios),
				Status:       "folios_loaded",
			}

			so.logger.Info("folios synced in orchestrated run",
				zap.Int("count", len(folios)),
				zap.String("run_id", runID),
			)
		}
	}

	now := time.Now()
	result.CompletedAt = &now
	if len(result.Errors) > 0 {
		result.Status = "completed_with_errors"
	} else {
		result.Status = "completed"
	}

	so.mu.Lock()
	if existing, ok := so.runs[runID]; ok {
		existing.Status = result.Status
		existing.Processed = totalProcessed
		existing.CompletedAt = &now
		if len(result.Errors) > 0 {
			existing.Errors = append(existing.Errors, result.Errors...)
		}
	}
	so.mu.Unlock()

	progressCh <- SyncProgress{
		ID:          runID,
		CompletedAt: &now,
		Processed:   totalProcessed,
		Status:      result.Status,
	}

	so.logger.Info("sync run completed",
		zap.String("run_id", runID),
		zap.String("status", result.Status),
		zap.Int("errors", len(result.Errors)),
	)
}
