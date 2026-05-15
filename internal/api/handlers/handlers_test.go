package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nexus/pos/internal/core/audit"
	"github.com/nexus/pos/internal/core/auth"
	"github.com/nexus/pos/internal/core/checkout"
	"github.com/nexus/pos/internal/core/customer"
	"github.com/nexus/pos/internal/core/employee"
	"github.com/nexus/pos/internal/core/hardware"
	"github.com/nexus/pos/internal/core/inventory"
	"github.com/nexus/pos/internal/core/payment"
	"github.com/nexus/pos/internal/core/sync"
	"github.com/nexus/pos/internal/shared"
)

// ===== Mock Services =====

type mockAuthService struct{}

func (m *mockAuthService) Register(ctx context.Context, tenantID string, req auth.RegisterRequest) (*auth.User, *auth.TokenPair, error) {
	return &auth.User{ID: "user-1", Email: req.Email}, &auth.TokenPair{AccessToken: "token-123", TokenType: "Bearer"}, nil
}
func (m *mockAuthService) Login(ctx context.Context, tenantID string, req auth.LoginRequest) (*auth.TokenPair, error) {
	return &auth.TokenPair{AccessToken: "token-123", TokenType: "Bearer"}, nil
}
func (m *mockAuthService) LoginWithPIN(ctx context.Context, tenantID string, req auth.LoginPINRequest) (*auth.TokenPair, error) {
	return &auth.TokenPair{AccessToken: "token-123", TokenType: "Bearer"}, nil
}
func (m *mockAuthService) RefreshToken(ctx context.Context, req auth.RefreshRequest) (*auth.TokenPair, error) {
	return &auth.TokenPair{AccessToken: "new-token", TokenType: "Bearer"}, nil
}
func (m *mockAuthService) Logout(ctx context.Context, tokenID string) error { return nil }
func (m *mockAuthService) ValidateToken(ctx context.Context, token string) (*auth.User, error) {
	return &auth.User{ID: "user-1"}, nil
}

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

type mockPaymentService struct{}

func (m *mockPaymentService) Process(ctx context.Context, tenantID string, req payment.PaymentRequest) (*payment.PaymentResult, error) {
	return &payment.PaymentResult{PaymentID: "pay-1", Status: "approved", Amount: req.Amount, Currency: req.Currency, Method: req.Method}, nil
}
func (m *mockPaymentService) Refund(ctx context.Context, tenantID string, req payment.RefundRequest) (*payment.RefundResult, error) {
	return &payment.RefundResult{RefundID: "ref-1", Status: "approved", Amount: req.Amount}, nil
}
func (m *mockPaymentService) Split(ctx context.Context, tenantID string, req payment.SplitRequest) (*payment.PaymentResult, error) {
	return &payment.PaymentResult{PaymentID: "split-1", Status: "approved"}, nil
}
func (m *mockPaymentService) GetMethods(ctx context.Context, tenantID string) ([]payment.PaymentMethod, error) {
	return []payment.PaymentMethod{{ID: "cash", Name: "Cash", Type: "cash", Enabled: true}}, nil
}
func (m *mockPaymentService) Tokenize(ctx context.Context, tenantID string, card payment.CardData) (*payment.Token, error) {
	return &payment.Token{Token: "tok-1", Last4: "1234", Brand: "visa"}, nil
}

type mockInventoryService struct{}

