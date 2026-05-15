package pms

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
)

// OutletRepository abstracts persistence for outlet configuration.
type OutletRepository interface {
	GetByID(ctx context.Context, id string) (*Outlet, error)
	GetByProperty(ctx context.Context, propertyID string) ([]Outlet, error)
	GetByType(ctx context.Context, propertyID string, outletType OutletType) ([]Outlet, error)
	GetRevenueCodeMappings(ctx context.Context, outletID string) ([]RevenueCodeMapping, error)
	Upsert(ctx context.Context, outlet *Outlet) error
}

// OutletService manages outlet configuration and revenue code mappings.
type OutletService struct {
	repo   OutletRepository
	logger *zap.Logger
	mu     sync.RWMutex
	cache  map[string]*Outlet
}

// NewOutletService creates a new OutletService with an in-memory cache.
func NewOutletService(repo OutletRepository, logger *zap.Logger) *OutletService {
	return &OutletService{
		repo:   repo,
		logger: logger,
		cache:  make(map[string]*Outlet),
	}
}

// GetOutlet retrieves an outlet by ID, using the cache if available.
func (s *OutletService) GetOutlet(ctx context.Context, outletID string) (*Outlet, error) {
	s.mu.RLock()
	if cached, ok := s.cache[outletID]; ok {
		s.mu.RUnlock()
		return cached, nil
	}
	s.mu.RUnlock()

	outlet, err := s.repo.GetByID(ctx, outletID)
	if err != nil {
		return nil, fmt.Errorf("get outlet %s: %w", outletID, err)
	}
	if outlet == nil {
		return nil, ErrOutletNotFound
	}

	s.mu.Lock()
	s.cache[outletID] = outlet
	s.mu.Unlock()

	return outlet, nil
}

// GetOutletsByProperty returns all outlets for a property.
func (s *OutletService) GetOutletsByProperty(ctx context.Context, propertyID string) ([]Outlet, error) {
	outlets, err := s.repo.GetByProperty(ctx, propertyID)
	if err != nil {
		return nil, fmt.Errorf("get outlets by property %s: %w", propertyID, err)
	}

	// Update cache.
	s.mu.Lock()
	for i := range outlets {
		s.cache[outlets[i].ID] = &outlets[i]
	}
	s.mu.Unlock()

	return outlets, nil
}

// GetOutletsByType returns all outlets of a given type for a property.
func (s *OutletService) GetOutletsByType(ctx context.Context, propertyID string, outletType OutletType) ([]Outlet, error) {
	outlets, err := s.repo.GetByType(ctx, propertyID, outletType)
	if err != nil {
		return nil, fmt.Errorf("get outlets by type %s/%s: %w", propertyID, outletType, err)
	}
	return outlets, nil
}

// GetRevenueCode resolves a local charge category to a PMS revenue code for an outlet.
func (s *OutletService) GetRevenueCode(ctx context.Context, outletID string, category ChargeCategory) (string, string, error) {
	mappings, err := s.repo.GetRevenueCodeMappings(ctx, outletID)
	if err != nil {
		return "", "", fmt.Errorf("get revenue code for outlet %s category %s: %w", outletID, category, err)
	}

	for _, m := range mappings {
		if m.Category == category {
			return m.PMSRevenueCode, m.PMSTaxCode, nil
		}
	}

	// Fallback to outlet-level defaults.
	outlet, err := s.GetOutlet(ctx, outletID)
	if err != nil {
		return "", "", err
	}

	if outlet.PMSRevenueCode == "" {
		return "", "", fmt.Errorf("%w: no revenue code mapping for outlet %s category %s", ErrInvalidOutletConfig, outletID, category)
	}

	return outlet.PMSRevenueCode, outlet.PMSTaxCode, nil
}

// RegisterOutlet creates or updates an outlet with revenue code mappings.
func (s *OutletService) RegisterOutlet(ctx context.Context, outlet *Outlet, mappings []RevenueCodeMapping) error {
	if outlet.Name == "" {
		return fmt.Errorf("%w: outlet name is required", ErrInvalidOutletConfig)
	}
	if outlet.PMSRevenueCode == "" {
		return fmt.Errorf("%w: PMS revenue code is required", ErrInvalidOutletConfig)
	}
	if outlet.PropertyID == "" {
		return fmt.Errorf("%w: property ID is required", ErrInvalidOutletConfig)
	}

	now := time.Now()
	if outlet.CreatedAt.IsZero() {
		outlet.CreatedAt = now
	}
	outlet.UpdatedAt = now

	if err := s.repo.Upsert(ctx, outlet); err != nil {
		return fmt.Errorf("register outlet: %w", err)
	}

	s.logger.Info("outlet registered",
		zap.String("outlet_id", outlet.ID),
		zap.String("name", outlet.Name),
		zap.String("type", string(outlet.Type)),
		zap.String("property_id", outlet.PropertyID),
	)

	// Update cache.
	s.mu.Lock()
	s.cache[outlet.ID] = outlet
	s.mu.Unlock()

	return nil
}

// InvalidateCache removes an outlet from the in-memory cache.
func (s *OutletService) InvalidateCache(outletID string) {
	s.mu.Lock()
	delete(s.cache, outletID)
	s.mu.Unlock()
}

// ClearCache wipes the entire outlet cache.
func (s *OutletService) ClearCache() {
	s.mu.Lock()
	s.cache = make(map[string]*Outlet)
	s.mu.Unlock()
}
