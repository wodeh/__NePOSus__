package payment

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// MockGateway is a mock payment gateway for testing.
type MockGateway struct{}

func (m *MockGateway) Process(ctx context.Context, req PaymentRequest) (*PaymentResult, error) {
	return &PaymentResult{
		PaymentID: "mock-payment-id",
		Status:    PaymentStatusCompleted,
		Amount:    req.Amount,
		Currency:  req.Currency,
		Method:    req.Method,
		Reference: "mock-ref",
	}, nil
}

func (m *MockGateway) Refund(ctx context.Context, paymentID string, amount int64) (*RefundResult, error) {
	return &RefundResult{
		RefundID:  "mock-refund-id",
		PaymentID: paymentID,
		Status:    RefundStatusCompleted,
		Amount:    amount,
	}, nil
}

func (m *MockGateway) GetMethods(ctx context.Context) ([]PaymentMethodInfo, error) {
	return []PaymentMethodInfo{
		{
			ID:      "mock_card",
			Name:    "Mock Card",
			Method:  PaymentMethodCard,
			Gateway: "mock",
			Enabled: true,
		},
	}, nil
}

func (m *MockGateway) TokenizeCard(ctx context.Context, card CardData) (*TokenResult, error) {
	return &TokenResult{
		Token:     "mock-token",
		Gateway:   "mock",
		CardLast4: card.Number[len(card.Number)-4:],
	}, nil
}

func (m *MockGateway) Void(ctx context.Context, paymentID string) error {
	return nil
}

func TestNewGatewayFactory(t *testing.T) {
	gf := NewGatewayFactory()
	require.NotNil(t, gf)
	assert.NotNil(t, gf.gateways)
	assert.Empty(t, gf.ListProviders())
}

func TestGatewayFactory_RegisterAndGet(t *testing.T) {
	gf := NewGatewayFactory()
	mock := &MockGateway{}

	gf.Register("mock", mock)
	assert.Len(t, gf.ListProviders(), 1)
	assert.True(t, gf.IsRegistered("mock"))

	gw, err := gf.Get("mock")
	require.NoError(t, err)
	assert.Equal(t, mock, gw)
}

func TestGatewayFactory_Get_NotFound(t *testing.T) {
	gf := NewGatewayFactory()

	_, err := gf.Get("nonexistent")
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrGatewayUnavailable)
}

func TestGatewayFactory_IsRegistered(t *testing.T) {
	gf := NewGatewayFactory()
	gf.Register("stripe", &MockGateway{})

	assert.True(t, gf.IsRegistered("stripe"))
	assert.False(t, gf.IsRegistered("adyen"))
}

func TestGatewayFactory_ListProviders(t *testing.T) {
	gf := NewGatewayFactory()
	gf.Register("stripe", &MockGateway{})
	gf.Register("adyen", &MockGateway{})

	providers := gf.ListProviders()
	assert.Len(t, providers, 2)
	assert.Contains(t, providers, "stripe")
	assert.Contains(t, providers, "adyen")
}

func TestMockGateway_Process(t *testing.T) {
	mock := &MockGateway{}
	ctx := context.Background()

	req := PaymentRequest{
		Amount:   10000,
		Currency: "USD",
		Method:   PaymentMethodCard,
	}

	result, err := mock.Process(ctx, req)
	require.NoError(t, err)
	assert.Equal(t, "mock-payment-id", result.PaymentID)
	assert.Equal(t, PaymentStatusCompleted, result.Status)
	assert.Equal(t, int64(10000), result.Amount)
}

func TestMockGateway_Refund(t *testing.T) {
	mock := &MockGateway{}
	ctx := context.Background()

	result, err := mock.Refund(ctx, "payment-1", 5000)
	require.NoError(t, err)
	assert.Equal(t, "mock-refund-id", result.RefundID)
	assert.Equal(t, RefundStatusCompleted, result.Status)
	assert.Equal(t, int64(5000), result.Amount)
}

func TestMockGateway_GetMethods(t *testing.T) {
	mock := &MockGateway{}
	ctx := context.Background()

	methods, err := mock.GetMethods(ctx)
	require.NoError(t, err)
	assert.Len(t, methods, 1)
	assert.Equal(t, "mock_card", methods[0].ID)
}

func TestMockGateway_TokenizeCard(t *testing.T) {
	mock := &MockGateway{}
	ctx := context.Background()

	card := CardData{
		Number:         "4111111111111111",
		ExpiryMonth:    "12",
		ExpiryYear:     "2025",
		CVC:            "123",
		CardholderName: "Test User",
	}

	result, err := mock.TokenizeCard(ctx, card)
	require.NoError(t, err)
	assert.Equal(t, "mock-token", result.Token)
	assert.Equal(t, "1111", result.CardLast4)
}

func TestMockGateway_Void(t *testing.T) {
	mock := &MockGateway{}
	ctx := context.Background()

	err := mock.Void(ctx, "payment-1")
	assert.NoError(t, err)
}

func TestPaymentStatus_IsFinal(t *testing.T) {
	assert.True(t, PaymentStatusCompleted.IsFinal())
	assert.True(t, PaymentStatusFailed.IsFinal())
	assert.True(t, PaymentStatusCancelled.IsFinal())
	assert.True(t, PaymentStatusRefunded.IsFinal())
	assert.True(t, PaymentStatusPartiallyRefunded.IsFinal())
	assert.False(t, PaymentStatusPending.IsFinal())
	assert.False(t, PaymentStatusProcessing.IsFinal())
}

func TestPaymentStatus_IsSuccessful(t *testing.T) {
	assert.True(t, PaymentStatusCompleted.IsSuccessful())
	assert.False(t, PaymentStatusFailed.IsSuccessful())
	assert.False(t, PaymentStatusPending.IsSuccessful())
}

func TestRefundStatus_IsFinal(t *testing.T) {
	assert.True(t, RefundStatusCompleted.IsFinal())
	assert.True(t, RefundStatusFailed.IsFinal())
	assert.True(t, RefundStatusCancelled.IsFinal())
	assert.False(t, RefundStatusPending.IsFinal())
}

func TestRefundStatus_IsSuccessful(t *testing.T) {
	assert.True(t, RefundStatusCompleted.IsSuccessful())
	assert.False(t, RefundStatusFailed.IsSuccessful())
	assert.False(t, RefundStatusPending.IsSuccessful())
}
