// internal/core/customer/gdpr.go
package customer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// GDPRManager handles GDPR compliance operations.
type GDPRManager struct {
	repo   Repository
	logger *zap.Logger
}

// NewGDPRManager creates a new GDPR manager.
func NewGDPRManager(repo Repository, logger *zap.Logger) *GDPRManager {
	return &GDPRManager{
		repo:   repo,
		logger: logger,
	}
}

// ConsentPurpose defines standard GDPR consent purposes.
type ConsentPurpose string

const (
	ConsentMarketing   ConsentPurpose = "marketing"
	ConsentAnalytics   ConsentPurpose = "analytics"
	ConsentProfiling   ConsentPurpose = "profiling"
	ConsentThirdParty  ConsentPurpose = "third_party_sharing"
)

// DefaultConsent returns the default consent map with all purposes set to false.
func DefaultConsent() map[string]bool {
	return map[string]bool{
		string(ConsentMarketing):  false,
		string(ConsentAnalytics):  false,
		string(ConsentProfiling):  false,
		string(ConsentThirdParty): false,
	}
}

// ValidateConsentPurposes validates that all consent keys are known purposes.
func ValidateConsentPurposes(consent map[string]bool) error {
	valid := map[string]bool{
		string(ConsentMarketing):  true,
		string(ConsentAnalytics):  true,
		string(ConsentProfiling):  true,
		string(ConsentThirdParty): true,
	}
	for key := range consent {
		if !valid[key] {
			return fmt.Errorf("unknown consent purpose: %s", key)
		}
	}
	return nil
}

// HasConsent returns true if the customer has given consent for the specified purpose.
func (g *GDPRManager) HasConsent(ctx context.Context, customerID string, purpose ConsentPurpose) (bool, error) {
	if customerID == "" {
		return false, fmt.Errorf("customer_id is required")
	}
	c, err := g.repo.GetCustomer(ctx, customerID)
	if err != nil {
		g.logger.Error("HasConsent fetch failed", zap.Error(err))
		return false, fmt.Errorf("customer not found: %w", err)
	}
	if c.GdprStatus == GDPRStatusErased {
		return false, fmt.Errorf("customer data has been erased")
	}
	if c.Consent == nil {
		return false, nil
	}
	return c.Consent[string(purpose)], nil
}

// RecordConsentChange records a consent update with timestamp.
func (g *GDPRManager) RecordConsentChange(ctx context.Context, customerID string, consent map[string]bool) error {
	if customerID == "" {
		return fmt.Errorf("customer_id is required")
	}
	if consent == nil {
		return fmt.Errorf("consent cannot be nil")
	}
	if err := ValidateConsentPurposes(consent); err != nil {
		return err
	}

	c, err := g.repo.GetCustomer(ctx, customerID)
	if err != nil {
		g.logger.Error("RecordConsentChange fetch failed", zap.Error(err))
		return fmt.Errorf("customer not found: %w", err)
	}
	if c.GdprStatus == GDPRStatusErased {
		return fmt.Errorf("cannot record consent for erased customer")
	}

	if c.Consent == nil {
		c.Consent = DefaultConsent()
	}
	for k, v := range consent {
		c.Consent[k] = v
	}
	c.UpdatedAt = time.Now().UTC()

	if err := g.repo.UpdateConsent(ctx, customerID, c.Consent); err != nil {
		g.logger.Error("RecordConsentChange failed", zap.Error(err))
		return fmt.Errorf("record consent: %w", err)
	}

	g.logger.Info("Consent change recorded",
		zap.String("customer_id", customerID),
		zap.Int("purposes", len(consent)),
	)
	return nil
}

// ExportCustomerData returns all personal data for a customer as JSON bytes (GDPR Article 20).
func (g *GDPRManager) ExportCustomerData(ctx context.Context, customerID string) ([]byte, error) {
	if customerID == "" {
		return nil, fmt.Errorf("customer_id is required")
	}

	c, err := g.repo.GetCustomer(ctx, customerID)
	if err != nil {
		g.logger.Error("ExportCustomerData fetch failed", zap.Error(err))
		return nil, fmt.Errorf("customer not found: %w", err)
	}

	if c.GdprStatus == GDPRStatusErased {
		return nil, fmt.Errorf("customer data has been erased")
	}

	pointsHistory, err := g.repo.ListPointsTransactions(ctx, customerID)
	if err != nil {
		g.logger.Error("ExportCustomerData points history failed", zap.Error(err))
		return nil, fmt.Errorf("fetch points history: %w", err)
	}

	consentHistory, err := g.repo.GetConsentHistory(ctx, customerID)
	if err != nil {
		g.logger.Warn("ExportCustomerData consent history failed", zap.Error(err))
		consentHistory = []ConsentSnapshot{}
	}

	export := &CustomerExport{
		Customer:       *c,
		PointsHistory:  pointsHistory,
		ConsentHistory: consentHistory,
		ExportedAt:     time.Now().UTC(),
	}

	data, err := json.MarshalIndent(export, "", "  ")
	if err != nil {
		g.logger.Error("ExportCustomerData marshal failed", zap.Error(err))
		return nil, fmt.Errorf("marshal export: %w", err)
	}

	g.logger.Info("Customer data exported (GDPR)",
		zap.String("customer_id", customerID),
		zap.Int("size_bytes", len(data)),
	)
	return data, nil
}

