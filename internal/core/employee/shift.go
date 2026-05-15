// internal/core/employee/shift.go
package employee

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"
)

// ShiftManager handles shift lifecycle operations.
type ShiftManager struct {
	repo   Repository
	logger *zap.Logger
}

// NewShiftManager creates a new shift manager.
func NewShiftManager(repo Repository, logger *zap.Logger) *ShiftManager {
	return &ShiftManager{
		repo:   repo,
		logger: logger,
	}
}

// GetShiftDuration returns how long a shift has been/was open.
func (m *ShiftManager) GetShiftDuration(shift *Shift) time.Duration {
	if shift == nil {
		return 0
	}
	end := time.Now().UTC()
	if shift.ClosedAt != nil {
		end = *shift.ClosedAt
	}
	return end.Sub(shift.OpenedAt)
}

// IsShiftOverlong returns true if the shift has been open longer than maxDuration.
func (m *ShiftManager) IsShiftOverlong(shift *Shift, maxDuration time.Duration) bool {
	if shift == nil || shift.Status != ShiftStatusOpen {
		return false
	}
	return m.GetShiftDuration(shift) > maxDuration
}

// ForceCloseShift closes a shift without actual cash count (for administrative override).
func (m *ShiftManager) ForceCloseShift(ctx context.Context, shiftID string, closedBy string) (*Shift, error) {
	shift, err := m.repo.GetShift(ctx, shiftID)
	if err != nil {
		m.logger.Error("ForceCloseShift fetch failed", zap.Error(err))
		return nil, fmt.Errorf("shift not found: %w", err)
	}

	if shift.Status != ShiftStatusOpen {
		return nil, fmt.Errorf("shift is not open: %s", shift.Status)
	}

	// Load cash movements
	movements, err := m.repo.ListCashMovements(ctx, shiftID)
	if err != nil {
		m.logger.Error("ForceCloseShift movements failed", zap.Error(err))
		return nil, fmt.Errorf("fetch movements: %w", err)
	}
	shift.Movements = movements

	now := time.Now().UTC()
	expectedCash := shift.ExpectedCashAtClose()
	actualCash := expectedCash // Assume balanced for force close
	diff := int64(0)

	shift.ClosedAt = &now
	shift.ExpectedCash = expectedCash
	shift.ActualCash = &actualCash
	shift.CashDifference = &diff
	shift.Status = ShiftStatusClosed

	if err := m.repo.UpdateShift(ctx, shift); err != nil {
		m.logger.Error("ForceCloseShift update failed", zap.Error(err))
		return nil, fmt.Errorf("force close shift: %w", err)
	}

	m.logger.Info("Shift force-closed",
		zap.String("shift_id", shiftID),
		zap.String("closed_by", closedBy),
	)
	return shift, nil
}

// GetShiftSummary returns a summary of shift activity.
type ShiftSummary struct {
	ShiftID        string        `json:"shift_id"`
	EmployeeID     string        `json:"employee_id"`
	RegisterID     string        `json:"register_id"`
	Status         ShiftStatus   `json:"status"`
	Duration       time.Duration `json:"duration"`
	StartingCash   int64         `json:"starting_cash_cents"`
	ExpectedCash   int64         `json:"expected_cash_cents"`
	ActualCash     *int64        `json:"actual_cash_cents,omitempty"`
	CashDifference *int64        `json:"cash_difference_cents,omitempty"`
	TotalPayIns    int64         `json:"total_pay_ins_cents"`
	TotalPayOuts   int64         `json:"total_pay_outs_cents"`
	MovementCount  int           `json:"movement_count"`
}

