package handlers

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/pms"
	"github.com/nexus/pos/internal/shared"
)

// PMSHandler handles PMS HTTP requests.
type PMSHandler struct {
	adapter     pms.Adapter
	folioSvc    pms.FolioService
	log         *zap.Logger
}

// NewPMSHandler creates a new PMSHandler.
func NewPMSHandler(adapter pms.Adapter, folioSvc pms.FolioService, log *zap.Logger) *PMSHandler {
	return &PMSHandler{adapter: adapter, folioSvc: folioSvc, log: log}
}

// RegisterRoutes registers PMS routes.
func (h *PMSHandler) RegisterRoutes(router fiber.Router) {
	p := router.Group("/pms")
	p.Get("/folios", h.GetFolios)
	p.Get("/folios/:id", h.GetFolioByID)
	p.Post("/folios/:id/charge", h.PostCharge)
	p.Get("/guests", h.SearchGuests)
	p.Get("/guests/:room", h.GetGuestByRoom)
	p.Post("/sync", h.SyncGuests)
	p.Post("/webhook", h.HandleWebhook)
}

// PostChargeRequest represents a charge posting request.
type PostChargeRequest struct {
	Description string  `json:"description" validate:"required,min=1,max=200"`
	Amount      float64 `json:"amount" validate:"required,gt=0"`
	Category    string  `json:"category" validate:"required"`
	Reference   string  `json:"reference,omitempty"`
}

// GetFolios retrieves folios with filters.
func (h *PMSHandler) GetFolios(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	page, pageSize := getPagination(c)
	filter := pms.FolioFilter{
		RoomNumber: c.Query("room_number"),
		Status:     c.Query("status"),
		GuestName:  c.Query("guest_name"),
		Page:       page,
		PageSize:   pageSize,
	}

	folios, total, err := h.folioSvc.GetFolios(ctx, tenantID, filter)
	if err != nil {
		h.log.Error("failed to get folios", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "PMS_ERROR", Message: "Failed to get folios", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: folios,
		Meta: &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
	})
}

// GetFolioByID retrieves a folio by ID.
func (h *PMSHandler) GetFolioByID(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	folio, err := h.adapter.GetFolioByID(ctx, tenantID, id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "NOT_FOUND", Message: "Folio not found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: folio, Meta: &shared.Meta{RequestID: reqID}})
}

// PostCharge posts a charge to a folio.
func (h *PMSHandler) PostCharge(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	folioID := c.Params("id")

	var req PostChargeRequest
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

	charge, err := h.folioSvc.PostCharge(ctx, tenantID, folioID, pms.FolioCharge{
		Description: req.Description, Amount: req.Amount, Category: req.Category, Reference: req.Reference,
	})
	if err != nil {
		h.log.Error("failed to post charge", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "CHARGE_ERROR", Message: "Failed to post charge", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{Success: true, Data: charge, Meta: &shared.Meta{RequestID: reqID}})
}

// SearchGuests searches for guests.
func (h *PMSHandler) SearchGuests(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	query := c.Query("q")

	if query == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "MISSING_QUERY", Message: "Query parameter q is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	guests, err := h.folioSvc.SearchGuests(ctx, tenantID, query)
	if err != nil {
		h.log.Error("failed to search guests", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "SEARCH_ERROR", Message: "Failed to search guests", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: guests, Meta: &shared.Meta{RequestID: reqID}})
}

// GetGuestByRoom retrieves a guest by room number.
func (h *PMSHandler) GetGuestByRoom(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	roomNumber := c.Params("room")

	guest, err := h.adapter.GetGuestByRoom(ctx, tenantID, roomNumber)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "NOT_FOUND", Message: "Guest not found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: guest, Meta: &shared.Meta{RequestID: reqID}})
}

// SyncGuests triggers guest synchronization.
func (h *PMSHandler) SyncGuests(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	if err := h.folioSvc.Sync(ctx, tenantID); err != nil {
		h.log.Error("failed to sync guests", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "SYNC_ERROR", Message: "Failed to sync guests", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: map[string]string{"status": "syncing", "message": "Guest sync triggered"},
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// HandleWebhook handles PMS webhooks.
func (h *PMSHandler) HandleWebhook(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	payload := c.Body()
	if err := h.adapter.HandleWebhook(ctx, tenantID, payload); err != nil {
		h.log.Error("failed to handle webhook", zap.Error(err))
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "WEBHOOK_ERROR", Message: "Failed to process webhook", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: map[string]string{"status": "processed"},
		Meta:    &shared.Meta{RequestID: reqID},
	})
}
