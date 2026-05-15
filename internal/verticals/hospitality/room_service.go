package hospitality

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/pms"
)

// RoomServiceRepository abstracts persistence for room service orders.
type RoomServiceRepository interface {
	Create(ctx context.Context, order *RoomServiceOrder) error
	GetByID(ctx context.Context, id string) (*RoomServiceOrder, error)
	List(ctx context.Context, filter RoomServiceOrderFilter) ([]RoomServiceOrder, int, error)
	UpdateStatus(ctx context.Context, id string, status RoomServiceStatus) error
	Update(ctx context.Context, order *RoomServiceOrder) error
}

// roomServiceService implements room service ordering with folio integration.
type roomServiceService struct {
	repo       RoomServiceRepository
	folioSvc   *pms.FolioService
	logger     *zap.Logger
}

// newRoomServiceService creates a new room service handler.
func newRoomServiceService(repo RoomServiceRepository, folioSvc *pms.FolioService, logger *zap.Logger) *roomServiceService {
	return &roomServiceService{
		repo:     repo,
		folioSvc: folioSvc,
		logger:   logger,
	}
}

// validStatusTransitions maps each status to the set of statuses it can transition to.
var validRoomServiceTransitions = map[RoomServiceStatus][]RoomServiceStatus{
	RoomServiceStatusNew:        {RoomServiceStatusConfirmed, RoomServiceStatusCancelled},
	RoomServiceStatusConfirmed:  {RoomServiceStatusPreparing, RoomServiceStatusCancelled},
	RoomServiceStatusPreparing:  {RoomServiceStatusReady, RoomServiceStatusCancelled},
	RoomServiceStatusReady:      {RoomServiceStatusDelivering, RoomServiceStatusCancelled},
	RoomServiceStatusDelivering: {RoomServiceStatusDelivered, RoomServiceStatusCancelled},
	RoomServiceStatusDelivered:  {},
	RoomServiceStatusCancelled:  {},
}

// CreateRoomServiceOrder creates a new order, validates items, calculates totals,
// and optionally posts to the guest folio.
func (s *roomServiceService) CreateRoomServiceOrder(ctx context.Context, order *RoomServiceOrder, postToFolio bool) (*RoomServiceOrder, error) {
	if order.FolioID == "" {
		return nil, fmt.Errorf("folio_id is required for room service order")
	}
	if order.RoomNumber == "" {
		return nil, fmt.Errorf("room_number is required")
	}
	if len(order.Items) == 0 {
		return nil, fmt.Errorf("order must contain at least one item")
	}

	order.ID = uuid.New().String()
	order.Status = RoomServiceStatusNew
	now := time.Now()
	order.CreatedAt = now
	order.UpdatedAt = now

	// Calculate totals with default service charge 15% and tax 10%.
	order.CalculateTotals(0.15, 0.10)

	if order.Currency == "" {
		order.Currency = "USD"
	}

	if err := s.repo.Create(ctx, order); err != nil {
		s.logger.Error("failed to create room service order", zap.Error(err), zap.String("folio_id", order.FolioID))
		return nil, fmt.Errorf("create room service order: %w", err)
	}

	s.logger.Info("room service order created",
		zap.String("order_id", order.ID),
		zap.String("folio_id", order.FolioID),
		zap.String("room", order.RoomNumber),
		zap.Float64("total", order.Total),
	)

	if postToFolio {
		charge, err := s.folioSvc.PostCharge(ctx, pms.ChargeRequest{
			FolioID:        order.FolioID,
			Description:    fmt.Sprintf("Room Service %s - %s", order.OrderType, order.ID),
			Amount:         order.Total,
			Quantity:       1,
			Category:       pms.ChargeCategoryFAndB,
			RevenueCode:    "RMSVC",
			OutletID:       order.OutletID,
			IdempotencyKey: fmt.Sprintf("rs-%s", order.ID),
		})
		if err != nil {
			s.logger.Warn("folio post failed for room service",
				zap.Error(err),
				zap.String("order_id", order.ID),
			)
			order.ChargeStatus = pms.ChargeStatusQueued
		} else {
			order.PMSChargeID = charge.PMSReference
			order.ChargeStatus = charge.Status
			s.logger.Info("room service posted to folio",
				zap.String("order_id", order.ID),
				zap.String("charge_id", charge.ID),
				zap.String("pms_ref", charge.PMSReference),
			)
		}

		if updateErr := s.repo.Update(ctx, order); updateErr != nil {
			s.logger.Error("failed to update order with charge info", zap.Error(updateErr))
		}
	}

	return order, nil
}

