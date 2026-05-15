package handlers

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/core/employee"
	"github.com/nexus/pos/internal/shared"
)

// EmployeeHandler handles employee HTTP requests.
type EmployeeHandler struct {
	svc employee.Service
	log *zap.Logger
}

// NewEmployeeHandler creates a new EmployeeHandler.
func NewEmployeeHandler(svc employee.Service, log *zap.Logger) *EmployeeHandler {
	return &EmployeeHandler{svc: svc, log: log}
}

// RegisterRoutes registers employee routes.
func (h *EmployeeHandler) RegisterRoutes(router fiber.Router) {
	emp := router.Group("/employees")
	emp.Post("/", h.CreateEmployee)
	emp.Get("/", h.ListEmployees)
	emp.Get("/:id", h.GetEmployee)
	emp.Put("/:id", h.UpdateEmployee)
	emp.Patch("/:id", h.UpdateEmployee)
	emp.Delete("/:id", h.DeleteEmployee)
	emp.Post("/shifts/open", h.OpenShift)
	emp.Post("/shifts/:id/close", h.CloseShift)
	emp.Get("/shifts/current", h.GetCurrentShift)
	emp.Post("/shifts/movements", h.AddCashMovement)
}

// CreateEmployeeRequest represents an employee creation request.
type CreateEmployeeRequest struct {
	FirstName  string `json:"first_name" validate:"required,min=1,max=100"`
	LastName   string `json:"last_name" validate:"required,min=1,max=100"`
	Email      string `json:"email" validate:"required,email"`
	Phone      string `json:"phone,omitempty"`
	Role       string `json:"role" validate:"required,oneof=admin manager cashier server kitchen staff"`
	PIN        string `json:"pin" validate:"required,len=4,numeric"`
	HireDate   string `json:"hire_date,omitempty"`
	LocationID string `json:"location_id" validate:"required"`
}

// UpdateEmployeeRequest represents an employee update request.
type UpdateEmployeeRequest struct {
	FirstName  *string `json:"first_name,omitempty"`
	LastName   *string `json:"last_name,omitempty"`
	Email      *string `json:"email,omitempty" validate:"omitempty,email"`
	Phone      *string `json:"phone,omitempty"`
	Role       *string `json:"role,omitempty" validate:"omitempty,oneof=admin manager cashier server kitchen staff"`
	PIN        *string `json:"pin,omitempty" validate:"omitempty,len=4,numeric"`
	Active     *bool   `json:"active,omitempty"`
	LocationID *string `json:"location_id,omitempty"`
}

// OpenShiftRequest represents a shift opening request.
type OpenShiftRequest struct {
	EmployeeID string  `json:"employee_id" validate:"required"`
	StartCash  float64 `json:"start_cash" validate:"required,gte=0"`
	LocationID string  `json:"location_id" validate:"required"`
}

// CloseShiftRequest represents a shift closing request.
type CloseShiftRequest struct {
	EndCash float64 `json:"end_cash" validate:"required,gte=0"`
}

// CashMovementRequest represents a cash movement request.
type CashMovementRequest struct {
	ShiftID string  `json:"shift_id" validate:"required"`
	Type    string  `json:"type" validate:"required,oneof=in out"`
	Amount  float64 `json:"amount" validate:"required,gt=0"`
	Reason  string  `json:"reason" validate:"required,min=3"`
}

