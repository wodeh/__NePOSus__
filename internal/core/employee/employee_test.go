// internal/core/employee/employee_test.go
package employee

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

// ---------- Mocks ----------

type mockEmployeeRepo struct {
	employees   map[string]*Employee
	shifts      map[string]*Shift
	movements   map[string][]CashMovement
}

func newMockEmployeeRepo() *mockEmployeeRepo {
	return &mockEmployeeRepo{
		employees: make(map[string]*Employee),
		shifts:    make(map[string]*Shift),
		movements: make(map[string][]CashMovement),
	}
}

func (m *mockEmployeeRepo) CreateEmployee(ctx context.Context, e *Employee) error {
	m.employees[e.ID] = e
	return nil
}

func (m *mockEmployeeRepo) GetEmployee(ctx context.Context, id string) (*Employee, error) {
	e, ok := m.employees[id]
	if !ok {
		return nil, assert.AnError
	}
	return e, nil
}

func (m *mockEmployeeRepo) UpdateEmployee(ctx context.Context, e *Employee) error {
	m.employees[e.ID] = e
	return nil
}

func (m *mockEmployeeRepo) DeactivateEmployee(ctx context.Context, id string) error {
	e, ok := m.employees[id]
	if !ok {
		return assert.AnError
	}
	now := time.Now().UTC()
	e.Active = false
	e.TerminationDate = &now
	return nil
}

func (m *mockEmployeeRepo) ListEmployees(ctx context.Context, filter EmployeeFilter) ([]Employee, int64, error) {
	var result []Employee
	for _, e := range m.employees {
		if filter.TenantID != "" && e.TenantID != filter.TenantID {
			continue
		}
		if filter.Role != nil && string(e.Role) != *filter.Role {
			continue
		}
		if filter.Active != nil && e.Active != *filter.Active {
			continue
		}
		result = append(result, *e)
	}
	return result, int64(len(result)), nil
}

func (m *mockEmployeeRepo) GetEmployeeByPIN(ctx context.Context, tenantID, pinHash string) (*Employee, error) {
	for _, e := range m.employees {
		if e.TenantID == tenantID && e.PINHash == pinHash {
			return e, nil
		}
	}
	return nil, assert.AnError
}

func (m *mockEmployeeRepo) GetEmployeeByUserID(ctx context.Context, tenantID, userID string) (*Employee, error) {
	for _, e := range m.employees {
		if e.TenantID == tenantID && e.UserID == userID {
			return e, nil
		}
	}
	return nil, assert.AnError
}

func (m *mockEmployeeRepo) CreateShift(ctx context.Context, shift *Shift) error {
	m.shifts[shift.ID] = shift
	return nil
}

func (m *mockEmployeeRepo) GetShift(ctx context.Context, id string) (*Shift, error) {
	s, ok := m.shifts[id]
	if !ok {
		return nil, assert.AnError
	}
	return s, nil
}

func (m *mockEmployeeRepo) UpdateShift(ctx context.Context, shift *Shift) error {
	m.shifts[shift.ID] = shift
	return nil
}

func (m *mockEmployeeRepo) GetCurrentShift(ctx context.Context, employeeID string) (*Shift, error) {
	for _, s := range m.shifts {
		if s.EmployeeID == employeeID && s.Status == ShiftStatusOpen {
			return s, nil
		}
	}
	return nil, nil // No open shift
}

func (m *mockEmployeeRepo) ListShifts(ctx context.Context, filter ShiftFilter) ([]Shift, int64, error) {
	var result []Shift
	for _, s := range m.shifts {
		if filter.TenantID != "" && s.TenantID != filter.TenantID {
			continue
		}
		if filter.EmployeeID != nil && s.EmployeeID != *filter.EmployeeID {
			continue
		}
		if filter.Status != nil && string(s.Status) != *filter.Status {
			continue
		}
		result = append(result, *s)
	}
	return result, int64(len(result)), nil
}

func (m *mockEmployeeRepo) CreateCashMovement(ctx context.Context, movement *CashMovement) error {
	m.movements[movement.ShiftID] = append(m.movements[movement.ShiftID], *movement)
	return nil
}

func (m *mockEmployeeRepo) ListCashMovements(ctx context.Context, shiftID string) ([]CashMovement, error) {
	return m.movements[shiftID], nil
}

