package checkout

import (
	"errors"
	"fmt"
	"math"
	"sync"
)

// ErrDiscountLimitExceeded is returned when a discount exceeds the maximum allowed.
var ErrDiscountLimitExceeded = errors.New("discount exceeds maximum allowed for this role")

// ErrInvalidDiscount is returned when the discount parameters are invalid.
var ErrInvalidDiscount = errors.New("invalid discount parameters")

// ErrDiscountNotApplicable is returned when a discount cannot be applied.
var ErrDiscountNotApplicable = errors.New("discount not applicable to transaction")

// RoleMaxDiscount defines the maximum discount percentage allowed per role.
var RoleMaxDiscount = map[string]float64{
	"owner":    100.0,
	"admin":    100.0,
	"manager":  50.0,
	"cashier":  15.0,
	"default":  10.0,
}

// DiscountEngine handles discount calculations and validation.
type DiscountEngine struct {
	mu sync.RWMutex
}

// NewDiscountEngine creates a new DiscountEngine.
func NewDiscountEngine() *DiscountEngine {
	return &DiscountEngine{}
}

// ValidateDiscount checks if a discount is valid and within role limits.
func (de *DiscountEngine) ValidateDiscount(discount Discount, actorRoles []string, transactionTotal int64) error {
	if discount.Type == "" {
		return ErrInvalidDiscount
	}

	if discount.Value < 0 {
		return ErrInvalidDiscount
	}

	// Check role-based maximum discount
	maxDiscount := de.getMaxDiscountForRoles(actorRoles)

	switch discount.Type {
	case DiscountTypePercentage:
		if discount.Value > maxDiscount {
			return fmt.Errorf("%w: percentage %.2f%% exceeds role maximum %.2f%%",
				ErrDiscountLimitExceeded, discount.Value, maxDiscount)
		}
		if discount.Value > 100 {
			return ErrInvalidDiscount
		}

	case DiscountTypeFixedAmount:
		if transactionTotal > 0 {
			percentageEquiv := (discount.Value / float64(transactionTotal)) * 100
			if percentageEquiv > maxDiscount {
				return fmt.Errorf("%w: fixed amount $%.2f (%.1f%%) exceeds role maximum %.1f%%",
					ErrDiscountLimitExceeded, float64(discount.Value)/100, percentageEquiv, maxDiscount)
			}
		}

	case DiscountTypeBuyXGetY:
		if discount.BuyQty <= 0 || discount.GetQty <= 0 {
			return fmt.Errorf("%w: buy and get quantities must be positive", ErrInvalidDiscount)
		}

	default:
		return fmt.Errorf("%w: unknown discount type %q", ErrInvalidDiscount, discount.Type)
	}

	return nil
}

// CalculateDiscount computes the discount amount for a transaction.
func (de *DiscountEngine) CalculateDiscount(discount Discount, transaction *Transaction) (int64, error) {
	if transaction == nil {
		return 0, ErrDiscountNotApplicable
	}

	// Check if discount is for a specific item
	if discount.TargetItemID != "" {
		return de.calculateItemDiscount(discount, transaction)
	}

	switch discount.Type {
	case DiscountTypePercentage:
		return de.calculatePercentageDiscount(discount, transaction.Subtotal), nil

	case DiscountTypeFixedAmount:
		return de.calculateFixedDiscount(discount, transaction.Subtotal), nil

	case DiscountTypeBuyXGetY:
		return de.calculateBuyXGetYDiscount(discount, transaction)

	default:
		return 0, fmt.Errorf("%w: unknown discount type %q", ErrInvalidDiscount, discount.Type)
	}
}

// calculatePercentageDiscount computes a percentage-based discount.
func (de *DiscountEngine) calculatePercentageDiscount(discount Discount, subtotal int64) int64 {
	if subtotal <= 0 || discount.Value <= 0 {
		return 0
	}
	amount := float64(subtotal) * discount.Value / 100.0
	return int64(math.Round(amount))
}

// calculateFixedDiscount computes a fixed amount discount, capped at subtotal.
func (de *DiscountEngine) calculateFixedDiscount(discount Discount, subtotal int64) int64 {
	if subtotal <= 0 {
		return 0
	}
	amount := int64(discount.Value)
	if amount > subtotal {
		amount = subtotal // Can't discount more than subtotal
	}
	return amount
}

