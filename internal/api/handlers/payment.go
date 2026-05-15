package handlers

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/core/payment"
	"github.com/nexus/pos/internal/shared"
)

// PaymentHandler handles payment HTTP requests.
type PaymentHandler struct {
	paymentService payment.Service
	log            *zap.Logger
}

// NewPaymentHandler creates a new PaymentHandler.
func NewPaymentHandler(paymentService payment.Service, log *zap.Logger) *PaymentHandler {
	return &PaymentHandler{
		paymentService: paymentService,
		log:            log,
	}
}

// RegisterRoutes registers payment routes.
func (h *PaymentHandler) RegisterRoutes(router fiber.Router) {
	p := router.Group("/payments")
	p.Post("/process", h.Process)
	p.Post("/refund", h.Refund)
	p.Post("/split", h.SplitBill)
	p.Get("/methods", h.GetMethods)
	p.Post("/tokenize", h.Tokenize)
}

// ProcessPaymentRequest represents a payment processing request.
type ProcessPaymentRequest struct {
	TransactionID string  `json:"transaction_id" validate:"required"`
	Method        string  `json:"method" validate:"required,oneof=cash card digital gift_card loyalty split"`
	Amount        float64 `json:"amount" validate:"required,gt=0"`
	Currency      string  `json:"currency" validate:"required"`
	CardToken     string  `json:"card_token,omitempty"`
	Tip           float64 `json:"tip,omitempty"`
	Reference     string  `json:"reference,omitempty"`
}

// RefundRequest represents a refund request.
type RefundPaymentRequest struct {
	PaymentID string  `json:"payment_id" validate:"required"`
	Amount    float64 `json:"amount" validate:"required,gt=0"`
	Reason    string  `json:"reason,omitempty"`
}

// SplitBillRequest represents a split bill request.
type SplitBillRequest struct {
	TransactionID string         `json:"transaction_id" validate:"required"`
	Currency      string         `json:"currency" validate:"required"`
	Payments      []SplitPayment `json:"payments" validate:"required,min=2,dive"`
}

// SplitPayment represents a payment in a split.
type SplitPayment struct {
	Method    string  `json:"method" validate:"required"`
	Amount    float64 `json:"amount" validate:"required,gt=0"`
	CardToken string  `json:"card_token,omitempty"`
}

// TokenizeCardRequest represents a card tokenization request.
type TokenizeCardRequest struct {
	Number      string `json:"number" validate:"required"`
	ExpiryMonth int    `json:"expiry_month" validate:"required,min=1,max=12"`
	ExpiryYear  int    `json:"expiry_year" validate:"required"`
	CVC         string `json:"cvc" validate:"required,len=3"`
	HolderName  string `json:"holder_name" validate:"required"`
}

// Process processes a payment.
func (h *PaymentHandler) Process(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "TENANT_REQUIRED", Message: "Tenant ID is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	var req ProcessPaymentRequest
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

	// For card payments, ensure token is used, not raw PAN
	if req.Method == "card" && req.CardToken == "" {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "CARD_TOKEN_REQUIRED", Message: "Card token is required. Tokenize card first."},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	result, err := h.paymentService.Process(ctx, tenantID, payment.PaymentRequest{
		TransactionID: req.TransactionID,
		Method:        req.Method,
		Amount:        req.Amount,
		Currency:      req.Currency,
		CardToken:     req.CardToken,
		Tip:           req.Tip,
		Reference:     req.Reference,
	})
	if err != nil {
		h.log.Error("payment processing failed", zap.Error(err), zap.String("transaction_id", req.TransactionID))
		status := fiber.StatusInternalServerError
		if strings.Contains(err.Error(), "insufficient") {
			status = fiber.StatusUnprocessableEntity
		} else if strings.Contains(err.Error(), "declined") {
			status = fiber.StatusPaymentRequired
		}
		return c.Status(status).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "PAYMENT_ERROR", Message: "Payment processing failed", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	h.log.Info("payment processed", zap.String("payment_id", result.PaymentID), zap.Float64("amount", result.Amount))

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    result,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// Refund processes a refund.
func (h *PaymentHandler) Refund(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "TENANT_REQUIRED", Message: "Tenant ID is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	var req RefundPaymentRequest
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

	result, err := h.paymentService.Refund(ctx, tenantID, payment.RefundRequest{
		PaymentID: req.PaymentID,
		Amount:    req.Amount,
		Reason:    req.Reason,
	})
	if err != nil {
		h.log.Error("refund failed", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "REFUND_ERROR", Message: "Refund processing failed", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    result,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// SplitBill processes a split payment.
func (h *PaymentHandler) SplitBill(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "TENANT_REQUIRED", Message: "Tenant ID is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	var req SplitBillRequest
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

	var payments []payment.SplitPayment
	var total float64
	for _, p := range req.Payments {
		payments = append(payments, payment.SplitPayment{
			Method:    p.Method,
			Amount:    p.Amount,
			CardToken: p.CardToken,
		})
		total += p.Amount
	}

	if total <= 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INVALID_SPLIT", Message: "Total split amount must be greater than zero"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	result, err := h.paymentService.Split(ctx, tenantID, payment.SplitRequest{
		TransactionID: req.TransactionID,
		Currency:      req.Currency,
		Payments:      payments,
	})
	if err != nil {
		h.log.Error("split payment failed", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "SPLIT_ERROR", Message: "Split payment failed", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    result,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// GetMethods returns available payment methods.
func (h *PaymentHandler) GetMethods(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "TENANT_REQUIRED", Message: "Tenant ID is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	methods, err := h.paymentService.GetMethods(ctx, tenantID)
	if err != nil {
		h.log.Error("failed to get payment methods", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "METHODS_ERROR", Message: "Failed to get payment methods", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    methods,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// Tokenize tokenizes a card.
func (h *PaymentHandler) Tokenize(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "TENANT_REQUIRED", Message: "Tenant ID is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	var req TokenizeCardRequest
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

	token, err := h.paymentService.Tokenize(ctx, tenantID, payment.CardData{
		Number:      req.Number,
		ExpiryMonth: req.ExpiryMonth,
		ExpiryYear:  req.ExpiryYear,
		CVC:         req.CVC,
		HolderName:  req.HolderName,
	})
	if err != nil {
		h.log.Error("card tokenization failed", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "TOKENIZE_ERROR", Message: "Card tokenization failed", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    token,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}