func (m *mockInventoryService) CreateProduct(ctx context.Context, tenantID string, req inventory.CreateProductRequest) (*inventory.Product, error) {
	return &inventory.Product{ID: "prod-1", TenantID: tenantID, Name: req.Name, SKU: req.SKU}, nil
}
func (m *mockInventoryService) GetProduct(ctx context.Context, tenantID, productID string) (*inventory.Product, error) {
	return &inventory.Product{ID: productID, TenantID: tenantID}, nil
}
func (m *mockInventoryService) UpdateProduct(ctx context.Context, tenantID, productID string, req inventory.UpdateProductRequest) (*inventory.Product, error) {
	return &inventory.Product{ID: productID, TenantID: tenantID}, nil
}
func (m *mockInventoryService) DeleteProduct(ctx context.Context, tenantID, productID string) error { return nil }
func (m *mockInventoryService) ListProducts(ctx context.Context, tenantID string, filter inventory.ProductFilter) ([]inventory.Product, int64, error) {
	return []inventory.Product{{ID: "prod-1", TenantID: tenantID}}, 1, nil
}
func (m *mockInventoryService) SearchByBarcode(ctx context.Context, tenantID, barcode string) (*inventory.Product, error) {
	return &inventory.Product{ID: "prod-bar", TenantID: tenantID, Barcode: barcode}, nil
}
func (m *mockInventoryService) AdjustStock(ctx context.Context, tenantID string, adj inventory.StockAdjustment) (*inventory.Product, error) {
	return &inventory.Product{ID: adj.ProductID, TenantID: tenantID}, nil
}
func (m *mockInventoryService) GetLowStock(ctx context.Context, tenantID string) ([]inventory.Product, error) {
	return []inventory.Product{}, nil
}
func (m *mockInventoryService) CreateCategory(ctx context.Context, tenantID string, cat *inventory.Category) (*inventory.Category, error) {
	return &inventory.Category{ID: "cat-1", TenantID: tenantID, Name: cat.Name}, nil
}
func (m *mockInventoryService) GetCategory(ctx context.Context, tenantID, categoryID string) (*inventory.Category, error) {
	return &inventory.Category{ID: categoryID, TenantID: tenantID}, nil
}
func (m *mockInventoryService) ListCategories(ctx context.Context, tenantID string) ([]inventory.Category, error) {
	return []inventory.Category{{ID: "cat-1", TenantID: tenantID, Name: "Default"}}, nil
}
func (m *mockInventoryService) UpdateCategory(ctx context.Context, tenantID, categoryID string, cat *inventory.Category) (*inventory.Category, error) {
	return &inventory.Category{ID: categoryID, TenantID: tenantID}, nil
}
func (m *mockInventoryService) DeleteCategory(ctx context.Context, tenantID, categoryID string) error { return nil }

type mockCustomerService struct{}

func (m *mockCustomerService) CreateCustomer(ctx context.Context, tenantID string, req customer.CreateCustomerRequest) (*customer.Customer, error) {
	return &customer.Customer{ID: "cust-1", TenantID: tenantID, Email: req.Email}, nil
}
func (m *mockCustomerService) GetCustomer(ctx context.Context, tenantID, customerID string) (*customer.Customer, error) {
	return &customer.Customer{ID: customerID, TenantID: tenantID}, nil
}
func (m *mockCustomerService) UpdateCustomer(ctx context.Context, tenantID, customerID string, req customer.UpdateCustomerRequest) (*customer.Customer, error) {
	return &customer.Customer{ID: customerID, TenantID: tenantID}, nil
}
func (m *mockCustomerService) DeleteCustomer(ctx context.Context, tenantID, customerID string) error { return nil }
func (m *mockCustomerService) ListCustomers(ctx context.Context, tenantID string, filter customer.CustomerFilter) ([]customer.Customer, int64, error) {
	return []customer.Customer{{ID: "cust-1", TenantID: tenantID}}, 1, nil
}
func (m *mockCustomerService) GetLoyalty(ctx context.Context, tenantID, customerID string) (*customer.LoyaltyInfo, error) {
	return &customer.LoyaltyInfo{Points: 100, Tier: "gold"}, nil
}
func (m *mockCustomerService) AdjustLoyalty(ctx context.Context, tenantID, customerID string, req customer.LoyaltyAdjustRequest) (*customer.LoyaltyInfo, error) {
	return &customer.LoyaltyInfo{Points: 200, Tier: "gold"}, nil
}
func (m *mockCustomerService) ExportGDPR(ctx context.Context, tenantID, customerID string) (map[string]interface{}, error) {
	return map[string]interface{}{"customer_id": customerID}, nil
}
func (m *mockCustomerService) EraseGDPR(ctx context.Context, tenantID, customerID string) error { return nil }

type mockEmployeeService struct{}

