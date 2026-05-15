// internal/core/employee/service.go
package employee

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

// Repository defines the persistence interface for employee data.
type Repository interface {
	CreateEmployee(ctx context.Context, e *Employee) error
	GetEmployee(ctx context.Context, id string) (*Employee, error)
	UpdateEmployee(ctx context.Context, e *Employee) error
	DeactivateEmployee(ctx context.Context, id string) error
	ListEmployees(ctx context.Context, filter EmployeeFilter) ([]Employee, int64, error)
	GetEmployeeByPIN(ctx context.Context, tenantID, pinHash string) (*Employee, error)
	GetEmployeeByUserID(ctx context.Context, tenantID, userID string) (*Employee, error)

	CreateShift(ctx context.Context, shift *Shift) error
	GetShift(ctx context.Context, id string) (*Shift, error)
	UpdateShift(ctx context.Context, shift *Shift) error
	GetCurrentShift(ctx context.Context, employeeID string) (*Shift, error)
	ListShifts(ctx context.Context, filter ShiftFilter) ([]Shift, int64, error)

	CreateCashMovement(ctx context.Context, movement *CashMovement) error
	ListCashMovements(ctx context.Context, shiftID string) ([]CashMovement, error)
}

// Service is the employee service interface.
type Service interface {
	CreateEmployee(ctx context.Context, req CreateEmployeeRequest) (*Employee, error)
	GetEmployee(ctx context.Context, id string) (*Employee, error)
	UpdateEmployee(ctx context.Context, id string, req UpdateEmployeeRequest) (*Employee, error)
	DeactivateEmployee(ctx context.Context, id string) error
	ListEmployees(ctx context.Context, filter EmployeeFilter) ([]Employee, int64, error)
	VerifyPIN(ctx context.Context, employeeID, pin string) error
	HasPermission(ctx context.Context, employeeID, resource, action string) (bool, error)

	// Shifts
	OpenShift(ctx context.Context, req OpenShiftRequest) (*Shift, error)
	CloseShift(ctx context.Context, shiftID string, req CloseShiftRequest) (*Shift, error)
	GetCurrentShift(ctx context.Context, employeeID string) (*Shift, error)
	GetShift(ctx context.Context, shiftID string) (*Shift, error)
	AddCashMovement(ctx context.Context, req CashMovementRequest) error
}

type service struct {
	repo      Repository
	logger    *zap.Logger
	validator *validator.Validate
	tenantID  string
}

// NewService creates an employee service.
func NewService(repo Repository, logger *zap.Logger, tenantID string) Service {
	return &service{
		repo:      repo,
		logger:    logger,
		validator: validator.New(),
		tenantID:  tenantID,
	}
}

// ---------- Employees ----------

