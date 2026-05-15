package checkout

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

const (
	suspendTokenTTL      = 24 * time.Hour
	voidApprovalThreshold = 100000 // $1000 in cents - requires dual approval
)

// Common checkout errors.
var (
	ErrTransactionNotFound    = errors.New("transaction not found")
	ErrTransactionCompleted   = errors.New("transaction is already completed")
	ErrTransactionVoided      = errors.New("transaction is already voided")
	ErrInvalidTransactionState = errors.New("invalid transaction state for operation")
	ErrItemNotFound           = errors.New("item not found in transaction")
	ErrProductNotFound        = errors.New("product not found")
	ErrInvalidQuantity        = errors.New("invalid quantity")
	ErrPaymentFailed          = errors.New("payment processing failed")
	ErrInsufficientPayment    = errors.New("insufficient payment amount")
	ErrVoidNotAllowed         = errors.New("void not allowed for this transaction")
	ErrVoidRequiresApproval   = errors.New("void requires manager approval")
	ErrSuspendTokenExpired    = errors.New("suspend token has expired")
	ErrSuspendTokenInvalid    = errors.New("invalid suspend token")
	ErrInvalidDiscount        = errors.New("invalid discount")
	ErrIdempotencyViolation   = errors.New("duplicate request detected")
	ErrContextCanceled        = errors.New("operation canceled")
)

// TransactionStore defines the persistence interface for transactions.
type TransactionStore interface {
	Create(ctx context.Context, tx *Transaction) error
	GetByID(ctx context.Context, tenantID, txID string) (*Transaction, error)
	Update(ctx context.Context, tx *Transaction) error
	List(ctx context.Context, filter TransactionFilter) ([]*Transaction, int64, error)
	AddItem(ctx context.Context, item *TransactionItem) error
	RemoveItem(ctx context.Context, tenantID, txID, itemID string) error
	UpdateItem(ctx context.Context, item *TransactionItem) error
	AddDiscount(ctx context.Context, discount *Discount) error
	GetDiscounts(ctx context.Context, tenantID, txID string) ([]*Discount, error)
	AddPayment(ctx context.Context, payment *PaymentInfo) error
	GetPayments(ctx context.Context, tenantID, txID string) ([]*PaymentInfo, error)
	AddAuditEntry(ctx context.Context, entry *AuditEntry) error
	GetAuditTrail(ctx context.Context, tenantID, txID string) ([]*AuditEntry, error)
}

// ProductService defines the interface for product lookups.
type ProductService interface {
	GetByID(ctx context.Context, tenantID, productID string) (*ProductInfo, error)
	GetBySKU(ctx context.Context, tenantID, sku string) (*ProductInfo, error)
	CheckStock(ctx context.Context, tenantID, productID string, quantity float64) (bool, error)
	DeductStock(ctx context.Context, tenantID, productID string, quantity float64) error
}

// ProductInfo holds product details needed for transaction processing.
type ProductInfo struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	SKU         string  `json:"sku"`
	UnitPrice   int64   `json:"unit_price"`  // cents
	CostPrice   int64   `json:"cost_price"`  // cents
	TaxRate     float64 `json:"tax_rate"`    // percentage
	TrackStock  bool    `json:"track_stock"`
	StockQty    float64 `json:"stock_qty"`
	CategoryID  string  `json:"category_id"`
	AllowDiscounts bool `json:"allow_discounts"`
}

// PaymentService defines the interface for payment processing.
type PaymentService interface {
	ProcessPayment(ctx context.Context, req PaymentRequest) (*PaymentResult, error)
	ProcessSplitPayment(ctx context.Context, txID string, payments []SplitPaymentRequest) ([]*PaymentResult, error)
	RefundPayment(ctx context.Context, paymentID string, amount int64) (*RefundResult, error)
}

// PaymentRequest holds a payment processing request.
type PaymentRequest struct {
	TenantID      string `json:"tenant_id"`
	TransactionID string `json:"transaction_id"`
	Amount        int64  `json:"amount"`         // cents
	Method        string `json:"method"`
	Gateway       string `json:"gateway"`
	Reference     string `json:"reference"`
}

