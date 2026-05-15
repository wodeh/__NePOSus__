package restaurant

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// SplitRepository abstracts persistence for bill splits.
type SplitRepository interface {
	CreateSplits(ctx context.Context, splits []Split) error
	GetByOrderID(ctx context.Context, orderID string) ([]Split, error)
	GetByID(ctx context.Context, splitID string) (*Split, error)
	MarkPaid(ctx context.Context, splitID string) error
	DeleteByOrderID(ctx context.Context, orderID string) error
}

// splitService implements bill splitting: equal, by-item, and percentage.
type splitService struct {
	repo     SplitRepository
	orderSvc *orderService
	logger   *zap.Logger
}

// newSplitService creates a bill splitting service.
func newSplitService(repo SplitRepository, orderSvc *orderService, logger *zap.Logger) *splitService {
	return &splitService{
		repo:     repo,
		orderSvc: orderSvc,
		logger:   logger,
	}
}

// SplitBillEqual divides a bill equally among N guests.
func (s *splitService) SplitBillEqual(ctx context.Context, orderID string, guestCount int) ([]Split, error) {
	if guestCount <= 0 {
		return nil, fmt.Errorf("guest count must be positive")
	}

	order, err := s.orderSvc.GetOrder(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("split bill equal: %w", err)
	}

	// Delete existing splits for this order.
	_ = s.repo.DeleteByOrderID(ctx, orderID)

	perPerson := order.Total / float64(guestCount)
	taxPerPerson := order.Tax / float64(guestCount)
	servicePerPerson := order.ServiceCharge / float64(guestCount)

	splits := make([]Split, guestCount)
	for i := 0; i < guestCount; i++ {
		splits[i] = Split{
			ID:            uuid.New().String(),
			OrderID:       orderID,
			SplitNumber:   i + 1,
			SplitType:     SplitTypeEqual,
			Label:         fmt.Sprintf("Guest %d", i+1),
			Subtotal:      order.Subtotal / float64(guestCount),
			Tax:           taxPerPerson,
			ServiceCharge: servicePerPerson,
			Total:         perPerson,
			Currency:      order.Currency,
			IsPaid:        false,
			CreatedAt:     time.Now(),
		}
	}

	if err := s.repo.CreateSplits(ctx, splits); err != nil {
		return nil, fmt.Errorf("create equal splits: %w", err)
	}

	s.logger.Info("bill split equally",
		zap.String("order_id", orderID),
		zap.Int("guest_count", guestCount),
		zap.Float64("per_person", perPerson),
	)

	return splits, nil
}

// SplitBillByItem assigns specific order items to each split.
func (s *splitService) SplitBillByItem(ctx context.Context, orderID string, itemAssignments map[int][]string) ([]Split, error) {
	order, err := s.orderSvc.GetOrder(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("split bill by item: %w", err)
	}

	if len(itemAssignments) == 0 {
		return nil, fmt.Errorf("item assignments cannot be empty")
	}

	// Build item lookup map.
	itemMap := make(map[string]OrderItem)
	for _, item := range order.Items {
		itemMap[item.ID] = item
	}

	_ = s.repo.DeleteByOrderID(ctx, orderID)

	taxRate := 0.10
	if order.Subtotal > 0 {
		taxRate = order.Tax / order.Subtotal
	}
	serviceRate := 0.0
	if order.Subtotal > 0 {
		serviceRate = order.ServiceCharge / order.Subtotal
	}

	splits := make([]Split, 0, len(itemAssignments))
	splitNum := 1
	for _, itemIDs := range itemAssignments {
		var subtotal float64
		var assignedItems []string

		for _, itemID := range itemIDs {
			item, ok := itemMap[itemID]
			if !ok {
				return nil, fmt.Errorf("order item %s not found", itemID)
			}
			subtotal += item.TotalPrice
			assignedItems = append(assignedItems, itemID)
		}

		tax := subtotal * taxRate
		service := subtotal * serviceRate
		total := subtotal + tax + service

		splits = append(splits, Split{
			ID:            uuid.New().String(),
			OrderID:       orderID,
			SplitNumber:   splitNum,
			SplitType:     SplitTypeByItem,
			Label:         fmt.Sprintf("Guest %d", splitNum),
			ItemIDs:       assignedItems,
			Subtotal:      subtotal,
			Tax:           tax,
			ServiceCharge: service,
			Total:         total,
			Currency:      order.Currency,
			IsPaid:        false,
			CreatedAt:     time.Now(),
		})
		splitNum++
	}

	if err := s.repo.CreateSplits(ctx, splits); err != nil {
		return nil, fmt.Errorf("create by-item splits: %w", err)
	}

	s.logger.Info("bill split by item",
		zap.String("order_id", orderID),
		zap.Int("split_count", len(splits)),
	)

	return splits, nil
}

