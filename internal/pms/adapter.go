package pms

import (
	"context"
)

// Adapter defines the contract that every PMS integration must satisfy.
// Implementations handle authentication, data retrieval, charge posting,
// guest synchronization, and webhook processing.
type Adapter interface {
	// Authenticate exchanges credentials for an access token and stores it
	// internally for subsequent requests. It is called automatically by the
	// client before the first API call if no valid token exists.
	Authenticate(ctx context.Context) error

	// GetFolios returns a paginated list of folios matching the filter.
	// The implementation must translate the local filter to PMS-specific query
	// parameters and return normalized Folio structs.
	GetFolios(ctx context.Context, filter FolioFilter) ([]Folio, int, error)

	// GetFolio fetches a single folio by its local or PMS reference ID.
	GetFolio(ctx context.Context, folioID string) (*Folio, error)

	// GetGuestByRoom retrieves the active guest checked into the given room number.
	GetGuestByRoom(ctx context.Context, roomNumber string) (*Guest, error)

	// SearchGuests performs a fuzzy search across guest names, emails, and room numbers.
	SearchGuests(ctx context.Context, filter GuestFilter) ([]Guest, int, error)

	// PostChargeToFolio sends a charge to the PMS folio. The implementation must
	// use the IdempotencyKey in ChargeRequest to guarantee exactly-once posting.
	PostChargeToFolio(ctx context.Context, req ChargeRequest) (*FolioCharge, error)

	// SyncGuests triggers a full or incremental guest sync from the PMS.
	// The progress channel receives real-time updates; close the channel when done.
	SyncGuests(ctx context.Context, incremental bool, progress chan<- SyncProgress) error

	// HandleWebhook validates and processes an incoming PMS webhook payload.
	// It returns the event type and any parsed entity IDs.
	HandleWebhook(ctx context.Context, payload []byte, headers map[string]string) (string, map[string]interface{}, error)
}

// NamedAdapter extends Adapter with human-readable identification.
type NamedAdapter interface {
	Adapter
	Name() string
	Version() string
}
