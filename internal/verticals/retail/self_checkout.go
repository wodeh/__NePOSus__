package retail

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/pms"
)

// SelfCheckoutRepository abstracts persistence for self-checkout sessions.
type SelfCheckoutRepository interface {
	CreateSession(ctx context.Context, session *SelfCheckoutSession) error
	GetSessionByID(ctx context.Context, sessionID string) (*SelfCheckoutSession, error)
	UpdateSession(ctx context.Context, session *SelfCheckoutSession) error
	AddScannedItem(ctx context.Context, sessionID, productID string, quantity int) error
}

// SelfCheckoutProductLookup resolves product IDs to pricing information.
type SelfCheckoutProductLookup interface {
	GetProductPrice(ctx context.Context, productID string) (float64, string, error)
}

// selfCheckoutService implements self-checkout terminal operations.
type selfCheckoutService struct {
	repo       SelfCheckoutRepository
	productSvc SelfCheckoutProductLookup
	folioSvc   *pms.FolioService
	logger     *zap.Logger
}

// newSelfCheckoutService creates a new self-checkout service.
func newSelfCheckoutService(repo SelfCheckoutRepository, productSvc SelfCheckoutProductLookup, folioSvc *pms.FolioService, logger *zap.Logger) *selfCheckoutService {
	return &selfCheckoutService{
		repo:       repo,
		productSvc: productSvc,
		folioSvc:   folioSvc,
		logger:     logger,
	}
}

// StartSelfCheckoutSession initializes a new self-checkout session.
func (s *selfCheckoutService) StartSelfCheckoutSession(ctx context.Context, terminalID string) (*SelfCheckoutSession, error) {
	if terminalID == "" {
		return nil, fmt.Errorf("terminal_id is required")
	}

	session := &SelfCheckoutSession{
		ID:         uuid.New().String(),
		TerminalID: terminalID,
		Status:     "ACTIVE",
		TotalAmount: 0,
		Currency:   "USD",
		StartedAt:  time.Now(),
	}

	if err := s.repo.CreateSession(ctx, session); err != nil {
		return nil, fmt.Errorf("start self-checkout session: %w", err)
	}

	s.logger.Info("self-checkout session started",
		zap.String("session_id", session.ID),
		zap.String("terminal_id", terminalID),
	)

	return session, nil
}

// AddScannedItem adds a product scan to an active self-checkout session.
func (s *selfCheckoutService) AddScannedItem(ctx context.Context, sessionID, productID string, quantity int) (*SelfCheckoutSession, error) {
	if productID == "" {
		return nil, fmt.Errorf("product_id is required")
	}
	if quantity <= 0 {
		return nil, fmt.Errorf("quantity must be positive")
	}

	session, err := s.repo.GetSessionByID(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("add scanned item: %w", err)
	}
	if session == nil {
		return nil, fmt.Errorf("self-checkout session %s not found", sessionID)
	}
	if session.Status != "ACTIVE" {
		return nil, fmt.Errorf("self-checkout session %s is %s, cannot add items", sessionID, session.Status)
	}

	// Look up product price.
	unitPrice, currency, err := s.productSvc.GetProductPrice(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("get product price for %s: %w", productID, err)
	}

	// Add to session.
	for i := 0; i < quantity; i++ {
		session.ScannedItems = append(session.ScannedItems, productID)
	}
	session.TotalAmount += unitPrice * float64(quantity)
	session.Currency = currency

	if err := s.repo.AddScannedItem(ctx, sessionID, productID, quantity); err != nil {
		return nil, fmt.Errorf("save scanned item to session: %w", err)
	}

	s.logger.Info("item scanned at self-checkout",
		zap.String("session_id", sessionID),
		zap.String("product_id", productID),
		zap.Int("quantity", quantity),
		zap.Float64("unit_price", unitPrice),
		zap.Float64("running_total", session.TotalAmount),
	)

	return session, nil
}

