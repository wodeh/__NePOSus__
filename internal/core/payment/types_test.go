package payment

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPaymentMethodConstants(t *testing.T) {
	assert.Equal(t, PaymentMethod("card"), PaymentMethodCard)
	assert.Equal(t, PaymentMethod("cash"), PaymentMethodCash)
	assert.Equal(t, PaymentMethod("gift_card"), PaymentMethodGiftCard)
	assert.Equal(t, PaymentMethod("loyalty"), PaymentMethodLoyalty)
	assert.Equal(t, PaymentMethod("bank_transfer"), PaymentMethodBankTransfer)
	assert.Equal(t, PaymentMethod("check"), PaymentMethodCheck)
	assert.Equal(t, PaymentMethod("other"), PaymentMethodOther)
}

func TestPaymentStatusConstants(t *testing.T) {
	assert.Equal(t, PaymentStatus("pending"), PaymentStatusPending)
	assert.Equal(t, PaymentStatus("processing"), PaymentStatusProcessing)
	assert.Equal(t, PaymentStatus("completed"), PaymentStatusCompleted)
	assert.Equal(t, PaymentStatus("failed"), PaymentStatusFailed)
	assert.Equal(t, PaymentStatus("cancelled"), PaymentStatusCancelled)
	assert.Equal(t, PaymentStatus("refunded"), PaymentStatusRefunded)
	assert.Equal(t, PaymentStatus("partially_refunded"), PaymentStatusPartiallyRefunded)
	assert.Equal(t, PaymentStatus("disputed"), PaymentStatusDisputed)
}

func TestRefundStatusConstants(t *testing.T) {
	assert.Equal(t, RefundStatus("pending"), RefundStatusPending)
	assert.Equal(t, RefundStatus("completed"), RefundStatusCompleted)
	assert.Equal(t, RefundStatus("failed"), RefundStatusFailed)
	assert.Equal(t, RefundStatus("cancelled"), RefundStatusCancelled)
}

func TestPaymentStatusIsFinal(t *testing.T) {
	tests := []struct {
		status   PaymentStatus
		expected bool
	}{
		{PaymentStatusCompleted, true},
		{PaymentStatusFailed, true},
		{PaymentStatusCancelled, true},
		{PaymentStatusRefunded, true},
		{PaymentStatusPartiallyRefunded, true},
		{PaymentStatusPending, false},
		{PaymentStatusProcessing, false},
		{PaymentStatusDisputed, false},
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.status.IsFinal())
		})
	}
}

func TestPaymentStatusIsSuccessful(t *testing.T) {
	assert.True(t, PaymentStatusCompleted.IsSuccessful())
	assert.False(t, PaymentStatusFailed.IsSuccessful())
	assert.False(t, PaymentStatusPending.IsSuccessful())
	assert.False(t, PaymentStatusProcessing.IsSuccessful())
}

func TestRefundStatusIsFinal(t *testing.T) {
	assert.True(t, RefundStatusCompleted.IsFinal())
	assert.True(t, RefundStatusFailed.IsFinal())
	assert.True(t, RefundStatusCancelled.IsFinal())
	assert.False(t, RefundStatusPending.IsFinal())
}

func TestRefundStatusIsSuccessful(t *testing.T) {
	assert.True(t, RefundStatusCompleted.IsSuccessful())
	assert.False(t, RefundStatusFailed.IsSuccessful())
	assert.False(t, RefundStatusPending.IsSuccessful())
}

func TestPaymentRequestValidation(t *testing.T) {
	req := PaymentRequest{
		ID:            "pay-1",
		TenantID:      "tenant-1",
		TransactionID: "tx-1",
		Amount:        10000,
		Currency:      "USD",
		Method:        PaymentMethodCard,
		Card: &CardData{
			Number:         "4111111111111111",
			ExpiryMonth:    "12",
			ExpiryYear:     "2025",
			CVC:            "123",
			CardholderName: "John Doe",
		},
		CustomerID: "cust-1",
	}

	assert.Equal(t, "pay-1", req.ID)
	assert.Equal(t, "tenant-1", req.TenantID)
	assert.Equal(t, int64(10000), req.Amount)
	assert.Equal(t, "USD", req.Currency)
	assert.Equal(t, PaymentMethodCard, req.Method)
	assert.Equal(t, "4111111111111111", req.Card.Number)
}

func TestPaymentResult(t *testing.T) {
	result := PaymentResult{
		PaymentID: "pay-1",
		Gateway:   "stripe",
		Status:    PaymentStatusCompleted,
		Amount:    10000,
		Currency:  "USD",
		Method:    PaymentMethodCard,
		Reference: "ref-1",
		CardLast4: "4242",
		CardBrand: "visa",
	}

	assert.Equal(t, "pay-1", result.PaymentID)
	assert.Equal(t, "stripe", result.Gateway)
	assert.Equal(t, PaymentStatusCompleted, result.Status)
	assert.Equal(t, int64(10000), result.Amount)
	assert.Equal(t, "visa", result.CardBrand)
}

