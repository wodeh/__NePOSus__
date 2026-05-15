package retail

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// WarrantyRepository abstracts persistence for warranty records.
type WarrantyRepository interface {
	Create(ctx context.Context, warranty *Warranty) error
	GetByID(ctx context.Context, id string) (*Warranty, error)
	Search(ctx context.Context, filter WarrantyFilter) ([]Warranty, int, error)
	UpdateStatus(ctx context.Context, id string, status WarrantyStatus) error
	UpdateClaim(ctx context.Context, id string, claimedAt time.Time, reason string) error
	GetExpiringBefore(ctx context.Context, date time.Time, limit int) ([]Warranty, error)
}

// warrantyService implements warranty tracking with expiration alerts.
type warrantyService struct {
	repo   WarrantyRepository
	logger *zap.Logger
}

// newWarrantyService creates a new warranty tracking service.
func newWarrantyService(repo WarrantyRepository, logger *zap.Logger) *warrantyService {
	return &warrantyService{
		repo:   repo,
		logger: logger,
	}
}

// RegisterWarranty creates a new warranty record and computes the expiry date.
func (s *warrantyService) RegisterWarranty(ctx context.Context, warranty *Warranty) (*Warranty, error) {
	if warranty.ProductID == "" {
		return nil, fmt.Errorf("product_id is required")
	}
	if warranty.CustomerName == "" {
		return nil, fmt.Errorf("customer_name is required")
	}
	if warranty.TransactionID == "" {
		return nil, fmt.Errorf("transaction_id is required")
	}
	if warranty.DurationMonths <= 0 {
		return nil, fmt.Errorf("duration_months must be positive")
	}

	warranty.ID = uuid.New().String()
	warranty.Status = WarrantyStatusActive
	warranty.CreatedAt = time.Now()
	warranty.UpdatedAt = warranty.CreatedAt

	// Compute expiry from purchased date.
	warranty.ExpiresAt = warranty.PurchasedAt.AddDate(0, warranty.DurationMonths, 0)

	if warranty.Currency == "" {
		warranty.Currency = "USD"
	}

	if err := s.repo.Create(ctx, warranty); err != nil {
		return nil, fmt.Errorf("register warranty: %w", err)
	}

	s.logger.Info("warranty registered",
		zap.String("warranty_id", warranty.ID),
		zap.String("product_id", warranty.ProductID),
		zap.String("customer", warranty.CustomerName),
		zap.Time("expires_at", warranty.ExpiresAt),
	)

	return warranty, nil
}

// GetWarranty retrieves a warranty by ID.
func (s *warrantyService) GetWarranty(ctx context.Context, warrantyID string) (*Warranty, error) {
	warranty, err := s.repo.GetByID(ctx, warrantyID)
	if err != nil {
		return nil, fmt.Errorf("get warranty %s: %w", warrantyID, err)
	}
	if warranty == nil {
		return nil, fmt.Errorf("warranty %s not found", warrantyID)
	}

	// Auto-update status if expired.
	if warranty.Status == WarrantyStatusActive && warranty.IsExpired() {
		warranty.Status = WarrantyStatusExpired
		_ = s.repo.UpdateStatus(ctx, warrantyID, WarrantyStatusExpired)
	}

	return warranty, nil
}

// SearchWarranties searches warranties by customer, product, or status.
func (s *warrantyService) SearchWarranties(ctx context.Context, filter WarrantyFilter) ([]Warranty, int, error) {
	warranties, count, err := s.repo.Search(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("search warranties: %w", err)
	}

	// Auto-update expired statuses.
	now := time.Now()
	for i := range warranties {
		if warranties[i].Status == WarrantyStatusActive && now.After(warranties[i].ExpiresAt) {
			warranties[i].Status = WarrantyStatusExpired
			_ = s.repo.UpdateStatus(ctx, warranties[i].ID, WarrantyStatusExpired)
		}
	}

	return warranties, count, nil
}

// GetExpiringWarranties returns warranties nearing expiration within the given days.
func (s *warrantyService) GetExpiringWarranties(ctx context.Context, daysAhead int) ([]Warranty, error) {
	if daysAhead <= 0 {
		daysAhead = 30
	}

	cutoff := time.Now().AddDate(0, 0, daysAhead)

	warranties, err := s.repo.GetExpiringBefore(ctx, cutoff, 500)
	if err != nil {
		return nil, fmt.Errorf("get expiring warranties: %w", err)
	}

	var activeExpiring []Warranty
	now := time.Now()
	for _, w := range warranties {
		if w.Status == WarrantyStatusActive && w.ExpiresAt.After(now) {
			activeExpiring = append(activeExpiring, w)
		}
	}

	s.logger.Info("expiring warranties retrieved",
		zap.Int("days_ahead", daysAhead),
		zap.Int("count", len(activeExpiring)),
	)

	return activeExpiring, nil
}