// PaymentResult holds the result of a payment.
type PaymentResult struct {
	PaymentID string `json:"payment_id"`
	Status    string `json:"status"`
	Reference string `json:"reference"`
	Amount    int64  `json:"amount"`
}

// RefundResult holds the result of a refund.
type RefundResult struct {
	RefundID  string `json:"refund_id"`
	PaymentID string `json:"payment_id"`
	Status    string `json:"status"`
	Amount    int64  `json:"amount"`
}

// SplitPaymentRequest holds a single payment in a split payment.
type SplitPaymentRequest struct {
	Method  string `json:"method"`
	Amount  int64  `json:"amount"` // cents
	Gateway string `json:"gateway"`
}

// AuditService defines the interface for audit logging.
type AuditService interface {
	LogAction(ctx context.Context, entry *AuditEntry) error
	GetTrail(ctx context.Context, tenantID, txID string) ([]*AuditEntry, error)
}

// TransactionService implements the core transaction processing logic.
type TransactionService struct {
	store          TransactionStore
	productService ProductService
	paymentService PaymentService
	idempotency    *IdempotencyService
	discountEngine *DiscountEngine
	auditService   AuditService
	logger         *zap.Logger
	mu             sync.RWMutex
}

// NewTransactionService creates a new TransactionService.
func NewTransactionService(
	store TransactionStore,
	productService ProductService,
	paymentService PaymentService,
	idempotency *IdempotencyService,
	auditService AuditService,
	logger *zap.Logger,
) *TransactionService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &TransactionService{
		store:          store,
		productService: productService,
		paymentService: paymentService,
		idempotency:    idempotency,
		discountEngine: NewDiscountEngine(),
		auditService:   auditService,
		logger:         logger,
	}
}

// Create creates a new transaction with idempotency protection.
func (s *TransactionService) Create(ctx context.Context, req CreateTransactionRequest) (*Transaction, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if req.IdempotencyKey == "" {
		req.IdempotencyKey = uuid.New().String()
	}

	result, err := s.idempotency.Process(ctx, req.IdempotencyKey, req.TenantID, "", func() (interface{}, error) {
		return s.createTransaction(ctx, req)
	})
	if err != nil {
		if errors.Is(err, ErrIdempotencyKeyExists) {
			return nil, ErrIdempotencyViolation
		}
		return nil, err
	}

	return result.(*Transaction), nil
}

// createTransaction performs the actual transaction creation.
func (s *TransactionService) createTransaction(ctx context.Context, req CreateTransactionRequest) (interface{}, error) {
	tx := &Transaction{
		ID:             uuid.New().String(),
		TenantID:       req.TenantID,
		RegisterID:     req.RegisterID,
		CashierID:      req.CashierID,
		CustomerID:     req.CustomerID,
		Type:           req.Type,
		Status:         TransactionStatusDraft,
		IdempotencyKey: req.IdempotencyKey,
		Notes:          req.Notes,
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}

	// Process and validate items
	for _, itemReq := range req.Items {
		item, err := s.validateAndBuildItem(ctx, req.TenantID, tx.ID, itemReq)
		if err != nil {
			s.logger.Warn("failed to validate item",
				zap.String("product_id", itemReq.ProductID),
				zap.Error(err),
			)
			return nil, fmt.Errorf("item validation failed for %s: %w", itemReq.ProductID, err)
		}
		tx.Items = append(tx.Items, *item)
	}

	// Calculate totals
	tx.CalculateTotals()

	// Persist
	if err := s.store.Create(ctx, tx); err != nil {
		s.logger.Error("failed to create transaction", zap.Error(err))
		return nil, fmt.Errorf("failed to create transaction: %w", err)
	}

	// Audit log
	if err := s.logAudit(ctx, tx, "create", tx.CashierID, "cashier", "Transaction created", tx, nil); err != nil {
		s.logger.Warn("failed to create audit entry", zap.Error(err))
	}

	s.logger.Info("transaction created",
		zap.String("transaction_id", tx.ID),
		zap.String("tenant_id", tx.TenantID),
		zap.Int("items", len(tx.Items)),
		zap.Int64("grand_total", tx.GrandTotal),
	)

	return tx, nil
}

