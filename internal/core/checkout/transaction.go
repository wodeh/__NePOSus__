package checkout

import (
	"time"
)

// TransactionType represents the type of transaction.
type TransactionType string

const (
	TransactionTypeSale     TransactionType = "sale"
	TransactionTypeRefund   TransactionType = "refund"
	TransactionTypeExchange TransactionType = "exchange"
)

// TransactionStatus represents the current status of a transaction.
type TransactionStatus string

const (
	TransactionStatusDraft     TransactionStatus = "draft"
	TransactionStatusSuspended TransactionStatus = "suspended"
	TransactionStatusCompleted TransactionStatus = "completed"
	TransactionStatusVoided    TransactionStatus = "voided"
)

// Transaction represents a point-of-sale transaction.
type Transaction struct {
	ID             string                 `json:"id"`
	TenantID       string                 `json:"tenant_id"`
	RegisterID     string                 `json:"register_id"`
	CashierID      string                 `json:"cashier_id"`
	CustomerID     *string                `json:"customer_id,omitempty"`
	Type           TransactionType        `json:"type"`
	Status         TransactionStatus      `json:"status"`
	Items          []TransactionItem      `json:"items"`
	Subtotal       int64                  `json:"subtotal"`        // cents
	TaxTotal       int64                  `json:"tax_total"`       // cents
	DiscountTotal  int64                  `json:"discount_total"`  // cents
	GrandTotal     int64                  `json:"grand_total"`     // cents
	Payments       []PaymentInfo          `json:"payments"`
	PaymentSummary map[string]interface{} `json:"payment_summary"`
	IdempotencyKey string                 `json:"idempotency_key"`
	SuspendedAt    *time.Time             `json:"suspended_at,omitempty"`
	SuspendToken   *string                `json:"suspend_token,omitempty"`
	VoidReason     *string                `json:"void_reason,omitempty"`
	VoidedBy       *string                `json:"voided_by,omitempty"`
	VoidedAt       *time.Time             `json:"voided_at,omitempty"`
	Notes          string                 `json:"notes"`
	CreatedAt      time.Time              `json:"created_at"`
	UpdatedAt      time.Time              `json:"updated_at"`
	CompletedAt    *time.Time             `json:"completed_at,omitempty"`
}

// TransactionItem represents a line item within a transaction.
type TransactionItem struct {
	ID          string  `json:"id"`
	TransactionID string `json:"transaction_id"`
	ProductID   string  `json:"product_id"`
	ProductName string  `json:"product_name"`
	SKU         string  `json:"sku"`
	Quantity    float64 `json:"quantity"`
	UnitPrice   int64   `json:"unit_price"`   // cents
	DiscountAmt int64   `json:"discount_amt"` // cents
	TaxRate     float64 `json:"tax_rate"`     // percentage, e.g., 8.5
	TaxAmt      int64   `json:"tax_amt"`      // cents
	TotalAmt    int64   `json:"total_amt"`    // cents (after discount + tax)
	CostPrice   int64   `json:"cost_price"`   // cents, for margin calculation
	IsReturned  bool    `json:"is_returned"`
	ReturnQty   float64 `json:"return_qty"`
	ReturnReason *string `json:"return_reason,omitempty"`
	Modifiers   []ItemModifier `json:"modifiers,omitempty"`
	SerialNumber *string `json:"serial_number,omitempty"`
	Notes       string  `json:"notes"`
	AddedBy     string  `json:"added_by"`
	AddedAt     time.Time `json:"added_at"`
}

// ItemModifier represents a modifier applied to a transaction item.
type ItemModifier struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Price    int64  `json:"price"` // cents, can be negative for discounts
	Quantity float64 `json:"quantity"`
	GroupID  string `json:"group_id"`
}

