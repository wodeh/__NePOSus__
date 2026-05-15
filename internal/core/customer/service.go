// internal/core/customer/service.go
package customer

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Repository defines the persistence interface for customer data.
type Repository interface {
	CreateCustomer(ctx context.Context, c *Customer) error
	GetCustomer(ctx context.Context, id string) (*Customer, error)
	UpdateCustomer(ctx context.Context, c *Customer) error
	DeleteCustomer(ctx context.Context, id string) error
	ListCustomers(ctx context.Context, filter CustomerFilter) ([]Customer, int64, error)
	SearchCustomers(ctx context.Context, tenantID, query string, limit int) ([]Customer, error)

	GetPointsBalance(ctx context.Context, customerID string) (int64, error)
	AddPointsTransaction(ctx context.Context, tx *PointsTransaction) error
	ListPointsTransactions(ctx context.Context, customerID string) ([]PointsTransaction, error)

	UpdateConsent(ctx context.Context, customerID string, consent map[string]bool) error
	GetConsentHistory(ctx context.Context, customerID string) ([]ConsentSnapshot, error)
	UpdateGDPRStatus(ctx context.Context, customerID string, status GDPRStatus) error
	MarkErased(ctx context.Context, customerID string) error
}

// Service is the customer service interface.
type Service interface {
	CreateCustomer(ctx context.Context, req CreateCustomerRequest) (*Customer, error)
	GetCustomer(ctx context.Context, id string) (*Customer, error)
	UpdateCustomer(ctx context.Context, id string, req UpdateCustomerRequest) (*Customer, error)
	DeleteCustomer(ctx context.Context, id string) error
	ListCustomers(ctx context.Context, filter CustomerFilter) ([]Customer, int64, error)
	SearchCustomers(ctx context.Context, query string, limit int) ([]Customer, error)

	// Loyalty
	GetLoyaltyPoints(ctx context.Context, customerID string) (int64, error)
	AdjustLoyaltyPoints(ctx context.Context, customerID string, delta int64, reason string) error
	GetLoyaltyTier(ctx context.Context, customerID string) (LoyaltyTier, error)

	// Consent (GDPR)
	UpdateConsent(ctx context.Context, customerID string, consent map[string]bool) error
	ExportData(ctx context.Context, customerID string) (*CustomerExport, error)
	RequestErasure(ctx context.Context, customerID string) (*ErasureRequest, error)
}

type service struct {
	repo      Repository
	logger    *zap.Logger
	validator *validator.Validate
	tenantID  string
}

// NewService creates a customer service.
func NewService(repo Repository, logger *zap.Logger, tenantID string) Service {
	return &service{
		repo:      repo,
		logger:    logger,
		validator: validator.New(),
		tenantID:  tenantID,
	}
}

// ---------- Customers ----------

