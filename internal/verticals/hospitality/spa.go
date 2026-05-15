package hospitality

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/pms"
)

// SpaRepository abstracts persistence for spa bookings and therapists.
type SpaRepository interface {
	CreateBooking(ctx context.Context, booking *SpaBooking) error
	GetBookingByID(ctx context.Context, id string) (*SpaBooking, error)
	ListBookings(ctx context.Context, filter SpaBookingFilter) ([]SpaBooking, int, error)
	UpdateBookingStatus(ctx context.Context, id string, status SpaBookingStatus) error
	UpdateBooking(ctx context.Context, booking *SpaBooking) error

	GetTherapistByID(ctx context.Context, id string) (*Therapist, error)
	ListTherapists(ctx context.Context, propertyID string) ([]Therapist, error)
	GetTherapistSlots(ctx context.Context, therapistID string, from, to time.Time) ([]WorkSlot, error)
	CreateWorkSlot(ctx context.Context, slot *WorkSlot) error
	ReserveSlot(ctx context.Context, slotID, bookingID string) error
	ReleaseSlot(ctx context.Context, slotID string) error
}

// spaService implements spa booking with therapist scheduling.
type spaService struct {
	repo     SpaRepository
	folioSvc *pms.FolioService
	logger   *zap.Logger
}

// newSpaService creates a new spa service handler.
func newSpaService(repo SpaRepository, folioSvc *pms.FolioService, logger *zap.Logger) *spaService {
	return &spaService{
		repo:     repo,
		folioSvc: folioSvc,
		logger:   logger,
	}
}

var validSpaTransitions = map[SpaBookingStatus][]SpaBookingStatus{
	SpaBookingStatusRequested:  {SpaBookingStatusConfirmed, SpaBookingStatusCancelled},
	SpaBookingStatusConfirmed:  {SpaBookingStatusCheckedIn, SpaBookingStatusCancelled, SpaBookingStatusNoShow},
	SpaBookingStatusCheckedIn:  {SpaBookingStatusInProgress, SpaBookingStatusCancelled},
	SpaBookingStatusInProgress: {SpaBookingStatusCompleted, SpaBookingStatusCancelled},
	SpaBookingStatusCompleted:  {},
	SpaBookingStatusCancelled:  {},
	SpaBookingStatusNoShow:     {},
}

// CreateSpaBooking creates a new booking, validates therapist availability,
// reserves the slot, and optionally posts to folio.
func (s *spaService) CreateSpaBooking(ctx context.Context, booking *SpaBooking, postToFolio bool) (*SpaBooking, error) {
	if booking.FolioID == "" {
		return nil, fmt.Errorf("folio_id is required for spa booking")
	}
	if booking.TherapistID == "" {
		return nil, fmt.Errorf("therapist_id is required")
	}
	if booking.ScheduledAt.IsZero() {
		return nil, fmt.Errorf("scheduled_at is required")
	}
	if booking.Duration <= 0 {
		return nil, fmt.Errorf("duration must be positive")
	}

	// Validate therapist exists and is active.
	therapist, err := s.repo.GetTherapistByID(ctx, booking.TherapistID)
	if err != nil {
		return nil, fmt.Errorf("get therapist: %w", err)
	}
	if therapist == nil {
		return nil, fmt.Errorf("therapist %s not found", booking.TherapistID)
	}
	if !therapist.IsActive {
		return nil, fmt.Errorf("therapist %s is not active", booking.TherapistID)
	}
	booking.TherapistName = therapist.Name

	// Check therapist availability.
	endTime := booking.ScheduledAt.Add(time.Duration(booking.Duration) * time.Minute)
	slots, err := s.repo.GetTherapistSlots(ctx, booking.TherapistID, booking.ScheduledAt, endTime)
	if err != nil {
		return nil, fmt.Errorf("get therapist slots: %w", err)
	}

	// Find a contiguous available slot that covers the booking duration.
	var selectedSlot *WorkSlot
	for i := range slots {
		if slots[i].IsAvailable && slots[i].StartTime.Before(booking.ScheduledAt.Add(1*time.Minute)) &&
			slots[i].EndTime.After(endTime.Add(-1*time.Minute)) {
			selectedSlot = &slots[i]
			break
		}
	}

	if selectedSlot == nil {
		return nil, fmt.Errorf("therapist %s is not available from %s to %s",
			booking.TherapistID, booking.ScheduledAt.Format(time.RFC3339), endTime.Format(time.RFC3339))
	}

	booking.ID = uuid.New().String()
	booking.Status = SpaBookingStatusConfirmed
	now := time.Now()
	booking.CreatedAt = now
	booking.UpdatedAt = now

	if booking.Currency == "" {
		booking.Currency = "USD"
	}

	if err := s.repo.CreateBooking(ctx, booking); err != nil {
		return nil, fmt.Errorf("create spa booking: %w", err)
	}

	// Reserve the time slot.
	if err := s.repo.ReserveSlot(ctx, selectedSlot.ID, booking.ID); err != nil {
		// Rollback: cancel the booking.
		_ = s.repo.UpdateBookingStatus(ctx, booking.ID, SpaBookingStatusCancelled)
		return nil, fmt.Errorf("reserve slot %s: %w", selectedSlot.ID, err)
	}

	s.logger.Info("spa booking created",
		zap.String("booking_id", booking.ID),
		zap.String("guest_id", booking.GuestID),
		zap.String("therapist", booking.TherapistName),
		zap.Time("scheduled", booking.ScheduledAt),
		zap.Float64("price", booking.Price),
	)

	// Post to folio if requested.
	if postToFolio {
		charge, err := s.folioSvc.PostCharge(ctx, pms.ChargeRequest{
			FolioID:        booking.FolioID,
			Description:    fmt.Sprintf("Spa %s - %s (%d min)", booking.ServiceType, booking.ServiceName, booking.Duration),
			Amount:         booking.Price,
			Quantity:       1,
			Category:       pms.ChargeCategorySpa,
			RevenueCode:    "SPA",
			OutletID:       booking.OutletID,
			IdempotencyKey: fmt.Sprintf("spa-%s", booking.ID),
		})
		if err != nil {
			s.logger.Warn("folio post failed for spa booking",
				zap.Error(err),
				zap.String("booking_id", booking.ID),
			)
			booking.ChargeStatus = pms.ChargeStatusQueued
		} else {
			booking.PMSChargeID = charge.PMSReference
			booking.ChargeStatus = charge.Status
		}

		if updateErr := s.repo.UpdateBooking(ctx, booking); updateErr != nil {
			s.logger.Error("failed to update booking with charge info", zap.Error(updateErr))
		}
	}

	return booking, nil
}