// CompleteSelfCheckoutSession finalizes a session and optionally posts to a guest folio.
func (s *selfCheckoutService) CompleteSelfCheckoutSession(ctx context.Context, sessionID string, folioID string) (*SelfCheckoutSession, *pms.FolioCharge, error) {
	session, err := s.repo.GetSessionByID(ctx, sessionID)
	if err != nil {
		return nil, nil, fmt.Errorf("complete self-checkout session: %w", err)
	}
	if session == nil {
		return nil, nil, fmt.Errorf("self-checkout session %s not found", sessionID)
	}
	if session.Status != "ACTIVE" {
		return nil, nil, fmt.Errorf("self-checkout session %s is %s", sessionID, session.Status)
	}
	if len(session.ScannedItems) == 0 {
		return nil, nil, fmt.Errorf("self-checkout session %s has no items", sessionID)
	}

	now := time.Now()
	session.Status = "COMPLETED"
	session.CompletedAt = &now

	if err := s.repo.UpdateSession(ctx, session); err != nil {
		return nil, nil, fmt.Errorf("update completed session: %w", err)
	}

	s.logger.Info("self-checkout session completed",
		zap.String("session_id", sessionID),
		zap.Int("items", len(session.ScannedItems)),
		zap.Float64("total", session.TotalAmount),
	)

	// Post to folio if linked.
	var charge *pms.FolioCharge
	if folioID != "" {
		charge, err = s.folioSvc.PostCharge(ctx, pms.ChargeRequest{
			FolioID:        folioID,
			Description:    fmt.Sprintf("Self-Checkout %s (%d items)", session.ID, len(session.ScannedItems)),
			Amount:         session.TotalAmount,
			Quantity:       1,
			Category:       pms.ChargeCategoryRetail,
			RevenueCode:    "RTL",
			OutletID:       session.OutletID,
			IdempotencyKey: fmt.Sprintf("sco-%s", session.ID),
		})
		if err != nil {
			s.logger.Warn("folio post failed for self-checkout",
				zap.Error(err),
				zap.String("session_id", sessionID),
			)
		} else {
			s.logger.Info("self-checkout posted to folio",
				zap.String("session_id", sessionID),
				zap.String("folio_id", folioID),
				zap.String("charge_id", charge.ID),
			)
		}
	}

	return session, charge, nil
}

// AbandonSelfCheckoutSession marks a session as abandoned.
func (s *selfCheckoutService) AbandonSelfCheckoutSession(ctx context.Context, sessionID string) error {
	session, err := s.repo.GetSessionByID(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("abandon self-checkout session: %w", err)
	}
	if session == nil {
		return fmt.Errorf("self-checkout session %s not found", sessionID)
	}
	if session.Status == "COMPLETED" {
		return fmt.Errorf("cannot abandon completed session %s", sessionID)
	}

	session.Status = "ABANDONED"

	if err := s.repo.UpdateSession(ctx, session); err != nil {
		return fmt.Errorf("update abandoned session: %w", err)
	}

	s.logger.Info("self-checkout session abandoned",
		zap.String("session_id", sessionID),
		zap.Int("scanned_items", len(session.ScannedItems)),
	)

	return nil
}

// PostRetailCharge posts a generic retail charge to a guest folio.
func (s *selfCheckoutService) PostRetailCharge(ctx context.Context, folioID string, description string, amount float64, outletID string) (*pms.FolioCharge, error) {
	charge, err := s.folioSvc.PostCharge(ctx, pms.ChargeRequest{
		FolioID:        folioID,
		Description:    description,
		Amount:         amount,
		Quantity:       1,
		Category:       pms.ChargeCategoryRetail,
		RevenueCode:    "RTL",
		OutletID:       outletID,
		IdempotencyKey: fmt.Sprintf("rtl-%s-%d", folioID, time.Now().Unix()),
	})
	if err != nil {
		return nil, fmt.Errorf("post retail charge: %w", err)
	}

	s.logger.Info("retail charge posted to folio",
		zap.String("folio_id", folioID),
		zap.Float64("amount", amount),
		zap.String("charge_id", charge.ID),
	)

	return charge, nil
}