func TestTokenResult(t *testing.T) {
	token := TokenResult{
		Token:           "tok-1",
		Gateway:         "stripe",
		CardLast4:       "4242",
		CardBrand:       "visa",
		CardExpiryMonth: "12",
		CardExpiryYear:  "2025",
		Fingerprint:     "fp-1",
		Funding:         "credit",
	}

	assert.Equal(t, "tok-1", token.Token)
	assert.Equal(t, "stripe", token.Gateway)
	assert.Equal(t, "4242", token.CardLast4)
	assert.Equal(t, "visa", token.CardBrand)
	assert.Equal(t, "credit", token.Funding)
}

func TestCardData(t *testing.T) {
	card := CardData{
		Number:         "4111111111111111",
		ExpiryMonth:    "12",
		ExpiryYear:     "2025",
		CVC:            "123",
		CardholderName: "John Doe",
		PostalCode:     "12345",
		Country:        "US",
	}

	assert.Equal(t, "4111111111111111", card.Number)
	assert.Equal(t, "12", card.ExpiryMonth)
	assert.Equal(t, "2025", card.ExpiryYear)
	assert.Equal(t, "123", card.CVC)
	assert.Equal(t, "John Doe", card.CardholderName)
	assert.Equal(t, "12345", card.PostalCode)
	assert.Equal(t, "US", card.Country)
}

func TestRefundResult(t *testing.T) {
	refund := RefundResult{
		RefundID:  "refund-1",
		PaymentID: "pay-1",
		Gateway:   "stripe",
		Status:    RefundStatusCompleted,
		Amount:    5000,
		Currency:  "USD",
		Reason:    "Customer request",
	}

	assert.Equal(t, "refund-1", refund.RefundID)
	assert.Equal(t, "pay-1", refund.PaymentID)
	assert.Equal(t, RefundStatusCompleted, refund.Status)
	assert.Equal(t, int64(5000), refund.Amount)
	assert.Equal(t, "Customer request", refund.Reason)
}

func TestSplitPayment(t *testing.T) {
	split := SplitPayment{
		ID:      "split-1",
		Method:  PaymentMethodCard,
		Amount:  5000,
		Gateway: "stripe",
		Status:  PaymentStatusCompleted,
	}

	assert.Equal(t, "split-1", split.ID)
	assert.Equal(t, PaymentMethodCard, split.Method)
	assert.Equal(t, int64(5000), split.Amount)
	assert.Equal(t, "stripe", split.Gateway)
	assert.Equal(t, PaymentStatusCompleted, split.Status)
}

func TestPaymentMethodInfo(t *testing.T) {
	method := PaymentMethodInfo{
		ID:          "stripe_card",
		Name:        "Credit Card",
		Method:      PaymentMethodCard,
		Gateway:     "stripe",
		Enabled:     true,
		Currencies:  []string{"USD", "EUR"},
		MinAmount:   50,
		MaxAmount:   99999900,
		Requires3DS: true,
	}

	assert.Equal(t, "stripe_card", method.ID)
	assert.True(t, method.Enabled)
	assert.True(t, method.Requires3DS)
	assert.Equal(t, int64(50), method.MinAmount)
}

func TestGatewayConfig(t *testing.T) {
	config := GatewayConfig{
		Name:          "Stripe",
		Provider:      "stripe",
		Enabled:       true,
		TestMode:      true,
		APIKey:        "sk_test_xxx",
		APISecret:     "secret",
		WebhookSecret: "whsec_xxx",
		Endpoint:      "https://api.stripe.com",
		Timeout:       30,
		RetryCount:    3,
	}

	assert.Equal(t, "Stripe", config.Name)
	assert.True(t, config.TestMode)
	assert.Equal(t, 30, config.Timeout)
	assert.Equal(t, 3, config.RetryCount)
}

func TestPaymentRecord(t *testing.T) {
	record := PaymentRecord{
		ID:            "pay-1",
		TenantID:      "tenant-1",
		TransactionID: "tx-1",
		Gateway:       "stripe",
		Method:        PaymentMethodCard,
		Amount:        10000,
		Currency:      "USD",
		Status:        PaymentStatusCompleted,
		Reference:     "ref-1",
	}

	assert.Equal(t, "pay-1", record.ID)
	assert.Equal(t, "stripe", record.Gateway)
	assert.Equal(t, PaymentStatusCompleted, record.Status)
}

func TestRefundRecord(t *testing.T) {
	record := RefundRecord{
		ID:        "refund-1",
		TenantID:  "tenant-1",
		PaymentID: "pay-1",
		Gateway:   "stripe",
		Amount:    5000,
		Currency:  "USD",
		Status:    RefundStatusCompleted,
		Reason:    "Customer request",
	}

	assert.Equal(t, "refund-1", record.ID)
	assert.Equal(t, "pay-1", record.PaymentID)
	assert.Equal(t, RefundStatusCompleted, record.Status)
}
