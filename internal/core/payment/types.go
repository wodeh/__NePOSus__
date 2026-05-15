package payment

import (
	"time"
)

// PaymentRequest contains the data needed to process a payment.
type PaymentRequest struct {
	ID            string                 `json:"id"`
	TenantID      string                 `json:"tenant_id" validate:"required"`
	TransactionID string                 `json:"transaction_id" validate:"required"`
	Amount        int64                  `json:"amount" validate:"required,min=1"` // cents
	Currency      string                 `json:"currency" validate:"required,len=3"` // ISO 4217
	Method        PaymentMethod          `json:"method" validate:"required"`
	Card          *CardData              `json:"card,omitempty"`
	Token         string                 `json:"token,omitempty"`      // tokenized card
	Metadata      map[string]interface{} `json:"metadata,omitempty"`
	CustomerID    string                 `json:"customer_id,omitempty"`
	CustomerEmail string                 `json:"customer_email,omitempty"`
	IP            string                 `json:"ip,omitempty"`
	UserAgent     string                 `json:"user_agent,omitempty"`
	ReturnURL     string                 `json:"return_url,omitempty"`
	WebhookURL    string                 `json:"webhook_url,omitempty"`
}

// PaymentResult contains the result of a processed payment.
type PaymentResult struct {
	PaymentID       string            `json:"payment_id"`
	Gateway         string            `json:"gateway"`
	Status          PaymentStatus     `json:"status"`
	Amount          int64             `json:"amount"`
	Currency        string            `json:"currency"`
	Method          PaymentMethod     `json:"method"`
	Reference       string            `json:"reference"`         // gateway reference
	TransactionRef  string            `json:"transaction_ref"`   // transaction-level reference
	CardLast4       string            `json:"card_last4,omitempty"`
	CardBrand       string            `json:"card_brand,omitempty"`
	CardExpiryMonth string            `json:"card_expiry_month,omitempty"`
	CardExpiryYear  string            `json:"card_expiry_year,omitempty"`
	FailureCode     string            `json:"failure_code,omitempty"`
	FailureMessage  string            `json:"failure_message,omitempty"`
	CapturedAt      *time.Time        `json:"captured_at,omitempty"`
	ReceiptURL      string            `json:"receipt_url,omitempty"`
	Metadata        map[string]interface{} `json:"metadata,omitempty"`
	RawResponse     map[string]interface{} `json:"raw_response,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
}

// RefundResult contains the result of a refund operation.
type RefundResult struct {
	RefundID    string        `json:"refund_id"`
	PaymentID   string        `json:"payment_id"`
	Gateway     string        `json:"gateway"`
	Status      RefundStatus  `json:"status"`
	Amount      int64         `json:"amount"`
	Currency    string        `json:"currency"`
	Reason      string        `json:"reason,omitempty"`
	Reference   string        `json:"reference"`
	ProcessedAt *time.Time    `json:"processed_at,omitempty"`
	CreatedAt   time.Time     `json:"created_at"`
}

// TokenResult contains the result of a card tokenization.
type TokenResult struct {
	Token           string    `json:"token"`
	Gateway         string    `json:"gateway"`
	CardLast4       string    `json:"card_last4"`
	CardBrand       string    `json:"card_brand"`
	CardExpiryMonth string    `json:"card_expiry_month"`
	CardExpiryYear  string    `json:"card_expiry_year"`
	CardholderName  string    `json:"cardholder_name,omitempty"`
	Fingerprint     string    `json:"fingerprint"`
	Country         string    `json:"country,omitempty"`
	Funding         string    `json:"funding,omitempty"` // credit, debit, prepaid, unknown
	CreatedAt       time.Time `json:"created_at"`
}

// CardData contains raw card information for processing or tokenization.
// This is NEVER persisted - only used for one-time processing.
type CardData struct {
	Number          string `json:"number" validate:"required,credit_card"`
	ExpiryMonth     string `json:"expiry_month" validate:"required,len=2"`
	ExpiryYear      string `json:"expiry_year" validate:"required,len=4"`
	CVC             string `json:"cvc" validate:"required,min=3,max=4"`
	CardholderName  string `json:"cardholder_name" validate:"required"`
	PostalCode      string `json:"postal_code,omitempty"`
	Country         string `json:"country,omitempty"` // ISO 3166-1 alpha-2
}

// PaymentMethod defines supported payment methods.
type PaymentMethod string

const (
	PaymentMethodCard       PaymentMethod = "card"
	PaymentMethodCash       PaymentMethod = "cash"
	PaymentMethodGiftCard   PaymentMethod = "gift_card"
	PaymentMethodLoyalty    PaymentMethod = "loyalty"
	PaymentMethodBankTransfer PaymentMethod = "bank_transfer"
	PaymentMethodCheck      PaymentMethod = "check"
	PaymentMethodOther      PaymentMethod = "other"
)

// PaymentStatus represents the status of a payment.
type PaymentStatus string

const (
	PaymentStatusPending    PaymentStatus = "pending"
	PaymentStatusProcessing PaymentStatus = "processing"
	PaymentStatusCompleted  PaymentStatus = "completed"
	PaymentStatusFailed     PaymentStatus = "failed"
	PaymentStatusCancelled  PaymentStatus = "cancelled"
	PaymentStatusRefunded   PaymentStatus = "refunded"
	PaymentStatusPartiallyRefunded PaymentStatus = "partially_refunded"
	PaymentStatusDisputed   PaymentStatus = "disputed"
)

// RefundStatus represents the status of a refund.
type RefundStatus string

const (
	RefundStatusPending   RefundStatus = "pending"
	RefundStatusCompleted RefundStatus = "completed"
	RefundStatusFailed    RefundStatus = "failed"
	RefundStatusCancelled RefundStatus = "cancelled"
)

// PaymentMethodInfo provides information about an available payment method.
type PaymentMethodInfo struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Method      PaymentMethod     `json:"method"`
	Gateway     string            `json:"gateway"`
	Enabled     bool              `json:"enabled"`
	Currencies  []string          `json:"currencies"`
	MinAmount   int64             `json:"min_amount"` // cents
	MaxAmount   int64             `json:"max_amount"` // cents
	Requires3DS bool              `json:"requires_3ds"`
	Settings    map[string]interface{} `json:"settings,omitempty"`
}

// SplitPayment represents a payment split across multiple methods.
type SplitPayment struct {
	ID       string        `json:"id"`
	Method   PaymentMethod `json:"method"`
	Amount   int64         `json:"amount"` // cents
	Gateway  string        `json:"gateway"`
	Reference string       `json:"reference,omitempty"`
	Status   PaymentStatus `json:"status"`
	Result   *PaymentResult `json:"result,omitempty"`
}

// VoidResult contains the result of a void operation.
type VoidResult struct {
	PaymentID   string    `json:"payment_id"`
	Gateway     string    `json:"gateway"`
	Status      string    `json:"status"`
	VoidedAt    time.Time `json:"voided_at"`
}

// GatewayConfig holds configuration for a payment gateway.
type GatewayConfig struct {
	Name          string            `json:"name"`
	Provider      string            `json:"provider"`
	Enabled       bool              `json:"enabled"`
	TestMode      bool              `json:"test_mode"`
	APIKey        string            `json:"api_key"`
	APISecret     string            `json:"api_secret"`
	WebhookSecret string            `json:"webhook_secret"`
	Endpoint      string            `json:"endpoint"`
	Timeout       int               `json:"timeout"` // seconds
	RetryCount    int               `json:"retry_count"`
	Extra         map[string]interface{} `json:"extra,omitempty"`
}

// WebhookEvent represents a payment gateway webhook event.
type WebhookEvent struct {
	ID          string                 `json:"id"`
	Gateway     string                 `json:"gateway"`
	EventType   string                 `json:"event_type"`
	PaymentID   string                 `json:"payment_id"`
	Data        map[string]interface{} `json:"data"`
	ReceivedAt  time.Time              `json:"received_at"`
	Signature   string                 `json:"signature"`
	RawBody     []byte                 `json:"raw_body"`
	Processed   bool                   `json:"processed"`
}

// IsFinal reports whether the payment is in a terminal state.
func (ps PaymentStatus) IsFinal() bool {
	switch ps {
	case PaymentStatusCompleted, PaymentStatusFailed, PaymentStatusCancelled,
		PaymentStatusRefunded, PaymentStatusPartiallyRefunded:
		return true
	default:
		return false
	}
}

// IsSuccessful reports whether the payment completed successfully.
func (ps PaymentStatus) IsSuccessful() bool {
	return ps == PaymentStatusCompleted
}

// IsFinal reports whether the refund is in a terminal state.
func (rs RefundStatus) IsFinal() bool {
	switch rs {
	case RefundStatusCompleted, RefundStatusFailed, RefundStatusCancelled:
		return true
	default:
		return false
	}
}

// IsSuccessful reports whether the refund completed successfully.
func (rs RefundStatus) IsSuccessful() bool {
	return rs == RefundStatusCompleted
}