func newTestEmployeeService() (Service, *mockEmployeeRepo) {
	repo := newMockEmployeeRepo()
	logger := zap.NewNop()
	svc := NewService(repo, logger, "tenant-1")
	return svc, repo
}

// ---------- Employee CRUD Tests ----------

func TestCreateEmployee(t *testing.T) {
	svc, _, _ := newTestEmployeeService()
	ctx := context.Background()

	req := CreateEmployeeRequest{
		EmployeeNumber: "EMP001",
		FirstName:      "John",
		LastName:       "Cashier",
		Email:          "john@example.com",
		Role:           "cashier",
		PIN:            "123456",
		HireDate:       time.Now().UTC(),
	}

	e, err := svc.CreateEmployee(ctx, req)
	require.NoError(t, err)
	assert.NotEmpty(t, e.ID)
	assert.Equal(t, "EMP001", e.EmployeeNumber)
	assert.Equal(t, "John", e.FirstName)
	assert.Equal(t, "Cashier", e.LastName)
	assert.Equal(t, "john@example.com", e.Email)
	assert.Equal(t, RoleCashier, e.Role)
	assert.True(t, e.Active)
	assert.Equal(t, "tenant-1", e.TenantID)
	assert.NotEmpty(t, e.Permissions)
	assert.NotEmpty(t, e.PINHash)
}

func TestCreateEmployeeValidation(t *testing.T) {
	svc, _, _ := newTestEmployeeService()
	ctx := context.Background()

	// Missing required fields
	req := CreateEmployeeRequest{
		FirstName: "No",
		PIN:       "123456",
	}
	_, err := svc.CreateEmployee(ctx, req)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "validation failed")
}

func TestGetEmployee(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	repo.employees["emp-1"] = &Employee{
		ID:             "emp-1",
		TenantID:       "tenant-1",
		EmployeeNumber: "EMP001",
		FirstName:      "Jane",
		LastName:       "Manager",
		Email:          "jane@example.com",
		Role:           RoleLocationManager,
		Active:         true,
		HireDate:       time.Now().UTC(),
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}

	e, err := svc.GetEmployee(ctx, "emp-1")
	require.NoError(t, err)
	assert.Equal(t, "Jane", e.FirstName)
	assert.Equal(t, RoleLocationManager, e.Role)
}

func TestUpdateEmployee(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	pinHash, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
	repo.employees["emp-1"] = &Employee{
		ID:             "emp-1",
		TenantID:       "tenant-1",
		EmployeeNumber: "EMP001",
		FirstName:      "Original",
		Role:           RoleCashier,
		PINHash:        string(pinHash),
		Active:         true,
		HireDate:       time.Now().UTC(),
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}

	newName := "Updated"
	req := UpdateEmployeeRequest{
		FirstName: &newName,
	}
	e, err := svc.UpdateEmployee(ctx, "emp-1", req)
	require.NoError(t, err)
	assert.Equal(t, "Updated", e.FirstName)
	assert.Equal(t, RoleCashier, e.Role) // Unchanged
}

func TestDeactivateEmployee(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	repo.employees["emp-1"] = &Employee{
		ID:             "emp-1",
		TenantID:       "tenant-1",
		EmployeeNumber: "EMP001",
		FirstName:      "ToDeactivate",
		Active:         true,
		HireDate:       time.Now().UTC(),
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}

	err := svc.DeactivateEmployee(ctx, "emp-1")
	require.NoError(t, err)
	assert.False(t, repo.employees["emp-1"].Active)
	assert.NotNil(t, repo.employees["emp-1"].TerminationDate)
}

