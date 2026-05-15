package pms

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"
)

// GuestRepository abstracts persistence for guest records.
type GuestRepository interface {
	GetByID(ctx context.Context, id string) (*Guest, error)
	GetByPMSReference(ctx context.Context, pmsRef string) (*Guest, error)
	GetByRoom(ctx context.Context, roomNumber string) (*Guest, error)
	Search(ctx context.Context, filter GuestFilter) ([]Guest, int, error)
	Upsert(ctx context.Context, guest *Guest) error
	UpdateSyncTime(ctx context.Context, guestID string, t time.Time) error
	GetLastSyncTime(ctx context.Context) (*time.Time, error)
}

// GuestService handles guest lookup, search, and periodic sync from the PMS.
type GuestService struct {
	adapter    Adapter
	repo       GuestRepository
	logger     *zap.Logger
	syncTicker *time.Ticker
	stopCh     chan struct{}
}

// NewGuestService creates a GuestService and starts the background sync ticker.
func NewGuestService(adapter Adapter, repo GuestRepository, logger *zap.Logger, syncInterval time.Duration) *GuestService {
	gs := &GuestService{
		adapter: adapter,
		repo:    repo,
		logger:  logger,
		stopCh:  make(chan struct{}),
	}

	if syncInterval > 0 {
		gs.syncTicker = time.NewTicker(syncInterval)
		go gs.backgroundSync(syncInterval)
	}

	return gs
}

// Stop halts the background sync goroutine.
func (s *GuestService) Stop() {
	if s.syncTicker != nil {
		s.syncTicker.Stop()
	}
	close(s.stopCh)
}

// GetGuestByRoom returns the currently checked-in guest for a room.
func (s *GuestService) GetGuestByRoom(ctx context.Context, roomNumber string) (*Guest, error) {
	if roomNumber == "" {
		return nil, fmt.Errorf("%w: room number is required", ErrGuestNotFound)
	}

	// Try local cache first.
	guest, err := s.repo.GetByRoom(ctx, roomNumber)
	if err == nil && guest != nil && guest.IsActive() {
		s.logger.Debug("guest cache hit", zap.String("room", roomNumber), zap.String("guest_id", guest.ID))
		return guest, nil
	}

	// Fallback to PMS.
	guest, err = s.adapter.GetGuestByRoom(ctx, roomNumber)
	if err != nil {
		s.logger.Error("failed to get guest by room from PMS", zap.Error(err), zap.String("room", roomNumber))
		return nil, fmt.Errorf("get guest by room %s: %w", roomNumber, err)
	}

	// Persist to local cache.
	if upsertErr := s.repo.Upsert(ctx, guest); upsertErr != nil {
		s.logger.Warn("failed to cache guest", zap.Error(upsertErr), zap.String("guest_id", guest.ID))
	}

	return guest, nil
}

// SearchGuests performs a fuzzy search across cached guests and falls back to PMS.
func (s *GuestService) SearchGuests(ctx context.Context, filter GuestFilter) ([]Guest, int, error) {
	// Search local cache first.
	guests, count, err := s.repo.Search(ctx, filter)
	if err == nil && count > 0 {
		s.logger.Debug("guest search cache hit", zap.Int("count", count))
		return guests, count, nil
	}

	// Fallback to PMS search.
	guests, count, err = s.adapter.SearchGuests(ctx, filter)
	if err != nil {
		s.logger.Error("guest search from PMS failed", zap.Error(err))
		return nil, 0, fmt.Errorf("search guests: %w", err)
	}

	// Cache results.
	for i := range guests {
		if upsertErr := s.repo.Upsert(ctx, &guests[i]); upsertErr != nil {
			s.logger.Warn("failed to cache searched guest", zap.Error(upsertErr))
		}
	}

	return guests, count, nil
}

// SearchGuestsByName searches guests by name (first or last).
func (s *GuestService) SearchGuestsByName(ctx context.Context, name string) ([]Guest, int, error) {
	if strings.TrimSpace(name) == "" {
		return nil, 0, fmt.Errorf("search name cannot be empty")
	}
	return s.SearchGuests(ctx, GuestFilter{
		Name:  name,
		Limit: 50,
	})
}

// SearchGuestsByEmail searches guests by email address.
func (s *GuestService) SearchGuestsByEmail(ctx context.Context, email string) ([]Guest, int, error) {
	if strings.TrimSpace(email) == "" {
		return nil, 0, fmt.Errorf("search email cannot be empty")
	}
	return s.SearchGuests(ctx, GuestFilter{
		Email: email,
		Limit: 20,
	})
}

// SyncGuestsNow triggers an immediate incremental sync from the PMS.
func (s *GuestService) SyncGuestsNow(ctx context.Context, incremental bool) (*SyncProgress, error) {
	progressCh := make(chan SyncProgress, 10)

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.adapter.SyncGuests(ctx, incremental, progressCh)
	}()

	var final SyncProgress
	for prog := range progressCh {
		final = prog
		s.logger.Debug("sync progress",
			zap.Int("processed", prog.Processed),
			zap.Int("inserted", prog.Inserted),
			zap.Int("updated", prog.Updated),
			zap.Int("failed", prog.Failed),
			zap.String("status", prog.Status),
		)
	}

	if err := <-errCh; err != nil {
		s.logger.Error("guest sync failed", zap.Error(err))
		return &final, fmt.Errorf("guest sync: %w", err)
	}

	s.logger.Info("guest sync completed",
		zap.Int("total", final.TotalRecords),
		zap.Int("inserted", final.Inserted),
		zap.Int("updated", final.Updated),
	)
	return &final, nil
}

// backgroundSync runs periodic incremental syncs.
func (s *GuestService) backgroundSync(interval time.Duration) {
	s.logger.Info("starting background guest sync", zap.Duration("interval", interval))
	for {
		select {
		case <-s.syncTicker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			_, err := s.SyncGuestsNow(ctx, true)
			if err != nil {
				s.logger.Error("background guest sync failed", zap.Error(err))
			}
			cancel()
		case <-s.stopCh:
			s.logger.Info("stopping background guest sync")
			return
		}
	}
}

// HandleGuestUpdate processes a CDC event for a guest update from the PMS.
func (s *GuestService) HandleGuestUpdate(ctx context.Context, pmsRef string, data map[string]interface{}) error {
	if pmsRef == "" {
		return fmt.Errorf("%w: pms_ref is required", ErrGuestNotFound)
	}

	// Try to fetch the full guest from PMS.
	filter := GuestFilter{Limit: 1}
	guests, _, err := s.adapter.SearchGuests(ctx, filter)
	if err != nil {
		return fmt.Errorf("handle guest update: %w", err)
	}

	// Update local cache if found.
	for _, g := range guests {
		if g.PMSReference == pmsRef {
			now := time.Now()
			g.LastSyncAt = &now
			if upsertErr := s.repo.Upsert(ctx, &g); upsertErr != nil {
				s.logger.Warn("failed to upsert guest from CDC", zap.Error(upsertErr))
			}
			s.logger.Info("guest updated from CDC", zap.String("pms_ref", pmsRef), zap.String("guest_id", g.ID))
			return nil
		}
	}

	return fmt.Errorf("%w: pms_ref=%s", ErrGuestNotFound, pmsRef)
}