// UpdateWarrantyStatus changes the warranty status.
func (s *warrantyService) UpdateWarrantyStatus(ctx context.Context, warrantyID string, status WarrantyStatus) (*Warranty, error) {
	warranty, err := s.repo.GetByID(ctx, warrantyID)
	if err != nil {
		return nil, fmt.Errorf("update warranty status: %w", err)
	}
	if warranty == nil {
		return nil, fmt.Errorf("warranty %s not found", warrantyID)
	}

	validTransitions := map[WarrantyStatus][]WarrantyStatus{
		WarrantyStatusActive:   {WarrantyStatusExpired, WarrantyStatusClaimed, WarrantyStatusVoid},
		WarrantyStatusPending:  {WarrantyStatusActive, WarrantyStatusVoid},
		WarrantyStatusExpired:  {WarrantyStatusClaimed},
		WarrantyStatusClaimed:  {},
		WarrantyStatusVoid:     {},
	}

	allowed, ok := validTransitions[warranty.Status]
	if !ok {
		return nil, fmt.Errorf("invalid status transition from %s to %s", warranty.Status, status)
	}

	valid := false
	for _, s := range allowed {
		if s == status {
			valid = true
			break
		}
	}
	if !valid && len(allowed) > 0 {
		return nil, fmt.Errorf("invalid status transition from %s to %s", warranty.Status, status)
	}

	warranty.Status = status
	warranty.UpdatedAt = time.Now()

	if err := s.repo.UpdateStatus(ctx, warrantyID, status); err != nil {
		return nil, fmt.Errorf("update warranty %s status: %w", warrantyID, err)
	}

	s.logger.Info("warranty status updated",
		zap.String("warranty_id", warrantyID),
		zap.String("new_status", string(status)),
	)

	return warranty, nil
}

// ClaimWarranty processes a warranty claim.
func (s *warrantyService) ClaimWarranty(ctx context.Context, warrantyID string, reason string) (*Warranty, error) {
	if reason == "" {
		return nil, fmt.Errorf("claim reason is required")
	}

	warranty, err := s.repo.GetByID(ctx, warrantyID)
	if err != nil {
		return nil, fmt.Errorf("claim warranty: %w", err)
	}
	if warranty == nil {
		return nil, fmt.Errorf("warranty %s not found", warrantyID)
	}

	if warranty.Status == WarrantyStatusClaimed {
		return nil, fmt.Errorf("warranty %s is already claimed", warrantyID)
	}
	if warranty.Status == WarrantyStatusVoid {
		return nil, fmt.Errorf("warranty %s has been voided", warrantyID)
	}
	if warranty.IsExpired() {
		warranty.Status = WarrantyStatusExpired
		_ = s.repo.UpdateStatus(ctx, warrantyID, WarrantyStatusExpired)
		return nil, fmt.Errorf("warranty %s has expired", warrantyID)
	}

	now := time.Now()
	warranty.Status = WarrantyStatusClaimed
	warranty.ClaimedAt = &now
	warranty.ClaimReason = reason
	warranty.ClaimStatus = "UNDER_REVIEW"
	warranty.UpdatedAt = now

	if err := s.repo.UpdateClaim(ctx, warrantyID, now, reason); err != nil {
		return nil, fmt.Errorf("process warranty claim %s: %w", warrantyID, err)
	}

	s.logger.Info("warranty claim submitted",
		zap.String("warranty_id", warrantyID),
		zap.String("reason", reason),
		zap.Time("claimed_at", now),
	)

	return warranty, nil
}

// GetWarrantyExpiryAlerts returns all active warranties grouped by alert level.
func (s *warrantyService) GetWarrantyExpiryAlerts(ctx context.Context) (map[ExpiryAlertLevel][]Warranty, error) {
	filter := WarrantyFilter{
		Status: []WarrantyStatus{WarrantyStatusActive, WarrantyStatusPending},
		Limit:  1000,
	}

	warranties, _, err := s.repo.Search(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("get warranty alerts: %w", err)
	}

	alerts := map[ExpiryAlertLevel][]Warranty{
		ExpiryAlertNone:     {},
		ExpiryAlertInfo:     {},
		ExpiryAlertWarning:  {},
		ExpiryAlertCritical: {},
		ExpiryAlertExpired:  {},
	}

	now := time.Now()
	for _, w := range warranties {
		if w.Status == WarrantyStatusActive && now.After(w.ExpiresAt) {
			w.Status = WarrantyStatusExpired
			_ = s.repo.UpdateStatus(ctx, w.ID, WarrantyStatusExpired)
			alerts[ExpiryAlertExpired] = append(alerts[ExpiryAlertExpired], w)
			continue
		}
		level := w.GetExpiryAlertLevel()
		alerts[level] = append(alerts[level], w)
	}

	s.logger.Info("warranty expiry alerts generated",
		zap.Int("info", len(alerts[ExpiryAlertInfo])),
		zap.Int("warning", len(alerts[ExpiryAlertWarning])),
		zap.Int("critical", len(alerts[ExpiryAlertCritical])),
		zap.Int("expired", len(alerts[ExpiryAlertExpired])),
	)

	return alerts, nil
}

// GetDailyWarrantySummary returns a count of warranties by status for dashboard display.
func (s *warrantyService) GetDailyWarrantySummary(ctx context.Context) (map[string]int, error) {
	statuses := []WarrantyStatus{
		WarrantyStatusActive,
		WarrantyStatusExpired,
		WarrantyStatusClaimed,
		WarrantyStatusVoid,
		WarrantyStatusPending,
	}

	summary := make(map[string]int)
	for _, status := range statuses {
		filter := WarrantyFilter{
			Status: []WarrantyStatus{status},
			Limit:  1,
		}
		_, count, err := s.repo.Search(ctx, filter)
		if err != nil {
			s.logger.Warn("failed to count warranties by status",
				zap.Error(err),
				zap.String("status", string(status)),
			)
			continue
		}
		summary[string(status)] = count
	}

	return summary, nil
}
