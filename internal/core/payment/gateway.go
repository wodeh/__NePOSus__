package payment

import (
	"context"
	"errors"
)

// Common gateway errors.
var (
	ErrGatewayUnavailable    = errors.New("payment gateway is unavailable")
	ErrPaymentDeclined       = errors.New("payment was declined")
	ErrInvalidCard           = errors.New("invalid card data")
	ErrPaymentNotFound       = errors.New("payment not found")
	ErrRefundNotAllowed      = errors.New("refund not allowed for this payment")
	ErrRefundAmountExceeds   = errors.New("refund amount exceeds payment amount")
	ErrVoidNotAllowed        = errors.New("void not allowed for this payment")
	ErrInvalidAmount         = errors.New("invalid payment amount")
	ErrUnsupportedMethod     = errors.New("unsupported payment method")
	ErrDuplicatePayment      = errors.New("duplicate payment detected")
	ErrGatewayTimeout        = errors.New("payment gateway timeout")
	ErrGatewayError          = errors.New("payment gateway error")
	Err3DSRequired           = errors.New("3D Secure authentication required")
	ErrContextCanceled       = errors.New("payment operation canceled")
)

// Gateway defines the interface for payment gateway implementations.
type Gateway interface {
	// Process processes a payment request.
	Process(ctx context.Context, req PaymentRequest) (*PaymentResult, error)
	// Refund refunds all or part of a payment.
	Refund(ctx context.Context, paymentID string, amount int64) (*RefundResult, error)
	// GetMethods returns the payment methods supported by this gateway.
	GetMethods(ctx context.Context) ([]PaymentMethodInfo, error)
	// TokenizeCard tokenizes card data for future use.
	TokenizeCard(ctx context.Context, card CardData) (*TokenResult, error)
	// Void cancels an authorized but not yet captured payment.
	Void(ctx context.Context, paymentID string) error
}

// GatewayFactory creates Gateway instances by provider name.
type GatewayFactory struct {
	gateways map[string]Gateway
}

// NewGatewayFactory creates a new GatewayFactory.
func NewGatewayFactory() *GatewayFactory {
	return &GatewayFactory{
		gateways: make(map[string]Gateway),
	}
}

// Register registers a gateway under a provider name.
func (gf *GatewayFactory) Register(provider string, gateway Gateway) {
	gf.gateways[provider] = gateway
}

// Get retrieves a gateway by provider name.
func (gf *GatewayFactory) Get(provider string) (Gateway, error) {
	gw, ok := gf.gateways[provider]
	if !ok {
		return nil, ErrGatewayUnavailable
	}
	return gw, nil
}

// ListProviders returns all registered gateway providers.
func (gf *GatewayFactory) ListProviders() []string {
	providers := make([]string, 0, len(gf.gateways))
	for name := range gf.gateways {
		providers = append(providers, name)
	}
	return providers
}

// IsRegistered checks if a gateway provider is registered.
func (gf *GatewayFactory) IsRegistered(provider string) bool {
	_, ok := gf.gateways[provider]
	return ok
}