// AddItem adds a product to an existing transaction.
func (s *TransactionService) AddItem(ctx context.Context, txID string, item TransactionItem) (*Transaction, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	tx, err := s.getAndValidateTransaction(ctx, "", txID, TransactionStatusDraft)
	if err != nil {
		return nil, err
	}

	// Validate and build item
	newItem, err := s.validateAndBuildItem(ctx, tx.TenantID, tx.ID, item)
	if err != nil {
		return nil, err
	}
	newItem.AddedBy = item.AddedBy
	if newItem.AddedBy == "" {
		newItem.AddedBy = tx.CashierID
	}
	newItem.AddedAt = time.Now().UTC()

	// Persist
	if err := s.store.AddItem(ctx, newItem); err != nil {
		s.logger.Error("failed to add item", zap.Error(err))
		return nil, fmt.Errorf("failed to add item: %w", err)
	}

	// Update in-memory and recalculate
	tx.Items = append(tx.Items, *newItem)
	tx.CalculateTotals()
	tx.UpdatedAt = time.Now().UTC()

	if err := s.store.Update(ctx, tx); err != nil {
		s.logger.Error("failed to update transaction after adding item", zap.Error(err))
		return nil, fmt.Errorf("failed to update transaction: %w", err)
	}

	s.logAudit(ctx, tx, "add_item", newItem.AddedBy, "cashier",
		fmt.Sprintf("Added item %s (qty: %.2f)", newItem.ProductName, newItem.Quantity), nil, nil)

	return tx, nil
}

// RemoveItem removes an item from a transaction and recalculates totals.
func (s *TransactionService) RemoveItem(ctx context.Context, txID, itemID string) (*Transaction, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	tx, err := s.getAndValidateTransaction(ctx, "", txID, TransactionStatusDraft)
	if err != nil {
		return nil, err
	}

	// Find the item
	found := false
	for i := range tx.Items {
		if tx.Items[i].ID == itemID {
			found = true
			// Remove item by swapping with last and truncating
			tx.Items[i] = tx.Items[len(tx.Items)-1]
			tx.Items = tx.Items[:len(tx.Items)-1]
			break
		}
	}
	if !found {
		return nil, ErrItemNotFound
	}

	// Remove from persistence
	if err := s.store.RemoveItem(ctx, tx.TenantID, txID, itemID); err != nil {
		s.logger.Error("failed to remove item", zap.Error(err))
		return nil, fmt.Errorf("failed to remove item: %w", err)
	}

	// Recalculate
	tx.CalculateTotals()
	tx.UpdatedAt = time.Now().UTC()

	if err := s.store.Update(ctx, tx); err != nil {
		s.logger.Error("failed to update transaction after removing item", zap.Error(err))
		return nil, fmt.Errorf("failed to update transaction: %w", err)
	}

	s.logAudit(ctx, tx, "remove_item", tx.CashierID, "cashier",
		fmt.Sprintf("Removed item %s from transaction", itemID), nil, nil)

	return tx, nil
}

// UpdateQuantity updates an item's quantity and recalculates totals.
func (s *TransactionService) UpdateQuantity(ctx context.Context, txID, itemID string, quantity float64) (*Transaction, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if quantity <= 0 {
		return nil, ErrInvalidQuantity
	}

	tx, err := s.getAndValidateTransaction(ctx, "", txID, TransactionStatusDraft)
	if err != nil {
		return nil, err
	}

	// Find and update item
	found := false
	for i := range tx.Items {
		if tx.Items[i].ID == itemID {
			found = true
			tx.Items[i].Quantity = quantity
			// Recalculate item-level amounts
			itemTotal := int64(float64(tx.Items[i].UnitPrice) * quantity)
			tx.Items[i].TaxAmt = int64(float64(itemTotal-tx.Items[i].DiscountAmt) * tx.Items[i].TaxRate / 100)
			tx.Items[i].TotalAmt = itemTotal - tx.Items[i].DiscountAmt + tx.Items[i].TaxAmt
			break
		}
	}
	if !found {
		return nil, ErrItemNotFound
	}

	// Persist
	for i := range tx.Items {
		if tx.Items[i].ID == itemID {
			if err := s.store.UpdateItem(ctx, &tx.Items[i]); err != nil {
				s.logger.Error("failed to update item quantity", zap.Error(err))
				return nil, fmt.Errorf("failed to update item: %w", err)
			}
			break
		}
	}

	tx.CalculateTotals()
	tx.UpdatedAt = time.Now().UTC()

	if err := s.store.Update(ctx, tx); err != nil {
		s.logger.Error("failed to update transaction after quantity change", zap.Error(err))
		return nil, fmt.Errorf("failed to update transaction: %w", err)
	}

	s.logAudit(ctx, tx, "update_quantity", tx.CashierID, "cashier",
		fmt.Sprintf("Updated item %s quantity to %.2f", itemID, quantity), nil, nil)

	return tx, nil
}