// CreateEmployee creates a new employee.
func (h *EmployeeHandler) CreateEmployee(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req CreateEmployeeRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	emp, err := h.svc.CreateEmployee(ctx, tenantID, employee.CreateEmployeeRequest{
		FirstName: req.FirstName, LastName: req.LastName, Email: req.Email,
		Phone: req.Phone, Role: req.Role, PIN: req.PIN,
		HireDate: req.HireDate, LocationID: req.LocationID,
	})
	if err != nil {
		h.log.Error("failed to create employee", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "CREATE_ERROR", Message: "Failed to create employee", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{Success: true, Data: emp, Meta: &shared.Meta{RequestID: reqID}})
}

// GetEmployee retrieves an employee by ID.
func (h *EmployeeHandler) GetEmployee(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	emp, err := h.svc.GetEmployee(ctx, tenantID, id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "NOT_FOUND", Message: "Employee not found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: emp, Meta: &shared.Meta{RequestID: reqID}})
}

// UpdateEmployee updates an employee.
func (h *EmployeeHandler) UpdateEmployee(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	var req UpdateEmployeeRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	emp, err := h.svc.UpdateEmployee(ctx, tenantID, id, employee.UpdateEmployeeRequest{
		FirstName: req.FirstName, LastName: req.LastName, Email: req.Email,
		Phone: req.Phone, Role: req.Role, PIN: req.PIN,
		Active: req.Active, LocationID: req.LocationID,
	})
	if err != nil {
		h.log.Error("failed to update employee", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "UPDATE_ERROR", Message: "Failed to update employee", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: emp, Meta: &shared.Meta{RequestID: reqID}})
}

// DeleteEmployee deletes an employee.
func (h *EmployeeHandler) DeleteEmployee(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	if err := h.svc.DeleteEmployee(ctx, tenantID, id); err != nil {
		h.log.Error("failed to delete employee", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "DELETE_ERROR", Message: "Failed to delete employee", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusNoContent).JSON(shared.ResponseEnvelope{Success: true, Meta: &shared.Meta{RequestID: reqID}})
}

// ListEmployees lists employees with filters.
func (h *EmployeeHandler) ListEmployees(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	page, pageSize := getPagination(c)
	role := c.Query("role")
	search := c.Query("search")
	locationID := c.Query("location_id")

	emps, total, err := h.svc.ListEmployees(ctx, tenantID, employee.EmployeeFilter{
		Role: role, Search: search, LocationID: locationID, Page: page, PageSize: pageSize,
	})
	if err != nil {
		h.log.Error("failed to list employees", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "LIST_ERROR", Message: "Failed to list employees", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: emps, Meta: &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total}})
}

// OpenShift opens a new shift.
func (h *EmployeeHandler) OpenShift(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req OpenShiftRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	shift, err := h.svc.OpenShift(ctx, tenantID, employee.OpenShiftRequest{
		EmployeeID: req.EmployeeID, StartCash: req.StartCash, LocationID: req.LocationID,
	})
	if err != nil {
		h.log.Error("failed to open shift", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "SHIFT_ERROR", Message: "Failed to open shift", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{Success: true, Data: shift, Meta: &shared.Meta{RequestID: reqID}})
}

// CloseShift closes an open shift.
func (h *EmployeeHandler) CloseShift(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	shiftID := c.Params("id")

	var req CloseShiftRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	shift, err := h.svc.CloseShift(ctx, tenantID, shiftID, employee.CloseShiftRequest{EndCash: req.EndCash})
	if err != nil {
		h.log.Error("failed to close shift", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "SHIFT_ERROR", Message: "Failed to close shift", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: shift, Meta: &shared.Meta{RequestID: reqID}})
}

// GetCurrentShift retrieves the current open shift for an employee.
func (h *EmployeeHandler) GetCurrentShift(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	employeeID := c.Query("employee_id")

	if employeeID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "MISSING_PARAM", Message: "employee_id query parameter is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	shift, err := h.svc.GetCurrentShift(ctx, tenantID, employeeID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "NOT_FOUND", Message: "No open shift found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: shift, Meta: &shared.Meta{RequestID: reqID}})
}

// AddCashMovement records a cash movement.
func (h *EmployeeHandler) AddCashMovement(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req CashMovementRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	movement, err := h.svc.AddCashMovement(ctx, tenantID, employee.CashMovement{
		ShiftID: req.ShiftID, Type: req.Type, Amount: req.Amount, Reason: req.Reason,
	})
	if err != nil {
		h.log.Error("failed to add cash movement", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "MOVEMENT_ERROR", Message: "Failed to add cash movement", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{Success: true, Data: movement, Meta: &shared.Meta{RequestID: reqID}})
}
