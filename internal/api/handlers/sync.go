package handlers

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/core/sync"
	"github.com/nexus/pos/internal/shared"
)

// SyncHandler handles sync HTTP requests.
type SyncHandler struct {
	svc sync.QueueService
	log *zap.Logger
}

// NewSyncHandler creates a new SyncHandler.
func NewSyncHandler(svc sync.QueueService, log *zap.Logger) *SyncHandler {
	return &SyncHandler{svc: svc, log: log}
}

// RegisterRoutes registers sync routes.
func (h *SyncHandler) RegisterRoutes(router fiber.Router) {
	s := router.Group("/sync")
	s.Get("/queue", h.GetQueue)
	s.Get("/queue/stats", h.GetQueueStats)
	s.Post("/queue/process", h.ProcessItem)
	s.Post("/queue/retry/:id", h.RetryItem)
	s.Get("/queue/failed", h.GetFailedItems)
}

// ProcessItemRequest represents a process item request.
type ProcessItemRequest struct {
	ItemID string `json:"item_id" validate:"required"`
}

// GetQueue retrieves the sync queue.
func (h *SyncHandler) GetQueue(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	page, pageSize := getPagination(c)
	status := c.Query("status", "pending")

	items, total, err := h.svc.GetQueue(ctx, tenantID, status, page, pageSize)
	if err != nil {
		h.log.Error("failed to get queue", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "QUEUE_ERROR", Message: "Failed to get sync queue", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: items,
		Meta: &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
	})
}

// GetQueueStats retrieves queue statistics.
func (h *SyncHandler) GetQueueStats(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	stats, err := h.svc.GetQueueStats(ctx, tenantID)
	if err != nil {
		h.log.Error("failed to get queue stats", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "STATS_ERROR", Message: "Failed to get queue stats", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: stats, Meta: &shared.Meta{RequestID: reqID},
	})
}

// ProcessItem manually processes a sync item.
func (h *SyncHandler) ProcessItem(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req ProcessItemRequest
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

	if err := h.svc.ProcessItem(ctx, tenantID, req.ItemID); err != nil {
		h.log.Error("failed to process item", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "PROCESS_ERROR", Message: "Failed to process item", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: map[string]string{"item_id": req.ItemID, "status": "processed"},
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// RetryItem retries a failed sync item.
func (h *SyncHandler) RetryItem(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	itemID := c.Params("id")

	if err := h.svc.RetryItem(ctx, tenantID, itemID); err != nil {
		h.log.Error("failed to retry item", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "RETRY_ERROR", Message: "Failed to retry item", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: map[string]string{"item_id": itemID, "status": "retrying"},
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// GetFailedItems retrieves failed sync items.
func (h *SyncHandler) GetFailedItems(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	page, pageSize := getPagination(c)

	items, total, err := h.svc.GetFailedItems(ctx, tenantID, page, pageSize)
	if err != nil {
		h.log.Error("failed to get failed items", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "LIST_ERROR", Message: "Failed to get failed items", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: items,
		Meta: &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
	})
}
