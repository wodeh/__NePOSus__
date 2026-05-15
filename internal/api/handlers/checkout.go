package handlers

import (
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/core/checkout"
	"github.com/nexus/pos/internal/shared"
)

// CheckoutHandler handles checkout/transaction HTTP requests.
type CheckoutHandler struct {
	txService checkout.TransactionService
	log       *zap.Logger
}

// NewCheckoutHandler creates a new CheckoutHandler.
func NewCheckoutHandler(txService checkout.TransactionService, log *zap.Logger) *CheckoutHandler {
	return &CheckoutHandler{
		txService: txService,
		log:       log,
	}
}

// RegisterRoutes registers checkout routes.
func (h *CheckoutHandler) RegisterRoutes(router fiber.Router) {
	checkout := router.Group("/checkout")
	checkout.Post("/transactions", h.CreateTransaction)
	checkout.Get("/transactions", h.ListTransactions)
	checkout.Get("/transactions/:id", h.GetTransaction)
	checkout.Post("/transactions/:id/suspend", h.SuspendTransaction)
	checkout.Post("/transactions/:id/resume", h.ResumeTransaction)
	checkout.Post("/transactions/:id/void", h.VoidTransaction)
	checkout.Post("/transactions/:id/items", h.AddItem)
	checkout.Post("/transactions/:id/discount", h.ApplyDiscount)
	checkout.Post("/transactions/:id/complete", h.CompleteTransaction)
}

// CreateTransactionRequest represents a request to create a transaction.
type CreateTransactionRequest struct {
	EmployeeID string `json:"employee_id" validate:"required"`
	CustomerID string `json:"customer_id,omitempty"`
	DeviceID   string `json:"device_id" validate:"required"`
	LocationID string `json:"location_id" validate:"required"`
	Currency   string `json:"currency" validate:"required,oneof=USD EUR GBP JPY"`
}

// AddItemRequest represents a request to add an item.
type AddItemRequest struct {
	ProductID   string  `json:"product_id" validate:"required"`
	ProductName string  `json:"product_name" validate:"required"`
	Quantity    float64 `json:"quantity" validate:"required,gt=0"`
	UnitPrice   float64 `json:"unit_price" validate:"required,gt=0"`
	TaxRate     float64 `json:"tax_rate,omitempty"`
	Note        string  `json:"note,omitempty"`
}

// ApplyDiscountRequest represents a request to apply a discount.
type ApplyDiscountRequest struct {
	Type   string  `json:"type" validate:"required,oneof=percentage fixed_code loyalty"`
	Value  float64 `json:"value" validate:"required,gte=0"`
	Code   string  `json:"code,omitempty"`
	Reason string  `json:"reason,omitempty"`
}

// VoidTransactionRequest represents a void request.
type VoidTransactionRequest struct {
	Reason string `json:"reason" validate:"required,min=5"`
}

// ResumeTransactionRequest represents a resume request.
type ResumeTransactionRequest struct {
	Token     string    `json:"token" validate:"required"`
	ExpiresAt time.Time `json:"expires_at" validate:"required"`
}