func TestListEmployees(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	repo.employees["e1"] = &Employee{ID: "e1", TenantID: "tenant-1", EmployeeNumber: "E1", FirstName: "Alice", Role: RoleCashier, Active: true, HireDate: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	repo.employees["e2"] = &Employee{ID: "e2", TenantID: "tenant-1", EmployeeNumber: "E2", FirstName: "Bob", Role: RoleLocationManager, Active: true, HireDate: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}

	employees, total, err := svc.ListEmployees(ctx, EmployeeFilter{Limit: 10})
	require.NoError(t, err)
	assert.Len(t, employees, 2)
	assert.Equal(t, int64(2), total)
}

func TestVerifyPIN(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	pinHash, _ := bcrypt.GenerateFromPassword([]byte("654321"), bcrypt.DefaultCost)
	repo.employees["emp-1"] = &Employee{
		ID:             "emp-1",
		TenantID:       "tenant-1",
		EmployeeNumber: "EMP001",
		FirstName:      "PIN",
		Active:         true,
		PINHash:        string(pinHash),
		HireDate:       time.Now().UTC(),
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}

	// Correct PIN
	err := svc.VerifyPIN(ctx, "emp-1", "654321")
	require.NoError(t, err)

	// Wrong PIN
	err = svc.VerifyPIN(ctx, "emp-1", "000000")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid PIN")
}

func TestVerifyPINInactive(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	pinHash, _ := bcrypt.GenerateFromPassword([]byte("654321"), bcrypt.DefaultCost)
	repo.employees["emp-1"] = &Employee{
		ID:             "emp-1",
		TenantID:       "tenant-1",
		EmployeeNumber: "EMP001",
		FirstName:      "Inactive",
		Active:         false,
		PINHash:        string(pinHash),
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}

	err := svc.VerifyPIN(ctx, "emp-1", "654321")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not active")
}

func TestHasPermission(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	repo.employees["emp-cashier"] = &Employee{
		ID:             "emp-cashier",
		TenantID:       "tenant-1",
		EmployeeNumber: "E001",
		FirstName:      "Cashier",
		Role:           RoleCashier,
		Active:         true,
		HireDate:       time.Now().UTC(),
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}

	repo.employees["emp-manager"] = &Employee{
		ID:             "emp-manager",
		TenantID:       "tenant-1",
		EmployeeNumber: "E002",
		FirstName:      "Manager",
		Role:           RoleLocationManager,
		Active:         true,
		HireDate:       time.Now().UTC(),
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}

	// Cashier can create transactions
	has, err := svc.HasPermission(ctx, "emp-cashier", "transactions", "create")
	require.NoError(t, err)
	assert.True(t, has)

	// Cashier cannot delete products
	has, err = svc.HasPermission(ctx, "emp-cashier", "products", "delete")
	require.NoError(t, err)
	assert.False(t, has)

	// Manager can delete products
	has, err = svc.HasPermission(ctx, "emp-manager", "products", "delete")
	require.NoError(t, err)
	assert.True(t, has)

	// Manager can create transactions (inherited)
	has, err = svc.HasPermission(ctx, "emp-manager", "transactions", "create")
	require.NoError(t, err)
	assert.True(t, has)
}

func TestHasPermissionWildcard(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	repo.employees["emp-admin"] = &Employee{
		ID:             "emp-admin",
		TenantID:       "tenant-1",
		EmployeeNumber: "E003",
		FirstName:      "Admin",
		Role:           RoleSuperAdmin,
		Active:         true,
		HireDate:       time.Now().UTC(),
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}

	// Super admin has all permissions
	has, err := svc.HasPermission(ctx, "emp-admin", "anything", "anything")
	require.NoError(t, err)
	assert.True(t, has)
}

// ---------- Shift Tests ----------

func TestOpenShift(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.WithValue(context.Background(), "employee_id", "emp-1")

	req := OpenShiftRequest{
		RegisterID:   "reg-1",
		StartingCash: 5000,
	}

	shift, err := svc.OpenShift(ctx, req)
	require.NoError(t, err)
	assert.NotEmpty(t, shift.ID)
	assert.Equal(t, "emp-1", shift.EmployeeID)
	assert.Equal(t, "reg-1", shift.RegisterID)
	assert.Equal(t, int64(5000), shift.StartingCash)
	assert.Equal(t, ShiftStatusOpen, shift.Status)
}

func TestOpenShiftAlreadyOpen(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.WithValue(context.Background(), "employee_id", "emp-1")

	// Pre-existing open shift
	repo.shifts["shift-1"] = &Shift{
		ID:         "shift-1",
		TenantID:   "tenant-1",
		EmployeeID: "emp-1",
		RegisterID: "reg-1",
		Status:     ShiftStatusOpen,
		OpenedAt:   time.Now().UTC(),
	}

	req := OpenShiftRequest{
		RegisterID:   "reg-2",
		StartingCash: 3000,
	}

	_, err := svc.OpenShift(ctx, req)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already has an open shift")
}

func TestCloseShift(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	now := time.Now().UTC()
	repo.shifts["shift-1"] = &Shift{
		ID:           "shift-1",
		TenantID:     "tenant-1",
		EmployeeID:   "emp-1",
		RegisterID:   "reg-1",
		Status:       ShiftStatusOpen,
		OpenedAt:     now.Add(-4 * time.Hour),
		StartingCash: 5000,
	}
	// Add some movements
	repo.movements["shift-1"] = []CashMovement{
		{ID: "m1", ShiftID: "shift-1", Type: CashMovementPayIn, Amount: 15000, RecordedAt: now},
		{ID: "m2", ShiftID: "shift-1", Type: CashMovementPayOut, Amount: -2000, RecordedAt: now},
	}

	req := CloseShiftRequest{
		ActualCash: 18000,
	}

	shift, err := svc.CloseShift(ctx, "shift-1", req)
	require.NoError(t, err)
	assert.Equal(t, ShiftStatusClosed, shift.Status)
	assert.NotNil(t, shift.ClosedAt)
	assert.Equal(t, int64(18000), *shift.ActualCash)
	// Expected = 5000 + 15000 - 2000 = 18000, Actual = 18000, diff = 0
	assert.Equal(t, int64(0), *shift.CashDifference)
}

func TestCloseShiftWithDiscrepancy(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	now := time.Now().UTC()
	repo.shifts["shift-1"] = &Shift{
		ID:           "shift-1",
		TenantID:     "tenant-1",
		EmployeeID:   "emp-1",
		RegisterID:   "reg-1",
		Status:       ShiftStatusOpen,
		OpenedAt:     now.Add(-4 * time.Hour),
		StartingCash: 5000,
	}

	req := CloseShiftRequest{
		ActualCash: 4950,
	}

	shift, err := svc.CloseShift(ctx, "shift-1", req)
	require.NoError(t, err)
	assert.Equal(t, ShiftStatusClosed, shift.Status)
	// Expected = 5000, Actual = 4950, diff = -50 (shortage)
	assert.Equal(t, int64(-50), *shift.CashDifference)
}

func TestCloseShiftNotOpen(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	repo.shifts["shift-1"] = &Shift{
		ID:         "shift-1",
		TenantID:   "tenant-1",
		Status:     ShiftStatusClosed,
		OpenedAt:   time.Now().UTC(),
		StartingCash: 5000,
	}

	_, err := svc.CloseShift(ctx, "shift-1", CloseShiftRequest{ActualCash: 5000})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not open")
}

func TestAddCashMovement(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	repo.shifts["shift-1"] = &Shift{
		ID:         "shift-1",
		TenantID:   "tenant-1",
		EmployeeID: "emp-1",
		Status:     ShiftStatusOpen,
		OpenedAt:   time.Now().UTC(),
	}

	req := CashMovementRequest{
		ShiftID:    "shift-1",
		Type:       CashMovementPayIn,
		Amount:     5000,
		Reason:     "Extra float",
		RecordedBy: "emp-1",
	}

	err := svc.AddCashMovement(ctx, req)
	require.NoError(t, err)
	assert.Len(t, repo.movements["shift-1"], 1)
	assert.Equal(t, int64(5000), repo.movements["shift-1"][0].Amount)
}

func TestAddCashMovementPayOut(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	repo.shifts["shift-1"] = &Shift{
		ID:         "shift-1",
		TenantID:   "tenant-1",
		EmployeeID: "emp-1",
		Status:     ShiftStatusOpen,
		OpenedAt:   time.Now().UTC(),
		StartingCash: 10000,
	}

	req := CashMovementRequest{
		ShiftID:    "shift-1",
		Type:       CashMovementPayOut,
		Amount:     2000,
		Reason:     "Register change",
		RecordedBy: "emp-1",
	}

	err := svc.AddCashMovement(ctx, req)
	require.NoError(t, err)
	assert.Len(t, repo.movements["shift-1"], 1)
	assert.Equal(t, int64(-2000), repo.movements["shift-1"][0].Amount)
}

func TestAddCashMovementClosedShift(t *testing.T) {
	svc, repo, _ := newTestEmployeeService()
	ctx := context.Background()

	repo.shifts["shift-1"] = &Shift{
		ID:         "shift-1",
		TenantID:   "tenant-1",
		Status:     ShiftStatusClosed,
		OpenedAt:   time.Now().UTC(),
	}

	req := CashMovementRequest{
		ShiftID:    "shift-1",
		Type:       CashMovementPayIn,
		Amount:     5000,
		RecordedBy: "emp-1",
	}

	err := svc.AddCashMovement(ctx, req)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "closed shift")
}

