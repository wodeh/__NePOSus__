package handlers

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/core/customer"
	"github.com/nexus/pos/internal/shared"
)

// CustomerHandler handles customer HTTP requests.
type CustomerHandler struct {
	svc customer.Service
	log *zap.Logger
}

// NewCustomerHandler creates a new CustomerHandler.
func NewCustomerHandler(svc customer.Service, log *zap.Logger) *CustomerHandler {
	return &CustomerHandler{svc: svc, log: log}
}

// RegisterRoutes registers customer routes.
func (h *CustomerHandler) RegisterRoutes(router fiber.Router) {
	cust := router.Group("/customers")
	cust.Post("/", h.CreateCustomer)
	cust.Get("/", h.ListCustomers)
	cust.Get("/:id", h.GetCustomer)
	cust.Put("/:id", h.UpdateCustomer)
	cust.Patch("/:id", h.UpdateCustomer)
	cust.Delete("/:id", h.DeleteCustomer)
	cust.Get("/:id/loyalty", h.GetLoyalty)
	cust.Post("/:id/loyalty/adjust", h.AdjustLoyalty)
	cust.Get("/:id/gdpr/export", h.ExportGDPR)
	cust.Post("/:id/gdpr/erase", h.EraseGDPR)
}

// CreateCustomerRequest represents a customer creation request.
type CreateCustomerRequest struct {
	FirstName   string            `json:"first_name" validate:"required,min=1,max=100"`
	LastName    string            `json:"last_name" validate:"required,min=1,max=100"`
	Email       string            `json:"email" validate:"required,email"`
	Phone       string            `json:"phone,omitempty"`
	BirthDate   string            `json:"birth_date,omitempty"`
	Address     *customer.Address `json:"address,omitempty"`
	GDPRConsent map[string]bool   `json:"gdpr_consent,omitempty"`
	Notes       string            `json:"notes,omitempty"`
}

// UpdateCustomerRequest represents a customer update request.
type UpdateCustomerRequest struct {
	FirstName   *string           `json:"first_name,omitempty"`
	LastName    *string           `json:"last_name,omitempty"`
	Email       *string           `json:"email,omitempty" validate:"omitempty,email"`
	Phone       *string           `json:"phone,omitempty"`
	BirthDate   *string           `json:"birth_date,omitempty"`
	Address     *customer.Address `json:"address,omitempty"`
	Notes       *string           `json:"notes,omitempty"`
	GDPRConsent map[string]bool   `json:"gdpr_consent,omitempty"`
}

// LoyaltyAdjustRequest represents a loyalty points adjustment request.
type LoyaltyAdjustRequest struct {
	Points int    `json:"points" validate:"required"`
	Reason string `json:"reason" validate:"required,min=3"`
}

// CreateCustomer creates a new customer.
func (h *CustomerHandler) CreateCustomer(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req CreateCustomerRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	cust, err := h.svc.CreateCustomer(ctx, tenantID, customer.CreateCustomerRequest{
		FirstName:   req.FirstName,
		LastName:    req.LastName,
		Email:       req.Email,
		Phone:       req.Phone,
		BirthDate:   req.BirthDate,
		Address:     req.Address,
		GDPRConsent: req.GDPRConsent,
		Notes:       req.Notes,
	})
	if err != nil {
		h.log.Error("failed to create customer", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "CREATE_ERROR", Message: "Failed to create customer", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    cust,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// GetCustomer retrieves a customer by ID.
func (h *CustomerHandler) GetCustomer(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	cust, err := h.svc.GetCustomer(ctx, tenantID, id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "NOT_FOUND", Message: "Customer not found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    cust,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// UpdateCustomer updates a customer.
func (h *CustomerHandler) UpdateCustomer(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	var req UpdateCustomerRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	cust, err := h.svc.UpdateCustomer(ctx, tenantID, id, customer.UpdateCustomerRequest{
		FirstName:   req.FirstName,
		LastName:    req.LastName,
		Email:       req.Email,
		Phone:       req.Phone,
		BirthDate:   req.BirthDate,
		Address:     req.Address,
		Notes:       req.Notes,
		GDPRConsent: req.GDPRConsent,
	})
	if err != nil {
		h.log.Error("failed to update customer", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "UPDATE_ERROR", Message: "Failed to update customer", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    cust,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// DeleteCustomer deletes a customer.
func (h *CustomerHandler) DeleteCustomer(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	if err := h.svc.DeleteCustomer(ctx, tenantID, id); err != nil {
		h.log.Error("failed to delete customer", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "DELETE_ERROR", Message: "Failed to delete customer", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusNoContent).JSON(shared.ResponseEnvelope{
		Success: true,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// ListCustomers lists customers with filters.
func (h *CustomerHandler) ListCustomers(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	page, pageSize := getPagination(c)
	search := c.Query("search")
	tier := c.Query("tier")

	customers, total, err := h.svc.ListCustomers(ctx, tenantID, customer.CustomerFilter{
		Search:   search,
		Tier:     tier,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		h.log.Error("failed to list customers", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "LIST_ERROR", Message: "Failed to list customers", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    customers,
		Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
	})
}

// GetLoyalty retrieves loyalty info for a customer.
func (h *CustomerHandler) GetLoyalty(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	loyalty, err := h.svc.GetLoyalty(ctx, tenantID, id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "NOT_FOUND", Message: "Customer loyalty info not found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    loyalty,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// AdjustLoyalty adjusts loyalty points for a customer.
func (h *CustomerHandler) AdjustLoyalty(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	var req LoyaltyAdjustRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	loyalty, err := h.svc.AdjustLoyalty(ctx, tenantID, id, customer.LoyaltyAdjustRequest{
		Points: req.Points,
		Reason: req.Reason,
	})
	if err != nil {
		h.log.Error("failed to adjust loyalty", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "ADJUST_ERROR", Message: "Failed to adjust loyalty", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    loyalty,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// ExportGDPR exports customer data for GDPR.
func (h *CustomerHandler) ExportGDPR(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	data, err := h.svc.ExportGDPR(ctx, tenantID, id)
	if err != nil {
		h.log.Error("failed to export GDPR data", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "EXPORT_ERROR", Message: "Failed to export GDPR data", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    data,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// EraseGDPR erases customer data for GDPR.
func (h *CustomerHandler) EraseGDPR(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	if err := h.svc.EraseGDPR(ctx, tenantID, id); err != nil {
		h.log.Error("failed to erase GDPR data", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "ERASE_ERROR", Message: "Failed to erase customer data", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    map[string]string{"status": "erased", "message": "Customer data erased successfully"},
		Meta:    &shared.Meta{RequestID: reqID},
	})
}