// CreateTransaction creates a new transaction.
func (h *CheckoutHandler) CreateTransaction(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "TENANT_REQUIRED",
				Message: "Tenant ID is required",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	idempotencyKey := idempotencyKeyFromHeader(c)
	_ = idempotencyKey

	var req CreateTransactionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "INVALID_REQUEST",
				Message: "Failed to parse request body",
				Details: err.Error(),
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "VALIDATION_ERROR",
				Message: "Request validation failed",
				Details: strings.Join(errs, "; "),
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	tx, err := h.txService.Create(ctx, tenantID, checkout.CreateTransactionRequest{
		EmployeeID: req.EmployeeID,
		CustomerID: req.CustomerID,
		DeviceID:   req.DeviceID,
		LocationID: req.LocationID,
		Currency:   req.Currency,
	})
	if err != nil {
		h.log.Error("failed to create transaction", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "TRANSACTION_ERROR",
				Message: "Failed to create transaction",
				Details: err.Error(),
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	h.log.Info("transaction created", zap.String("transaction_id", tx.ID))

	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    tx,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// GetTransaction retrieves a transaction by ID.
func (h *CheckoutHandler) GetTransaction(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	txID := c.Params("id")

	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "TENANT_REQUIRED", Message: "Tenant ID is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	if txID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "INVALID_ID", Message: "Transaction ID is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	tx, err := h.txService.Get(ctx, tenantID, txID)
	if err != nil {
		h.log.Error("failed to get transaction", zap.Error(err))
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "NOT_FOUND", Message: "Transaction not found", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    tx,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// ListTransactions lists transactions with filters.
func (h *CheckoutHandler) ListTransactions(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "TENANT_REQUIRED", Message: "Tenant ID is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	page, pageSize := getPagination(c)

	status := c.Query("status")
	startDateStr := c.Query("start_date")
	endDateStr := c.Query("end_date")
	employeeID := c.Query("employee_id")
	customerID := c.Query("customer_id")

	filter := checkout.TransactionFilter{
		Status:     status,
		EmployeeID: employeeID,
		CustomerID: customerID,
		Page:       page,
		PageSize:   pageSize,
	}

	if startDateStr != "" {
		if t, err := time.Parse(time.RFC3339, startDateStr); err == nil {
			filter.StartDate = t
		}
	}
	if endDateStr != "" {
		if t, err := time.Parse(time.RFC3339, endDateStr); err == nil {
			filter.EndDate = t
		}
	}

	txs, total, err := h.txService.List(ctx, tenantID, filter)
	if err != nil {
		h.log.Error("failed to list transactions", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "LIST_ERROR", Message: "Failed to list transactions", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    txs,
		Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
	})
}

// SuspendTransaction suspends an active transaction.
func (h *CheckoutHandler) SuspendTransaction(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	txID := c.Params("id")

	if tenantID == "" || txID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Tenant ID and Transaction ID are required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	token, err := h.txService.Suspend(ctx, tenantID, txID)
	if err != nil {
		h.log.Error("failed to suspend transaction", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "SUSPEND_ERROR", Message: "Failed to suspend transaction", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	h.log.Info("transaction suspended", zap.String("transaction_id", txID))

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    token,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// ResumeTransaction resumes a suspended transaction.
func (h *CheckoutHandler) ResumeTransaction(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "TENANT_REQUIRED", Message: "Tenant ID is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	var req ResumeTransactionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	tx, err := h.txService.Resume(ctx, tenantID, checkout.SuspendToken{
		Token:     req.Token,
		ExpiresAt: req.ExpiresAt,
	})
	if err != nil {
		h.log.Error("failed to resume transaction", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "RESUME_ERROR", Message: "Failed to resume transaction", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	h.log.Info("transaction resumed", zap.String("transaction_id", tx.ID))

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    tx,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// VoidTransaction voids a transaction.
func (h *CheckoutHandler) VoidTransaction(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	txID := c.Params("id")

	if tenantID == "" || txID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Tenant ID and Transaction ID are required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	var req VoidTransactionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	if err := h.txService.Void(ctx, tenantID, txID, req.Reason); err != nil {
		h.log.Error("failed to void transaction", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "VOID_ERROR", Message: "Failed to void transaction", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	h.log.Info("transaction voided", zap.String("transaction_id", txID))

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data: map[string]string{
			"id":      txID,
			"status":  "voided",
			"message": "Transaction voided successfully",
		},
		Meta: &shared.Meta{RequestID: reqID},
	})
}

// AddItem adds an item to a transaction.
func (h *CheckoutHandler) AddItem(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	txID := c.Params("id")

	if tenantID == "" || txID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Tenant ID and Transaction ID are required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	var req AddItemRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	item := checkout.TransactionItem{
		ProductID:   req.ProductID,
		ProductName: req.ProductName,
		Quantity:    req.Quantity,
		UnitPrice:   req.UnitPrice,
		TaxRate:     req.TaxRate,
		Note:        req.Note,
	}

	tx, err := h.txService.AddItem(ctx, tenantID, txID, item)
	if err != nil {
		h.log.Error("failed to add item", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "ADD_ITEM_ERROR", Message: "Failed to add item", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    tx,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// ApplyDiscount applies a discount to a transaction.
func (h *CheckoutHandler) ApplyDiscount(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	txID := c.Params("id")

	if tenantID == "" || txID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Tenant ID and Transaction ID are required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	var req ApplyDiscountRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	tx, err := h.txService.ApplyDiscount(ctx, tenantID, txID, checkout.Discount{
		Type:   req.Type,
		Value:  req.Value,
		Code:   req.Code,
		Reason: req.Reason,
	})
	if err != nil {
		h.log.Error("failed to apply discount", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "DISCOUNT_ERROR", Message: "Failed to apply discount", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    tx,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// CompleteTransaction completes a transaction.
func (h *CheckoutHandler) CompleteTransaction(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	txID := c.Params("id")

	if tenantID == "" || txID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Tenant ID and Transaction ID are required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	tx, err := h.txService.Complete(ctx, tenantID, txID)
	if err != nil {
		h.log.Error("failed to complete transaction", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{Code: "COMPLETE_ERROR", Message: "Failed to complete transaction", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	h.log.Info("transaction completed", zap.String("transaction_id", txID))

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    tx,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}
