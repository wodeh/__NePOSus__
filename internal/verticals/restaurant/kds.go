package restaurant

import (
	"context"
	"fmt"
	"sort"
	"time"

	"go.uber.org/zap"
)

// KDSRepository abstracts persistence for kitchen display system data.
type KDSRepository interface {
	GetPendingItems(ctx context.Context, station string) ([]KDSOrder, error)
	GetOrderByID(ctx context.Context, orderID string) (*KDSOrder, error)
	UpdateItemStatus(ctx context.Context, orderID, itemID string, status OrderItemStatus, preparedAt *time.Time) error
	GetOrdersByStatus(ctx context.Context, station string, status OrderItemStatus) ([]KDSOrder, error)
}

// kdsService implements the Kitchen Display System with elapsed time color coding.
type kdsService struct {
	repo   KDSRepository
	logger *zap.Logger

	// SLA thresholds in seconds
	slaNormal  int // Green
	slaWarning int // Orange
	slaOverdue int // Red
}

// newKDSService creates a new KDS service with default SLA thresholds.
func newKDSService(repo KDSRepository, logger *zap.Logger) *kdsService {
	return &kdsService{
		repo:       repo,
		logger:     logger,
		slaNormal:  300,  // 5 minutes
		slaWarning: 600,  // 10 minutes
		slaOverdue: 900,  // 15 minutes
	}
}

// GetKDSOrders retrieves all active orders for a KDS station, sorted by priority and elapsed time.
func (s *kdsService) GetKDSOrders(ctx context.Context, station string) ([]KDSOrder, error) {
	orders, err := s.repo.GetPendingItems(ctx, station)
	if err != nil {
		return nil, fmt.Errorf("get KDS orders for station %s: %w", station, err)
	}

	// Calculate elapsed times and colors.
	now := time.Now()
	for i := range orders {
		orders[i].ElapsedSeconds = int(now.Sub(orders[i].CreatedAt).Seconds())
		for j := range orders[i].Items {
			orders[i].Items[j].ElapsedSeconds = orders[i].ElapsedSeconds
		}
	}

	// Sort: priority descending, then elapsed time descending (oldest first).
	sort.Slice(orders, func(i, j int) bool {
		if orders[i].Priority != orders[j].Priority {
			return orders[i].Priority > orders[j].Priority
		}
		return orders[i].ElapsedSeconds > orders[j].ElapsedSeconds
	})

	s.logger.Debug("KDS orders retrieved",
		zap.String("station", station),
		zap.Int("count", len(orders)),
	)

	return orders, nil
}

// UpdateKDSItemStatus updates the status of a single KDS item and records timestamps.
func (s *kdsService) UpdateKDSItemStatus(ctx context.Context, orderID, itemID string, status OrderItemStatus) error {
	var preparedAt *time.Time
	if status == OrderItemStatusReady {
		now := time.Now()
		preparedAt = &now
	}

	if err := s.repo.UpdateItemStatus(ctx, orderID, itemID, status, preparedAt); err != nil {
		return fmt.Errorf("update KDS item %s/%s to %s: %w", orderID, itemID, status, err)
	}

	s.logger.Info("KDS item status updated",
		zap.String("order_id", orderID),
		zap.String("item_id", itemID),
		zap.String("new_status", string(status)),
	)

	return nil
}

// GetKDSElapsedColor returns the display color based on elapsed seconds.
// Green: within SLA, Orange: approaching SLA, Red: exceeded SLA, Purple: critically overdue.
func (s *kdsService) GetKDSElapsedColor(elapsedSeconds int) KDSElapsedColor {
	switch {
	case elapsedSeconds < s.slaNormal:
		return KDSColorNormal
	case elapsedSeconds < s.slaWarning:
		return KDSColorWarning
	case elapsedSeconds < s.slaOverdue:
		return KDSColorOverdue
	default:
		return KDSColorCritical
	}
}

// SendOrderToKDS dispatches all pending items of an order to the KDS.
func (s *kdsService) SendOrderToKDS(ctx context.Context, orderID string) error {
	order, err := s.repo.GetOrderByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("send order to KDS: %w", err)
	}
	if order == nil {
		return fmt.Errorf("order %s not found in KDS", orderID)
	}

	now := time.Now()
	updated := 0
	for _, item := range order.Items {
		if item.Status == OrderItemStatusPending {
			if err := s.repo.UpdateItemStatus(ctx, orderID, item.ID, OrderItemStatusPreparing, nil); err != nil {
				s.logger.Warn("failed to send item to KDS",
					zap.Error(err),
					zap.String("item_id", item.ID),
				)
				continue
			}
			updated++
		}
	}

	s.logger.Info("order sent to KDS",
		zap.String("order_id", orderID),
		zap.String("station", order.Station),
		zap.Int("items_sent", updated),
		zap.Time("sent_at", now),
	)

	return nil
}

// SetSLAThresholds updates the SLA timing thresholds.
func (s *kdsService) SetSLAThresholds(normal, warning, overdue int) {
	s.slaNormal = normal
	s.slaWarning = warning
	s.slaOverdue = overdue
	s.logger.Info("KDS SLA thresholds updated",
		zap.Int("normal", normal),
		zap.Int("warning", warning),
		zap.Int("overdue", overdue),
	)
}

// GetStationSummary returns a summary of orders grouped by status for a station.
func (s *kdsService) GetStationSummary(ctx context.Context, station string) (map[string]int, error) {
	summary := map[string]int{
		"preparing": 0,
		"ready":     0,
		"overdue":   0,
	}

	preparing, err := s.repo.GetOrdersByStatus(ctx, station, OrderItemStatusPreparing)
	if err != nil {
		return nil, fmt.Errorf("get preparing orders: %w", err)
	}
	summary["preparing"] = len(preparing)

	ready, err := s.repo.GetOrdersByStatus(ctx, station, OrderItemStatusReady)
	if err != nil {
		return nil, fmt.Errorf("get ready orders: %w", err)
	}
	summary["ready"] = len(ready)

	// Count overdue items.
	allPending, err := s.repo.GetPendingItems(ctx, station)
	if err != nil {
		return nil, fmt.Errorf("get pending items: %w", err)
	}

	overdueCount := 0
	now := time.Now()
	for _, order := range allPending {
		elapsed := int(now.Sub(order.CreatedAt).Seconds())
		if elapsed > s.slaOverdue {
			overdueCount++
		}
	}
	summary["overdue"] = overdueCount

	return summary, nil
}
