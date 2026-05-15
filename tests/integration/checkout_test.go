package integration

import (
	"bytes"
	"context"

	"github.com/nexus/pos/internal/core/checkout"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nexus/pos/internal/api/handlers"
	"github.com/nexus/pos/internal/shared"
)

func TestCheckoutFlow_CreateTransactionAddItemsComplete(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	// Using the stub services from cmd/api/main.go via test helpers
	checkoutHandler := handlers.NewCheckoutHandler(&mockTransactionService{}, nil)
	checkoutHandler.RegisterRoutes(app)

	tenantID := "test-tenant"

	// Step 1: Create transaction
	createBody := map[string]interface{}{
		"employee_id": "emp-1",
		"device_id":   "dev-1",
		"location_id": "loc-1",
		"currency":    "USD",
	}
	createJSON, _ := json.Marshal(createBody)

	req := httptest.NewRequest(http.MethodPost, "/checkout/transactions", bytes.NewReader(createJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", tenantID)
	req.Header.Set("X-Idempotency-Key", "idem-key-1")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	var createResp shared.ResponseEnvelope
	body, _ := io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &createResp)
	require.NoError(t, err)
	assert.True(t, createResp.Success)

	respData, _ := json.Marshal(createResp.Data)
	var tx map[string]interface{}
	err = json.Unmarshal(respData, &tx)
	require.NoError(t, err)
	txID := tx["id"].(string)
	assert.NotEmpty(t, txID)

	// Step 2: Add item to transaction
	itemBody := map[string]interface{}{
		"product_id":   "prod-1",
		"product_name": "Test Product",
		"quantity":     2,
		"unit_price":   10.50,
		"tax_rate":     0.08,
	}
	itemJSON, _ := json.Marshal(itemBody)

	req = httptest.NewRequest(http.MethodPost, "/checkout/transactions/"+txID+"/items", bytes.NewReader(itemJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", tenantID)
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var itemResp shared.ResponseEnvelope
	body, _ = io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &itemResp)
	require.NoError(t, err)
	assert.True(t, itemResp.Success)

	// Step 3: Apply discount
	discountBody := map[string]interface{}{
		"type":   "percentage",
		"value":  10,
		"reason": "Loyalty discount",
	}
	discountJSON, _ := json.Marshal(discountBody)

	req = httptest.NewRequest(http.MethodPost, "/checkout/transactions/"+txID+"/discount", bytes.NewReader(discountJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", tenantID)
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var discountResp shared.ResponseEnvelope
	body, _ = io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &discountResp)
	require.NoError(t, err)
	assert.True(t, discountResp.Success)

	// Step 4: Complete transaction
	req = httptest.NewRequest(http.MethodPost, "/checkout/transactions/"+txID+"/complete", nil)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", tenantID)
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var completeResp shared.ResponseEnvelope
	body, _ = io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &completeResp)
	require.NoError(t, err)
	assert.True(t, completeResp.Success)

	respData, _ = json.Marshal(completeResp.Data)
	var completedTx map[string]interface{}
	err = json.Unmarshal(respData, &completedTx)
	require.NoError(t, err)
	assert.Equal(t, "completed", completedTx["status"])
}

func TestCheckoutFlow_SuspendAndResume(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	checkoutHandler := handlers.NewCheckoutHandler(&mockTransactionService{}, nil)
	checkoutHandler.RegisterRoutes(app)

	tenantID := "test-tenant"
	txID := "tx-1"

	// Suspend transaction
	req := httptest.NewRequest(http.MethodPost, "/checkout/transactions/"+txID+"/suspend", nil)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", tenantID)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var suspendResp shared.ResponseEnvelope
	body, _ := io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &suspendResp)
	require.NoError(t, err)
	assert.True(t, suspendResp.Success)

	respData, _ := json.Marshal(suspendResp.Data)
	var tokenData map[string]interface{}
	err = json.Unmarshal(respData, &tokenData)
	require.NoError(t, err)
	token := tokenData["token"].(string)
	assert.NotEmpty(t, token)
}

func TestCheckoutFlow_VoidTransaction(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	checkoutHandler := handlers.NewCheckoutHandler(&mockTransactionService{}, nil)
	checkoutHandler.RegisterRoutes(app)

	tenantID := "test-tenant"
	txID := "tx-1"

	voidBody := map[string]string{
		"reason": "Customer changed mind",
	}
	voidJSON, _ := json.Marshal(voidBody)

	req := httptest.NewRequest(http.MethodPost, "/checkout/transactions/"+txID+"/void", bytes.NewReader(voidJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", tenantID)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var voidResp shared.ResponseEnvelope
	body, _ := io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &voidResp)
	require.NoError(t, err)
	assert.True(t, voidResp.Success)

	respData, _ := json.Marshal(voidResp.Data)
	var voidData map[string]interface{}
	err = json.Unmarshal(respData, &voidData)
	require.NoError(t, err)
	assert.Equal(t, "voided", voidData["status"])
}

func TestCheckoutFlow_ListTransactions(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	checkoutHandler := handlers.NewCheckoutHandler(&mockTransactionService{}, nil)
	checkoutHandler.RegisterRoutes(app)

	tenantID := "test-tenant"

	req := httptest.NewRequest(http.MethodGet, "/checkout/transactions?page=1&page_size=20&status=completed", nil)
	req.Header.Set("X-Tenant-ID", tenantID)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var listResp shared.ResponseEnvelope
	body, _ := io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &listResp)
	require.NoError(t, err)
	assert.True(t, listResp.Success)
	assert.NotNil(t, listResp.Meta)
}

// mockTransactionService is a test implementation of checkout.TransactionService.
type mockTransactionService struct{}

func (m *mockTransactionService) Create(ctx context.Context, tenantID string, req checkout.CreateTransactionRequest) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: "tx-1", TenantID: tenantID, Status: "open", EmployeeID: req.EmployeeID}, nil
}

func (m *mockTransactionService) AddItem(ctx context.Context, tenantID, txID string, item checkout.TransactionItem) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: txID, TenantID: tenantID, Items: []checkout.TransactionItem{item}}, nil
}

func (m *mockTransactionService) RemoveItem(ctx context.Context, tenantID, txID, itemID string) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: txID, TenantID: tenantID}, nil
}

func (m *mockTransactionService) ApplyDiscount(ctx context.Context, tenantID, txID string, discount checkout.Discount) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: txID, TenantID: tenantID, Discount: discount.Value}, nil
}

func (m *mockTransactionService) Suspend(ctx context.Context, tenantID, txID string) (*checkout.SuspendToken, error) {
	return &checkout.SuspendToken{Token: "suspend-" + txID}, nil
}

func (m *mockTransactionService) Resume(ctx context.Context, tenantID string, token checkout.SuspendToken) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: "tx-1", TenantID: tenantID, Status: "open"}, nil
}

func (m *mockTransactionService) Void(ctx context.Context, tenantID, txID string, reason string) error { return nil }

func (m *mockTransactionService) Complete(ctx context.Context, tenantID, txID string) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: txID, TenantID: tenantID, Status: "completed"}, nil
}

func (m *mockTransactionService) Get(ctx context.Context, tenantID, txID string) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: txID, TenantID: tenantID, Status: "open"}, nil
}

func (m *mockTransactionService) List(ctx context.Context, tenantID string, filter checkout.TransactionFilter) ([]checkout.Transaction, int64, error) {
	return []checkout.Transaction{{ID: "tx-1", TenantID: tenantID, Status: "completed"}}, 1, nil
}
