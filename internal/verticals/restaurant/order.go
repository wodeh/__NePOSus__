package restaurant

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/pms"
)

// OrderRepository abstracts persistence for restaurant orders.
type OrderRepository interface {
	Create(ctx context.Context, order *Order) error
	GetByID(ctx context.Context, id string) (*Order, error)
	List(ctx context.Context, filter OrderFilter) ([]Order, int, error)
	Update(ctx context.Context, order *Order) error
	UpdateStatus(ctx context.Context, id string, status OrderStatus) error

	CreateItems(ctx context.Context, orderID string, items []OrderItem) error
	GetItemByID(ctx context.Context, orderID, itemID string) (*OrderItem, error)
	UpdateItemStatus(ctx context.Context, orderID, itemID string, status OrderItemStatus) error
	VoidItem(ctx context.Context, orderID, itemID, reason string) error
}

// orderService handles restaurant order CRUD and folio integration.
type orderService struct {
	repo     OrderRepository
	tableSvc *tableService
	folioSvc *pms.FolioService
	logger   *zap.Logger
}

// newOrderService creates an order management service.
func newOrderService(repo OrderRepository, tableSvc *tableService, folioSvc *pms.FolioService, logger *zap.Logger) *orderService {
	return &orderService{
		repo:     repo,
		tableSvc: tableSvc,
		folioSvc: folioSvc,
		logger:   logger,
	}
}

// CreateOrder creates a new restaurant order with items and totals calculation.
func (s *orderService) CreateOrder(ctx context.Context, order *Order) (*Order, error) {
	if len(order.Items) == 0 {
		return nil, fmt.Errorf("order must contain at least one item")
	}

	order.ID = uuid.New().String()
	order.Status = OrderStatusOpen
	now := time.Now()
	order.CreatedAt = now
	order.UpdatedAt = now

	if order.Currency == "" {
		order.Currency = "USD"
	}

	// Calculate totals with default tax rate 10%.
	order.CalculateTotals(0.10)

	// Mark all items as pending initially.
	for i := range order.Items {
		order.Items[i].ID = uuid.New().String()
		order.Items[i].OrderID = order.ID
		order.Items[i].Status = OrderItemStatusPending
		order.Items[i].CalculateTotal()
	}

	if err := s.repo.Create(ctx, order); err != nil {
		return nil, fmt.Errorf("create order: %w", err)
	}

	if err := s.repo.CreateItems(ctx, order.ID, order.Items); err != nil {
		return nil, fmt.Errorf("create order items: %w", err)
	}

	s.logger.Info("order created",
		zap.String("order_id", order.ID),
		zap.String("table_number", order.TableNumber),
		zap.Int("item_count", len(order.Items)),
		zap.Float64("total", order.Total),
	)

	return order, nil
}

// GetOrder retrieves an order by ID.
func (s *orderService) GetOrder(ctx context.Context, orderID string) (*Order, error) {
	order, err := s.repo.GetByID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("get order %s: %w", orderID, err)
	}
	if order == nil {
		return nil, fmt.Errorf("order %s not found", orderID)
	}
	return order, nil
}

// GetOrders retrieves orders matching the filter.
func (s *orderService) GetOrders(ctx context.Context, filter OrderFilter) ([]Order, int, error) {
	orders, count, err := s.repo.List(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("list orders: %w", err)
	}
	return orders, count, nil
}

// AddOrderItems adds items to an existing open order.
func (s *orderService) AddOrderItems(ctx context.Context, orderID string, items []OrderItem) (*Order, error) {
	order, err := s.repo.GetByID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("add order items: %w", err)
	}
	if order == nil {
		return nil, fmt.Errorf("order %s not found", orderID)
	}

	if order.Status != OrderStatusOpen && order.Status != OrderStatusSent {
		return nil, fmt.Errorf("cannot add items to order with status %s", order.Status)
	}

	for i := range items {
		items[i].ID = uuid.New().String()
		items[i].OrderID = orderID
		items[i].Status = OrderItemStatusPending
		items[i].CalculateTotal()
	}

	if err := s.repo.CreateItems(ctx, orderID, items); err != nil {
		return nil, fmt.Errorf("create items for order %s: %w", orderID, err)
	}

	// Recalculate totals.
	order.Items = append(order.Items, items...)
	order.CalculateTotals(0.10)
	order.UpdatedAt = time.Now()

	if err := s.repo.Update(ctx, order); err != nil {
		return nil, fmt.Errorf("update order after adding items: %w", err)
	}

	s.logger.Info("items added to order",
		zap.String("order_id", orderID),
		zap.Int("new_items", len(items)),
		zap.Float64("new_total", order.Total),
	)

	return order, nil
}

// UpdateOrderItemStatus updates the kitchen status of a single item.
func (s *orderService) UpdateOrderItemStatus(ctx context.Context, orderID, itemID string, status OrderItemStatus) (*Order, error) {
	order, err := s.repo.GetByID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("update item status: %w", err)
	}
	if order == nil {
		return nil, fmt.Errorf("order %s not found", orderID)
	}

	if err := s.repo.UpdateItemStatus(ctx, orderID, itemID, status); err != nil {
		return nil, fmt.Errorf("update item %s status: %w", itemID, err)
	}

	// Update order status based on item statuses.
	_ = s.syncOrderStatus(ctx, order)

	s.logger.Info("order item status updated",
		zap.String("order_id", orderID),
		zap.String("item_id", itemID),
		zap.String("status", string(status)),
	)

	return order, nil
}