// GetShiftSummary generates a summary for a shift.
func (m *ShiftManager) GetShiftSummary(ctx context.Context, shiftID string) (*ShiftSummary, error) {
	shift, err := m.repo.GetShift(ctx, shiftID)
	if err != nil {
		m.logger.Error("GetShiftSummary fetch failed", zap.Error(err))
		return nil, fmt.Errorf("shift not found: %w", err)
	}

	movements, err := m.repo.ListCashMovements(ctx, shiftID)
	if err != nil {
		m.logger.Error("GetShiftSummary movements failed", zap.Error(err))
		return nil, fmt.Errorf("fetch movements: %w", err)
	}
	shift.Movements = movements

	var totalPayIns, totalPayOuts int64
	for _, mov := range movements {
		if mov.Amount > 0 {
			totalPayIns += mov.Amount
		} else {
			totalPayOuts += -mov.Amount
		}
	}

	summary := &ShiftSummary{
		ShiftID:        shift.ID,
		EmployeeID:     shift.EmployeeID,
		RegisterID:     shift.RegisterID,
		Status:         shift.Status,
		Duration:       m.GetShiftDuration(shift),
		StartingCash:   shift.StartingCash,
		ExpectedCash:   shift.ExpectedCashAtClose(),
		ActualCash:     shift.ActualCash,
		CashDifference: shift.CashDifference,
		TotalPayIns:    totalPayIns,
		TotalPayOuts:   totalPayOuts,
		MovementCount:  len(movements),
	}

	return summary, nil
}

// ListOpenShifts returns all currently open shifts for a tenant.
func (m *ShiftManager) ListOpenShifts(ctx context.Context, tenantID string) ([]Shift, error) {
	status := string(ShiftStatusOpen)
	shifts, _, err := m.repo.ListShifts(ctx, ShiftFilter{
		TenantID: tenantID,
		Status:   &status,
		Limit:    100,
	})
	if err != nil {
		m.logger.Error("ListOpenShifts failed", zap.Error(err))
		return nil, fmt.Errorf("list open shifts: %w", err)
	}

	// Load movements for each shift
	for i := range shifts {
		movements, err := m.repo.ListCashMovements(ctx, shifts[i].ID)
		if err != nil {
			m.logger.Warn("ListOpenShifts movements failed",
				zap.Error(err),
				zap.String("shift_id", shifts[i].ID),
			)
			continue
		}
		shifts[i].Movements = movements
	}

	return shifts, nil
}

// CanEmployeeOpenShift checks if an employee is eligible to open a new shift.
func (m *ShiftManager) CanEmployeeOpenShift(ctx context.Context, employeeID string) (bool, error) {
	if employeeID == "" {
		return false, fmt.Errorf("employee_id is required")
	}

	// Check if employee already has an open shift
	existing, err := m.repo.GetCurrentShift(ctx, employeeID)
	if err != nil {
		m.logger.Error("CanEmployeeOpenShift check failed", zap.Error(err))
		return false, fmt.Errorf("check current shift: %w", err)
	}

	return existing == nil, nil
}

// TransferShift transfers an open shift from one employee to another.
func (m *ShiftManager) TransferShift(ctx context.Context, shiftID, newEmployeeID string) (*Shift, error) {
	shift, err := m.repo.GetShift(ctx, shiftID)
	if err != nil {
		m.logger.Error("TransferShift fetch failed", zap.Error(err))
		return nil, fmt.Errorf("shift not found: %w", err)
	}

	if shift.Status != ShiftStatusOpen {
		return nil, fmt.Errorf("only open shifts can be transferred")
	}

	shift.EmployeeID = newEmployeeID
	shift.UpdatedAt = time.Now().UTC()

	if err := m.repo.UpdateShift(ctx, shift); err != nil {
		m.logger.Error("TransferShift update failed", zap.Error(err))
		return nil, fmt.Errorf("transfer shift: %w", err)
	}

	m.logger.Info("Shift transferred",
		zap.String("shift_id", shiftID),
		zap.String("new_employee", newEmployeeID),
	)
	return shift, nil
}

// ValidateCashMovement validates a cash movement request before recording.
func (m *ShiftManager) ValidateCashMovement(ctx context.Context, shiftID string, movType CashMovementType, amount int64) error {
	shift, err := m.repo.GetShift(ctx, shiftID)
	if err != nil {
		return fmt.Errorf("shift not found: %w", err)
	}
	if shift.Status != ShiftStatusOpen {
		return fmt.Errorf("cannot add movement to closed shift")
	}

	if amount <= 0 {
		return fmt.Errorf("amount must be positive")
	}

	// For pay_out, ensure there's enough cash in the drawer
	if movType == CashMovementPayOut {
		movements, err := m.repo.ListCashMovements(ctx, shiftID)
		if err != nil {
			return fmt.Errorf("fetch movements: %w", err)
		}
		shift.Movements = movements
		expected := shift.ExpectedCashAtClose()
		if expected < amount {
			return fmt.Errorf("insufficient cash in drawer: expected=%d, payout=%d", expected, amount)
		}
	}

	return nil
}