func (s *service) CreateCustomer(ctx context.Context, req CreateCustomerRequest) (*Customer, error) {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("CreateCustomer validation failed", zap.Error(err))
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	now := time.Now().UTC()
	c := &Customer{
		ID:            uuid.NewString(),
		TenantID:      s.tenantID,
		Type:          CustomerType(req.Type),
		FirstName:     req.FirstName,
		LastName:      req.LastName,
		Email:         req.Email,
		Phone:         req.Phone,
		LoyaltyPoints: 0,
		Tier:          LoyaltyTierBronze,
		Consent:       req.Consent,
		GdprStatus:    GDPRStatusActive,
		Metadata:      req.Metadata,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if c.Consent == nil {
		c.Consent = make(map[string]bool)
	}

	if err := s.repo.CreateCustomer(ctx, c); err != nil {
		s.logger.Error("CreateCustomer failed", zap.Error(err))
		return nil, fmt.Errorf("create customer: %w", err)
	}

	s.logger.Info("Customer created", zap.String("customer_id", c.ID), zap.String("type", string(c.Type)))
	return c, nil
}

func (s *service) GetCustomer(ctx context.Context, id string) (*Customer, error) {
	if id == "" {
		return nil, fmt.Errorf("customer id is required")
	}
	c, err := s.repo.GetCustomer(ctx, id)
	if err != nil {
		s.logger.Error("GetCustomer failed", zap.Error(err), zap.String("id", id))
		return nil, fmt.Errorf("get customer: %w", err)
	}
	return c, nil
}

func (s *service) UpdateCustomer(ctx context.Context, id string, req UpdateCustomerRequest) (*Customer, error) {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("UpdateCustomer validation failed", zap.Error(err))
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	c, err := s.repo.GetCustomer(ctx, id)
	if err != nil {
		s.logger.Error("UpdateCustomer fetch failed", zap.Error(err), zap.String("id", id))
		return nil, fmt.Errorf("customer not found: %w", err)
	}

	if c.GdprStatus == GDPRStatusErased {
		return nil, fmt.Errorf("cannot update erased customer")
	}

	if req.Type != nil { c.Type = CustomerType(*req.Type) }
	if req.FirstName != nil { c.FirstName = *req.FirstName }
	if req.LastName != nil { c.LastName = *req.LastName }
	if req.Email != nil { c.Email = *req.Email }
	if req.Phone != nil { c.Phone = *req.Phone }
	if req.Metadata != nil { c.Metadata = req.Metadata }
	c.UpdatedAt = time.Now().UTC()

	if err := s.repo.UpdateCustomer(ctx, c); err != nil {
		s.logger.Error("UpdateCustomer failed", zap.Error(err), zap.String("id", id))
		return nil, fmt.Errorf("update customer: %w", err)
	}

	s.logger.Info("Customer updated", zap.String("customer_id", id))
	return c, nil
}

func (s *service) DeleteCustomer(ctx context.Context, id string) error {
	c, err := s.repo.GetCustomer(ctx, id)
	if err != nil {
		s.logger.Error("DeleteCustomer fetch failed", zap.Error(err), zap.String("id", id))
		return fmt.Errorf("customer not found: %w", err)
	}

	if c.GdprStatus == GDPRStatusErased {
		return fmt.Errorf("customer already erased")
	}

	// GDPR-compliant soft delete: mark as erased instead of hard delete
	c.GdprStatus = GDPRStatusErased
	c.Email = ""
	c.Phone = ""
	c.Metadata = map[string]interface{}{"erased": true}
	c.Consent = map[string]bool{}
	c.UpdatedAt = time.Now().UTC()

	if err := s.repo.UpdateCustomer(ctx, c); err != nil {
		s.logger.Error("DeleteCustomer failed", zap.Error(err), zap.String("id", id))
		return fmt.Errorf("delete customer: %w", err)
	}

	if err := s.repo.MarkErased(ctx, id); err != nil {
		s.logger.Error("DeleteCustomer mark erased failed", zap.Error(err))
		return fmt.Errorf("mark erased: %w", err)
	}

	s.logger.Info("Customer soft-deleted (GDPR erased)", zap.String("customer_id", id))
	return nil
}

func (s *service) ListCustomers(ctx context.Context, filter CustomerFilter) ([]Customer, int64, error) {
	filter.TenantID = s.tenantID
	if filter.Limit <= 0 { filter.Limit = 20 }
	if filter.Limit > 200 { filter.Limit = 200 }
	if filter.Offset < 0 { filter.Offset = 0 }

	customers, total, err := s.repo.ListCustomers(ctx, filter)
	if err != nil {
		s.logger.Error("ListCustomers failed", zap.Error(err))
		return nil, 0, fmt.Errorf("list customers: %w", err)
	}
	return customers, total, nil
}

func (s *service) SearchCustomers(ctx context.Context, query string, limit int) ([]Customer, error) {
	if limit <= 0 { limit = 10 }
	if limit > 100 { limit = 100 }
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("query cannot be empty")
	}
	customers, err := s.repo.SearchCustomers(ctx, s.tenantID, q, limit)
	if err != nil {
		s.logger.Error("SearchCustomers failed", zap.Error(err), zap.String("query", q))
		return nil, fmt.Errorf("search customers: %w", err)
	}
	return customers, nil
}

// ---------- Loyalty ----------

func (s *service) GetLoyaltyPoints(ctx context.Context, customerID string) (int64, error) {
	if customerID == "" {
		return 0, fmt.Errorf("customer_id is required")
	}
	balance, err := s.repo.GetPointsBalance(ctx, customerID)
	if err != nil {
		s.logger.Error("GetLoyaltyPoints failed", zap.Error(err), zap.String("customer_id", customerID))
		return 0, fmt.Errorf("get loyalty points: %w", err)
	}
	return balance, nil
}

func (s *service) AdjustLoyaltyPoints(ctx context.Context, customerID string, delta int64, reason string) error {
	if customerID == "" {
		return fmt.Errorf("customer_id is required")
	}

	// Get current balance
	currentBalance, err := s.repo.GetPointsBalance(ctx, customerID)
	if err != nil {
		s.logger.Error("AdjustLoyaltyPoints balance fetch failed", zap.Error(err))
		return fmt.Errorf("fetch balance: %w", err)
	}

	newBalance := currentBalance + delta
	if newBalance < 0 {
		return fmt.Errorf("insufficient loyalty points: balance=%d, delta=%d", currentBalance, delta)
	}

	tx := &PointsTransaction{
		ID:         uuid.NewString(),
		CustomerID: customerID,
		Delta:      delta,
		Balance:    newBalance,
		Reason:     reason,
		CreatedAt:  time.Now().UTC(),
	}

	if err := s.repo.AddPointsTransaction(ctx, tx); err != nil {
		s.logger.Error("AdjustLoyaltyPoints transaction failed", zap.Error(err))
		return fmt.Errorf("record points transaction: %w", err)
	}

	// Recalculate tier
	newTier := CalculateTier(newBalance)
	c, err := s.repo.GetCustomer(ctx, customerID)
	if err == nil && c.Tier != newTier {
		c.Tier = newTier
		c.LoyaltyPoints = newBalance
		c.UpdatedAt = time.Now().UTC()
		if err := s.repo.UpdateCustomer(ctx, c); err != nil {
			s.logger.Warn("AdjustLoyaltyPoints tier update failed", zap.Error(err))
		}
	}

	s.logger.Info("Loyalty points adjusted",
		zap.String("customer_id", customerID),
		zap.Int64("delta", delta),
		zap.Int64("new_balance", newBalance),
		zap.String("tier", string(newTier)),
	)
	return nil
}