// ApplyDiscount applies a discount to a transaction with role-based validation.
func (s *TransactionService) ApplyDiscount(ctx context.Context, txID string, discount Discount, actorRoles []string) (*Transaction, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	tx, err := s.getAndValidateTransaction(ctx, "", txID, TransactionStatusDraft)
	if err != nil {
		return nil, err
	}

	// Validate discount
	if err := s.discountEngine.CanApplyDiscount(discount, actorRoles, tx.GrandTotal); err != nil {
		return nil, fmt.Errorf("discount validation failed: %w", err)
	}

	// Calculate discount amount
	discountAmount, err := s.discountEngine.CalculateDiscount(discount, tx)
	if err != nil {
		return nil, fmt.Errorf("discount calculation failed: %w", err)
	}

	discount.ID = uuid.New().String()
	discount.TransactionID = tx.ID
	discount.Amount = discountAmount
	discount.AppliedAt = time.Now().UTC()
	if discount.AppliedBy == "" {
		discount.AppliedBy = tx.CashierID
	}

	// Persist discount
	if err := s.store.AddDiscount(ctx, &discount); err != nil {
		s.logger.Error("failed to add discount", zap.Error(err))
		return nil, fmt.Errorf("failed to apply discount: %w", err)
	}

	// Apply discount to the transaction
	if discount.TargetItemID != "" {
		// Apply to specific item
		for i := range tx.Items {
			if tx.Items[i].ID == discount.TargetItemID || tx.Items[i].ProductID == discount.TargetItemID {
				tx.Items[i].DiscountAmt += discountAmount
				itemTotal := int64(float64(tx.Items[i].UnitPrice) * tx.Items[i].Quantity)
				tx.Items[i].TaxAmt = int64(float64(itemTotal-tx.Items[i].DiscountAmt) * tx.Items[i].TaxRate / 100)
				tx.Items[i].TotalAmt = itemTotal - tx.Items[i].DiscountAmt + tx.Items[i].TaxAmt
				break
			}
		}
	}

	tx.DiscountTotal += discountAmount
	tx.GrandTotal = tx.Subtotal - tx.DiscountTotal + tx.TaxTotal
	tx.UpdatedAt = time.Now().UTC()

	if err := s.store.Update(ctx, tx); err != nil {
		s.logger.Error("failed to update transaction after discount", zap.Error(err))
		return nil, fmt.Errorf("failed to update transaction: %w", err)
	}

	s.logAudit(ctx, tx, "apply_discount", discount.AppliedBy, strings.Join(actorRoles, ","),
		fmt.Sprintf("Applied %s discount of %d cents", discount.Type, discountAmount), nil, nil)

	return tx, nil
}