func (m *mockEmployeeService) CreateEmployee(ctx context.Context, tenantID string, req employee.CreateEmployeeRequest) (*employee.Employee, error) {
	return &employee.Employee{ID: "emp-1", TenantID: tenantID, Email: req.Email}, nil
}
func (m *mockEmployeeService) GetEmployee(ctx context.Context, tenantID, employeeID string) (*employee.Employee, error) {
	return &employee.Employee{ID: employeeID, TenantID: tenantID}, nil
}
func (m *mockEmployeeService) UpdateEmployee(ctx context.Context, tenantID, employeeID string, req employee.UpdateEmployeeRequest) (*employee.Employee, error) {
	return &employee.Employee{ID: employeeID, TenantID: tenantID}, nil
}
func (m *mockEmployeeService) DeleteEmployee(ctx context.Context, tenantID, employeeID string) error { return nil }
func (m *mockEmployeeService) ListEmployees(ctx context.Context, tenantID string, filter employee.EmployeeFilter) ([]employee.Employee, int64, error) {
	return []employee.Employee{{ID: "emp-1", TenantID: tenantID}}, 1, nil
}
func (m *mockEmployeeService) OpenShift(ctx context.Context, tenantID string, req employee.OpenShiftRequest) (*employee.Shift, error) {
	return &employee.Shift{ID: "shift-1", TenantID: tenantID, Status: "open"}, nil
}
func (m *mockEmployeeService) CloseShift(ctx context.Context, tenantID, shiftID string, req employee.CloseShiftRequest) (*employee.Shift, error) {
	return &employee.Shift{ID: shiftID, TenantID: tenantID, Status: "closed"}, nil
}
func (m *mockEmployeeService) GetCurrentShift(ctx context.Context, tenantID, employeeID string) (*employee.Shift, error) {
	return &employee.Shift{ID: "shift-1", TenantID: tenantID, EmployeeID: employeeID, Status: "open"}, nil
}
func (m *mockEmployeeService) AddCashMovement(ctx context.Context, tenantID string, movement employee.CashMovement) (*employee.CashMovement, error) {
	return &employee.CashMovement{ID: "cm-1", ShiftID: movement.ShiftID}, nil
}

type mockAuditService struct{}

func (m *mockAuditService) LogAction(ctx context.Context, tenantID string, log audit.AuditLog) (*audit.AuditLog, error) {
	return &audit.AuditLog{ID: "log-1", TenantID: tenantID}, nil
}
func (m *mockAuditService) GetAuditTrail(ctx context.Context, tenantID string, filter audit.AuditFilter) ([]audit.AuditLog, int64, error) {
	return []audit.AuditLog{{ID: "log-1", TenantID: tenantID}}, 1, nil
}
func (m *mockAuditService) GetLedgerEntries(ctx context.Context, tenantID string, filter audit.LedgerFilter) ([]audit.LedgerEntry, int64, error) {
	return []audit.LedgerEntry{{ID: "le-1", TenantID: tenantID}}, 1, nil
}
func (m *mockAuditService) VerifyLedger(ctx context.Context, tenantID string, startDate, endDate time.Time) (bool, []audit.LedgerEntry, error) {
	return true, []audit.LedgerEntry{}, nil
}

type mockHardwareManager struct{}

func (m *mockHardwareManager) CreateDevice(ctx context.Context, tenantID string, req hardware.CreateDeviceRequest) (*hardware.Device, error) {
	return &hardware.Device{ID: "dev-1", TenantID: tenantID, Name: req.Name}, nil
}
func (m *mockHardwareManager) GetDevice(ctx context.Context, tenantID, deviceID string) (*hardware.Device, error) {
	return &hardware.Device{ID: deviceID, TenantID: tenantID}, nil
}
func (m *mockHardwareManager) UpdateDevice(ctx context.Context, tenantID, deviceID string, device *hardware.Device) (*hardware.Device, error) {
	return &hardware.Device{ID: deviceID, TenantID: tenantID}, nil
}
func (m *mockHardwareManager) DeleteDevice(ctx context.Context, tenantID, deviceID string) error { return nil }
func (m *mockHardwareManager) ListDevices(ctx context.Context, tenantID string, filter hardware.DeviceFilter) ([]hardware.Device, int64, error) {
	return []hardware.Device{{ID: "dev-1", TenantID: tenantID}}, 1, nil
}
func (m *mockHardwareManager) Connect(ctx context.Context, tenantID, deviceID string) (*hardware.Device, error) {
	return &hardware.Device{ID: deviceID, TenantID: tenantID, Status: hardware.DeviceStatusOnline}, nil
}
func (m *mockHardwareManager) Disconnect(ctx context.Context, tenantID, deviceID string) (*hardware.Device, error) {
	return &hardware.Device{ID: deviceID, TenantID: tenantID, Status: hardware.DeviceStatusOffline}, nil
}
func (m *mockHardwareManager) PrintReceipt(ctx context.Context, tenantID, deviceID string, receipt hardware.ReceiptData) error { return nil }
func (m *mockHardwareManager) GetDeviceStatus(ctx context.Context, tenantID, deviceID string) (*hardware.Device, error) {
	return &hardware.Device{ID: deviceID, TenantID: tenantID, Status: hardware.DeviceStatusOnline}, nil
}