func (s *service) GetLoyaltyTier(ctx context.Context, customerID string) (LoyaltyTier, error) {
	if customerID == "" {
		return "", fmt.Errorf("customer_id is required")
	}
	c, err := s.repo.GetCustomer(ctx, customerID)
	if err != nil {
		s.logger.Error("GetLoyaltyTier failed", zap.Error(err))
		return "", fmt.Errorf("get customer: %w", err)
	}
	return c.Tier, nil
}

// ---------- GDPR / Consent ----------

func (s *service) UpdateConsent(ctx context.Context, customerID string, consent map[string]bool) error {
	if customerID == "" {
		return fmt.Errorf("customer_id is required")
	}
	if consent == nil {
		return fmt.Errorf("consent cannot be nil")
	}

	c, err := s.repo.GetCustomer(ctx, customerID)
	if err != nil {
		s.logger.Error("UpdateConsent fetch failed", zap.Error(err))
		return fmt.Errorf("customer not found: %w", err)
	}

	if c.GdprStatus == GDPRStatusErased {
		return fmt.Errorf("cannot update consent for erased customer")
	}

	// Merge new consent values
	if c.Consent == nil {
		c.Consent = make(map[string]bool)
	}
	for k, v := range consent {
		c.Consent[k] = v
	}
	c.UpdatedAt = time.Now().UTC()

	if err := s.repo.UpdateConsent(ctx, customerID, c.Consent); err != nil {
		s.logger.Error("UpdateConsent failed", zap.Error(err))
		return fmt.Errorf("update consent: %w", err)
	}

	if err := s.repo.UpdateCustomer(ctx, c); err != nil {
		s.logger.Error("UpdateConsent customer update failed", zap.Error(err))
		return fmt.Errorf("update customer consent: %w", err)
	}

	s.logger.Info("Consent updated", zap.String("customer_id", customerID), zap.Int("consent_keys", len(c.Consent)))
	return nil
}

func (s *service) ExportData(ctx context.Context, customerID string) (*CustomerExport, error) {
	if customerID == "" {
		return nil, fmt.Errorf("customer_id is required")
	}

	c, err := s.repo.GetCustomer(ctx, customerID)
	if err != nil {
		s.logger.Error("ExportData fetch failed", zap.Error(err))
		return nil, fmt.Errorf("customer not found: %w", err)
	}

	if c.GdprStatus == GDPRStatusErased {
		return nil, fmt.Errorf("customer data has been erased")
	}

	pointsHistory, err := s.repo.ListPointsTransactions(ctx, customerID)
	if err != nil {
		s.logger.Error("ExportData points history failed", zap.Error(err))
		return nil, fmt.Errorf("fetch points history: %w", err)
	}

	consentHistory, err := s.repo.GetConsentHistory(ctx, customerID)
	if err != nil {
		s.logger.Warn("ExportData consent history failed", zap.Error(err))
		consentHistory = []ConsentSnapshot{}
	}

	export := &CustomerExport{
		Customer:       *c,
		PointsHistory:  pointsHistory,
		ConsentHistory: consentHistory,
		ExportedAt:     time.Now().UTC(),
	}

	s.logger.Info("Customer data exported", zap.String("customer_id", customerID))
	return export, nil
}

func (s *service) RequestErasure(ctx context.Context, customerID string) (*ErasureRequest, error) {
	if customerID == "" {
		return nil, fmt.Errorf("customer_id is required")
	}

	c, err := s.repo.GetCustomer(ctx, customerID)
	if err != nil {
		s.logger.Error("RequestErasure fetch failed", zap.Error(err))
		return nil, fmt.Errorf("customer not found: %w", err)
	}

	if c.GdprStatus == GDPRStatusErased {
		return nil, fmt.Errorf("customer already erased")
	}

	if c.GdprStatus == GDPRStatusErasureRequested {
		return nil, fmt.Errorf("erasure request already pending")
	}

	req := &ErasureRequest{
		ID:          uuid.NewString(),
		CustomerID:  customerID,
		Status:      "pending",
		RequestedAt: time.Now().UTC(),
		Reason:      "Customer exercised right to erasure (GDPR Article 17)",
	}

	c.GdprStatus = GDPRStatusErasureRequested
	c.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateGDPRStatus(ctx, customerID, GDPRStatusErasureRequested); err != nil {
		s.logger.Error("RequestErasure status update failed", zap.Error(err))
		return nil, fmt.Errorf("update GDPR status: %w", err)
	}

	s.logger.Info("Erasure request created",
		zap.String("request_id", req.ID),
		zap.String("customer_id", customerID),
	)
	return req, nil
}