// Suspend saves a transaction's state and returns a suspend token (valid 24h).
func (s *TransactionService) Suspend(ctx context.Context, txID string) (*SuspendToken, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	tx, err := s.getAndValidateTransaction(ctx, "", txID, TransactionStatusDraft)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	tx.Status = TransactionStatusSuspended
	tx.SuspendedAt = &now
	tx.UpdatedAt = now

	tokenStr := uuid.New().String()
	tx.SuspendToken = &tokenStr

	suspendToken := &SuspendToken{
		Token:         tokenStr,
		TransactionID: tx.ID,
		TenantID:      tx.TenantID,
		CreatedAt:     now,
		ExpiresAt:     now.Add(suspendTokenTTL),
	}

	if err := s.store.Update(ctx, tx); err != nil {
		s.logger.Error("failed to suspend transaction", zap.Error(err))
		return nil, fmt.Errorf("failed to suspend transaction: %w", err)
	}

	s.logAudit(ctx, tx, "suspend", tx.CashierID, "cashier",
		"Transaction suspended", nil, nil)

	s.logger.Info("transaction suspended",
		zap.String("transaction_id", tx.ID),
		zap.String("suspend_token", tokenStr),
	)

	return suspendToken, nil
}

// Resume loads a transaction from its suspended state.
func (s *TransactionService) Resume(ctx context.Context, token SuspendToken) (*Transaction, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if token.IsExpired() {
		return nil, ErrSuspendTokenExpired
	}

	tx, err := s.store.GetByID(ctx, token.TenantID, token.TransactionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrTransactionNotFound
		}
		return nil, fmt.Errorf("failed to get suspended transaction: %w", err)
	}

	if tx.Status != TransactionStatusSuspended {
		return nil, fmt.Errorf("%w: transaction is not suspended", ErrInvalidTransactionState)
	}

	if tx.SuspendToken == nil || *tx.SuspendToken != token.Token {
		return nil, ErrSuspendTokenInvalid
	}

	tx.Status = TransactionStatusDraft
	tx.SuspendedAt = nil
	tx.SuspendToken = nil
	tx.UpdatedAt = time.Now().UTC()

	if err := s.store.Update(ctx, tx); err != nil {
		s.logger.Error("failed to resume transaction", zap.Error(err))
		return nil, fmt.Errorf("failed to resume transaction: %w", err)
	}

	s.logAudit(ctx, tx, "resume", tx.CashierID, "cashier",
		"Transaction resumed from suspend", nil, nil)

	s.logger.Info("transaction resumed",
		zap.String("transaction_id", tx.ID),
	)

	return tx, nil
}

// Void voids a transaction. High-value voids require dual approval.
func (s *TransactionService) Void(ctx context.Context, txID string, reason string, voidedBy string, approverID *string) error {
	select {
	case <-ctx.Done():
		return ErrContextCanceled
	default:
	}

	if reason == "" {
		return errors.New("void reason is required")
	}

	tx, err := s.store.GetByID(ctx, "", txID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTransactionNotFound
		}
		return fmt.Errorf("failed to get transaction: %w", err)
	}

	if tx.Status == TransactionStatusVoided {
		return ErrTransactionVoided
	}
	if tx.Status == TransactionStatusCompleted {
		return fmt.Errorf("%w: completed transaction must be refunded, not voided", ErrVoidNotAllowed)
	}
	if tx.Status == TransactionStatusSuspended {
		return fmt.Errorf("%w: cannot void suspended transaction", ErrInvalidTransactionState)
	}

	// Check dual-approval for high-value voids (>$1000)
	if tx.GrandTotal >= voidApprovalThreshold {
		if approverID == nil || *approverID == "" {
			return ErrVoidRequiresApproval
		}
		if *approverID == voidedBy {
			return fmt.Errorf("%w: void approver must be different from void initiator", ErrVoidRequiresApproval)
		}
	}

	now := time.Now().UTC()
	tx.Status = TransactionStatusVoided
	tx.VoidReason = &reason
	tx.VoidedBy = &voidedBy
	tx.VoidedAt = &now
	tx.UpdatedAt = now

	if err := s.store.Update(ctx, tx); err != nil {
		s.logger.Error("failed to void transaction", zap.Error(err))
		return fmt.Errorf("failed to void transaction: %w", err)
	}

	details := fmt.Sprintf("Transaction voided. Reason: %s", reason)
	if approverID != nil {
		details += fmt.Sprintf(". Approved by: %s", *approverID)
	}

	s.logAudit(ctx, tx, "void", voidedBy, "cashier", details, tx, tx)

	s.logger.Info("transaction voided",
		zap.String("transaction_id", tx.ID),
		zap.String("voided_by", voidedBy),
		zap.String("reason", reason),
		zap.Int64("grand_total", tx.GrandTotal),
	)

	return nil
}

