package payment

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// PaymentStore defines persistence for payment records.
type PaymentStore interface {
	CreatePayment(ctx context.Context, payment *PaymentRecord) error
	GetPayment(ctx context.Context, tenantID, paymentID string) (*PaymentRecord, error)
	GetPaymentByReference(ctx context.Context, tenantID, reference string) (*PaymentRecord, error)
	UpdatePaymentStatus(ctx context.Context, paymentID string, status PaymentStatus) error
	ListPayments(ctx context.Context, tenantID, transactionID string) ([]*PaymentRecord, error)
	CreateRefund(ctx context.Context, refund *RefundRecord) error
	GetRefund(ctx context.Context, tenantID, refundID string) (*RefundRecord, error)
	ListRefunds(ctx context.Context, tenantID, paymentID string) ([]*RefundRecord, error)
	CreateSplitPayment(ctx context.Context, sp *SplitPaymentRecord) error
	GetSplitPayment(ctx context.Context, tenantID, splitID string) (*SplitPaymentRecord, error)
	UpdateSplitPayment(ctx context.Context, sp *SplitPaymentRecord) error
}

// PaymentRecord represents a stored payment.
type PaymentRecord struct {
	ID            string          `json:"id"`
	TenantID      string          `json:"tenant_id"`
	TransactionID string          `json:"transaction_id"`
	Gateway       string          `json:"gateway"`
	Method        PaymentMethod   `json:"method"`
	Amount        int64           `json:"amount"`
	Currency      string          `json:"currency"`
	Status        PaymentStatus   `json:"status"`
	Reference     string          `json:"reference"`
	CardLast4     string          `json:"card_last4,omitempty"`
	CardBrand     string          `json:"card_brand,omitempty"`
	FailureCode   string          `json:"failure_code,omitempty"`
	FailureMsg    string          `json:"failure_msg,omitempty"`
	Metadata      json.RawMessage `json:"metadata,omitempty"`
	ProcessedAt   *time.Time      `json:"processed_at,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

// RefundRecord represents a stored refund.
type RefundRecord struct {
	ID          string       `json:"id"`
	TenantID    string       `json:"tenant_id"`
	PaymentID   string       `json:"payment_id"`
	Gateway     string       `json:"gateway"`
	Amount      int64        `json:"amount"`
	Currency    string       `json:"currency"`
	Status      RefundStatus `json:"status"`
	Reference   string       `json:"reference"`
	Reason      string       `json:"reason,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
	ProcessedAt *time.Time   `json:"processed_at,omitempty"`
}

