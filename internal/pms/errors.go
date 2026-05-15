package pms

import "errors"

// Sentinel errors for PMS operations.
var (
	ErrMissingFolioID        = errors.New("folio_id is required")
	ErrMissingDescription    = errors.New("charge description is required")
	ErrInvalidAmount         = errors.New("charge amount must be positive")
	ErrMissingIdempotencyKey = errors.New("idempotency key is required")
	ErrFolioNotFound         = errors.New("folio not found")
	ErrGuestNotFound         = errors.New("guest not found")
	ErrChargeNotFound        = errors.New("charge not found")
	ErrOutletNotFound        = errors.New("outlet not found")
	ErrPMSUnavailable        = errors.New("PMS is unavailable")
	ErrCircuitOpen           = errors.New("circuit breaker is open")
	ErrAuthFailed            = errors.New("PMS authentication failed")
	ErrDuplicateCharge       = errors.New("duplicate charge detected")
	ErrInvalidOutletConfig   = errors.New("invalid outlet configuration")
	ErrSyncInProgress        = errors.New("sync already in progress")
	ErrWebhookInvalid        = errors.New("invalid webhook payload")
	ErrWebhookTypeUnknown    = errors.New("unknown webhook event type")
)