// ---------- Shift Helper Tests ----------

func TestShiftNetCashMovements(t *testing.T) {
	shift := &Shift{
		StartingCash: 5000,
		Movements: []CashMovement{
			{Amount: 10000},
			{Amount: -2000},
			{Amount: 3000},
		},
	}
	assert.Equal(t, int64(11000), shift.NetCashMovements())
	assert.Equal(t, int64(16000), shift.ExpectedCashAtClose())
}

func TestShiftDuration(t *testing.T) {
	repo := newMockEmployeeRepo()
	logger := zap.NewNop()
	mgr := NewShiftManager(repo, logger)

	now := time.Now().UTC()
	shift := &Shift{
		OpenedAt: now.Add(-2 * time.Hour),
		ClosedAt: &now,
		Status:   ShiftStatusClosed,
	}

	duration := mgr.GetShiftDuration(shift)
	assert.Equal(t, 2*time.Hour, duration)
}

func TestCanEmployeeOpenShift(t *testing.T) {
	repo := newMockEmployeeRepo()
	logger := zap.NewNop()
	mgr := NewShiftManager(repo, logger)
	ctx := context.Background()

	// No existing shift - can open
	can, err := mgr.CanEmployeeOpenShift(ctx, "emp-1")
	require.NoError(t, err)
	assert.True(t, can)

	// Existing open shift - cannot open
	repo.shifts["shift-1"] = &Shift{
		ID:         "shift-1",
		EmployeeID: "emp-1",
		Status:     ShiftStatusOpen,
		OpenedAt:   time.Now().UTC(),
	}

	can, err = mgr.CanEmployeeOpenShift(ctx, "emp-1")
	require.NoError(t, err)
	assert.False(t, can)
}