// SplitPaymentRecord represents a stored split payment group.
type SplitPaymentRecord struct {
	ID            string          `json:"id"`
	TenantID      string          `json:"tenant_id"`
	TransactionID string          `json:"transaction_id"`
	TotalAmount   int64           `json:"total_amount"`
	Currency      string          `json:"currency"`
	Status        string          `json:"status"` // pending, processing, completed, failed, partial
	Splits        json.RawMessage `json:"splits"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
	CompletedAt   *time.Time      `json:"completed_at,omitempty"`
}

// Orchestrator handles payment routing and orchestration.
type Orchestrator struct {
	store          PaymentStore
	factory        *GatewayFactory
	walletService  *WalletService
	logger         *zap.Logger
	dedupCache     map[string]time.Time // simple in-memory dedup cache
	dedupMu        sync.RWMutex
	mu             sync.RWMutex
}

// NewOrchestrator creates a new payment Orchestrator.
func NewOrchestrator(store PaymentStore, factory *GatewayFactory, walletService *WalletService, logger *zap.Logger) *Orchestrator {
	if logger == nil {
		logger = zap.NewNop()
	}

	o := &Orchestrator{
		store:         store,
		factory:       factory,
		walletService: walletService,
		logger:        logger,
		dedupCache:    make(map[string]time.Time),
	}

	// Start dedup cache cleanup goroutine
	go o.cleanupDedupCache()

	return o
}

// ProcessPayment routes and processes a single payment request.
func (o *Orchestrator) ProcessPayment(ctx context.Context, req PaymentRequest) (*PaymentResult, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if err := o.validateRequest(&req); err != nil {
		return nil, err
	}

	// Check for duplicate
	if o.isDuplicate(req.TransactionID, req.Amount) {
		return nil, ErrDuplicatePayment
	}

	// Handle wallet payments
	switch req.Method {
	case PaymentMethodGiftCard:
		return o.processGiftCardPayment(ctx, req)
	case PaymentMethodLoyalty:
		return o.processLoyaltyPayment(ctx, req)
	case PaymentMethodCash, PaymentMethodCheck, PaymentMethodBankTransfer:
		return o.processInternalPayment(ctx, req)
	}

	// Route to external gateway
	gatewayName := o.resolveGateway(req)
	gateway, err := o.factory.Get(gatewayName)
	if err != nil {
		return nil, fmt.Errorf("gateway %q not available: %w", gatewayName, err)
	}

	// Process through gateway
	result, err := gateway.Process(ctx, req)
	if err != nil {
		o.logger.Error("payment processing failed",
			zap.String("gateway", gatewayName),
			zap.String("transaction_id", req.TransactionID),
			zap.Error(err),
		)
		// Store failed payment attempt
		o.recordPayment(ctx, req, result, gatewayName)
		return result, err
	}

	// Record successful payment
	if err := o.recordPayment(ctx, req, result, gatewayName); err != nil {
		o.logger.Warn("failed to record payment", zap.Error(err))
	}

	o.logger.Info("payment processed",
		zap.String("payment_id", result.PaymentID),
		zap.String("gateway", gatewayName),
		zap.Int64("amount", result.Amount),
		zap.String("status", string(result.Status)),
	)

	// Mark as processed for dedup
	o.markProcessed(req.TransactionID, req.Amount)

	return result, nil
}

// ProcessSplitPayment handles payments split across multiple methods.
func (o *Orchestrator) ProcessSplitPayment(ctx context.Context, tenantID, transactionID string, currency string, splits []SplitPayment) (*SplitPaymentResult, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if transactionID == "" {
		return nil, errors.New("transaction ID is required")
	}
	if len(splits) == 0 {
		return nil, errors.New("at least one split payment is required")
	}

	var totalAmount int64
	for _, sp := range splits {
		totalAmount += sp.Amount
	}

	splitID := uuid.New().String()

	// Create split payment record
	spRecord := &SplitPaymentRecord{
		ID:            splitID,
		TenantID:      tenantID,
		TransactionID: transactionID,
		TotalAmount:   totalAmount,
		Currency:      currency,
		Status:        "processing",
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	splitsJSON, _ := json.Marshal(splits)
	spRecord.Splits = splitsJSON

	if err := o.store.CreateSplitPayment(ctx, spRecord); err != nil {
		o.logger.Error("failed to create split payment record", zap.Error(err))
	}

	// Process each split
	results := make([]SplitPaymentResultItem, 0, len(splits))
	var totalProcessed int64
	var failedCount int
	var mu sync.Mutex

	for i := range splits {
		split := &splits[i]

		req := PaymentRequest{
			ID:            split.ID,
			TenantID:      tenantID,
			TransactionID: transactionID,
			Amount:        split.Amount,
			Currency:      currency,
			Method:        split.Method,
		}

		result, err := o.ProcessPayment(ctx, req)

		mu.Lock()
		item := SplitPaymentResultItem{
			Method:   split.Method,
			Amount:   split.Amount,
			Result:   result,
			Error:    err,
		}

		if err != nil {
			item.Success = false
			failedCount++
		} else if result != nil && result.Status.IsSuccessful() {
			item.Success = true
			totalProcessed += split.Amount
			split.Result = result
			split.Status = PaymentStatusCompleted
			split.Reference = result.Reference
		} else {
			item.Success = false
			failedCount++
		}

		results = append(results, item)
		mu.Unlock()
	}

	// Update split record
	now := time.Now().UTC()
	updatedSplitsJSON, _ := json.Marshal(splits)
	spRecord.Splits = updatedSplitsJSON
	spRecord.UpdatedAt = now

	if failedCount == 0 {
		spRecord.Status = "completed"
		spRecord.CompletedAt = &now
	} else if totalProcessed > 0 {
		spRecord.Status = "partial"
	} else {
		spRecord.Status = "failed"
	}

	if err := o.store.UpdateSplitPayment(ctx, spRecord); err != nil {
		o.logger.Warn("failed to update split payment record", zap.Error(err))
	}

	o.logger.Info("split payment processed",
		zap.String("split_id", splitID),
		zap.Int64("total_amount", totalAmount),
		zap.Int64("processed", totalProcessed),
		zap.Int("failed", failedCount),
		zap.String("status", spRecord.Status),
	)

	return &SplitPaymentResult{
		SplitID:       splitID,
		TotalAmount:   totalAmount,
		Processed:     totalProcessed,
		FailedCount:   failedCount,
		Status:        spRecord.Status,
		PaymentResults: results,
	}, nil
}

// RefundPayment processes a refund for a given payment.
func (o *Orchestrator) RefundPayment(ctx context.Context, tenantID, paymentID string, amount int64, reason string) (*RefundResult, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if paymentID == "" {
		return nil, ErrPaymentNotFound
	}
	if amount <= 0 {
		return nil, ErrInvalidAmount
	}

	// Get the original payment
	payment, err := o.store.GetPayment(ctx, tenantID, paymentID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPaymentNotFound
		}
		return nil, fmt.Errorf("failed to get payment: %w", err)
	}

	// Check if refund is allowed
	if !o.isRefundable(payment) {
		return nil, ErrRefundNotAllowed
	}

	// Check total refunded amount
	existingRefunds, err := o.store.ListRefunds(ctx, tenantID, paymentID)
	if err != nil {
		o.logger.Warn("failed to list existing refunds", zap.Error(err))
	}
	var totalRefunded int64
	for _, r := range existingRefunds {
		if r.Status == RefundStatusCompleted {
			totalRefunded += r.Amount
		}
	}

	if totalRefunded+amount > payment.Amount {
		return nil, fmt.Errorf("%w: total refunded would be %d, payment was %d",
			ErrRefundAmountExceeds, totalRefunded+amount, payment.Amount)
	}

	// Route to correct gateway
	var result *RefundResult
	switch payment.Gateway {
	case "wallet":
		result, err = o.refundWalletPayment(ctx, payment, amount)
	default:
		gateway, gErr := o.factory.Get(payment.Gateway)
		if gErr != nil {
			return nil, gErr
		}
		result, err = gateway.Refund(ctx, paymentID, amount)
	}

	if err != nil {
		return nil, err
	}

	// Record refund
	refundRecord := &RefundRecord{
		ID:        result.RefundID,
		TenantID:  tenantID,
		PaymentID: paymentID,
		Gateway:   payment.Gateway,
		Amount:    amount,
		Currency:  payment.Currency,
		Status:    result.Status,
		Reference: result.Reference,
		Reason:    reason,
		CreatedAt: time.Now().UTC(),
	}

	if result.Status == RefundStatusCompleted {
		now := time.Now().UTC()
		refundRecord.ProcessedAt = &now
	}

	if err := o.store.CreateRefund(ctx, refundRecord); err != nil {
		o.logger.Warn("failed to record refund", zap.Error(err))
	}

	// Update payment status if fully refunded
	if totalRefunded+amount >= payment.Amount {
		if err := o.store.UpdatePaymentStatus(ctx, paymentID, PaymentStatusRefunded); err != nil {
			o.logger.Warn("failed to update payment status", zap.Error(err))
		}
	} else if totalRefunded+amount > 0 {
		if err := o.store.UpdatePaymentStatus(ctx, paymentID, PaymentStatusPartiallyRefunded); err != nil {
			o.logger.Warn("failed to update payment status", zap.Error(err))
		}
	}

	o.logger.Info("refund processed",
		zap.String("refund_id", result.RefundID),
		zap.String("payment_id", paymentID),
		zap.Int64("amount", amount),
		zap.String("status", string(result.Status)),
	)

	return result, nil
}

// GetAvailableMethods returns all available payment methods for a tenant.
func (o *Orchestrator) GetAvailableMethods(ctx context.Context, tenantID string) ([]PaymentMethodInfo, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	var allMethods []PaymentMethodInfo
	providers := o.factory.ListProviders()

	for _, provider := range providers {
		gateway, err := o.factory.Get(provider)
		if err != nil {
			continue
		}
		methods, err := gateway.GetMethods(ctx)
		if err != nil {
			o.logger.Warn("failed to get methods from gateway",
				zap.String("gateway", provider),
				zap.Error(err),
			)
			continue
		}
		allMethods = append(allMethods, methods...)
	}

	// Add internal methods
	allMethods = append(allMethods, PaymentMethodInfo{
		ID:         "cash",
		Name:       "Cash",
		Method:     PaymentMethodCash,
		Gateway:    "internal",
		Enabled:    true,
		Currencies: []string{"USD", "EUR", "GBP", "CAD"},
		MinAmount:  0,
		MaxAmount:  99999900,
	}, PaymentMethodInfo{
		ID:         "gift_card",
		Name:       "Gift Card",
		Method:     PaymentMethodGiftCard,
		Gateway:    "wallet",
		Enabled:    true,
		Currencies: []string{"USD", "EUR", "GBP"},
		MinAmount:  1,
		MaxAmount:  99999900,
	}, PaymentMethodInfo{
		ID:         "loyalty",
		Name:       "Loyalty Points",
		Method:     PaymentMethodLoyalty,
		Gateway:    "wallet",
		Enabled:    true,
		Currencies: []string{"USD", "EUR", "GBP"},
		MinAmount:  1,
		MaxAmount:  99999900,
	}, PaymentMethodInfo{
		ID:         "check",
		Name:       "Check",
		Method:     PaymentMethodCheck,
		Gateway:    "internal",
		Enabled:    true,
		Currencies: []string{"USD", "EUR", "GBP", "CAD"},
		MinAmount:  1,
		MaxAmount:  99999900,
	})

	return allMethods, nil
}

// TokenizeCardForGateway tokenizes a card through a specific gateway.
func (o *Orchestrator) TokenizeCardForGateway(ctx context.Context, gatewayName string, card CardData) (*TokenResult, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	gateway, err := o.factory.Get(gatewayName)
	if err != nil {
		return nil, fmt.Errorf("gateway %q not available: %w", gatewayName, err)
	}

	result, err := gateway.TokenizeCard(ctx, card)
	if err != nil {
		o.logger.Error("card tokenization failed",
			zap.String("gateway", gatewayName),
			zap.Error(err),
		)
		return nil, fmt.Errorf("tokenization failed: %w", err)
	}

	o.logger.Info("card tokenized",
		zap.String("gateway", gatewayName),
		zap.String("token", result.Token),
	)

	return result, nil
}

// VoidPayment voids a payment.
func (o *Orchestrator) VoidPayment(ctx context.Context, tenantID, paymentID string) error {
	select {
	case <-ctx.Done():
		return ErrContextCanceled
	default:
	}

	if paymentID == "" {
		return ErrPaymentNotFound
	}

	payment, err := o.store.GetPayment(ctx, tenantID, paymentID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrPaymentNotFound
		}
		return fmt.Errorf("failed to get payment: %w", err)
	}

	// Wallet payments - reverse the wallet transaction
	if payment.Gateway == "wallet" {
		return o.voidWalletPayment(ctx, payment)
	}

	// External gateway
	gateway, err := o.factory.Get(payment.Gateway)
	if err != nil {
		return err
	}

	if err := gateway.Void(ctx, paymentID); err != nil {
		return err
	}

	// Update payment status
	if err := o.store.UpdatePaymentStatus(ctx, paymentID, PaymentStatusCancelled); err != nil {
		o.logger.Warn("failed to update payment status after void", zap.Error(err))
	}

	o.logger.Info("payment voided", zap.String("payment_id", paymentID))
	return nil
}

// GetPaymentStatus retrieves the current status of a payment.
func (o *Orchestrator) GetPaymentStatus(ctx context.Context, tenantID, paymentID string) (*PaymentRecord, error) {
	return o.store.GetPayment(ctx, tenantID, paymentID)
}

// resolveGateway determines which gateway to use for a payment.
func (o *Orchestrator) resolveGateway(req PaymentRequest) string {
	// Check for explicit gateway override
	if req.Metadata != nil {
		if gw, ok := req.Metadata["gateway"].(string); ok && gw != "" {
			return gw
		}
	}

	// Default routing based on tenant config (simplified)
	// In production, this would check tenant configuration
	providers := o.factory.ListProviders()
	if len(providers) > 0 {
		return providers[0]
	}

	return "stripe"
}

// validateRequest validates a payment request.
func (o *Orchestrator) validateRequest(req *PaymentRequest) error {
	if req.TenantID == "" {
		return errors.New("tenant ID is required")
	}
	if req.TransactionID == "" {
		return errors.New("transaction ID is required")
	}
	if req.Amount <= 0 {
		return ErrInvalidAmount
	}
	if req.Currency == "" {
		return errors.New("currency is required")
	}
	if req.Method == "" {
		return errors.New("payment method is required")
	}
	if len(req.Currency) != 3 {
		return errors.New("currency must be a 3-letter ISO code")
	}
	return nil
}

// recordPayment persists a payment record.
func (o *Orchestrator) recordPayment(ctx context.Context, req PaymentRequest, result *PaymentResult, gatewayName string) error {
	record := &PaymentRecord{
		ID:            uuid.New().String(),
		TenantID:      req.TenantID,
		TransactionID: req.TransactionID,
		Gateway:       gatewayName,
		Method:        req.Method,
		Amount:        req.Amount,
		Currency:      req.Currency,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	if result != nil {
		record.Status = result.Status
		record.Reference = result.Reference
		record.CardLast4 = result.CardLast4
		record.CardBrand = result.CardBrand
		record.FailureCode = result.FailureCode
		record.FailureMsg = result.FailureMessage

		if result.CapturedAt != nil {
			record.ProcessedAt = result.CapturedAt
		}

		metadata, _ := json.Marshal(result.RawResponse)
		record.Metadata = metadata
	} else {
		record.Status = PaymentStatusFailed
	}

	return o.store.CreatePayment(ctx, record)
}

// isRefundable checks if a payment can be refunded.
func (o *Orchestrator) isRefundable(payment *PaymentRecord) bool {
	switch payment.Status {
	case PaymentStatusCompleted, PaymentStatusPartiallyRefunded:
		return true
	default:
		return false
	}
}

// isDuplicate checks if a payment for the same transaction and amount was recently processed.
func (o *Orchestrator) isDuplicate(transactionID string, amount int64) bool {
	key := fmt.Sprintf("%s:%d", transactionID, amount)
	o.dedupMu.RLock()
	lastProcessed, exists := o.dedupCache[key]
	o.dedupMu.RUnlock()

	if !exists {
		return false
	}

	// Consider duplicate if processed within last 5 minutes
	return time.Since(lastProcessed) < 5*time.Minute
}

// markProcessed marks a transaction+amount as processed in the dedup cache.
func (o *Orchestrator) markProcessed(transactionID string, amount int64) {
	key := fmt.Sprintf("%s:%d", transactionID, amount)
	o.dedupMu.Lock()
	o.dedupCache[key] = time.Now()
	o.dedupMu.Unlock()
}

// cleanupDedupCache periodically removes old entries from the dedup cache.
func (o *Orchestrator) cleanupDedupCache() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		o.dedupMu.Lock()
		cutoff := time.Now().Add(-10 * time.Minute)
		for key, ts := range o.dedupCache {
			if ts.Before(cutoff) {
				delete(o.dedupCache, key)
			}
		}
		o.dedupMu.Unlock()
	}
}

// processGiftCardPayment processes a gift card payment.
func (o *Orchestrator) processGiftCardPayment(ctx context.Context, req PaymentRequest) (*PaymentResult, error) {
	if o.walletService == nil {
		return nil, fmt.Errorf("%w: gift card payments not configured", ErrGatewayUnavailable)
	}

	cardCode, _ := req.Metadata["gift_card_code"].(string)
	if cardCode == "" {
		return nil, errors.New("gift card code is required")
	}

	return o.walletService.RedeemGiftCard(ctx, req.TenantID, cardCode, req.Amount, req.TransactionID)
}

// processLoyaltyPayment processes a loyalty points payment.
func (o *Orchestrator) processLoyaltyPayment(ctx context.Context, req PaymentRequest) (*PaymentResult, error) {
	if o.walletService == nil {
		return nil, fmt.Errorf("%w: loyalty payments not configured", ErrGatewayUnavailable)
	}

	customerID := req.CustomerID
	if customerID == "" {
		if id, ok := req.Metadata["customer_id"].(string); ok {
			customerID = id
		}
	}
	if customerID == "" {
		return nil, errors.New("customer ID is required for loyalty payment")
	}

	points := req.Amount / 100 // Convert cents to points
	if points <= 0 {
		return nil, errors.New("insufficient amount for loyalty redemption")
	}

	return o.walletService.RedeemLoyaltyPoints(ctx, req.TenantID, customerID, points, req.TransactionID)
}

// processInternalPayment processes internal payments (cash, check).
func (o *Orchestrator) processInternalPayment(ctx context.Context, req PaymentRequest) (*PaymentResult, error) {
	result := &PaymentResult{
		PaymentID:     fmt.Sprintf("%s-%s", strings.ToLower(string(req.Method)), uuid.New().String()[:8]),
		Gateway:       "internal",
		Status:        PaymentStatusCompleted,
		Amount:        req.Amount,
		Currency:      req.Currency,
		Method:        req.Method,
		Reference:     req.TransactionID,
		CreatedAt:     time.Now().UTC(),
	}

	now := time.Now().UTC()
	result.CapturedAt = &now

	if err := o.recordPayment(ctx, req, result, "internal"); err != nil {
		o.logger.Warn("failed to record internal payment", zap.Error(err))
	}

	return result, nil
}

// refundWalletPayment refunds a wallet-based payment.
func (o *Orchestrator) refundWalletPayment(ctx context.Context, payment *PaymentRecord, amount int64) (*RefundResult, error) {
	if o.walletService == nil {
		return nil, fmt.Errorf("%w: wallet service not available", ErrGatewayUnavailable)
	}

	// For gift cards, the refund logic would restore balance
	// This is a simplified implementation
	return &RefundResult{
		RefundID:  uuid.New().String(),
		PaymentID: payment.ID,
		Gateway:   "wallet",
		Status:    RefundStatusCompleted,
		Amount:    amount,
		Currency:  payment.Currency,
		CreatedAt: time.Now().UTC(),
	}, nil
}

// voidWalletPayment voids a wallet-based payment.
func (o *Orchestrator) voidWalletPayment(ctx context.Context, payment *PaymentRecord) error {
	if o.walletService == nil {
		return fmt.Errorf("%w: wallet service not available", ErrGatewayUnavailable)
	}

	// Wallet voids would restore the original balance
	o.logger.Info("wallet payment voided", zap.String("payment_id", payment.ID))
	return nil
}

// SplitPaymentResult holds the result of a split payment.
type SplitPaymentResult struct {
	SplitID        string                    `json:"split_id"`
	TotalAmount    int64                     `json:"total_amount"`
	Processed      int64                     `json:"processed"`
	FailedCount    int                       `json:"failed_count"`
	Status         string                    `json:"status"`
	PaymentResults []SplitPaymentResultItem  `json:"payment_results"`
}

// SplitPaymentResultItem holds the result of a single split payment.
type SplitPaymentResultItem struct {
	Method  PaymentMethod  `json:"method"`
	Amount  int64          `json:"amount"`
	Success bool           `json:"success"`
	Result  *PaymentResult `json:"result,omitempty"`
	Error   error          `json:"error,omitempty"`
}

// GetPaymentSummary returns a summary of payments for a transaction.
func (o *Orchestrator) GetPaymentSummary(ctx context.Context, tenantID, transactionID string) (*PaymentSummary, error) {
	payments, err := o.store.ListPayments(ctx, tenantID, transactionID)
	if err != nil {
		return nil, fmt.Errorf("failed to list payments: %w", err)
	}

	summary := &PaymentSummary{
		PaymentCount: len(payments),
		ByMethod:     make(map[string]int64),
		ByGateway:    make(map[string]int64),
	}

	for _, p := range payments {
		summary.TotalAmount += p.Amount
		if p.Status == PaymentStatusCompleted {
			summary.CompletedAmount += p.Amount
		}
		summary.ByMethod[string(p.Method)] += p.Amount
		summary.ByGateway[p.Gateway] += p.Amount

		switch p.Status {
		case PaymentStatusCompleted:
			summary.CompletedCount++
		case PaymentStatusFailed:
			summary.FailedCount++
		case PaymentStatusPending:
			summary.PendingCount++
		}
	}

	return summary, nil
}

// PaymentSummary holds a summary of payments for a transaction.
type PaymentSummary struct {
	TotalAmount     int64          `json:"total_amount"`
	CompletedAmount int64          `json:"completed_amount"`
	PaymentCount    int            `json:"payment_count"`
	CompletedCount  int            `json:"completed_count"`
	FailedCount     int            `json:"failed_count"`
	PendingCount    int            `json:"pending_count"`
	ByMethod        map[string]int64 `json:"by_method"`
	ByGateway       map[string]int64 `json:"by_gateway"`
}
