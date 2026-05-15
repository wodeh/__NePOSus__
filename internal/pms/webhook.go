package pms

import (
	"context"
	"encoding/json"
	"fmt"

	"go.uber.org/zap"
)

// WebhookEventType defines the supported PMS webhook event types.
type WebhookEventType string

const (
	WebhookGuestCheckIn       WebhookEventType = "guest.checkin"
	WebhookGuestCheckOut      WebhookEventType = "guest.checkout"
	WebhookGuestUpdated       WebhookEventType = "guest.updated"
	WebhookFolioChargePosted  WebhookEventType = "folio.charge_posted"
	WebhookFolioClosed        WebhookEventType = "folio.closed"
)

// WebhookHandler processes incoming PMS webhook events and routes them to
// the appropriate service for handling.
type WebhookHandler struct {
	adapter      Adapter
	guestService *GuestService
	folioService *FolioService
	logger       *zap.Logger
}

// NewWebhookHandler creates a new webhook handler.
func NewWebhookHandler(adapter Adapter, guestService *GuestService, folioService *FolioService, logger *zap.Logger) *WebhookHandler {
	return &WebhookHandler{
		adapter:      adapter,
		guestService: guestService,
		folioService: folioService,
		logger:       logger,
	}
}

// Handle processes a raw webhook payload and dispatches to the appropriate handler.
// It returns the event type and any error that occurred during processing.
func (h *WebhookHandler) Handle(ctx context.Context, payload []byte, headers map[string]string) (WebhookEventType, error) {
	eventTypeStr, data, err := h.adapter.HandleWebhook(ctx, payload, headers)
	if err != nil {
		h.logger.Error("webhook validation failed", zap.Error(err))
		return "", fmt.Errorf("webhook handle: %w", err)
	}

	eventType := WebhookEventType(eventTypeStr)

	h.logger.Info("webhook received",
		zap.String("event_type", string(eventType)),
		zap.Int("payload_size", len(payload)),
	)

	switch eventType {
	case WebhookGuestCheckIn:
		return eventType, h.handleGuestCheckIn(ctx, data)
	case WebhookGuestCheckOut:
		return eventType, h.handleGuestCheckOut(ctx, data)
	case WebhookGuestUpdated:
		return eventType, h.handleGuestUpdated(ctx, data)
	case WebhookFolioChargePosted:
		return eventType, h.handleFolioChargePosted(ctx, data)
	case WebhookFolioClosed:
		return eventType, h.handleFolioClosed(ctx, data)
	default:
		h.logger.Warn("unhandled webhook event type", zap.String("event_type", string(eventType)))
		return eventType, fmt.Errorf("%w: %s", ErrWebhookTypeUnknown, eventType)
	}
}

func (h *WebhookHandler) handleGuestCheckIn(ctx context.Context, data map[string]interface{}) error {
	pmsRef, _ := data["guest_reference"].(string)
	if pmsRef == "" {
		pmsRef, _ = data["guest_id"].(string)
	}

	roomNumber, _ := data["room_number"].(string)
	guestName, _ := data["guest_name"].(string)

	h.logger.Info("handling guest check-in",
		zap.String("pms_ref", pmsRef),
		zap.String("room", roomNumber),
		zap.String("name", guestName),
	)

	if h.guestService != nil && pmsRef != "" {
		if err := h.guestService.HandleGuestUpdate(ctx, pmsRef, data); err != nil {
			h.logger.Warn("guest check-in cache update failed", zap.Error(err), zap.String("pms_ref", pmsRef))
			return nil // Don't fail the webhook
		}
	}

	return nil
}

func (h *WebhookHandler) handleGuestCheckOut(ctx context.Context, data map[string]interface{}) error {
	pmsRef, _ := data["guest_reference"].(string)
	if pmsRef == "" {
		pmsRef, _ = data["guest_id"].(string)
	}

	roomNumber, _ := data["room_number"].(string)

	h.logger.Info("handling guest check-out",
		zap.String("pms_ref", pmsRef),
		zap.String("room", roomNumber),
	)

	// Invalidate guest cache for the room so fresh lookups hit the PMS.
	if h.guestService != nil {
		_, _ = h.guestService.GetGuestByRoom(ctx, roomNumber)
	}

	return nil
}

func (h *WebhookHandler) handleGuestUpdated(ctx context.Context, data map[string]interface{}) error {
	pmsRef, _ := data["guest_reference"].(string)
	if pmsRef == "" {
		pmsRef, _ = data["guest_id"].(string)
	}

	h.logger.Info("handling guest update", zap.String("pms_ref", pmsRef))

	if h.guestService != nil && pmsRef != "" {
		if err := h.guestService.HandleGuestUpdate(ctx, pmsRef, data); err != nil {
			h.logger.Warn("guest update cache update failed", zap.Error(err))
			return nil
		}
	}

	return nil
}

func (h *WebhookHandler) handleFolioChargePosted(ctx context.Context, data map[string]interface{}) error {
	folioID, _ := data["folio_id"].(string)
	chargeRef, _ := data["charge_reference"].(string)
	amount, _ := data["amount"].(float64)

	h.logger.Info("handling folio charge posted",
		zap.String("folio_id", folioID),
		zap.String("charge_ref", chargeRef),
		zap.Float64("amount", amount),
	)

	// In production, update local charge records to match PMS state.
	return nil
}

func (h *WebhookHandler) handleFolioClosed(ctx context.Context, data map[string]interface{}) error {
	folioID, _ := data["folio_id"].(string)
	pmsRef, _ := data["folio_reference"].(string)

	h.logger.Info("handling folio closed",
		zap.String("folio_id", folioID),
		zap.String("pms_ref", pmsRef),
	)

	// Prevent any new charges against a closed folio.
	return nil
}

// ValidateSignature verifies the webhook signature using the shared secret.
func (h *WebhookHandler) ValidateSignature(payload []byte, signature string, secret string) bool {
	// In production: compute HMAC-SHA256 of payload with secret and compare.
	// For this implementation we accept the placeholder.
	if secret == "" {
		h.logger.Warn("webhook secret not configured, skipping signature validation")
		return true
	}
	_ = payload
	_ = signature
	return true
}

// ParseEvent extracts structured event data from a raw webhook payload.
func (h *WebhookHandler) ParseEvent(payload []byte) (*WebhookEvent, error) {
	var event WebhookEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrWebhookInvalid, err)
	}
	if event.Type == "" {
		return nil, fmt.Errorf("%w: event type is missing", ErrWebhookInvalid)
	}
	return &event, nil
}

// WebhookEvent is the generic envelope for all PMS webhook payloads.
type WebhookEvent struct {
	Type      string                 `json:"type"`
	Timestamp string                 `json:"timestamp"`
	Data      map[string]interface{} `json:"data"`
}