func (s *service) CreateEmployee(ctx context.Context, req CreateEmployeeRequest) (*Employee, error) {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("CreateEmployee validation failed", zap.Error(err))
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	now := time.Now().UTC()

	// Hash PIN with bcrypt
	pinHash, err := bcrypt.GenerateFromPassword([]byte(req.PIN), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Error("CreateEmployee PIN hash failed", zap.Error(err))
		return nil, fmt.Errorf("hash PIN: %w", err)
	}

	// Build permissions from role
	role := Role(req.Role)
	perms := GetRolePermissions(role)

	e := &Employee{
		ID:             uuid.NewString(),
		TenantID:       s.tenantID,
		EmployeeNumber: req.EmployeeNumber,
		FirstName:      req.FirstName,
		LastName:       req.LastName,
		Email:          req.Email,
		Role:           role,
		Permissions:    perms,
		PINHash:        string(pinHash),
		BiometricKey:   req.BiometricKey,
		Active:         true,
		HireDate:       req.HireDate,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.repo.CreateEmployee(ctx, e); err != nil {
		s.logger.Error("CreateEmployee failed", zap.Error(err))
		return nil, fmt.Errorf("create employee: %w", err)
	}

	s.logger.Info("Employee created",
		zap.String("employee_id", e.ID),
		zap.String("number", e.EmployeeNumber),
		zap.String("role", string(e.Role)),
	)
	return e, nil
}

func (s *service) GetEmployee(ctx context.Context, id string) (*Employee, error) {
	if id == "" {
		return nil, fmt.Errorf("employee id is required")
	}
	e, err := s.repo.GetEmployee(ctx, id)
	if err != nil {
		s.logger.Error("GetEmployee failed", zap.Error(err), zap.String("id", id))
		return nil, fmt.Errorf("get employee: %w", err)
	}
	return e, nil
}

func (s *service) UpdateEmployee(ctx context.Context, id string, req UpdateEmployeeRequest) (*Employee, error) {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("UpdateEmployee validation failed", zap.Error(err))
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	e, err := s.repo.GetEmployee(ctx, id)
	if err != nil {
		s.logger.Error("UpdateEmployee fetch failed", zap.Error(err), zap.String("id", id))
		return nil, fmt.Errorf("employee not found: %w", err)
	}

	if req.EmployeeNumber != nil { e.EmployeeNumber = *req.EmployeeNumber }
	if req.FirstName != nil { e.FirstName = *req.FirstName }
	if req.LastName != nil { e.LastName = *req.LastName }
	if req.Email != nil { e.Email = *req.Email }
	if req.Role != nil {
		e.Role = Role(*req.Role)
		e.Permissions = GetRolePermissions(e.Role)
	}
	if req.Active != nil { e.Active = *req.Active }
	e.UpdatedAt = time.Now().UTC()

	if err := s.repo.UpdateEmployee(ctx, e); err != nil {
		s.logger.Error("UpdateEmployee failed", zap.Error(err), zap.String("id", id))
		return nil, fmt.Errorf("update employee: %w", err)
	}

	s.logger.Info("Employee updated", zap.String("employee_id", id))
	return e, nil
}

func (s *service) DeactivateEmployee(ctx context.Context, id string) error {
	e, err := s.repo.GetEmployee(ctx, id)
	if err != nil {
		s.logger.Error("DeactivateEmployee fetch failed", zap.Error(err), zap.String("id", id))
		return fmt.Errorf("employee not found: %w", err)
	}

	now := time.Now().UTC()
	e.Active = false
	e.TerminationDate = &now
	e.UpdatedAt = now

	if err := s.repo.UpdateEmployee(ctx, e); err != nil {
		s.logger.Error("DeactivateEmployee failed", zap.Error(err), zap.String("id", id))
		return fmt.Errorf("deactivate employee: %w", err)
	}

	s.logger.Info("Employee deactivated", zap.String("employee_id", id))
	return nil
}

func (s *service) ListEmployees(ctx context.Context, filter EmployeeFilter) ([]Employee, int64, error) {
	filter.TenantID = s.tenantID
	if filter.Limit <= 0 { filter.Limit = 20 }
	if filter.Limit > 200 { filter.Limit = 200 }
	if filter.Offset < 0 { filter.Offset = 0 }

	employees, total, err := s.repo.ListEmployees(ctx, filter)
	if err != nil {
		s.logger.Error("ListEmployees failed", zap.Error(err))
		return nil, 0, fmt.Errorf("list employees: %w", err)
	}
	return employees, total, nil
}

func (s *service) VerifyPIN(ctx context.Context, employeeID, pin string) error {
	if employeeID == "" || pin == "" {
		return fmt.Errorf("employee_id and pin are required")
	}
	e, err := s.repo.GetEmployee(ctx, employeeID)
	if err != nil {
		s.logger.Error("VerifyPIN fetch failed", zap.Error(err), zap.String("employee_id", employeeID))
		return fmt.Errorf("employee not found: %w", err)
	}

	if !e.IsActiveAndNotTerminated() {
		return fmt.Errorf("employee is not active")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(e.PINHash), []byte(pin)); err != nil {
		s.logger.Warn("VerifyPIN failed - invalid PIN",
			zap.String("employee_id", employeeID),
			zap.Error(err),
		)
		return fmt.Errorf("invalid PIN: %w", err)
	}

	return nil
}

func (s *service) HasPermission(ctx context.Context, employeeID, resource, action string) (bool, error) {
	if employeeID == "" || resource == "" || action == "" {
		return false, fmt.Errorf("employee_id, resource, and action are required")
	}
	e, err := s.repo.GetEmployee(ctx, employeeID)
	if err != nil {
		s.logger.Error("HasPermission fetch failed", zap.Error(err))
		return false, fmt.Errorf("employee not found: %w", err)
	}

	hasPerm := CheckPermission(e.Role, e.Permissions, resource, action)
	if !hasPerm {
		s.logger.Warn("Permission denied",
			zap.String("employee_id", employeeID),
			zap.String("role", string(e.Role)),
			zap.String("resource", resource),
			zap.String("action", action),
		)
		return false, nil
	}

	return true, nil
}

// ---------- Shifts ----------

func (s *service) OpenShift(ctx context.Context, req OpenShiftRequest) (*Shift, error) {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("OpenShift validation failed", zap.Error(err))
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	// Get employeeID from context (set by auth middleware)
	employeeID, ok := ctx.Value("employee_id").(string)
	if !ok || employeeID == "" {
		return nil, fmt.Errorf("employee_id not found in context")
	}

	// Check for existing open shift
	existing, err := s.repo.GetCurrentShift(ctx, employeeID)
	if err != nil {
		s.logger.Error("OpenShift current shift check failed", zap.Error(err))
		return nil, fmt.Errorf("check current shift: %w", err)
	}
	if existing != nil {
		return nil, fmt.Errorf("employee already has an open shift: %s", existing.ID)
	}

	now := time.Now().UTC()
	shift := &Shift{
		ID:           uuid.NewString(),
		TenantID:     s.tenantID,
		EmployeeID:   employeeID,
		RegisterID:   req.RegisterID,
		OpenedAt:     now,
		StartingCash: req.StartingCash,
		Status:       ShiftStatusOpen,
	}

	if err := s.repo.CreateShift(ctx, shift); err != nil {
		s.logger.Error("OpenShift create failed", zap.Error(err))
		return nil, fmt.Errorf("create shift: %w", err)
	}

	s.logger.Info("Shift opened",
		zap.String("shift_id", shift.ID),
		zap.String("employee_id", employeeID),
		zap.String("register_id", req.RegisterID),
	)
	return shift, nil
}

func (s *service) CloseShift(ctx context.Context, shiftID string, req CloseShiftRequest) (*Shift, error) {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("CloseShift validation failed", zap.Error(err))
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	shift, err := s.repo.GetShift(ctx, shiftID)
	if err != nil {
		s.logger.Error("CloseShift fetch failed", zap.Error(err))
		return nil, fmt.Errorf("shift not found: %w", err)
	}

	if shift.Status != ShiftStatusOpen {
		return nil, fmt.Errorf("shift is not open: %s", shift.Status)
	}

	// Load cash movements
	movements, err := s.repo.ListCashMovements(ctx, shiftID)
	if err != nil {
		s.logger.Error("CloseShift movements fetch failed", zap.Error(err))
		return nil, fmt.Errorf("fetch movements: %w", err)
	}
	shift.Movements = movements

	now := time.Now().UTC()
	expectedCash := shift.ExpectedCashAtClose()
	actualCash := req.ActualCash
	diff := actualCash - expectedCash

	shift.ClosedAt = &now
	shift.ExpectedCash = expectedCash
	shift.ActualCash = &actualCash
	shift.CashDifference = &diff
	shift.Status = ShiftStatusClosed

	if err := s.repo.UpdateShift(ctx, shift); err != nil {
		s.logger.Error("CloseShift update failed", zap.Error(err))
		return nil, fmt.Errorf("close shift: %w", err)
	}

	s.logger.Info("Shift closed",
		zap.String("shift_id", shiftID),
		zap.Int64("expected_cash", expectedCash),
		zap.Int64("actual_cash", actualCash),
		zap.Int64("difference", diff),
	)
	return shift, nil
}

func (s *service) GetCurrentShift(ctx context.Context, employeeID string) (*Shift, error) {
	if employeeID == "" {
		return nil, fmt.Errorf("employee_id is required")
	}
	shift, err := s.repo.GetCurrentShift(ctx, employeeID)
	if err != nil {
		s.logger.Error("GetCurrentShift failed", zap.Error(err))
		return nil, fmt.Errorf("get current shift: %w", err)
	}
	if shift == nil {
		return nil, fmt.Errorf("no open shift found for employee: %s", employeeID)
	}

	// Load movements
	movements, err := s.repo.ListCashMovements(ctx, shift.ID)
	if err != nil {
		s.logger.Error("GetCurrentShift movements failed", zap.Error(err))
		return nil, fmt.Errorf("fetch movements: %w", err)
	}
	shift.Movements = movements

	return shift, nil
}

func (s *service) GetShift(ctx context.Context, shiftID string) (*Shift, error) {
	if shiftID == "" {
		return nil, fmt.Errorf("shift_id is required")
	}
	shift, err := s.repo.GetShift(ctx, shiftID)
	if err != nil {
		s.logger.Error("GetShift failed", zap.Error(err))
		return nil, fmt.Errorf("get shift: %w", err)
	}

	// Load movements
	movements, err := s.repo.ListCashMovements(ctx, shiftID)
	if err != nil {
		s.logger.Error("GetShift movements failed", zap.Error(err))
		return nil, fmt.Errorf("fetch movements: %w", err)
	}
	shift.Movements = movements

	return shift, nil
}

func (s *service) AddCashMovement(ctx context.Context, req CashMovementRequest) error {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("AddCashMovement validation failed", zap.Error(err))
		return fmt.Errorf("validation failed: %w", err)
	}

	shift, err := s.repo.GetShift(ctx, req.ShiftID)
	if err != nil {
		s.logger.Error("AddCashMovement shift fetch failed", zap.Error(err))
		return fmt.Errorf("shift not found: %w", err)
	}
	if shift.Status != ShiftStatusOpen {
		return fmt.Errorf("cannot add movement to closed shift")
	}

	amount := req.Amount
	if req.Type == CashMovementPayOut {
		amount = -amount
	}

	movement := &CashMovement{
		ID:         uuid.NewString(),
		ShiftID:    req.ShiftID,
		Type:       req.Type,
		Amount:     amount,
		Reason:     req.Reason,
		RecordedBy: req.RecordedBy,
		RecordedAt: time.Now().UTC(),
	}

	if err := s.repo.CreateCashMovement(ctx, movement); err != nil {
		s.logger.Error("AddCashMovement create failed", zap.Error(err))
		return fmt.Errorf("create cash movement: %w", err)
	}

	s.logger.Info("Cash movement added",
		zap.String("movement_id", movement.ID),
		zap.String("shift_id", req.ShiftID),
		zap.String("type", string(req.Type)),
		zap.Int64("amount", amount),
	)
	return nil
}
