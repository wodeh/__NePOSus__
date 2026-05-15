package hospitality

import (
	"context"

	"github.com/nexus/pos/internal/pms"
)

// Service defines the contract for all hospitality vertical operations.
// Implementations must handle room service ordering, spa booking with therapist
// scheduling, and folio charge posting.
type Service interface {
	// === Room Service ===

	// CreateRoomServiceOrder creates a new room service order, validates the
	// guest's active folio, calculates totals, and optionally posts to the folio.
	CreateRoomServiceOrder(ctx context.Context, order *RoomServiceOrder, postToFolio bool) (*RoomServiceOrder, error)

	// GetRoomServiceOrders retrieves room service orders matching the filter.
	GetRoomServiceOrders(ctx context.Context, filter RoomServiceOrderFilter) ([]RoomServiceOrder, int, error)

	// GetRoomServiceOrder fetches a single order by ID.
	GetRoomServiceOrder(ctx context.Context, orderID string) (*RoomServiceOrder, error)

	// UpdateOrderStatus transitions an order to a new status following the
	// allowed state machine (e.g., NEW -> CONFIRMED -> PREPARING -> READY -> DELIVERED).
	UpdateOrderStatus(ctx context.Context, orderID string, newStatus RoomServiceStatus) (*RoomServiceOrder, error)

	// CancelRoomServiceOrder cancels an order that has not yet been delivered.
	CancelRoomServiceOrder(ctx context.Context, orderID string, reason string) (*RoomServiceOrder, error)

	// === Spa ===

	// CreateSpaBooking creates a new spa booking, validates therapist availability,
	// reserves the time slot, and optionally posts the charge to the folio.
	CreateSpaBooking(ctx context.Context, booking *SpaBooking, postToFolio bool) (*SpaBooking, error)

	// GetSpaBookings retrieves spa bookings matching the filter.
	GetSpaBookings(ctx context.Context, filter SpaBookingFilter) ([]SpaBooking, int, error)

	// GetSpaBooking fetches a single spa booking by ID.
	GetSpaBooking(ctx context.Context, bookingID string) (*SpaBooking, error)

	// UpdateSpaBookingStatus transitions a spa booking through its state machine.
	UpdateSpaBookingStatus(ctx context.Context, bookingID string, newStatus SpaBookingStatus) (*SpaBooking, error)

	// GetTherapistSchedule returns available time slots for a therapist on a given date.
	GetTherapistSchedule(ctx context.Context, therapistID string, date string) ([]WorkSlot, error)

	// GetAvailableTherapists returns therapists available for a service type and time range.
	GetAvailableTherapists(ctx context.Context, serviceType SpaServiceType, startTime, endTime string) ([]Therapist, error)

	// === Folio Integration ===

	// PostToFolio charges a hospitality service (room service or spa) to the guest folio.
	PostToFolio(ctx context.Context, folioID string, description string, amount float64, category pms.ChargeCategory, outletID string) (*pms.FolioCharge, error)

	// ReverseFolioCharge reverses a previously posted folio charge.
	ReverseFolioCharge(ctx context.Context, chargeID string) error
}