// Complete finalizes a transaction: process payments, deduct inventory, log audit.
func (s *TransactionService) Complete(ctx context.Context, txID string, cashierID string, payments []PaymentInfo) (*Transaction, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	tx, err := s.getAndValidateTransaction(ctx, "", txID, TransactionStatusDraft)
	if err != nil {
		return nil, err
	}

	if tx.GrandTotal <= 0 && len(tx.Items) > 0 {
		return nil, errors.New("transaction has no items")
	}

	// Calculate total payments
	var totalPaid int64
	for _, p := range payments {
		totalPaid += p.Amount
	}

	// Validate payment amount covers the total
	if totalPaid < tx.GrandTotal {
		return nil, fmt.Errorf("%w: expected %d, got %d", ErrInsufficientPayment, tx.GrandTotal, totalPaid)
	}

	// Process payments
	for i := range payments {
		payments[i].ID = uuid.New().String()
		payments[i].TransactionID = tx.ID
		payments[i].CreatedAt = time.Now().UTC()
		payments[i].Status = "completed"
		payments[i].ProcessedAt = func() *time.Time { t := time.Now().UTC(); return &t }()

		if err := s.store.AddPayment(ctx, &payments[i]); err != nil {
			s.logger.Error("failed to record payment", zap.Error(err))
			return nil, fmt.Errorf("payment recording failed: %w", err)
		}
	}

	tx.Payments = payments

	// Deduct inventory
	for _, item := range tx.Items {
		if item.IsReturned {
			continue
		}
		if err := s.productService.DeductStock(ctx, tx.TenantID, item.ProductID, item.Quantity); err != nil {
			s.logger.Warn("failed to deduct stock",
				zap.String("product_id", item.ProductID),
				zap.Error(err),
			)
			// Continue processing - stock issues should not block completion
			// but should be flagged for reconciliation
		}
	}

	now := time.Now().UTC()
	tx.Status = TransactionStatusCompleted
	tx.UpdatedAt = now
	tx.CompletedAt = &now

	if err := s.store.Update(ctx, tx); err != nil {
		s.logger.Error("failed to complete transaction", zap.Error(err))
		return nil, fmt.Errorf("failed to complete transaction: %w", err)
	}

	// Build payment summary
	tx.PaymentSummary = map[string]interface{}{
		"total_paid":    totalPaid,
		"change_due":    totalPaid - tx.GrandTotal,
		"payment_count": len(payments),
		"methods":       extractPaymentMethods(payments),
	}

	s.logAudit(ctx, tx, "complete", cashierID, "cashier",
		fmt.Sprintf("Transaction completed. Total: %d cents", tx.GrandTotal), nil, nil)

	s.logger.Info("transaction completed",
		zap.String("transaction_id", tx.ID),
		zap.Int64("grand_total", tx.GrandTotal),
		zap.Int("payment_count", len(payments)),
	)

	return tx, nil
}

// Get retrieves a transaction by ID.
func (s *TransactionService) Get(ctx context.Context, tenantID, txID string) (*Transaction, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	tx, err := s.store.GetByID(ctx, tenantID, txID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrTransactionNotFound
		}
		return nil, fmt.Errorf("failed to get transaction: %w", err)
	}

	return tx, nil
}

// List retrieves transactions with pagination and filters.
func (s *TransactionService) List(ctx context.Context, filter TransactionFilter) ([]*Transaction, int64, error) {
	select {
	case <-ctx.Done():
		return nil, 0, ErrContextCanceled
	default:
	}

	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	if filter.SortBy == "" {
		filter.SortBy = "created_at"
	}
	if filter.SortOrder == "" {
		filter.SortOrder = "desc"
	}

	transactions, total, err := s.store.List(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list transactions: %w", err)
	}

	return transactions, total, nil
}