// GetSpaBookings retrieves bookings matching the filter.
func (s *spaService) GetSpaBookings(ctx context.Context, filter SpaBookingFilter) ([]SpaBooking, int, error) {
	bookings, count, err := s.repo.ListBookings(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("list spa bookings: %w", err)
	}
	return bookings, count, nil
}

// GetSpaBooking fetches a single booking by ID.
func (s *spaService) GetSpaBooking(ctx context.Context, bookingID string) (*SpaBooking, error) {
	booking, err := s.repo.GetBookingByID(ctx, bookingID)
	if err != nil {
		return nil, fmt.Errorf("get spa booking %s: %w", bookingID, err)
	}
	if booking == nil {
		return nil, fmt.Errorf("spa booking %s not found", bookingID)
	}
	return booking, nil
}

// UpdateSpaBookingStatus transitions a booking to a new status.
func (s *spaService) UpdateSpaBookingStatus(ctx context.Context, bookingID string, newStatus SpaBookingStatus) (*SpaBooking, error) {
	booking, err := s.repo.GetBookingByID(ctx, bookingID)
	if err != nil {
		return nil, fmt.Errorf("update spa booking status: %w", err)
	}
	if booking == nil {
		return nil, fmt.Errorf("spa booking %s not found", bookingID)
	}

	if !isValidSpaTransition(booking.Status, newStatus) {
		return nil, fmt.Errorf("invalid spa status transition from %s to %s", booking.Status, newStatus)
	}

	booking.Status = newStatus
	now := time.Now()
	booking.UpdatedAt = now

	if newStatus == SpaBookingStatusCompleted {
		booking.CompletedAt = &now
	}

	if err := s.repo.UpdateBookingStatus(ctx, bookingID, newStatus); err != nil {
		return nil, fmt.Errorf("update spa booking %s status: %w", bookingID, err)
	}

	s.logger.Info("spa booking status updated",
		zap.String("booking_id", bookingID),
		zap.String("new_status", string(newStatus)),
	)

	return booking, nil
}

// GetTherapistSchedule returns all time slots for a therapist on a given date.
func (s *spaService) GetTherapistSchedule(ctx context.Context, therapistID string, date string) ([]WorkSlot, error) {
	parsedDate, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, fmt.Errorf("invalid date format %s (expected YYYY-MM-DD): %w", date, err)
	}

	from := parsedDate
	to := parsedDate.Add(24 * time.Hour)

	slots, err := s.repo.GetTherapistSlots(ctx, therapistID, from, to)
	if err != nil {
		return nil, fmt.Errorf("get therapist schedule: %w", err)
	}

	return slots, nil
}

// GetAvailableTherapists finds therapists available for a service type in a time range.
func (s *spaService) GetAvailableTherapists(ctx context.Context, serviceType SpaServiceType, startTime, endTime string) ([]Therapist, error) {
	start, err := time.Parse(time.RFC3339, startTime)
	if err != nil {
		return nil, fmt.Errorf("invalid start_time: %w", err)
	}
	end, err := time.Parse(time.RFC3339, endTime)
	if err != nil {
		return nil, fmt.Errorf("invalid end_time: %w", err)
	}

	allTherapists, err := s.repo.ListTherapists(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("list therapists: %w", err)
	}

	var available []Therapist
	for _, t := range allTherapists {
		if !t.IsActive {
			continue
		}
		// Check if therapist has the requested specialty.
		hasSpecialty := false
		for _, sp := range t.Specialties {
			if sp == string(serviceType) {
				hasSpecialty = true
				break
			}
		}
		if !hasSpecialty {
			continue
		}

		// Check availability.
		slots, err := s.repo.GetTherapistSlots(ctx, t.ID, start, end)
		if err != nil {
			s.logger.Warn("failed to get slots for therapist", zap.Error(err), zap.String("therapist_id", t.ID))
			continue
		}

		// Check if there's at least one available slot covering the range.
		for _, slot := range slots {
			if slot.IsAvailable && slot.StartTime.Before(start.Add(1*time.Minute)) &&
				slot.EndTime.After(end.Add(-1*time.Minute)) {
				available = append(available, t)
				break
			}
		}
	}

	return available, nil
}

func isValidSpaTransition(from, to SpaBookingStatus) bool {
	allowed, ok := validSpaTransitions[from]
	if !ok {
		return false
	}
	for _, a := range allowed {
		if a == to {
			return true
		}
	}
	return false
}
