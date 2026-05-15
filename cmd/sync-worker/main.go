package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/nexus/pos/internal/config"
	"github.com/nexus/pos/internal/db"
	"github.com/nexus/pos/internal/core/sync"
)

func main() {
	// 1. Load configuration
	cfg, err := config.Load()
	if err != nil {
		panic("failed to load configuration: " + err.Error())
	}

	// 2. Initialize logger
	log := initSyncLogger(cfg.App.Environment)
	defer log.Sync()

	log.Info("starting NeXuS POS sync worker",
		zap.String("name", cfg.App.Name),
		zap.String("version", cfg.App.Version),
		zap.String("environment", cfg.App.Environment),
	)

	// 3. Connect to database (Redis)
	database, err := db.NewDatabase(cfg, log)
	if err != nil {
		log.Error("failed to connect to databases", zap.Error(err))
		os.Exit(1)
	}
	defer database.Close()

	// 4. Initialize sync services
	var (
		syncQueue   sync.QueueService   = &syncQueueStub{}
		syncWorker  sync.WorkerService  = &syncWorkerStub{log: log}
	)
	_ = syncQueue

	// 5. Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 6. Start worker
	if err := syncWorker.Start(ctx); err != nil {
		log.Error("failed to start sync worker", zap.Error(err))
		os.Exit(1)
	}

	log.Info("sync worker started",
		zap.Duration("interval", cfg.Sync.Interval),
		zap.Int("batch_size", cfg.Sync.BatchSize),
	)

	// 7. Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	sig := <-quit
	log.Info("shutdown signal received", zap.String("signal", sig.String()))

	// 8. Graceful shutdown
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	cancel() // Cancel main context

	if err := syncWorker.Stop(); err != nil {
		log.Error("error stopping sync worker", zap.Error(err))
	}

	// Wait for worker to finish or timeout
	select {
	case <-shutdownCtx.Done():
		log.Warn("shutdown timed out")
	case <-time.After(100 * time.Millisecond):
		// Worker stopped cleanly
	}

	log.Info("sync worker stopped gracefully")
}

func initSyncLogger(env string) *zap.Logger {
	var cfg zap.Config
	if env == "production" {
		cfg = zap.NewProductionConfig()
		cfg.EncoderConfig.TimeKey = "timestamp"
		cfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	} else {
		cfg = zap.NewDevelopmentConfig()
		cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	}

	logger, err := cfg.Build()
	if err != nil {
		panic("failed to initialize logger: " + err.Error())
	}
	return logger
}

// syncQueueStub is a minimal implementation of sync.QueueService for the worker.
type syncQueueStub struct{}

func (s *syncQueueStub) Enqueue(ctx context.Context, tenantID string, item sync.SyncItem) (*sync.SyncItem, error) {
	return &sync.SyncItem{ID: "sync-1", TenantID: tenantID}, nil
}
func (s *syncQueueStub) Dequeue(ctx context.Context, tenantID string, limit int) ([]sync.SyncItem, error) {
	return []sync.SyncItem{}, nil
}
func (s *syncQueueStub) GetQueue(ctx context.Context, tenantID string, status string, page, pageSize int) ([]sync.SyncItem, int64, error) {
	return []sync.SyncItem{}, 0, nil
}
func (s *syncQueueStub) GetQueueStats(ctx context.Context, tenantID string) (*sync.QueueStats, error) {
	return &sync.QueueStats{Total: 0, Pending: 0, Completed: 0, Failed: 0}, nil
}
func (s *syncQueueStub) ProcessItem(ctx context.Context, tenantID, itemID string) error { return nil }
func (s *syncQueueStub) RetryItem(ctx context.Context, tenantID, itemID string) error   { return nil }
func (s *syncQueueStub) GetFailedItems(ctx context.Context, tenantID string, page, pageSize int) ([]sync.SyncItem, int64, error) {
	return []sync.SyncItem{}, 0, nil
}

// syncWorkerStub is a minimal implementation of sync.WorkerService.
type syncWorkerStub struct {
	log     *zap.Logger
	status  sync.WorkerStatus
	cancel  context.CancelFunc
	running bool
}

func (w *syncWorkerStub) Start(ctx context.Context) error {
	w.running = true
	w.status = sync.WorkerStatus{Running: true, Processed: 0, Failed: 0}

	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				w.log.Info("worker loop exiting")
				return
			case <-ticker.C:
				w.log.Info("worker processing batch")
				w.status.Processed += 1
			}
		}
	}()

	w.log.Info("sync worker started")
	return nil
}

func (w *syncWorkerStub) Stop() error {
	w.running = false
	w.status.Running = false
	w.log.Info("sync worker stopped")
	return nil
}

func (w *syncWorkerStub) GetStatus() sync.WorkerStatus {
	return w.status
}
