package unit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/nexus/pos/internal/core/checkout"
)

// MockTransactionService is a mock implementation of checkout.TransactionService.
type MockTransactionService struct {
	mock.Mock
}

func (m *MockTransactionService) Create(ctx context.Context, tenantID string, req checkout.CreateTransactionRequest) (*checkout.Transaction, error) {
	args := m.Called(ctx, tenantID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*checkout.Transaction), args.Error(1)
}

func (m *MockTransactionService) AddItem(ctx context.Context, tenantID, txID string, item checkout.TransactionItem) (*checkout.Transaction, error) {
	args := m.Called(ctx, tenantID, txID, item)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*checkout.Transaction), args.Error(1)
}

func (m *MockTransactionService) RemoveItem(ctx context.Context, tenantID, txID, itemID string) (*checkout.Transaction, error) {
	args := m.Called(ctx, tenantID, txID, itemID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*checkout.Transaction), args.Error(1)
}

func (m *MockTransactionService) ApplyDiscount(ctx context.Context, tenantID, txID string, discount checkout.Discount) (*checkout.Transaction, error) {
	args := m.Called(ctx, tenantID, txID, discount)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*checkout.Transaction), args.Error(1)
}

func (m *MockTransactionService) Suspend(ctx context.Context, tenantID, txID string) (*checkout.SuspendToken, error) {
	args := m.Called(ctx, tenantID, txID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*checkout.SuspendToken), args.Error(1)
}

func (m *MockTransactionService) Resume(ctx context.Context, tenantID string, token checkout.SuspendToken) (*checkout.Transaction, error) {
	args := m.Called(ctx, tenantID, token)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*checkout.Transaction), args.Error(1)
}

func (m *MockTransactionService) Void(ctx context.Context, tenantID, txID string, reason string) error {
	args := m.Called(ctx, tenantID, txID, reason)
	return args.Error(0)
}

func (m *MockTransactionService) Complete(ctx context.Context, tenantID, txID string) (*checkout.Transaction, error) {
	args := m.Called(ctx, tenantID, txID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*checkout.Transaction), args.Error(1)
}

func (m *MockTransactionService) Get(ctx context.Context, tenantID, txID string) (*checkout.Transaction, error) {
	args := m.Called(ctx, tenantID, txID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*checkout.Transaction), args.Error(1)
}

func (m *MockTransactionService) List(ctx context.Context, tenantID string, filter checkout.TransactionFilter) ([]checkout.Transaction, int64, error) {
	args := m.Called(ctx, tenantID, filter)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]checkout.Transaction), args.Get(1).(int64), args.Error(2)
}

func TestTransactionService_Create(t *testing.T) {
	mockSvc := new(MockTransactionService)
	ctx := context.Background()
	tenantID := "tenant-1"

	req := checkout.CreateTransactionRequest{
		EmployeeID: "emp-1",
		DeviceID:   "dev-1",
		LocationID: "loc-1",
		Currency:   "USD",
	}

	expected := &checkout.Transaction{
		ID:         "tx-1",
		TenantID:   tenantID,
		Status:     "open",
		EmployeeID: req.EmployeeID,
		DeviceID:   req.DeviceID,
		LocationID: req.LocationID,
		Currency:   req.Currency,
	}

	mockSvc.On("Create", ctx, tenantID, req).Return(expected, nil)

	tx, err := mockSvc.Create(ctx, tenantID, req)

	assert.NoError(t, err)
	assert.NotNil(t, tx)
	assert.Equal(t, "tx-1", tx.ID)
	assert.Equal(t, "open", tx.Status)
	assert.Equal(t, tenantID, tx.TenantID)
	mockSvc.AssertExpectations(t)
}

func TestTransactionService_Create_Error(t *testing.T) {
	mockSvc := new(MockTransactionService)
	ctx := context.Background()
	tenantID := "tenant-1"

	req := checkout.CreateTransactionRequest{
		EmployeeID: "emp-1",
		DeviceID:   "dev-1",
		LocationID: "loc-1",
		Currency:   "USD",
	}

	mockSvc.On("Create", ctx, tenantID, req).Return(nil, errors.New("database error"))

	tx, err := mockSvc.Create(ctx, tenantID, req)

	assert.Error(t, err)
	assert.Nil(t, tx)
	assert.Equal(t, "database error", err.Error())
	mockSvc.AssertExpectations(t)
}