// VoidOrderItem removes an item from an order with audit trail.
func (s *orderService) VoidOrderItem(ctx context.Context, orderID, itemID, reason string) (*Order, error) {
	if reason == "" {
		return nil, fmt.Errorf("void reason is required")
	}

	order, err := s.repo.GetByID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("void item: %w", err)
	}
	if order == nil {
		return nil, fmt.Errorf("order %s not found", orderID)
	}

	if err := s.repo.VoidItem(ctx, orderID, itemID, reason); err != nil {
		return nil, fmt.Errorf("void item %s: %w", itemID, err)
	}

	// Recalculate totals.
	var remaining []OrderItem
	for _, item := range order.Items {
		if item.ID != itemID {
			remaining = append(remaining, item)
		}
	}
	order.Items = remaining
	order.CalculateTotals(0.10)
	order.UpdatedAt = time.Now()

	if err := s.repo.Update(ctx, order); err != nil {
		return nil, fmt.Errorf("update order after void: %w", err)
	}

	s.logger.Info("order item voided",
		zap.String("order_id", orderID),
		zap.String("item_id", itemID),
		zap.String("reason", reason),
	)

	return order, nil
}

// CloseOrder finalizes an order and optionally posts to folio.
func (s *orderService) CloseOrder(ctx context.Context, orderID string, postToFolio bool) (*Order, error) {
	order, err := s.repo.GetByID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("close order: %w", err)
	}
	if order == nil {
		return nil, fmt.Errorf("order %s not found", orderID)
	}

	if order.Status == OrderStatusPaid || order.Status == OrderStatusCancelled {
		return nil, fmt.Errorf("order %s is already %s", orderID, order.Status)
	}

	order.Status = OrderStatusPaid
	order.UpdatedAt = time.Now()

	if err := s.repo.UpdateStatus(ctx, orderID, OrderStatusPaid); err != nil {
		return nil, fmt.Errorf("close order %s: %w", orderID, err)
	}

	// Post to folio if linked.
	if postToFolio && order.FolioID != "" {
		charge, err := s.folioSvc.PostCharge(ctx, pms.ChargeRequest{
			FolioID:        order.FolioID,
			Description:    fmt.Sprintf("Restaurant %s - Order %s", order.OrderType, order.ID),
			Amount:         order.Total,
			Quantity:       1,
			Category:       pms.ChargeCategoryFAndB,
			RevenueCode:    "F&B",
			OutletID:       order.OutletID,
			IdempotencyKey: fmt.Sprintf("rest-%s", order.ID),
		})
		if err != nil {
			s.logger.Warn("folio post failed for closed order",
				zap.Error(err),
				zap.String("order_id", orderID),
			)
			order.ChargeStatus = pms.ChargeStatusQueued
		} else {
			order.PMSChargeID = charge.PMSReference
			order.ChargeStatus = charge.Status
		}

		if updateErr := s.repo.Update(ctx, order); updateErr != nil {
			s.logger.Error("failed to update order charge status", zap.Error(updateErr))
		}
	}

	s.logger.Info("order closed",
		zap.String("order_id", orderID),
		zap.Float64("total", order.Total),
		zap.Bool("folio_posted", order.PMSChargeID != ""),
	)

	return order, nil
}

// PostOrderToFolio posts a restaurant order charge to a guest folio.
func (s *orderService) PostOrderToFolio(ctx context.Context, orderID string) (*pms.FolioCharge, error) {
	order, err := s.repo.GetByID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("post order to folio: %w", err)
	}
	if order == nil {
		return nil, fmt.Errorf("order %s not found", orderID)
	}
	if order.FolioID == "" {
		return nil, fmt.Errorf("order %s has no folio linked", orderID)
	}

	charge, err := s.folioSvc.PostCharge(ctx, pms.ChargeRequest{
		FolioID:        order.FolioID,
		Description:    fmt.Sprintf("Restaurant %s - Order %s", order.OrderType, order.ID),
		Amount:         order.Total,
		Quantity:       1,
		Category:       pms.ChargeCategoryFAndB,
		RevenueCode:    "F&B",
		OutletID:       order.OutletID,
		IdempotencyKey: fmt.Sprintf("rest-%s", order.ID),
	})
	if err != nil {
		return nil, fmt.Errorf("post order %s to folio: %w", orderID, err)
	}

	order.PMSChargeID = charge.PMSReference
	order.ChargeStatus = charge.Status
	order.UpdatedAt = time.Now()
	_ = s.repo.Update(ctx, order)

	s.logger.Info("order posted to folio",
		zap.String("order_id", orderID),
		zap.String("folio_id", order.FolioID),
		zap.String("charge_id", charge.ID),
	)

	return charge, nil
}

// syncOrderStatus synchronizes the order status based on item statuses.
func (s *orderService) syncOrderStatus(ctx context.Context, order *Order) error {
	if len(order.Items) == 0 {
		return nil
	}

	allServed := true
	allReady := true
	hasPreparing := false
	hasPending := false

	for _, item := range order.Items {
		switch item.Status {
		case OrderItemStatusPending:
			hasPending = true
			allServed = false
			allReady = false
		case OrderItemStatusPreparing:
			hasPreparing = true
			allServed = false
			allReady = false
		case OrderItemStatusReady:
			allServed = false
		case OrderItemStatusServed:
			// served
		case OrderItemStatusCancelled:
			// cancelled items don't block
		}
	}

	newStatus := order.Status
	switch {
	case allServed:
		newStatus = OrderStatusServed
	case allReady:
		newStatus = OrderStatusReady
	case hasPreparing:
		newStatus = OrderStatusPreparing
	case hasPending:
		newStatus = OrderStatusSent
	}

	if newStatus != order.Status {
		order.Status = newStatus
		order.UpdatedAt = time.Now()
		return s.repo.UpdateStatus(ctx, order.ID, newStatus)
	}
	return nil
}