// GetRoomServiceOrders retrieves orders matching the filter.
func (s *roomServiceService) GetRoomServiceOrders(ctx context.Context, filter RoomServiceOrderFilter) ([]RoomServiceOrder, int, error) {
	orders, count, err := s.repo.List(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("list room service orders: %w", err)
	}
	return orders, count, nil
}

// GetRoomServiceOrder fetches a single order by ID.
func (s *roomServiceService) GetRoomServiceOrder(ctx context.Context, orderID string) (*RoomServiceOrder, error) {
	order, err := s.repo.GetByID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("get room service order %s: %w", orderID, err)
	}
	if order == nil {
		return nil, fmt.Errorf("room service order %s not found", orderID)
	}
	return order, nil
}

// UpdateOrderStatus transitions an order to a new status following the state machine.
func (s *roomServiceService) UpdateOrderStatus(ctx context.Context, orderID string, newStatus RoomServiceStatus) (*RoomServiceOrder, error) {
	order, err := s.repo.GetByID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("update order status: %w", err)
	}
	if order == nil {
		return nil, fmt.Errorf("room service order %s not found", orderID)
	}

	if !isValidRoomServiceTransition(order.Status, newStatus) {
		return nil, fmt.Errorf("invalid status transition from %s to %s for order %s", order.Status, newStatus, orderID)
	}

	order.Status = newStatus
	now := time.Now()
	order.UpdatedAt = now

	if newStatus == RoomServiceStatusDelivered {
		order.DeliveryTime = &now
	}

	if err := s.repo.UpdateStatus(ctx, orderID, newStatus); err != nil {
		return nil, fmt.Errorf("update order %s status to %s: %w", orderID, newStatus, err)
	}

	s.logger.Info("room service order status updated",
		zap.String("order_id", orderID),
		zap.String("new_status", string(newStatus)),
	)

	return order, nil
}

// CancelRoomServiceOrder cancels an order that has not been delivered yet.
func (s *roomServiceService) CancelRoomServiceOrder(ctx context.Context, orderID string, reason string) (*RoomServiceOrder, error) {
	order, err := s.repo.GetByID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("cancel room service order: %w", err)
	}
	if order == nil {
		return nil, fmt.Errorf("room service order %s not found", orderID)
	}

	if order.Status == RoomServiceStatusDelivered {
		return nil, fmt.Errorf("cannot cancel already delivered order %s", orderID)
	}
	if order.Status == RoomServiceStatusCancelled {
		return nil, fmt.Errorf("order %s is already cancelled", orderID)
	}

	prevStatus := order.Status
	order.Status = RoomServiceStatusCancelled
	now := time.Now()
	order.UpdatedAt = now
	order.SpecialRequests = fmt.Sprintf("%s [CANCELLED from %s: %s]", order.SpecialRequests, prevStatus, reason)

	if err := s.repo.UpdateStatus(ctx, orderID, RoomServiceStatusCancelled); err != nil {
		return nil, fmt.Errorf("cancel order %s: %w", orderID, err)
	}

	// If charge was posted, reverse it.
	if order.PMSChargeID != "" && order.ChargeStatus == pms.ChargeStatusPosted {
		if revErr := s.folioSvc.PostCharge(ctx, pms.ChargeRequest{
			FolioID:        order.FolioID,
			Description:    fmt.Sprintf("REVERSE Room Service %s", order.ID),
			Amount:         -order.Total,
			Quantity:       1,
			Category:       pms.ChargeCategoryFAndB,
			RevenueCode:    "RMSVC",
			OutletID:       order.OutletID,
			IdempotencyKey: fmt.Sprintf("rs-rev-%s", order.ID),
		}); revErr != nil {
			s.logger.Warn("failed to reverse folio charge for cancelled order",
				zap.Error(revErr),
				zap.String("order_id", orderID),
			)
		}
	}

	s.logger.Info("room service order cancelled",
		zap.String("order_id", orderID),
		zap.String("reason", reason),
		zap.String("previous_status", string(prevStatus)),
	)

	return order, nil
}

func isValidRoomServiceTransition(from, to RoomServiceStatus) bool {
	allowed, ok := validRoomServiceTransitions[from]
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
