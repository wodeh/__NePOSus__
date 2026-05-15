package hospitality

import (
	"time"

	"github.com/nexus/pos/internal/pms"
)

// RoomServiceStatus represents the lifecycle of a room service order.
type RoomServiceStatus string

const (
	RoomServiceStatusNew        RoomServiceStatus = "NEW"
	RoomServiceStatusConfirmed  RoomServiceStatus = "CONFIRMED"
	RoomServiceStatusPreparing  RoomServiceStatus = "PREPARING"
	RoomServiceStatusReady      RoomServiceStatus = "READY"
	RoomServiceStatusDelivering RoomServiceStatus = "DELIVERING"
	RoomServiceStatusDelivered  RoomServiceStatus = "DELIVERED"
	RoomServiceStatusCancelled  RoomServiceStatus = "CANCELLED"
)

// RoomServiceType distinguishes order categories.
type RoomServiceType string

const (
	RoomServiceTypeBreakfast  RoomServiceType = "BREAKFAST"
	RoomServiceTypeLunch      RoomServiceType = "LUNCH"
	RoomServiceTypeDinner     RoomServiceType = "DINNER"
	RoomServiceTypeAllDay     RoomServiceType = "ALL_DAY"
	RoomServiceTypeBeverage   RoomServiceType = "BEVERAGE"
	RoomServiceTypeSpecial    RoomServiceType = "SPECIAL"
)

// RoomServiceOrderItem represents a single line item in a room service order.
type RoomServiceOrderItem struct {
	ID          string  `json:"id" db:"id"`
	OrderID     string  `json:"order_id" db:"order_id"`
	MenuItemID  string  `json:"menu_item_id" db:"menu_item_id"`
	Name        string  `json:"name" db:"name"`
	Description string  `json:"description,omitempty" db:"description"`
	Quantity    int     `json:"quantity" db:"quantity"`
	UnitPrice   float64 `json:"unit_price" db:"unit_price"`
	TotalPrice  float64 `json:"total_price" db:"total_price"`
	SpecialRequests string `json:"special_requests,omitempty" db:"special_requests"`
	DietaryNotes    string `json:"dietary_notes,omitempty" db:"dietary_notes"`
}

// CalculateTotal recalculates the total price for this line item.
func (i *RoomServiceOrderItem) CalculateTotal() {
	i.TotalPrice = i.UnitPrice * float64(i.Quantity)
}

// RoomServiceOrder represents an in-room dining order posted to a guest folio.
type RoomServiceOrder struct {
	ID              string              `json:"id" db:"id"`
	FolioID         string              `json:"folio_id" db:"folio_id"`
	GuestID         string              `json:"guest_id" db:"guest_id"`
	GuestName       string              `json:"guest_name" db:"guest_name"`
	RoomNumber      string              `json:"room_number" db:"room_number"`
	ReservationID   string              `json:"reservation_id,omitempty" db:"reservation_id"`
	OrderType       RoomServiceType     `json:"order_type" db:"order_type"`
	Status          RoomServiceStatus   `json:"status" db:"status"`
	Items           []RoomServiceOrderItem `json:"items" db:"-"`
	Subtotal        float64             `json:"subtotal" db:"subtotal"`
	ServiceCharge   float64             `json:"service_charge" db:"service_charge"`
	Tax             float64             `json:"tax" db:"tax"`
	Total           float64             `json:"total" db:"total"`
	Currency        string              `json:"currency" db:"currency"`
	SpecialRequests string              `json:"special_requests,omitempty" db:"special_requests"`
	PreferredTime   *time.Time          `json:"preferred_time,omitempty" db:"preferred_time"`
	DeliveryTime    *time.Time          `json:"delivery_time,omitempty" db:"delivery_time"`
	AttendantID     string              `json:"attendant_id,omitempty" db:"attendant_id"`
	AttendantName   string              `json:"attendant_name,omitempty" db:"attendant_name"`
	PMSChargeID     string              `json:"pms_charge_id,omitempty" db:"pms_charge_id"`
	ChargeStatus    pms.ChargeStatus    `json:"charge_status,omitempty" db:"charge_status"`
	PropertyID      string              `json:"property_id" db:"property_id"`
	OutletID        string              `json:"outlet_id" db:"outlet_id"`
	CreatedAt       time.Time           `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at" db:"updated_at"`
}

// CalculateTotals recalculates subtotal, service charge, tax, and grand total.
func (o *RoomServiceOrder) CalculateTotals(serviceRate, taxRate float64) {
	o.Subtotal = 0
	for i := range o.Items {
		o.Items[i].CalculateTotal()
		o.Subtotal += o.Items[i].TotalPrice
	}
	o.ServiceCharge = o.Subtotal * serviceRate
	o.Tax = (o.Subtotal + o.ServiceCharge) * taxRate
	o.Total = o.Subtotal + o.ServiceCharge + o.Tax
}

// SpaBookingStatus represents the lifecycle of a spa appointment.
type SpaBookingStatus string

const (
	SpaBookingStatusRequested   SpaBookingStatus = "REQUESTED"
	SpaBookingStatusConfirmed   SpaBookingStatus = "CONFIRMED"
	SpaBookingStatusCheckedIn   SpaBookingStatus = "CHECKED_IN"
	SpaBookingStatusInProgress  SpaBookingStatus = "IN_PROGRESS"
	SpaBookingStatusCompleted   SpaBookingStatus = "COMPLETED"
	SpaBookingStatusCancelled   SpaBookingStatus = "CANCELLED"
	SpaBookingStatusNoShow      SpaBookingStatus = "NO_SHOW"
)