// SplitBillByPercentage divides a bill by percentage shares.
func (s *splitService) SplitBillByPercentage(ctx context.Context, orderID string, percentages []float64) ([]Split, error) {
	if len(percentages) == 0 {
		return nil, fmt.Errorf("percentages cannot be empty")
	}

	// Validate percentages sum to 100.
	var totalPct float64
	for _, pct := range percentages {
		if pct <= 0 {
			return nil, fmt.Errorf("percentage must be positive, got %f", pct)
		}
		totalPct += pct
	}
	if totalPct != 100.0 {
		return nil, fmt.Errorf("percentages must sum to 100, got %f", totalPct)
	}

	order, err := s.orderSvc.GetOrder(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("split bill by percentage: %w", err)
	}

	_ = s.repo.DeleteByOrderID(ctx, orderID)

	splits := make([]Split, len(percentages))
	for i, pct := range percentages {
		ratio := pct / 100.0
		subtotal := order.Subtotal * ratio
		tax := order.Tax * ratio
		service := order.ServiceCharge * ratio
		total := order.Total * ratio

		splits[i] = Split{
			ID:            uuid.New().String(),
			OrderID:       orderID,
			SplitNumber:   i + 1,
			SplitType:     SplitTypePercentage,
			Label:         fmt.Sprintf("Guest %d (%.0f%%)", i+1, pct),
			Percentage:    pct,
			Subtotal:      subtotal,
			Tax:           tax,
			ServiceCharge: service,
			Total:         total,
			Currency:      order.Currency,
			IsPaid:        false,
			CreatedAt:     time.Now(),
		}
	}

	if err := s.repo.CreateSplits(ctx, splits); err != nil {
		return nil, fmt.Errorf("create percentage splits: %w", err)
	}

	s.logger.Info("bill split by percentage",
		zap.String("order_id", orderID),
		zap.Int("split_count", len(splits)),
	)

	return splits, nil
}

// GetSplits retrieves all splits for an order.
func (s *splitService) GetSplits(ctx context.Context, orderID string) ([]Split, error) {
	splits, err := s.repo.GetByOrderID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("get splits for order %s: %w", orderID, err)
	}
	return splits, nil
}

// MarkSplitPaid marks a split as paid and records the payment time.
func (s *splitService) MarkSplitPaid(ctx context.Context, splitID string) (*Split, error) {
	split, err := s.repo.GetByID(ctx, splitID)
	if err != nil {
		return nil, fmt.Errorf("mark split paid: %w", err)
	}
	if split == nil {
		return nil, fmt.Errorf("split %s not found", splitID)
	}
	if split.IsPaid {
		return split, nil
	}

	if err := s.repo.MarkPaid(ctx, splitID); err != nil {
		return nil, fmt.Errorf("mark split %s paid: %w", splitID, err)
	}

	split.IsPaid = true
	now := time.Now()
	split.PaidAt = &now

	s.logger.Info("split marked paid",
		zap.String("split_id", splitID),
		zap.String("order_id", split.OrderID),
		zap.Float64("amount", split.Total),
	)

	return split, nil
}