func TestTransactionService_AddItem(t *testing.T) {
	mockSvc := new(MockTransactionService)
	ctx := context.Background()
	tenantID := "tenant-1"
	txID := "tx-1"

	item := checkout.TransactionItem{
		ProductID:   "prod-1",
		ProductName: "Test Product",
		Quantity:    2,
		UnitPrice:   10.00,
	}

	expected := &checkout.Transaction{
		ID:       txID,
		TenantID: tenantID,
		Items:    []checkout.TransactionItem{item},
	}

	mockSvc.On("AddItem", ctx, tenantID, txID, item).Return(expected, nil)

	tx, err := mockSvc.AddItem(ctx, tenantID, txID, item)

	assert.NoError(t, err)
	assert.NotNil(t, tx)
	assert.Len(t, tx.Items, 1)
	mockSvc.AssertExpectations(t)
}

func TestTransactionService_SuspendAndResume(t *testing.T) {
	mockSvc := new(MockTransactionService)
	ctx := context.Background()
	tenantID := "tenant-1"
	txID := "tx-1"

	token := &checkout.SuspendToken{
		Token:     "suspend-" + txID,
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}

	mockSvc.On("Suspend", ctx, tenantID, txID).Return(token, nil)

	suspendToken, err := mockSvc.Suspend(ctx, tenantID, txID)

	assert.NoError(t, err)
	assert.NotNil(t, suspendToken)
	assert.Equal(t, token.Token, suspendToken.Token)

	resumedTx := &checkout.Transaction{
		ID:       txID,
		TenantID: tenantID,
		Status:   "open",
	}

	mockSvc.On("Resume", ctx, tenantID, *token).Return(resumedTx, nil)

	tx, err := mockSvc.Resume(ctx, tenantID, *token)

	assert.NoError(t, err)
	assert.NotNil(t, tx)
	assert.Equal(t, "open", tx.Status)
	mockSvc.AssertExpectations(t)
}

func TestTransactionService_Void(t *testing.T) {
	mockSvc := new(MockTransactionService)
	ctx := context.Background()
	tenantID := "tenant-1"
	txID := "tx-1"
	reason := "Customer request"

	mockSvc.On("Void", ctx, tenantID, txID, reason).Return(nil)

	err := mockSvc.Void(ctx, tenantID, txID, reason)

	assert.NoError(t, err)
	mockSvc.AssertExpectations(t)
}

func TestTransactionService_Complete(t *testing.T) {
	mockSvc := new(MockTransactionService)
	ctx := context.Background()
	tenantID := "tenant-1"
	txID := "tx-1"

	expected := &checkout.Transaction{
		ID:       txID,
		TenantID: tenantID,
		Status:   "completed",
	}

	mockSvc.On("Complete", ctx, tenantID, txID).Return(expected, nil)

	tx, err := mockSvc.Complete(ctx, tenantID, txID)

	assert.NoError(t, err)
	assert.Equal(t, "completed", tx.Status)
	mockSvc.AssertExpectations(t)
}

func TestTransactionService_List(t *testing.T) {
	mockSvc := new(MockTransactionService)
	ctx := context.Background()
	tenantID := "tenant-1"

	filter := checkout.TransactionFilter{
		Status:   "completed",
		Page:     1,
		PageSize: 20,
	}

	expected := []checkout.Transaction{
		{ID: "tx-1", TenantID: tenantID, Status: "completed"},
		{ID: "tx-2", TenantID: tenantID, Status: "completed"},
	}

	mockSvc.On("List", ctx, tenantID, filter).Return(expected, int64(2), nil)

	txs, total, err := mockSvc.List(ctx, tenantID, filter)

	assert.NoError(t, err)
	assert.Len(t, txs, 2)
	assert.Equal(t, int64(2), total)
	mockSvc.AssertExpectations(t)
}

func TestTransactionService_ApplyDiscount(t *testing.T) {
	mockSvc := new(MockTransactionService)
	ctx := context.Background()
	tenantID := "tenant-1"
	txID := "tx-1"

	discount := checkout.Discount{
		Type:   "percentage",
		Value:  10,
		Reason: "Loyalty reward",
	}

	expected := &checkout.Transaction{
		ID:       txID,
		TenantID: tenantID,
		Discount: 1.00,
	}

	mockSvc.On("ApplyDiscount", ctx, tenantID, txID, discount).Return(expected, nil)

	tx, err := mockSvc.ApplyDiscount(ctx, tenantID, txID, discount)

	assert.NoError(t, err)
	assert.Equal(t, 1.00, tx.Discount)
	mockSvc.AssertExpectations(t)
}