type mockSyncQueue struct{}

func (m *mockSyncQueue) Enqueue(ctx context.Context, tenantID string, item sync.SyncItem) (*sync.SyncItem, error) {
	return &sync.SyncItem{ID: "sync-1", TenantID: tenantID}, nil
}
func (m *mockSyncQueue) Dequeue(ctx context.Context, tenantID string, limit int) ([]sync.SyncItem, error) {
	return []sync.SyncItem{}, nil
}
func (m *mockSyncQueue) GetQueue(ctx context.Context, tenantID string, status string, page, pageSize int) ([]sync.SyncItem, int64, error) {
	return []sync.SyncItem{{ID: "sync-1", TenantID: tenantID}}, 1, nil
}
func (m *mockSyncQueue) GetQueueStats(ctx context.Context, tenantID string) (*sync.QueueStats, error) {
	return &sync.QueueStats{Total: 5, Pending: 2, Completed: 3}, nil
}
func (m *mockSyncQueue) ProcessItem(ctx context.Context, tenantID, itemID string) error { return nil }
func (m *mockSyncQueue) RetryItem(ctx context.Context, tenantID, itemID string) error   { return nil }
func (m *mockSyncQueue) GetFailedItems(ctx context.Context, tenantID string, page, pageSize int) ([]sync.SyncItem, int64, error) {
	return []sync.SyncItem{}, 0, nil
}

// ===== Test Helper =====

func setupTestApp(t *testing.T) *fiber.App {
	t.Helper()
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
				Success: false,
				Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
			})
		},
	})
	return app
}

func parseResponse(t *testing.T, resp *http.Response) shared.ResponseEnvelope {
	t.Helper()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var result shared.ResponseEnvelope
	err = json.Unmarshal(body, &result)
	require.NoError(t, err)
	return result
}

func makeRequest(t *testing.T, app *fiber.App, method, path string, body []byte, tenantID string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if tenantID != "" {
		req.Header.Set("X-Tenant-ID", tenantID)
	}
	resp, err := app.Test(req)
	require.NoError(t, err)
	return resp
}

// ===== Auth Handler Tests =====

func TestAuthHandler_Register(t *testing.T) {
	app := setupTestApp(t)
	handler := NewAuthHandler(&mockAuthService{}, "test-secret", 24, 168, 10, nil)
	handler.RegisterRoutes(app)

	body := map[string]string{"email": "test@test.com", "password": "password123", "name": "Test User"}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/auth/register", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
	assert.NotNil(t, result.Data)
	assert.NotNil(t, result.Meta)
}

func TestAuthHandler_Login(t *testing.T) {
	app := setupTestApp(t)
	handler := NewAuthHandler(&mockAuthService{}, "test-secret", 24, 168, 10, nil)
	handler.RegisterRoutes(app)

	body := map[string]string{"email": "test@test.com", "password": "password123"}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/auth/login", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestAuthHandler_LoginWithPIN(t *testing.T) {
	app := setupTestApp(t)
	handler := NewAuthHandler(&mockAuthService{}, "test-secret", 24, 168, 10, nil)
	handler.RegisterRoutes(app)

	body := map[string]string{"user_id": "user-1", "pin": "1234"}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/auth/login-pin", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestAuthHandler_Logout(t *testing.T) {
	app := setupTestApp(t)
	handler := NewAuthHandler(&mockAuthService{}, "test-secret", 24, 168, 10, nil)
	handler.RegisterRoutes(app)

	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer token-123")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestAuthHandler_MissingTenant(t *testing.T) {
	app := setupTestApp(t)
	handler := NewAuthHandler(&mockAuthService{}, "test-secret", 24, 168, 10, nil)
	handler.RegisterRoutes(app)

	body := map[string]string{"email": "test@test.com", "password": "password123", "name": "Test"}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/auth/register", jsonBody, "")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.False(t, result.Success)
	assert.Equal(t, "TENANT_REQUIRED", result.Error.Code)
}