// calculateBuyXGetYDiscount computes a BOGO-style discount.
func (de *DiscountEngine) calculateBuyXGetYDiscount(discount Discount, transaction *Transaction) (int64, error) {
	if transaction == nil || len(transaction.Items) == 0 {
		return 0, ErrDiscountNotApplicable
	}

	if discount.BuyQty <= 0 || discount.GetQty <= 0 {
		return 0, ErrInvalidDiscount
	}

	// Find matching items for BOGO
	// This implementation applies to the lowest-priced items first
	var eligibleItems []struct {
		item     *TransactionItem
		unitPrice int64
		quantity  float64
	}

	for i := range transaction.Items {
		item := &transaction.Items[i]
		if item.IsReturned {
			continue
		}
		// If target item specified, only match that product
		if discount.TargetItemID != "" && item.ProductID != discount.TargetItemID {
			continue
		}
		eligibleItems = append(eligibleItems, struct {
			item     *TransactionItem
			unitPrice int64
			quantity  float64
		}{
			item:     item,
			unitPrice: item.UnitPrice,
			quantity:  item.Quantity,
		})
	}

	if len(eligibleItems) == 0 {
		return 0, ErrDiscountNotApplicable
	}

	// Sort by unit price ascending to maximize discount (free cheapest items)
	// Simple bubble sort for small item sets
	for i := 0; i < len(eligibleItems); i++ {
		for j := i + 1; j < len(eligibleItems); j++ {
			if eligibleItems[j].unitPrice < eligibleItems[i].unitPrice {
				eligibleItems[i], eligibleItems[j] = eligibleItems[j], eligibleItems[i]
			}
		}
	}

	// Calculate total quantity and free items
	totalQty := 0.0
	for _, ei := range eligibleItems {
		totalQty += ei.quantity
	}

	groupSize := discount.BuyQty + discount.GetQty
	if groupSize <= 0 {
		return 0, ErrInvalidDiscount
	}

	numGroups := int(totalQty / groupSize)
	freeQtyRemaining := float64(numGroups) * discount.GetQty

	if freeQtyRemaining <= 0 {
		return 0, nil
	}

	// Allocate free items to lowest-priced items
	var totalDiscount int64
	for _, ei := range eligibleItems {
		if freeQtyRemaining <= 0 {
			break
		}
		qty := ei.quantity
		if qty > freeQtyRemaining {
			qty = freeQtyRemaining
		}
		totalDiscount += int64(math.Round(qty * float64(ei.unitPrice)))
		freeQtyRemaining -= qty
	}

	return totalDiscount, nil
}

// calculateItemDiscount computes a discount for a specific item.
func (de *DiscountEngine) calculateItemDiscount(discount Discount, transaction *Transaction) (int64, error) {
	for i := range transaction.Items {
		item := &transaction.Items[i]
		if item.ID == discount.TargetItemID || item.ProductID == discount.TargetItemID {
			switch discount.Type {
			case DiscountTypePercentage:
				itemSubtotal := int64(float64(item.UnitPrice) * item.Quantity)
				return de.calculatePercentageDiscount(discount, itemSubtotal), nil

			case DiscountTypeFixedAmount:
				itemSubtotal := int64(float64(item.UnitPrice) * item.Quantity)
				return de.calculateFixedDiscount(discount, itemSubtotal), nil

			case DiscountTypeBuyXGetY:
				return de.calculateBuyXGetYDiscount(discount, transaction)

			default:
				return 0, fmt.Errorf("%w: unknown discount type %q", ErrInvalidDiscount, discount.Type)
			}
		}
	}
	return 0, fmt.Errorf("%w: target item %s not found", ErrDiscountNotApplicable, discount.TargetItemID)
}

// getMaxDiscountForRoles returns the highest discount limit across the given roles.
func (de *DiscountEngine) getMaxDiscountForRoles(roles []string) float64 {
	maxDiscount := RoleMaxDiscount["default"]
	for _, role := range roles {
		if limit, ok := RoleMaxDiscount[role]; ok && limit > maxDiscount {
			maxDiscount = limit
		}
	}
	return maxDiscount
}

// RequiresApproval checks if a discount requires manager approval.
func (de *DiscountEngine) RequiresApproval(discount Discount, actorRoles []string) bool {
	maxDiscount := de.getMaxDiscountForRoles(actorRoles)

	switch discount.Type {
	case DiscountTypePercentage:
		// Require approval for discounts above half the role limit
		return discount.Value > maxDiscount/2 && discount.Value <= maxDiscount

	case DiscountTypeFixedAmount:
		// Fixed amounts above $500 require approval (in cents: 50000)
		return discount.Value >= 50000

	case DiscountTypeBuyXGetY:
		// BOGO discounts over 50% value require approval
		if discount.GetQty > discount.BuyQty {
			return true
		}
		if discount.BuyQty > 0 {
			ratio := discount.GetQty / discount.BuyQty
			return ratio > 0.5
		}
	}

	return false
}

// CanApplyDiscount checks if a discount can be applied without approval.
func (de *DiscountEngine) CanApplyDiscount(discount Discount, actorRoles []string, transactionTotal int64) error {
	// First validate the discount
	if err := de.ValidateDiscount(discount, actorRoles, transactionTotal); err != nil {
		return err
	}

	// Then check if it requires approval
	if discount.RequiresApproval && !hasManagerRole(actorRoles) {
		return errors.New("discount requires manager approval")
	}

	return nil
}

// hasManagerRole checks if any of the roles has manager-level or higher permissions.
func hasManagerRole(roles []string) bool {
	managerRoles := map[string]bool{
		"owner":   true,
		"admin":   true,
		"manager": true,
	}
	for _, role := range roles {
		if managerRoles[role] {
			return true
		}
	}
	return false
}

// DiscountSummary provides a summary of all discounts applied to a transaction.
type DiscountSummary struct {
	TotalDiscounts int64       `json:"total_discounts"`
	DiscountCount  int         `json:"discount_count"`
	ByType         map[string]int64 `json:"by_type"`
	Discounts      []Discount  `json:"discounts"`
}

// SummarizeDiscounts aggregates all discounts on a transaction.
func (de *DiscountEngine) SummarizeDiscounts(discounts []Discount) *DiscountSummary {
	summary := &DiscountSummary{
		ByType:    make(map[string]int64),
		Discounts: discounts,
	}

	for _, d := range discounts {
		summary.TotalDiscounts += d.Amount
		summary.DiscountCount++
		summary.ByType[string(d.Type)] += d.Amount
	}

	return summary
}