// ---------- Reconciliation Tests ----------

func TestShiftReconciler(t *testing.T) {
	repo := newMockEmployeeRepo()
	logger := zap.NewNop()
	reconciler := NewShiftReconciler(repo, logger, 500)
	ctx := context.Background()

	now := time.Now().UTC()
	repo.shifts["shift-1"] = &Shift{
		ID:           "shift-1",
		TenantID:     "tenant-1",
		EmployeeID:   "emp-1",
		Status:       ShiftStatusOpen,
		OpenedAt:     now.Add(-4 * time.Hour),
		StartingCash: 5000,
	}
	repo.movements["shift-1"] = []CashMovement{
		{ID: "m1", ShiftID: "shift-1", Type: CashMovementPayIn, Amount: 10000},
		{ID: "m2", ShiftID: "shift-1", Type: CashMovementPayIn, Amount: 5000},
		{ID: "m3", ShiftID: "shift-1", Type: CashMovementPayOut, Amount: -1000},
	}

	// Expected = 5000 + 10000 + 5000 - 1000 = 19000
	report, err := reconciler.Reconcile(ctx, "shift-1", 19000)
	require.NoError(t, err)
	assert.Equal(t, int64(5000), report.StartingCash)
	assert.Equal(t, int64(14000), report.NetMovements)
	assert.Equal(t, int64(19000), report.ExpectedCash)
	assert.Equal(t, int64(19000), report.ActualCash)
	assert.Equal(t, int64(0), report.CashDifference)
	assert.Equal(t, "balanced", report.DifferenceStatus)
	assert.False(t, report.NeedsAlert)
	assert.Equal(t, 3, report.MovementCount)
}

func TestShiftReconcilerWithShortage(t *testing.T) {
	repo := newMockEmployeeRepo()
	logger := zap.NewNop()
	reconciler := NewShiftReconciler(repo, logger, 500)
	ctx := context.Background()

	now := time.Now().UTC()
	repo.shifts["shift-1"] = &Shift{
		ID:           "shift-1",
		TenantID:     "tenant-1",
		EmployeeID:   "emp-1",
		Status:       ShiftStatusOpen,
		OpenedAt:     now.Add(-4 * time.Hour),
		StartingCash: 5000,
	}

	// Expected = 5000, Actual = 4400, diff = -600
	report, err := reconciler.Reconcile(ctx, "shift-1", 4400)
	require.NoError(t, err)
	assert.Equal(t, int64(-600), report.CashDifference)
	assert.Equal(t, "shortage", report.DifferenceStatus)
	assert.True(t, report.NeedsAlert)
}

