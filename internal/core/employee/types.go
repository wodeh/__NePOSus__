// internal/core/employee/types.go
package employee

import (
	"time"
)

// Role defines employee roles in the system.
type Role string

const (
	RoleSuperAdmin     Role = "super_admin"
	RoleTenantAdmin    Role = "tenant_admin"
	RoleLocationManager Role = "location_manager"
	RoleShiftSupervisor Role = "shift_supervisor"
	RoleCashier        Role = "cashier"
	RoleAuditor        Role = "auditor"
	RoleKitchenStaff   Role = "kitchen_staff"
	RoleWaiter         Role = "waiter"
)

// AllRoles is the complete list of valid roles.
var AllRoles = []Role{
	RoleSuperAdmin,
	RoleTenantAdmin,
	RoleLocationManager,
	RoleShiftSupervisor,
	RoleCashier,
	RoleAuditor,
	RoleKitchenStaff,
	RoleWaiter,
}

// IsValid checks if a role is valid.
func (r Role) IsValid() bool {
	for _, role := range AllRoles {
		if r == role {
			return true
		}
	}
	return false
}

// Permission defines a single resource-action permission.
type Permission struct {
	Resource string `json:"resource"`
	Action   string `json:"action"`
}

// ShiftStatus represents the state of a shift.
type ShiftStatus string

const (
	ShiftStatusOpen   ShiftStatus = "open"
	ShiftStatusClosed ShiftStatus = "closed"
)

// CashMovementType defines types of cash drawer movements.
type CashMovementType string

const (
	CashMovementPayIn  CashMovementType = "pay_in"
	CashMovementPayOut CashMovementType = "pay_out"
	CashMovementFloat  CashMovementType = "float"
)

// CashMovement records a cash-in/cash-out operation during a shift.
type CashMovement struct {
	ID          string
	ShiftID     string
	Type        CashMovementType
	Amount      int64 // cents, positive for pay_in, negative for pay_out
	Reason      string
	RecordedBy  string
	RecordedAt  time.Time
}

// Employee represents a staff member.
type Employee struct {
	ID              string
	TenantID        string
	UserID          string
	EmployeeNumber  string
	FirstName       string
	LastName        string
	Email           string
	Role            Role
	Permissions     []Permission
	PINHash         string
	BiometricKey    *string
	Active          bool
	HireDate        time.Time
	TerminationDate *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// FullName returns the employee's full name.
func (e *Employee) FullName() string {
	if e.LastName != "" {
		return e.FirstName + " " + e.LastName
	}
	return e.FirstName
}

// IsActiveAndNotTerminated returns true if the employee can work.
func (e *Employee) IsActiveAndNotTerminated() bool {
	if !e.Active {
		return false
	}
	if e.TerminationDate != nil && e.TerminationDate.Before(time.Now().UTC()) {
		return false
	}
	return true
}

// Shift represents a work shift at a register.
type Shift struct {
	ID             string
	TenantID       string
	EmployeeID     string
	RegisterID     string
	OpenedAt       time.Time
	ClosedAt       *time.Time
	StartingCash   int64 // cents
	ExpectedCash   int64 // cents
	ActualCash     *int64 // cents
	CashDifference *int64 // cents
	Status         ShiftStatus
	Movements      []CashMovement // populated on read
	UpdatedAt      time.Time
}

// NetCashMovements calculates the total of all pay-ins minus pay-outs.
func (s *Shift) NetCashMovements() int64 {
	var total int64
	for _, m := range s.Movements {
		total += m.Amount
	}
	return total
}

// ExpectedCashAtClose calculates the expected cash at shift close time.
func (s *Shift) ExpectedCashAtClose() int64 {
	return s.StartingCash + s.NetCashMovements()
}

// CreateEmployeeRequest is the payload for creating an employee.
type CreateEmployeeRequest struct {
	EmployeeNumber string    `json:"employee_number" validate:"required,max=64"`
	FirstName      string    `json:"first_name" validate:"required,max=255"`
	LastName       string    `json:"last_name" validate:"max=255"`
	Email          string    `json:"email" validate:"required,email,max=255"`
	Role           string    `json:"role" validate:"required,oneof=super_admin tenant_admin location_manager shift_supervisor cashier auditor kitchen_staff waiter"`
	PIN            string    `json:"pin" validate:"required,len=6,numeric"`
	BiometricKey   *string   `json:"biometric_key,omitempty"`
	HireDate       time.Time `json:"hire_date"`
}

// UpdateEmployeeRequest is the payload for updating an employee.
type UpdateEmployeeRequest struct {
	EmployeeNumber *string    `json:"employee_number,omitempty" validate:"omitempty,max=64"`
	FirstName      *string    `json:"first_name,omitempty" validate:"omitempty,max=255"`
	LastName       *string    `json:"last_name,omitempty" validate:"omitempty,max=255"`
	Email          *string    `json:"email,omitempty" validate:"omitempty,email,max=255"`
	Role           *string    `json:"role,omitempty" validate:"omitempty,oneof=super_admin tenant_admin location_manager shift_supervisor cashier auditor kitchen_staff waiter"`
	Active         *bool      `json:"active,omitempty"`
}

// EmployeeFilter provides filtering and pagination for employee listings.
type EmployeeFilter struct {
	TenantID   string
	Role       *string
	Active     *bool
	Query      string
	Limit      int
	Offset     int
}

// OpenShiftRequest is the payload for opening a shift.
type OpenShiftRequest struct {
	RegisterID   string `json:"register_id" validate:"required"`
	StartingCash int64  `json:"starting_cash" validate:"gte=0"`
}

// CloseShiftRequest is the payload for closing a shift.
type CloseShiftRequest struct {
	ActualCash int64  `json:"actual_cash" validate:"gte=0"`
	Notes      string `json:"notes,omitempty" validate:"max=1000"`
}

// CashMovementRequest is the payload for recording a cash movement.
type CashMovementRequest struct {
	ShiftID    string           `json:"shift_id" validate:"required"`
	Type       CashMovementType `json:"type" validate:"required,oneof=pay_in pay_out float"`
	Amount     int64            `json:"amount" validate:"gt=0"`
	Reason     string           `json:"reason" validate:"max=500"`
	RecordedBy string           `json:"recorded_by" validate:"required"`
}

// ReconciliationReport contains end-of-shift reconciliation details.
type ReconciliationReport struct {
	ShiftID          string        `json:"shift_id"`
	StartingCash     int64         `json:"starting_cash_cents"`
	NetMovements     int64         `json:"net_movements_cents"`
	ExpectedCash     int64         `json:"expected_cash_cents"`
	ActualCash       int64         `json:"actual_cash_cents"`
	CashDifference   int64         `json:"cash_difference_cents"`
	DifferenceStatus string        `json:"difference_status"` // balanced, overage, shortage
	MovementCount    int           `json:"movement_count"`
	Notes            string        `json:"notes,omitempty"`
	GeneratedAt      time.Time     `json:"generated_at"`
	AlertThreshold   int64         `json:"alert_threshold_cents"`
	NeedsAlert       bool          `json:"needs_alert"`
}

// ShiftFilter provides filtering for shift listings.
type ShiftFilter struct {
	TenantID   string
	EmployeeID *string
	RegisterID *string
	Status     *string
	Limit      int
	Offset     int
	From       *time.Time
	To         *time.Time
}
