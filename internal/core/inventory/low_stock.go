// internal/core/inventory/low_stock.go
package inventory

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"go.uber.org/zap"
)

// StockSubscriber defines the interface for receiving stock-change events.
type StockSubscriber interface {
	Subscribe(ctx context.Context, channel string) (StockChangeChan, error)
}

// StockChangeChan is a channel of stock change notifications.
type StockChangeChan <-chan *StockChangeEvent

// StockChangeEvent represents a stock level change notification.
type StockChangeEvent struct {
	ProductID  string    `json:"product_id"`
	LocationID string    `json:"location_id"`
	QtyOnHand  float64   `json:"qty_on_hand"`
	QtyBefore  float64   `json:"qty_before"`
	Timestamp  time.Time `json:"timestamp"`
}

// LowStockMonitor watches inventory levels and publishes alerts.
type LowStockMonitor struct {
	repo      Repository
	redis     RedisClient
	logger    *zap.Logger
	tenantID  string
	threshold float64
}

// NewLowStockMonitor creates a low-stock monitoring service.
func NewLowStockMonitor(repo Repository, redis RedisClient, logger *zap.Logger, tenantID string, threshold float64) *LowStockMonitor {
	if threshold <= 0 {
		threshold = 10.0 // default threshold
	}
	return &LowStockMonitor{
		repo:      repo,
		redis:     redis,
		logger:    logger,
		tenantID:  tenantID,
		threshold: threshold,
	}
}

// CheckAll scans all inventory items for the tenant and publishes alerts for low-stock items.
func (m *LowStockMonitor) CheckAll(ctx context.Context) error {
	items, err := m.repo.ListLowStock(ctx, m.tenantID, m.threshold)
	if err != nil {
		m.logger.Error("LowStockMonitor CheckAll failed", zap.Error(err))
		return fmt.Errorf("check low stock: %w", err)
	}

	for _, item := range items {
		alert := InventoryAlert{
			ProductID:    item.ProductID,
			LocationID:   item.LocationID,
			QtyOnHand:    item.QtyOnHand,
			ReorderLevel: item.ReorderLevel,
			AlertedAt:    time.Now().UTC(),
		}
		if err := m.PublishAlert(ctx, alert); err != nil {
			m.logger.Warn("failed to publish low stock alert",
				zap.String("product_id", item.ProductID),
				zap.Error(err),
			)
		}
	}

	m.logger.Info("LowStockMonitor CheckAll completed",
		zap.Int("alert_count", len(items)),
		zap.Float64("threshold", m.threshold),
	)
	return nil
}

// PublishAlert serializes and publishes an alert to Redis.
func (m *LowStockMonitor) PublishAlert(ctx context.Context, alert InventoryAlert) error {
	if m.redis == nil {
		return nil
	}
	data, err := json.Marshal(alert)
	if err != nil {
		return fmt.Errorf("marshal alert: %w", err)
	}
	channel := fmt.Sprintf("nexus:inventory:low_stock:%s", m.tenantID)
	if err := m.redis.Publish(ctx, channel, data); err != nil {
		return fmt.Errorf("publish alert: %w", err)
	}
	m.logger.Info("Low stock alert published",
		zap.String("product_id", alert.ProductID),
		zap.String("channel", channel),
	)
	return nil
}

// HandleChange processes a stock change event and emits an alert if needed.
func (m *LowStockMonitor) HandleChange(ctx context.Context, event *StockChangeEvent) error {
	if event == nil {
		return nil
	}
	if event.QtyOnHand > m.threshold {
		return nil // stock is above threshold
	}

	alert := InventoryAlert{
		ProductID:    event.ProductID,
		LocationID:   event.LocationID,
		QtyOnHand:    event.QtyOnHand,
		ReorderLevel: m.threshold,
		AlertedAt:    time.Now().UTC(),
	}

	if err := m.PublishAlert(ctx, alert); err != nil {
		return fmt.Errorf("handle change publish: %w", err)
	}
	return nil
}

// StartSubscriber begins a goroutine that listens to stock change events and triggers alerts.
// It runs until the provided context is cancelled.
func (m *LowStockMonitor) StartSubscriber(ctx context.Context, events <-chan *StockChangeEvent) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				m.logger.Info("LowStockMonitor subscriber stopped")
				return
			case event, ok := <-events:
				if !ok {
					m.logger.Warn("LowStockMonitor event channel closed")
					return
				}
				if err := m.HandleChange(ctx, event); err != nil {
					m.logger.Error("LowStockMonitor HandleChange failed",
						zap.Error(err),
						zap.String("product_id", event.ProductID),
					)
				}
			}
		}
	}()
}

// SetThreshold updates the threshold used for low-stock checks.
func (m *LowStockMonitor) SetThreshold(threshold float64) {
	if threshold > 0 {
		m.threshold = threshold
		m.logger.Info("LowStockMonitor threshold updated", zap.Float64("threshold", threshold))
	}
}
