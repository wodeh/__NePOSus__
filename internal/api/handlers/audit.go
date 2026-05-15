package handlers

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/core/audit"
	"github.com/nexus/pos/internal/shared"
)

// AuditHandler handles audit HTTP requests.
type AuditHandler struct {
	svc audit.Service
	log *zap.Logger
}

// NewAuditHandler creates a new AuditHandler.
func NewAuditHandler(svc audit.Service, log *zap.Logger) *AuditHandler {
	return &AuditHandler{svc: svc, log: log}
}

// RegisterRoutes registers audit routes.
func (h *AuditHandler) RegisterRoutes(router fiber.Router) {
	audit := router.Group("/audit")
	audit.Get("/logs", h.GetAuditTrail)
	audit.Get("/ledger", h.GetLedgerEntries)
	audit.Post("/ledger/verify", h.VerifyLedger)
}

// GetAuditTrail retrieves audit logs.
func (h *AuditHandler) GetAuditTrail(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	page, pageSize := getPagination(c)
	action := c.Query("action")
	entityType := c.Query("entity_type")
	entityID := c.Query("entity_id")
	userID := c.Query("user_id")
	startDateStr := c.Query("start_date")
	endDateStr := c.Query("end_date")

	filter := audit.AuditFilter{
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		UserID:     userID,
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

	logs, total, err := h.svc.GetAuditTrail(ctx, tenantID, filter)
	if err != nil {
		h.log.Error("failed to get audit trail", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "AUDIT_ERROR", Message: "Failed to get audit trail", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: logs,
		Meta: &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
	})
}

// GetLedgerEntries retrieves ledger entries.
func (h *AuditHandler) GetLedgerEntries(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	page, pageSize := getPagination(c)
	category := c.Query("category")
	startDateStr := c.Query("start_date")
	endDateStr := c.Query("end_date")

	filter := audit.LedgerFilter{Category: category, Page: page, PageSize: pageSize}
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

	entries, total, err := h.svc.GetLedgerEntries(ctx, tenantID, filter)
	if err != nil {
		h.log.Error("failed to get ledger entries", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "LEDGER_ERROR", Message: "Failed to get ledger entries", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: entries,
		Meta: &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
	})
}

// VerifyLedgerRequest represents a ledger verification request.
type VerifyLedgerRequest struct {
	StartDate string `json:"start_date" validate:"required"`
	EndDate   string `json:"end_date" validate:"required"`
}

// VerifyLedger verifies ledger integrity.
func (h *AuditHandler) VerifyLedger(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req VerifyLedgerRequest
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

	startDate, err := time.Parse(time.RFC3339, req.StartDate)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_DATE", Message: "Invalid start_date format", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	endDate, err := time.Parse(time.RFC3339, req.EndDate)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_DATE", Message: "Invalid end_date format", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	valid, entries, err := h.svc.VerifyLedger(ctx, tenantID, startDate, endDate)
	if err != nil {
		h.log.Error("failed to verify ledger", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VERIFY_ERROR", Message: "Failed to verify ledger", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data: map[string]interface{}{
			"valid":   valid,
			"entries": entries,
			"count":   len(entries),
		},
		Meta: &shared.Meta{RequestID: reqID},
	})
}