func TestShiftReconcilerWithOverage(t *testing.T) {
	repo := newMockEmployeeRepo()
	logger := zap.NewNop()
	reconciler := NewShiftReconciler(repo, logger, 500)
	ctx := context.Background()

	now := time.Now().UTC()
	repo.shifts["shift-1"] = &Shift{
		ID:           "shift-1",
		TenantID:     "tenant-1",
		EmployeeID:   "emp-1",
		Status:       ShiftStatusOpen,
		OpenedAt:     now.Add(-4 * time.Hour),
		StartingCash: 5000,
	}

	// Expected = 5000, Actual = 5700, diff = 700
	report, err := reconciler.Reconcile(ctx, "shift-1", 5700)
	require.NoError(t, err)
	assert.Equal(t, int64(700), report.CashDifference)
	assert.Equal(t, "overage", report.DifferenceStatus)
	assert.True(t, report.NeedsAlert)
}

func TestReconcilerNeedsAlert(t *testing.T) {
	reconciler := NewShiftReconciler(nil, zap.NewNop(), 500)
	assert.False(t, reconciler.NeedsAlert(500))
	assert.False(t, reconciler.NeedsAlert(-500))
	assert.True(t, reconciler.NeedsAlert(501))
	assert.True(t, reconciler.NeedsAlert(-501))
	assert.False(t, reconciler.NeedsAlert(0))
}

func TestClassifyDiscrepancy(t *testing.T) {
	reconciler := NewShiftReconciler(nil, zap.NewNop(), 500)

	assert.Equal(t, DiscrepancyNone, reconciler.ClassifyDiscrepancy(0))
	assert.Equal(t, DiscrepancyMinor, reconciler.ClassifyDiscrepancy(500))    // <= 2x
	assert.Equal(t, DiscrepancyMinor, reconciler.ClassifyDiscrepancy(-500))
	assert.Equal(t, DiscrepancyMinor, reconciler.ClassifyDiscrepancy(800))    // <= 1000 (2x)
	assert.Equal(t, DiscrepancyMajor, reconciler.ClassifyDiscrepancy(1500))   // 2-5x range
	assert.Equal(t, DiscrepancyMajor, reconciler.ClassifyDiscrepancy(-1500))
	assert.Equal(t, DiscrepancySevere, reconciler.ClassifyDiscrepancy(3000))  // > 5x
}

func TestCheckAndAlert(t *testing.T) {
	repo := newMockEmployeeRepo()
	logger := zap.NewNop()
	reconciler := NewShiftReconciler(repo, logger, 500)
	ctx := context.Background()

	now := time.Now().UTC()
	repo.shifts["shift-1"] = &Shift{
		ID:           "shift-1",
		TenantID:     "tenant-1",
		EmployeeID:   "emp-1",
		Status:       ShiftStatusOpen,
		OpenedAt:     now.Add(-4 * time.Hour),
		StartingCash: 5000,
	}

	// Balanced - no alert
	alert, err := reconciler.CheckAndAlert(ctx, "shift-1", 5000)
	require.NoError(t, err)
	assert.Nil(t, alert)

	// Shortage - should alert
	alert, err = reconciler.CheckAndAlert(ctx, "shift-1", 4400)
	require.NoError(t, err)
	require.NotNil(t, alert)
	assert.Equal(t, "shift-1", alert.ShiftID)
	assert.Equal(t, int64(-600), alert.Difference)
	assert.Equal(t, "minor", alert.Severity)
}

// ---------- RBAC Tests ----------

func TestGetRolePermissions(t *testing.T) {
	cashierPerms := GetRolePermissions(RoleCashier)
	assert.NotEmpty(t, cashierPerms)

	// Cashier should have transaction create
	found := false
	for _, p := range cashierPerms {
		if p.Resource == "transactions" && p.Action == "create" {
			found = true
			break
		}
	}
	assert.True(t, found)

	// Manager should have many more permissions
	managerPerms := GetRolePermissions(RoleLocationManager)
	assert.Greater(t, len(managerPerms), len(cashierPerms))

	// Manager inherits cashier permissions
	found = false
	for _, p := range managerPerms {
		if p.Resource == "transactions" && p.Action == "create" {
			found = true
			break
		}
	}
	assert.True(t, found)
}