func TestAuthHandler_InvalidBody(t *testing.T) {
	app := setupTestApp(t)
	handler := NewAuthHandler(&mockAuthService{}, "test-secret", 24, 168, 10, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodPost, "/auth/login", []byte("invalid json"), "tenant-1")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

// ===== Checkout Handler Tests =====

func TestCheckoutHandler_CreateTransaction(t *testing.T) {
	app := setupTestApp(t)
	handler := NewCheckoutHandler(&mockTransactionService{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]interface{}{
		"employee_id": "emp-1",
		"device_id":   "dev-1",
		"location_id": "loc-1",
		"currency":    "USD",
	}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/checkout/transactions", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestCheckoutHandler_GetTransaction(t *testing.T) {
	app := setupTestApp(t)
	handler := NewCheckoutHandler(&mockTransactionService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/checkout/transactions/tx-1", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestCheckoutHandler_AddItem(t *testing.T) {
	app := setupTestApp(t)
	handler := NewCheckoutHandler(&mockTransactionService{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]interface{}{
		"product_id":   "prod-1",
		"product_name": "Test Product",
		"quantity":     2,
		"unit_price":   10.50,
	}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/checkout/transactions/tx-1/items", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestCheckoutHandler_SuspendTransaction(t *testing.T) {
	app := setupTestApp(t)
	handler := NewCheckoutHandler(&mockTransactionService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodPost, "/checkout/transactions/tx-1/suspend", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestCheckoutHandler_VoidTransaction(t *testing.T) {
	app := setupTestApp(t)
	handler := NewCheckoutHandler(&mockTransactionService{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]string{"reason": "Customer request"}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/checkout/transactions/tx-1/void", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestCheckoutHandler_ListTransactions(t *testing.T) {
	app := setupTestApp(t)
	handler := NewCheckoutHandler(&mockTransactionService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/checkout/transactions?page=1&page_size=20", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
	assert.NotNil(t, result.Meta)
	assert.Equal(t, 1, result.Meta.Page)
	assert.Equal(t, 20, result.Meta.PageSize)
}

func TestCheckoutHandler_MissingTenant(t *testing.T) {
	app := setupTestApp(t)
	handler := NewCheckoutHandler(&mockTransactionService{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]interface{}{
		"employee_id": "emp-1",
		"device_id":   "dev-1",
		"location_id": "loc-1",
		"currency":    "USD",
	}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/checkout/transactions", jsonBody, "")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.False(t, result.Success)
}

// ===== Payment Handler Tests =====

func TestPaymentHandler_ProcessPayment(t *testing.T) {
	app := setupTestApp(t)
	handler := NewPaymentHandler(&mockPaymentService{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]interface{}{
		"transaction_id": "tx-1",
		"method":         "cash",
		"amount":         55.99,
		"currency":       "USD",
	}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/payments/process", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestPaymentHandler_GetMethods(t *testing.T) {
	app := setupTestApp(t)
	handler := NewPaymentHandler(&mockPaymentService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/payments/methods", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestPaymentHandler_Tokenize(t *testing.T) {
	app := setupTestApp(t)
	handler := NewPaymentHandler(&mockPaymentService{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]interface{}{
		"number":       "4111111111111111",
		"expiry_month": 12,
		"expiry_year":  2027,
		"cvc":          "123",
		"holder_name":  "Test User",
	}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/payments/tokenize", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

// ===== Inventory Handler Tests =====

func TestInventoryHandler_CreateProduct(t *testing.T) {
	app := setupTestApp(t)
	handler := NewInventoryHandler(&mockInventoryService{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]interface{}{
		"sku":        "SKU-001",
		"name":       "Test Product",
		"category_id": "cat-1",
		"price":      19.99,
	}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/inventory/products", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestInventoryHandler_GetProduct(t *testing.T) {
	app := setupTestApp(t)
	handler := NewInventoryHandler(&mockInventoryService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/inventory/products/prod-1", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestInventoryHandler_ListProducts(t *testing.T) {
	app := setupTestApp(t)
	handler := NewInventoryHandler(&mockInventoryService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/inventory/products?page=1&page_size=20", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
	assert.NotNil(t, result.Meta)
}

func TestInventoryHandler_SearchByBarcode(t *testing.T) {
	app := setupTestApp(t)
	handler := NewInventoryHandler(&mockInventoryService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/inventory/search/barcode?barcode=123456789", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestInventoryHandler_CreateCategory(t *testing.T) {
	app := setupTestApp(t)
	handler := NewInventoryHandler(&mockInventoryService{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]string{"name": "Electronics", "description": "Electronic products"}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/inventory/categories", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

// ===== Customer Handler Tests =====

func TestCustomerHandler_CreateCustomer(t *testing.T) {
	app := setupTestApp(t)
	handler := NewCustomerHandler(&mockCustomerService{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]interface{}{
		"first_name": "John",
		"last_name":  "Doe",
		"email":      "john@example.com",
		"phone":      "+1234567890",
	}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/customers/", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestCustomerHandler_GetCustomer(t *testing.T) {
	app := setupTestApp(t)
	handler := NewCustomerHandler(&mockCustomerService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/customers/cust-1", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestCustomerHandler_GetLoyalty(t *testing.T) {
	app := setupTestApp(t)
	handler := NewCustomerHandler(&mockCustomerService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/customers/cust-1/loyalty", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestCustomerHandler_ExportGDPR(t *testing.T) {
	app := setupTestApp(t)
	handler := NewCustomerHandler(&mockCustomerService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/customers/cust-1/gdpr/export", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

// ===== Employee Handler Tests =====

func TestEmployeeHandler_CreateEmployee(t *testing.T) {
	app := setupTestApp(t)
	handler := NewEmployeeHandler(&mockEmployeeService{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]interface{}{
		"first_name":  "Jane",
		"last_name":   "Smith",
		"email":       "jane@example.com",
		"role":        "cashier",
		"pin":         "1234",
		"location_id": "loc-1",
	}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/employees/", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestEmployeeHandler_GetEmployee(t *testing.T) {
	app := setupTestApp(t)
	handler := NewEmployeeHandler(&mockEmployeeService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/employees/emp-1", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestEmployeeHandler_OpenShift(t *testing.T) {
	app := setupTestApp(t)
	handler := NewEmployeeHandler(&mockEmployeeService{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]interface{}{
		"employee_id": "emp-1",
		"start_cash":  100.00,
		"location_id": "loc-1",
	}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/employees/shifts/open", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

// ===== Audit Handler Tests =====

func TestAuditHandler_GetAuditTrail(t *testing.T) {
	app := setupTestApp(t)
	handler := NewAuditHandler(&mockAuditService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/audit/logs?page=1&page_size=20", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestAuditHandler_GetLedgerEntries(t *testing.T) {
	app := setupTestApp(t)
	handler := NewAuditHandler(&mockAuditService{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/audit/ledger?page=1&page_size=20", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

// ===== Hardware Handler Tests =====

func TestHardwareHandler_CreateDevice(t *testing.T) {
	app := setupTestApp(t)
	handler := NewHardwareHandler(&mockHardwareManager{}, nil)
	handler.RegisterRoutes(app)

	body := map[string]interface{}{
		"name":        "Receipt Printer 1",
		"type":        "receipt_printer",
		"config":      map[string]interface{}{"port": "/dev/usb/lp0", "baud_rate": 9600},
		"location_id": "loc-1",
	}
	jsonBody, _ := json.Marshal(body)

	resp := makeRequest(t, app, http.MethodPost, "/hardware/devices", jsonBody, "tenant-1")
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestHardwareHandler_ConnectDevice(t *testing.T) {
	app := setupTestApp(t)
	handler := NewHardwareHandler(&mockHardwareManager{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodPost, "/hardware/devices/dev-1/connect", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

// ===== Sync Handler Tests =====

func TestSyncHandler_GetQueueStats(t *testing.T) {
	app := setupTestApp(t)
	handler := NewSyncHandler(&mockSyncQueue{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/sync/queue/stats", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestSyncHandler_GetQueue(t *testing.T) {
	app := setupTestApp(t)
	handler := NewSyncHandler(&mockSyncQueue{}, nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/sync/queue?status=pending&page=1&page_size=20", nil, "tenant-1")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

// ===== Health Handler Tests =====

func TestHealthHandler_Health(t *testing.T) {
	app := setupTestApp(t)
	handler := NewHealthHandler("1.0.0", func(ctx context.Context) error { return nil })
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/health", nil, "")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestHealthHandler_Liveness(t *testing.T) {
	app := setupTestApp(t)
	handler := NewHealthHandler("1.0.0", nil)
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/health/live", nil, "")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestHealthHandler_Readiness(t *testing.T) {
	app := setupTestApp(t)
	handler := NewHealthHandler("1.0.0", func(ctx context.Context) error { return nil })
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/health/ready", nil, "")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.True(t, result.Success)
}

func TestHealthHandler_Readiness_NotReady(t *testing.T) {
	app := setupTestApp(t)
	handler := NewHealthHandler("1.0.0", func(ctx context.Context) error {
		return assert.AnError
	})
	handler.RegisterRoutes(app)

	resp := makeRequest(t, app, http.MethodGet, "/health/ready", nil, "")
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)

	result := parseResponse(t, resp)
	assert.False(t, result.Success)
}