// PaymentInfo represents a payment applied to a transaction.
type PaymentInfo struct {
	ID            string    `json:"id"`
	TransactionID string    `json:"transaction_id"`
	Method        string    `json:"method"`        // cash, card, gift_card, loyalty, stripe, adyen
	Amount        int64     `json:"amount"`        // cents
	TipAmount     int64     `json:"tip_amount"`    // cents
	Reference     string    `json:"reference"`     // payment gateway reference
	Status        string    `json:"status"`        // pending, completed, failed, refunded, voided
	Gateway       string    `json:"gateway"`       // stripe, adyen, internal
	CardLast4     string    `json:"card_last4,omitempty"`
	CardBrand     string    `json:"card_brand,omitempty"`
	ProcessedAt   *time.Time `json:"processed_at,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// Discount represents a discount applied to a transaction.
type Discount struct {
	ID          string          `json:"id"`
	TransactionID string        `json:"transaction_id"`
	Name        string          `json:"name"`
	Type        DiscountType    `json:"type"`        // percentage, fixed_amount, buy_x_get_y
	Value       float64         `json:"value"`       // percentage or fixed amount
	Amount      int64           `json:"amount"`      // calculated discount in cents
	BuyQty      float64         `json:"buy_qty,omitempty"`       // for buy_x_get_y
	GetQty      float64         `json:"get_qty,omitempty"`       // for buy_x_get_y
	TargetItemID string         `json:"target_item_id,omitempty"` // specific item to discount
	AutoApply   bool            `json:"auto_apply"`
	Code        string          `json:"code,omitempty"`           // promo code
	RequiresApproval bool       `json:"requires_approval"`
	ApprovedBy  *string         `json:"approved_by,omitempty"`
	AppliedBy   string          `json:"applied_by"`
	AppliedAt   time.Time       `json:"applied_at"`
}

// DiscountType defines the type of discount.
type DiscountType string

const (
	DiscountTypePercentage  DiscountType = "percentage"
	DiscountTypeFixedAmount DiscountType = "fixed_amount"
	DiscountTypeBuyXGetY    DiscountType = "buy_x_get_y"
)

// SuspendToken represents a token used to resume a suspended transaction.
type SuspendToken struct {
	Token       string    `json:"token"`
	TransactionID string  `json:"transaction_id"`
	TenantID    string    `json:"tenant_id"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// IsExpired reports whether the suspend token has expired.
func (st *SuspendToken) IsExpired() bool {
	return time.Now().UTC().After(st.ExpiresAt)
}

// CreateTransactionRequest contains the data needed to create a new transaction.
type CreateTransactionRequest struct {
	TenantID     string            `json:"tenant_id" validate:"required"`
	RegisterID   string            `json:"register_id" validate:"required"`
	CashierID    string            `json:"cashier_id" validate:"required"`
	CustomerID   *string           `json:"customer_id,omitempty"`
	Type         TransactionType   `json:"type" validate:"required,oneof=sale refund exchange"`
	IdempotencyKey string          `json:"idempotency_key" validate:"required"`
	Items        []TransactionItem `json:"items" validate:"required,min=1,dive"`
	Notes        string            `json:"notes"`
}

// TransactionFilter provides filtering options for listing transactions.
type TransactionFilter struct {
	TenantID    string            `json:"tenant_id" validate:"required"`
	RegisterID  string            `json:"register_id,omitempty"`
	CashierID   string            `json:"cashier_id,omitempty"`
	CustomerID  string            `json:"customer_id,omitempty"`
	Status      TransactionStatus `json:"status,omitempty"`
	Type        TransactionType   `json:"type,omitempty"`
	StartDate   *time.Time        `json:"start_date,omitempty"`
	EndDate     *time.Time        `json:"end_date,omitempty"`
	MinAmount   int64             `json:"min_amount,omitempty"` // cents
	MaxAmount   int64             `json:"max_amount,omitempty"` // cents
	SearchQuery string            `json:"search_query,omitempty"`
	Limit       int               `json:"limit" validate:"min=1,max=100"`
	Offset      int               `json:"offset" validate:"min=0"`
	SortBy      string            `json:"sort_by,omitempty"`
	SortOrder   string            `json:"sort_order,omitempty"` // asc, desc
}

// DefaultTransactionFilter returns a filter with sensible defaults.
func DefaultTransactionFilter(tenantID string) TransactionFilter {
	return TransactionFilter{
		TenantID:  tenantID,
		Limit:     20,
		Offset:    0,
		SortBy:    "created_at",
		SortOrder: "desc",
	}
}

// VoidRequest contains the data needed to void a transaction.
type VoidRequest struct {
	TransactionID string `json:"transaction_id" validate:"required"`
	Reason        string `json:"reason" validate:"required,min=1,max=500"`
	VoidedBy      string `json:"voided_by" validate:"required"`
	// Dual approval for high-value voids
	ApproverID    string `json:"approver_id,omitempty"`
}

// CompleteRequest contains the data needed to complete a transaction.
type CompleteRequest struct {
	TransactionID string        `json:"transaction_id" validate:"required"`
	Payments      []PaymentInfo `json:"payments" validate:"required,min=1,dive"`
	CashierID     string        `json:"cashier_id" validate:"required"`
}

// TransactionStats holds aggregated transaction statistics.
type TransactionStats struct {
	TotalTransactions int64   `json:"total_transactions"`
	TotalSales        int64   `json:"total_sales"`     // cents
	TotalRefunds      int64   `json:"total_refunds"`   // cents
	TotalDiscounts    int64   `json:"total_discounts"` // cents
	TotalTax          int64   `json:"total_tax"`       // cents
	AverageOrderValue int64   `json:"average_order_value"` // cents
	ItemCount         int64   `json:"item_count"`
	VoidCount         int64   `json:"void_count"`
}

// AuditEntry represents an audit log entry for transaction operations.
type AuditEntry struct {
	ID            string    `json:"id"`
	TransactionID string    `json:"transaction_id"`
	TenantID      string    `json:"tenant_id"`
	Action        string    `json:"action"`        // create, add_item, remove_item, apply_discount, suspend, resume, void, complete
	ActorID       string    `json:"actor_id"`      // user who performed the action
	ActorRole     string    `json:"actor_role"`
	Details       string    `json:"details"`       // JSON-encoded details
	BeforeState   *string   `json:"before_state,omitempty"`
	AfterState    *string   `json:"after_state,omitempty"`
	IPAddress     string    `json:"ip_address"`
	CreatedAt     time.Time `json:"created_at"`
}

// CalculateTotals recalculates all financial totals for a transaction based on its items.
func (t *Transaction) CalculateTotals() {
	var subtotal, taxTotal, discountTotal int64

	for i := range t.Items {
		item := &t.Items[i]
		if item.IsReturned {
			continue
		}
		itemTotal := int64(float64(item.UnitPrice) * item.Quantity)
		itemDiscount := item.DiscountAmt
		itemTax := int64(float64(itemTotal-itemDiscount) * item.TaxRate / 100)

		item.TaxAmt = itemTax
		item.TotalAmt = itemTotal - itemDiscount + itemTax

		subtotal += itemTotal
		discountTotal += itemDiscount
		taxTotal += itemTax
	}

	t.Subtotal = subtotal
	t.DiscountTotal = discountTotal
	t.TaxTotal = taxTotal
	t.GrandTotal = subtotal - discountTotal + taxTotal
}