func TestCheckPermission(t *testing.T) {
	assert.True(t, CheckPermission(RoleCashier, nil, "transactions", "create"))
	assert.True(t, CheckPermission(RoleCashier, nil, "transactions", "read"))
	assert.False(t, CheckPermission(RoleCashier, nil, "products", "delete"))
	assert.False(t, CheckPermission(RoleCashier, nil, "employees", "create"))

	// Manager can delete products
	assert.True(t, CheckPermission(RoleLocationManager, nil, "products", "delete"))
	// Manager can create transactions (inherited from cashier)
	assert.True(t, CheckPermission(RoleLocationManager, nil, "transactions", "create"))

	// Super admin wildcard
	assert.True(t, CheckPermission(RoleSuperAdmin, nil, "anything", "anything"))
}

func TestMatchesPermission(t *testing.T) {
	assert.True(t, matchesPermission(Permission{Resource: "*", Action: "*"}, "anything", "anything"))
	assert.True(t, matchesPermission(Permission{Resource: "products", Action: "*"}, "products", "delete"))
	assert.True(t, matchesPermission(Permission{Resource: "products", Action: "read"}, "products", "read"))
	assert.False(t, matchesPermission(Permission{Resource: "products", Action: "read"}, "products", "delete"))
	assert.False(t, matchesPermission(Permission{Resource: "products", Action: "read"}, "employees", "read"))
}

func TestIsRoleHigherThan(t *testing.T) {
	assert.True(t, IsRoleHigherThan(RoleLocationManager, RoleCashier))
	assert.True(t, IsRoleHigherThan(RoleSuperAdmin, RoleTenantAdmin))
	assert.False(t, IsRoleHigherThan(RoleCashier, RoleLocationManager))
	assert.False(t, IsRoleHigherThan(RoleCashier, RoleCashier))
}

func TestGetAssignableRoles(t *testing.T) {
	// A manager can assign cashier, auditor, shift_supervisor, kitchen_staff, waiter, and manager
	assignable := GetAssignableRoles(RoleLocationManager)
	assert.NotEmpty(t, assignable)
	found := false
	for _, r := range assignable {
		if r == RoleCashier {
			found = true
			break
		}
	}
	assert.True(t, found)
}

func TestGrantRevokePermission(t *testing.T) {
	perms := []Permission{{Resource: "products", Action: "read"}}
	perms = GrantPermission(perms, "products", "delete")
	assert.Len(t, perms, 2)

	// Granting existing permission should not duplicate
	perms = GrantPermission(perms, "products", "delete")
	assert.Len(t, perms, 2)

	perms = RevokePermission(perms, "products", "delete")
	assert.Len(t, perms, 1)
	assert.Equal(t, "read", perms[0].Action)
}

func TestRoleIsValid(t *testing.T) {
	assert.True(t, RoleCashier.IsValid())
	assert.True(t, RoleSuperAdmin.IsValid())
	assert.False(t, Role("invalid_role").IsValid())
}

// ---------- Employee Helper Tests ----------

func TestEmployeeFullName(t *testing.T) {
	e := &Employee{FirstName: "John", LastName: "Doe"}
	assert.Equal(t, "John Doe", e.FullName())

	e = &Employee{FirstName: "Jane"}
	assert.Equal(t, "Jane", e.FullName())
}

func TestEmployeeIsActiveAndNotTerminated(t *testing.T) {
	// Active, no termination date
	e := &Employee{Active: true, HireDate: time.Now().UTC().Add(-365 * 24 * time.Hour)}
	assert.True(t, e.IsActiveAndNotTerminated())

	// Not active
	e.Active = false
	assert.False(t, e.IsActiveAndNotTerminated())

	// Active but terminated in the past
	e.Active = true
	past := time.Now().UTC().Add(-24 * time.Hour)
	e.TerminationDate = &past
	assert.False(t, e.IsActiveAndNotTerminated())

	// Active with future termination date
	future := time.Now().UTC().Add(24 * time.Hour)
	e.TerminationDate = &future
	assert.True(t, e.IsActiveAndNotTerminated())
}

func TestCashMovementTypes(t *testing.T) {
	assert.Equal(t, CashMovementPayIn, CashMovementType("pay_in"))
	assert.Equal(t, CashMovementPayOut, CashMovementType("pay_out"))
	assert.Equal(t, CashMovementFloat, CashMovementType("float"))
}

func TestAllRoles(t *testing.T) {
	assert.Len(t, AllRoles, 8)
}