// validateAndBuildItem validates a product and builds a transaction item.
func (s *TransactionService) validateAndBuildItem(ctx context.Context, tenantID, txID string, item TransactionItem) (*TransactionItem, error) {
	if item.ProductID == "" && item.SKU == "" {
		return nil, errors.New("product_id or sku is required")
	}
	if item.Quantity <= 0 {
		return nil, ErrInvalidQuantity
	}

	// Look up product
	var product *ProductInfo
	var err error
	if item.ProductID != "" {
		product, err = s.productService.GetByID(ctx, tenantID, item.ProductID)
	} else {
		product, err = s.productService.GetBySKU(ctx, tenantID, item.SKU)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrProductNotFound, err)
	}

	// Check stock
	if product.TrackStock {
		inStock, err := s.productService.CheckStock(ctx, tenantID, product.ID, item.Quantity)
		if err != nil {
			s.logger.Warn("failed to check stock", zap.Error(err))
		} else if !inStock {
			return nil, fmt.Errorf("insufficient stock for product %s", product.Name)
		}
	}

	// Build item
	result := &TransactionItem{
		ID:            uuid.New().String(),
		TransactionID: txID,
		ProductID:     product.ID,
		ProductName:   product.Name,
		SKU:           product.SKU,
		Quantity:      item.Quantity,
		UnitPrice:     product.UnitPrice,
		DiscountAmt:   0,
		TaxRate:       product.TaxRate,
		CostPrice:     product.CostPrice,
		IsReturned:    false,
		Modifiers:     item.Modifiers,
		Notes:         item.Notes,
		AddedAt:       time.Now().UTC(),
	}

	// Calculate item amounts
	itemTotal := int64(float64(result.UnitPrice) * result.Quantity)
	result.TaxAmt = int64(float64(itemTotal) * result.TaxRate / 100)
	result.TotalAmt = itemTotal + result.TaxAmt

	return result, nil
}

// getAndValidateTransaction retrieves a transaction and validates its state.
func (s *TransactionService) getAndValidateTransaction(ctx context.Context, tenantID, txID string, expectedStatus TransactionStatus) (*Transaction, error) {
	tx, err := s.store.GetByID(ctx, tenantID, txID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrTransactionNotFound
		}
		return nil, fmt.Errorf("failed to get transaction: %w", err)
	}

	switch tx.Status {
	case TransactionStatusCompleted:
		return nil, ErrTransactionCompleted
	case TransactionStatusVoided:
		return nil, ErrTransactionVoided
	}

	if expectedStatus != "" && tx.Status != expectedStatus {
		return nil, fmt.Errorf("%w: expected %s, got %s",
			ErrInvalidTransactionState, expectedStatus, tx.Status)
	}

	return tx, nil
}

// logAudit creates an audit log entry.
func (s *TransactionService) logAudit(ctx context.Context, tx *Transaction, action, actorID, actorRole, details string, before, after interface{}) error {
	var beforeJSON, afterJSON *string
	if before != nil {
		b, err := json.Marshal(before)
		if err == nil {
			s := string(b)
			beforeJSON = &s
		}
	}
	if after != nil {
		a, err := json.Marshal(after)
		if err == nil {
			s := string(a)
			afterJSON = &s
		}
	}

	entry := &AuditEntry{
		ID:            uuid.New().String(),
		TransactionID: tx.ID,
		TenantID:      tx.TenantID,
		Action:        action,
		ActorID:       actorID,
		ActorRole:     actorRole,
		Details:       details,
		BeforeState:   beforeJSON,
		AfterState:    afterJSON,
		CreatedAt:     time.Now().UTC(),
	}

	if err := s.store.AddAuditEntry(ctx, entry); err != nil {
		return fmt.Errorf("failed to add audit entry: %w", err)
	}
	return nil
}

// extractPaymentMethods extracts unique payment method names.
func extractPaymentMethods(payments []PaymentInfo) []string {
	seen := make(map[string]bool)
	var methods []string
	for _, p := range payments {
		if !seen[p.Method] {
			seen[p.Method] = true
			methods = append(methods, p.Method)
		}
	}
	return methods
}
