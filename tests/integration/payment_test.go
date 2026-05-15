package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nexus/pos/internal/api/handlers"
	"github.com/nexus/pos/internal/core/payment"
	"github.com/nexus/pos/internal/shared"
)

// mockPaymentService is a test implementation of payment.Service.
type mockPaymentService struct{}

func (m *mockPaymentService) Process(ctx context.Context, tenantID string, req payment.PaymentRequest) (*payment.PaymentResult, error) {
	return &payment.PaymentResult{
		PaymentID:     "pay-1",
		TransactionID: req.TransactionID,
		Status:        "approved",
		Amount:        req.Amount,
		Currency:      req.Currency,
		Method:        req.Method,
	}, nil
}

func (m *mockPaymentService) Refund(ctx context.Context, tenantID string, req payment.RefundRequest) (*payment.RefundResult, error) {
	return &payment.RefundResult{
		RefundID:  "ref-1",
		PaymentID: req.PaymentID,
		Amount:    req.Amount,
		Status:    "approved",
		Reason:    req.Reason,
	}, nil
}

func (m *mockPaymentService) Split(ctx context.Context, tenantID string, req payment.SplitRequest) (*payment.PaymentResult, error) {
	return &payment.PaymentResult{
		PaymentID:     "split-1",
		TransactionID: req.TransactionID,
		Status:        "approved",
		Amount:        100.00,
		Currency:      req.Currency,
		Method:        "split",
	}, nil
}

func (m *mockPaymentService) GetMethods(ctx context.Context, tenantID string) ([]payment.PaymentMethod, error) {
	return []payment.PaymentMethod{
		{ID: "cash", Name: "Cash", Type: "cash", Enabled: true},
		{ID: "card", Name: "Credit Card", Type: "card", Enabled: true},
		{ID: "digital", Name: "Digital Wallet", Type: "digital", Enabled: true},
	}, nil
}

func (m *mockPaymentService) Tokenize(ctx context.Context, tenantID string, card payment.CardData) (*payment.Token, error) {
	return &payment.Token{
		Token:       "tok-visa-1234",
		Last4:       "1234",
		Brand:       "visa",
		ExpiryMonth: card.ExpiryMonth,
		ExpiryYear:  card.ExpiryYear,
	}, nil
}

func TestPayment_ProcessPayment(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	paymentHandler := handlers.NewPaymentHandler(&mockPaymentService{}, nil)
	paymentHandler.RegisterRoutes(app)

	tenantID := "test-tenant"

	processBody := map[string]interface{}{
		"transaction_id": "tx-1",
		"method":         "cash",
		"amount":         55.99,
		"currency":       "USD",
		"tip":            5.00,
	}
	processJSON, _ := json.Marshal(processBody)

	req := httptest.NewRequest(http.MethodPost, "/payments/process", bytes.NewReader(processJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", tenantID)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var processResp shared.ResponseEnvelope
	body, _ := io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &processResp)
	require.NoError(t, err)
	assert.True(t, processResp.Success)

	respData, _ := json.Marshal(processResp.Data)
	var result map[string]interface{}
	err = json.Unmarshal(respData, &result)
	require.NoError(t, err)
	assert.Equal(t, "pay-1", result["payment_id"])
	assert.Equal(t, "approved", result["status"])
	assert.Equal(t, 55.99, result["amount"])
	assert.Equal(t, "cash", result["method"])
}

func TestPayment_CardPayment_RequiresToken(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	paymentHandler := handlers.NewPaymentHandler(&mockPaymentService{}, nil)
	paymentHandler.RegisterRoutes(app)

	processBody := map[string]interface{}{
		"transaction_id": "tx-1",
		"method":         "card",
		"amount":         55.99,
		"currency":       "USD",
	}
	processJSON, _ := json.Marshal(processBody)

	req := httptest.NewRequest(http.MethodPost, "/payments/process", bytes.NewReader(processJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", "test-tenant")
	resp, err := app.Test(req)
	require.NoError(t, err)
	// Should fail because no card_token provided for card payment
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestPayment_Refund(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	paymentHandler := handlers.NewPaymentHandler(&mockPaymentService{}, nil)
	paymentHandler.RegisterRoutes(app)

	refundBody := map[string]interface{}{
		"payment_id": "pay-1",
		"amount":     25.00,
		"reason":     "Customer complaint",
	}
	refundJSON, _ := json.Marshal(refundBody)

	req := httptest.NewRequest(http.MethodPost, "/payments/refund", bytes.NewReader(refundJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", "test-tenant")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var refundResp shared.ResponseEnvelope
	body, _ := io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &refundResp)
	require.NoError(t, err)
	assert.True(t, refundResp.Success)

	respData, _ := json.Marshal(refundResp.Data)
	var result map[string]interface{}
	err = json.Unmarshal(respData, &result)
	require.NoError(t, err)
	assert.Equal(t, "ref-1", result["refund_id"])
	assert.Equal(t, "approved", result["status"])
	assert.Equal(t, 25.00, result["amount"])
}

func TestPayment_SplitBill(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	paymentHandler := handlers.NewPaymentHandler(&mockPaymentService{}, nil)
	paymentHandler.RegisterRoutes(app)

	splitBody := map[string]interface{}{
		"transaction_id": "tx-1",
		"currency":       "USD",
		"payments": []map[string]interface{}{
			{"method": "cash", "amount": 50.00},
			{"method": "card", "amount": 50.00, "card_token": "tok-123"},
		},
	}
	splitJSON, _ := json.Marshal(splitBody)

	req := httptest.NewRequest(http.MethodPost, "/payments/split", bytes.NewReader(splitJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", "test-tenant")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var splitResp shared.ResponseEnvelope
	body, _ := io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &splitResp)
	require.NoError(t, err)
	assert.True(t, splitResp.Success)
}

func TestPayment_GetMethods(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	paymentHandler := handlers.NewPaymentHandler(&mockPaymentService{}, nil)
	paymentHandler.RegisterRoutes(app)

	req := httptest.NewRequest(http.MethodGet, "/payments/methods", nil)
	req.Header.Set("X-Tenant-ID", "test-tenant")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var methodsResp shared.ResponseEnvelope
	body, _ := io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &methodsResp)
	require.NoError(t, err)
	assert.True(t, methodsResp.Success)

	respData, _ := json.Marshal(methodsResp.Data)
	var methods []map[string]interface{}
	err = json.Unmarshal(respData, &methods)
	require.NoError(t, err)
	assert.Len(t, methods, 3)
}

func TestPayment_TokenizeCard(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	paymentHandler := handlers.NewPaymentHandler(&mockPaymentService{}, nil)
	paymentHandler.RegisterRoutes(app)

	cardBody := map[string]interface{}{
		"number":       "4111111111111111",
		"expiry_month": 12,
		"expiry_year":  2027,
		"cvc":          "123",
		"holder_name":  "Test User",
	}
	cardJSON, _ := json.Marshal(cardBody)

	req := httptest.NewRequest(http.MethodPost, "/payments/tokenize", bytes.NewReader(cardJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", "test-tenant")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var tokenResp shared.ResponseEnvelope
	body, _ := io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &tokenResp)
	require.NoError(t, err)
	assert.True(t, tokenResp.Success)

	respData, _ := json.Marshal(tokenResp.Data)
	var token map[string]interface{}
	err = json.Unmarshal(respData, &token)
	require.NoError(t, err)
	assert.Equal(t, "tok-visa-1234", token["token"])
	assert.Equal(t, "1234", token["last4"])
	assert.Equal(t, "visa", token["brand"])
	// Card number should NOT be in response
	assert.Empty(t, token["number"])
}
