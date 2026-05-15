// Package pms defines the core types and contracts for Property Management System integration.
// All PMS adapters must conform to the Adapter interface, and all vertical modules
// should use these shared types when interacting with guest folios, charges, and profiles.
package pms

import (
	"time"
)

// FolioStatus represents the current lifecycle state of a guest folio.
type FolioStatus string

const (
	FolioStatusActive    FolioStatus = "ACTIVE"
	FolioStatusClosed    FolioStatus = "CLOSED"
	FolioStatusPending   FolioStatus = "PENDING"
	FolioStatusCheckedIn FolioStatus = "CHECKED_IN"
	FolioStatusCheckedOut FolioStatus = "CHECKED_OUT"
)

// ChargeStatus represents the posting status of a folio charge.
type ChargeStatus string

const (
	ChargeStatusPosted     ChargeStatus = "POSTED"
	ChargeStatusPending    ChargeStatus = "PENDING"
	ChargeStatusFailed     ChargeStatus = "FAILED"
	ChargeStatusReversed   ChargeStatus = "REVERSED"
	ChargeStatusQueued     ChargeStatus = "QUEUED"
	ChargeStatusOffline    ChargeStatus = "OFFLINE"
)

// ChargeCategory groups related revenue codes for reporting.
type ChargeCategory string

const (
	ChargeCategoryRoom       ChargeCategory = "ROOM"
	ChargeCategoryFAndB      ChargeCategory = "FOOD_BEVERAGE"
	ChargeCategorySpa        ChargeCategory = "SPA"
	ChargeCategoryMiniBar    ChargeCategory = "MINIBAR"
	ChargeCategoryLaundry    ChargeCategory = "LAUNDRY"
	ChargeCategoryOther      ChargeCategory = "OTHER"
	ChargeCategoryRetail     ChargeCategory = "RETAIL"
)

// GuestStatus represents the current state of a guest in the PMS.
type GuestStatus string

const (
	GuestStatusCheckedIn  GuestStatus = "CHECKED_IN"
	GuestStatusCheckedOut GuestStatus = "CHECKED_OUT"
	GuestStatusReserved   GuestStatus = "RESERVED"
	GuestStatusNoShow     GuestStatus = "NO_SHOW"
	GuestStatusCancelled  GuestStatus = "CANCELLED"
)

// OutletType distinguishes the business vertical for revenue routing.
type OutletType string

const (
	OutletTypeRestaurant  OutletType = "RESTAURANT"
	OutletTypeBar         OutletType = "BAR"
	OutletTypeSpa         OutletType = "SPA"
	OutletTypeRetail      OutletType = "RETAIL"
	OutletTypeRoomService OutletType = "ROOM_SERVICE"
	OutletTypeMinibar     OutletType = "MINIBAR"
	OutletTypeBanquet     OutletType = "BANQUET"
	OutletTypeConcierge   OutletType = "CONCIERGE"
)

// Folio represents a guest's master billing account in the PMS.
type Folio struct {
	ID             string       `json:"id" db:"id"`
	PMSReference   string       `json:"pms_reference" db:"pms_reference"`
	GuestID        string       `json:"guest_id" db:"guest_id"`
	GuestName      string       `json:"guest_name" db:"guest_name"`
	RoomNumber     string       `json:"room_number" db:"room_number"`
	ReservationID  string       `json:"reservation_id" db:"reservation_id"`
	Status         FolioStatus  `json:"status" db:"status"`
	Balance        float64      `json:"balance" db:"balance"`
	CreditLimit    float64      `json:"credit_limit" db:"credit_limit"`
	Currency       string       `json:"currency" db:"currency"`
	CheckIn        *time.Time   `json:"check_in,omitempty" db:"check_in"`
	CheckOut       *time.Time   `json:"check_out,omitempty" db:"check_out"`
	RevenueCodes   []string     `json:"revenue_codes,omitempty" db:"-"`
	CreatedAt      time.Time    `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at" db:"updated_at"`
}

// FolioCharge represents a single monetary transaction posted to a folio.
type FolioCharge struct {
	ID            string         `json:"id" db:"id"`
	FolioID       string         `json:"folio_id" db:"folio_id"`
	PMSReference  string         `json:"pms_reference,omitempty" db:"pms_reference"`
	IdempotencyKey string        `json:"idempotency_key" db:"idempotency_key"`
	Description   string         `json:"description" db:"description"`
	Amount        float64        `json:"amount" db:"amount"`
	Quantity      int            `json:"quantity" db:"quantity"`
	Total         float64        `json:"total" db:"total"`
	Category      ChargeCategory `json:"category" db:"category"`
	RevenueCode   string         `json:"revenue_code" db:"revenue_code"`
	OutletID      string         `json:"outlet_id" db:"outlet_id"`
	OutletName    string         `json:"outlet_name" db:"outlet_name"`
	StaffID       string         `json:"staff_id,omitempty" db:"staff_id"`
	Status        ChargeStatus   `json:"status" db:"status"`
	PostedAt      *time.Time     `json:"posted_at,omitempty" db:"posted_at"`
	QueueID       string         `json:"queue_id,omitempty" db:"queue_id"`
	ErrorMessage  string         `json:"error_message,omitempty" db:"error_message"`
	CreatedAt     time.Time      `json:"created_at" db:"created_at"`
}