// SpaServiceType categorizes spa treatments.
type SpaServiceType string

const (
	SpaServiceTypeMassage    SpaServiceType = "MASSAGE"
	SpaServiceTypeFacial     SpaServiceType = "FACIAL"
	SpaServiceTypeBodyWrap   SpaServiceType = "BODY_WRAP"
	SpaServiceTypeManicure   SpaServiceType = "MANICURE"
	SpaServiceTypePedicure   SpaServiceType = "PEDICURE"
	SpaServiceTypeCouples    SpaServiceType = "COUPLES"
	SpaServiceTypeHydro      SpaServiceType = "HYDROTHERAPY"
	SpaServiceTypeWellness   SpaServiceType = "WELLNESS"
)

// SpaBooking represents a spa treatment reservation linked to a guest folio.
type SpaBooking struct {
	ID            string           `json:"id" db:"id"`
	FolioID       string           `json:"folio_id" db:"folio_id"`
	GuestID       string           `json:"guest_id" db:"guest_id"`
	GuestName     string           `json:"guest_name" db:"guest_name"`
	RoomNumber    string           `json:"room_number,omitempty" db:"room_number"`
	ServiceType   SpaServiceType   `json:"service_type" db:"service_type"`
	ServiceName   string           `json:"service_name" db:"service_name"`
	Status        SpaBookingStatus `json:"status" db:"status"`
	TherapistID   string           `json:"therapist_id" db:"therapist_id"`
	TherapistName string           `json:"therapist_name" db:"therapist_name"`
	Duration      int              `json:"duration_minutes" db:"duration_minutes"`
	Price         float64          `json:"price" db:"price"`
	Currency      string           `json:"currency" db:"currency"`
	ScheduledAt   time.Time        `json:"scheduled_at" db:"scheduled_at"`
	CompletedAt   *time.Time       `json:"completed_at,omitempty" db:"completed_at"`
	SpecialNotes  string           `json:"special_notes,omitempty" db:"special_notes"`
	Allergies     string           `json:"allergies,omitempty" db:"allergies"`
	PMSChargeID   string           `json:"pms_charge_id,omitempty" db:"pms_charge_id"`
	ChargeStatus  pms.ChargeStatus `json:"charge_status,omitempty" db:"charge_status"`
	PropertyID    string           `json:"property_id" db:"property_id"`
	OutletID      string           `json:"outlet_id" db:"outlet_id"`
	CreatedAt     time.Time        `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at" db:"updated_at"`
}

// Therapist represents a spa therapist with their schedule and skills.
type Therapist struct {
	ID          string    `json:"id" db:"id"`
	Name        string    `json:"name" db:"name"`
	Email       string    `json:"email,omitempty" db:"email"`
	Phone       string    `json:"phone,omitempty" db:"phone"`
	Specialties []string  `json:"specialties" db:"specialties"`
	Bio         string    `json:"bio,omitempty" db:"bio"`
	IsActive    bool      `json:"is_active" db:"is_active"`
	Rating      float64   `json:"rating" db:"rating"`
	PropertyID  string    `json:"property_id" db:"property_id"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at"`
}

// WorkSlot represents a single available or booked time slot for a therapist.
type WorkSlot struct {
	ID          string    `json:"id" db:"id"`
	TherapistID string    `json:"therapist_id" db:"therapist_id"`
	BookingID   *string   `json:"booking_id,omitempty" db:"booking_id"`
	StartTime   time.Time `json:"start_time" db:"start_time"`
	EndTime     time.Time `json:"end_time" db:"end_time"`
	IsAvailable bool      `json:"is_available" db:"is_available"`
	PropertyID  string    `json:"property_id" db:"property_id"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
}

// Duration returns the slot duration in minutes.
func (s *WorkSlot) Duration() int {
	return int(s.EndTime.Sub(s.StartTime).Minutes())
}

// RoomServiceOrderFilter provides query parameters for listing room service orders.
type RoomServiceOrderFilter struct {
	Status     []RoomServiceStatus `json:"status,omitempty"`
	RoomNumber string              `json:"room_number,omitempty"`
	FolioID    string              `json:"folio_id,omitempty"`
	OrderType  RoomServiceType     `json:"order_type,omitempty"`
	From       *time.Time          `json:"from,omitempty"`
	To         *time.Time          `json:"to,omitempty"`
	Limit      int                 `json:"limit,omitempty"`
	Offset     int                 `json:"offset,omitempty"`
}

// SpaBookingFilter provides query parameters for listing spa bookings.
type SpaBookingFilter struct {
	Status      []SpaBookingStatus `json:"status,omitempty"`
	GuestID     string             `json:"guest_id,omitempty"`
	FolioID     string             `json:"folio_id,omitempty"`
	TherapistID string             `json:"therapist_id,omitempty"`
	From        *time.Time         `json:"from,omitempty"`
	To          *time.Time         `json:"to,omitempty"`
	Limit       int                `json:"limit,omitempty"`
	Offset      int                `json:"offset,omitempty"`
}
