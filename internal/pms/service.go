package pms

import (
	"context"
	"time"
)

// AuthToken represents a PMS authentication token.
type AuthToken struct {
	Token     string    `json:"token"`
	Type      string    `json:"type"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Folio represents a guest folio in the PMS.
type Folio struct {
	ID          string    `json:"id"`
	GuestName   string    `json:"guest_name"`
	RoomNumber  string    `json:"room_number"`
	Status      string    `json:"status"`
	Balance     float64   `json:"balance"`
	Charges     []Charge  `json:"charges,omitempty"`
	CheckIn     time.Time `json:"check_in"`
	CheckOut    time.Time `json:"check_out"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Charge represents a folio charge.
type Charge struct {
	ID          string    `json:"id"`
	Description string    `json:"description"`
	Amount      float64   `json:"amount"`
	Category    string    `json:"category"`
	CreatedAt   time.Time `json:"created_at"`
}

// FolioCharge represents a charge to post to a folio.
type FolioCharge struct {
	Description string  `json:"description" validate:"required"`
	Amount      float64 `json:"amount" validate:"required,gt=0"`
	Category    string  `json:"category" validate:"required"`
	Reference   string  `json:"reference,omitempty"`
}

// FolioFilter contains filters for listing folios.
type FolioFilter struct {
	RoomNumber  string `json:"room_number,omitempty"`
	Status      string `json:"status,omitempty"`
	GuestName   string `json:"guest_name,omitempty"`
	Page        int    `json:"page" validate:"min=1"`
	PageSize    int    `json:"page_size" validate:"min=1,max=100"`
}

// Guest represents a PMS guest.
type Guest struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	Phone      string    `json:"phone"`
	RoomNumber string    `json:"room_number"`
	CheckIn    time.Time `json:"check_in"`
	CheckOut   time.Time `json:"check_out"`
	VIPStatus  string    `json:"vip_status,omitempty"`
}

// Adapter handles PMS integration operations.
type Adapter interface {
	Authenticate(ctx context.Context) (*AuthToken, error)
	GetFolios(ctx context.Context, tenantID string, filter FolioFilter) ([]Folio, int64, error)
	GetFolioByID(ctx context.Context, tenantID, folioID string) (*Folio, error)
	GetGuestByRoom(ctx context.Context, tenantID, roomNumber string) (*Guest, error)
	SearchGuests(ctx context.Context, tenantID, query string) ([]Guest, error)
	PostChargeToFolio(ctx context.Context, tenantID, folioID string, charge FolioCharge) (*Charge, error)
	SyncGuests(ctx context.Context, tenantID string, since time.Time) ([]Guest, error)
	HandleWebhook(ctx context.Context, tenantID string, payload []byte) error
}

// FolioService handles POS-facing folio operations.
type FolioService interface {
	GetFolios(ctx context.Context, tenantID string, filter FolioFilter) ([]Folio, int64, error)
	PostCharge(ctx context.Context, tenantID, folioID string, charge FolioCharge) (*Charge, error)
	SearchGuests(ctx context.Context, tenantID, query string) ([]Guest, error)
	Sync(ctx context.Context, tenantID string) error
}