// ProcessErasureRequest processes a data erasure request (GDPR Article 17).
// It anonymizes all personal data while preserving anonymized transaction records.
func (g *GDPRManager) ProcessErasureRequest(ctx context.Context, customerID string) (*ErasureRequest, error) {
	if customerID == "" {
		return nil, fmt.Errorf("customer_id is required")
	}

	c, err := g.repo.GetCustomer(ctx, customerID)
	if err != nil {
		g.logger.Error("ProcessErasureRequest fetch failed", zap.Error(err))
		return nil, fmt.Errorf("customer not found: %w", err)
	}

	if c.GdprStatus == GDPRStatusErased {
		return nil, fmt.Errorf("customer already erased")
	}

	req := &ErasureRequest{
		ID:          uuid.NewString(),
		CustomerID:  customerID,
		Status:      "in_progress",
		RequestedAt: time.Now().UTC(),
	}

	// Step 1: Update GDPR status
	c.GdprStatus = GDPRStatusErasureRequested
	c.UpdatedAt = time.Now().UTC()
	if err := g.repo.UpdateGDPRStatus(ctx, customerID, GDPRStatusErasureRequested); err != nil {
		g.logger.Error("ProcessErasureRequest status update failed", zap.Error(err))
		return nil, fmt.Errorf("update GDPR status: %w", err)
	}

	// Step 2: Anonymize personal data
	c.FirstName = "[REDACTED]"
	c.LastName = "[REDACTED]"
	c.Email = fmt.Sprintf("erased+%s@anonymized.local", customerID[:8])
	c.Phone = ""
	c.Metadata = map[string]interface{}{"erased_at": time.Now().UTC().Format(time.RFC3339)}
	c.Consent = map[string]bool{}
	c.LoyaltyPoints = 0
	c.Type = CustomerTypeGuest
	c.UpdatedAt = time.Now().UTC()

	if err := g.repo.UpdateCustomer(ctx, c); err != nil {
		g.logger.Error("ProcessErasureRequest anonymization failed", zap.Error(err))
		req.Status = "failed"
		return req, fmt.Errorf("anonymize customer: %w", err)
	}

	// Step 3: Mark fully erased
	c.GdprStatus = GDPRStatusErased
	if err := g.repo.MarkErased(ctx, customerID); err != nil {
		g.logger.Error("ProcessErasureRequest mark erased failed", zap.Error(err))
		return nil, fmt.Errorf("mark erased: %w", err)
	}
	if err := g.repo.UpdateGDPRStatus(ctx, customerID, GDPRStatusErased); err != nil {
		g.logger.Error("ProcessErasureRequest final status update failed", zap.Error(err))
	}

	now := time.Now().UTC()
	req.Status = "completed"
	req.CompletedAt = &now

	g.logger.Info("Customer data erased (GDPR Article 17)",
		zap.String("customer_id", customerID),
		zap.String("request_id", req.ID),
	)
	return req, nil
}

// IsDataProcessingAllowed returns true if the customer has not requested erasure
// and has given consent for the specified purpose.
func (g *GDPRManager) IsDataProcessingAllowed(ctx context.Context, customerID string, purpose ConsentPurpose) (bool, error) {
	if customerID == "" {
		return false, fmt.Errorf("customer_id is required")
	}
	c, err := g.repo.GetCustomer(ctx, customerID)
	if err != nil {
		g.logger.Error("IsDataProcessingAllowed fetch failed", zap.Error(err))
		return false, fmt.Errorf("customer not found: %w", err)
	}

	// Cannot process data for erased customers
	if c.GdprStatus == GDPRStatusErased || c.GdprStatus == GDPRStatusErasureRequested {
		return false, nil
	}

	// Check specific consent
	if c.Consent == nil {
		return false, nil
	}
	return c.Consent[string(purpose)], nil
}

// WithdrawAllConsent withdraws all consent for a customer.
func (g *GDPRManager) WithdrawAllConsent(ctx context.Context, customerID string) error {
	consent := DefaultConsent()
	return g.RecordConsentChange(ctx, customerID, consent)
}

// GetGDPRSummary returns a summary of the customer's GDPR state.
func (g *GDPRManager) GetGDPRSummary(ctx context.Context, customerID string) (*GDPRSummary, error) {
	if customerID == "" {
		return nil, fmt.Errorf("customer_id is required")
	}
	c, err := g.repo.GetCustomer(ctx, customerID)
	if err != nil {
		g.logger.Error("GetGDPRSummary fetch failed", zap.Error(err))
		return nil, fmt.Errorf("customer not found: %w", err)
	}

	consentCount := 0
	for _, v := range c.Consent {
		if v {
			consentCount++
		}
	}

	summary := &GDPRSummary{
		CustomerID:     customerID,
		GDPRStatus:     c.GdprStatus,
		ConsentCount:   consentCount,
		TotalPurposes:  len(DefaultConsent()),
		CanExport:      c.GdprStatus != GDPRStatusErased,
		CanErase:       c.GdprStatus != GDPRStatusErased && c.GdprStatus != GDPRStatusErasureRequested,
		LastUpdated:    c.UpdatedAt,
	}

	return summary, nil
}

// GDPRSummary provides a quick overview of a customer's privacy status.
type GDPRSummary struct {
	CustomerID    string     `json:"customer_id"`
	GDPRStatus    GDPRStatus `json:"gdpr_status"`
	ConsentCount  int        `json:"consent_count"`
	TotalPurposes int        `json:"total_purposes"`
	CanExport     bool       `json:"can_export"`
	CanErase      bool       `json:"can_erase"`
	LastUpdated   time.Time  `json:"last_updated"`
}