// Guest represents a guest profile stored in (or synced from) the PMS.
type Guest struct {
	ID           string      `json:"id" db:"id"`
	PMSReference string      `json:"pms_reference" db:"pms_reference"`
	Salutation   string      `json:"salutation,omitempty" db:"salutation"`
	FirstName    string      `json:"first_name" db:"first_name"`
	LastName     string      `json:"last_name" db:"last_name"`
	Email        string      `json:"email" db:"email"`
	Phone        string      `json:"phone,omitempty" db:"phone"`
	Language     string      `json:"language,omitempty" db:"language"`
	VIPCode      string      `json:"vip_code,omitempty" db:"vip_code"`
	RoomNumber   string      `json:"room_number,omitempty" db:"room_number"`
	FolioID      string      `json:"folio_id,omitempty" db:"folio_id"`
	Status       GuestStatus `json:"status" db:"status"`
	LastSyncAt   *time.Time  `json:"last_sync_at,omitempty" db:"last_sync_at"`
	CreatedAt    time.Time   `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at" db:"updated_at"`
}

// FullName returns the guest's complete name.
func (g *Guest) FullName() string {
	if g.Salutation != "" {
		return g.Salutation + " " + g.FirstName + " " + g.LastName
	}
	return g.FirstName + " " + g.LastName
}

// IsActive returns true if the guest is currently checked in.
func (g *Guest) IsActive() bool {
	return g.Status == GuestStatusCheckedIn
}

// Outlet maps a POS outlet to a PMS revenue code for charge routing.
type Outlet struct {
	ID              string     `json:"id" db:"id"`
	Name            string     `json:"name" db:"name"`
	Type            OutletType `json:"type" db:"type"`
	PMSRevenueCode  string     `json:"pms_revenue_code" db:"pms_revenue_code"`
	PMSTaxCode      string     `json:"pms_tax_code" db:"pms_tax_code"`
	PMSServiceCode  string     `json:"pms_service_code,omitempty" db:"pms_service_code"`
	PropertyID      string     `json:"property_id" db:"property_id"`
	Floor           string     `json:"floor,omitempty" db:"floor"`
	IsActive        bool       `json:"is_active" db:"is_active"`
	CreatedAt       time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at" db:"updated_at"`
}

// RevenueCodeMapping links a local category to a PMS revenue code.
type RevenueCodeMapping struct {
	ID             string         `json:"id" db:"id"`
	OutletID       string         `json:"outlet_id" db:"outlet_id"`
	Category       ChargeCategory `json:"category" db:"category"`
	PMSRevenueCode string         `json:"pms_revenue_code" db:"pms_revenue_code"`
	PMSTaxCode     string         `json:"pms_tax_code" db:"pms_tax_code"`
	Description    string         `json:"description,omitempty" db:"description"`
}

// FolioFilter provides query parameters for listing folios.
type FolioFilter struct {
	Status       []FolioStatus `json:"status,omitempty"`
	RoomNumber   string        `json:"room_number,omitempty"`
	GuestName    string        `json:"guest_name,omitempty"`
	PropertyID   string        `json:"property_id,omitempty"`
	CheckInFrom  *time.Time    `json:"check_in_from,omitempty"`
	CheckInTo    *time.Time    `json:"check_in_to,omitempty"`
	Limit        int           `json:"limit,omitempty"`
	Offset       int           `json:"offset,omitempty"`
}

// GuestFilter provides query parameters for guest search.
type GuestFilter struct {
	Status     []GuestStatus `json:"status,omitempty"`
	RoomNumber string        `json:"room_number,omitempty"`
	Name       string        `json:"name,omitempty"`
	Email      string        `json:"email,omitempty"`
	FolioID    string        `json:"folio_id,omitempty"`
	Limit      int           `json:"limit,omitempty"`
	Offset     int           `json:"offset,omitempty"`
}

// ChargeRequest encapsulates parameters for posting a charge to a folio.
type ChargeRequest struct {
	FolioID        string         `json:"folio_id"`
	Description    string         `json:"description"`
	Amount         float64        `json:"amount"`
	Quantity       int            `json:"quantity"`
	Category       ChargeCategory `json:"category"`
	RevenueCode    string         `json:"revenue_code"`
	OutletID       string         `json:"outlet_id"`
	StaffID        string         `json:"staff_id,omitempty"`
	IdempotencyKey string         `json:"idempotency_key"`
}

// Validate ensures the charge request contains required fields.
func (cr *ChargeRequest) Validate() error {
	if cr.FolioID == "" {
		return ErrMissingFolioID
	}
	if cr.Description == "" {
		return ErrMissingDescription
	}
	if cr.Amount <= 0 {
		return ErrInvalidAmount
	}
	if cr.Quantity <= 0 {
		cr.Quantity = 1
	}
	if cr.IdempotencyKey == "" {
		return ErrMissingIdempotencyKey
	}
	return nil
}

// SyncProgress tracks the current state of a guest or folio synchronization run.
type SyncProgress struct {
	ID           string    `json:"id"`
	StartedAt    time.Time `json:"started_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	TotalRecords int       `json:"total_records"`
	Processed    int       `json:"processed"`
	Inserted     int       `json:"inserted"`
	Updated      int       `json:"updated"`
	Failed       int       `json:"failed"`
	Errors       []string  `json:"errors,omitempty"`
	Status       string    `json:"status"`
}

// PercentComplete returns the percentage of records processed.
func (sp *SyncProgress) PercentComplete() int {
	if sp.TotalRecords == 0 {
		return 0
	}
	return int(float64(sp.Processed) / float64(sp.TotalRecords) * 100)
}
