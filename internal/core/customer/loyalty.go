// internal/core/customer/loyalty.go
package customer

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// TierThreshold defines the points required for each loyalty tier.
var TierThresholds = map[LoyaltyTier]int64{
	LoyaltyTierBronze:   0,
	LoyaltyTierSilver:   1000,
	LoyaltyTierGold:     5000,
	LoyaltyTierPlatinum: 20000,
}

// TierList is the ordered list of tiers from lowest to highest.
var TierList = []LoyaltyTier{
	LoyaltyTierBronze,
	LoyaltyTierSilver,
	LoyaltyTierGold,
	LoyaltyTierPlatinum,
}

// TierBenefits describes benefits for each tier.
type TierBenefits struct {
	PointsMultiplier float64 `json:"points_multiplier"`
	DiscountPercent  float64 `json:"discount_percent"`
	FreeShipping     bool    `json:"free_shipping"`
	PrioritySupport  bool    `json:"priority_support"`
	BirthdayBonus    int64   `json:"birthday_bonus"`
}

// DefaultTierBenefits returns the standard benefits for each tier.
var DefaultTierBenefits = map[LoyaltyTier]TierBenefits{
	LoyaltyTierBronze: {
		PointsMultiplier: 1.0,
		DiscountPercent:  0,
		FreeShipping:     false,
		PrioritySupport:  false,
		BirthdayBonus:    50,
	},
	LoyaltyTierSilver: {
		PointsMultiplier: 1.25,
		DiscountPercent:  5,
		FreeShipping:     false,
		PrioritySupport:  false,
		BirthdayBonus:    100,
	},
	LoyaltyTierGold: {
		PointsMultiplier: 1.5,
		DiscountPercent:  10,
		FreeShipping:     true,
		PrioritySupport:  true,
		BirthdayBonus:    250,
	},
	LoyaltyTierPlatinum: {
		PointsMultiplier: 2.0,
		DiscountPercent:  15,
		FreeShipping:     true,
		PrioritySupport:  true,
		BirthdayBonus:    500,
	},
}

// CalculateTier returns the loyalty tier based on total points.
func CalculateTier(points int64) LoyaltyTier {
	var currentTier LoyaltyTier = LoyaltyTierBronze
	for _, tier := range TierList {
		threshold := TierThresholds[tier]
		if points >= threshold {
			currentTier = tier
		}
	}
	return currentTier
}

// PointsToNextTier returns how many points are needed to reach the next tier.
func PointsToNextTier(points int64) (nextTier LoyaltyTier, pointsNeeded int64) {
	currentTier := CalculateTier(points)
	for i, tier := range TierList {
		if tier == currentTier && i+1 < len(TierList) {
			next := TierList[i+1]
			return next, TierThresholds[next] - points
		}
	}
	return currentTier, 0 // Already at max tier
}

// CalculatePointsEarned calculates points earned for a purchase amount (cents).
func CalculatePointsEarned(spendCents int64, tier LoyaltyTier) int64 {
	benefits, ok := DefaultTierBenefits[tier]
	if !ok {
		benefits = DefaultTierBenefits[LoyaltyTierBronze]
	}
	// 1 point per $1 spent, multiplied by tier bonus
	points := float64(spendCents) / 100.0 * benefits.PointsMultiplier
	return int64(math.Floor(points))
}

// PointsValueCents returns the monetary value of points in cents.
// Default: 100 points = $1
func PointsValueCents(points int64) int64 {
	return points // 1 point = 1 cent
}

// IsRedeemable returns true if the customer has enough points and they are eligible for redemption.
func IsRedeemable(points int64, cost int64) error {
	if points < 0 {
		return fmt.Errorf("invalid points balance")
	}
	if cost <= 0 {
		return fmt.Errorf("invalid redemption cost")
	}
	if points < cost {
		return fmt.Errorf("insufficient points: balance=%d, cost=%d", points, cost)
	}
	return nil
}

// ---------- Loyalty Engine ----------

// LoyaltyEngine handles points calculation, tier management, and reward processing.
type LoyaltyEngine struct {
	repo   Repository
	logger *zap.Logger
}

// NewLoyaltyEngine creates a new loyalty engine.
func NewLoyaltyEngine(repo Repository, logger *zap.Logger) *LoyaltyEngine {
	return &LoyaltyEngine{
		repo:   repo,
		logger: logger,
	}
}

// EarnPoints awards points for a purchase.
func (e *LoyaltyEngine) EarnPoints(ctx context.Context, customerID string, spendCents int64, sourceID string) (*PointsTransaction, error) {
	if customerID == "" {
		return nil, fmt.Errorf("customer_id is required")
	}
	if spendCents < 0 {
		return nil, fmt.Errorf("spend amount cannot be negative")
	}

	c, err := e.repo.GetCustomer(ctx, customerID)
	if err != nil {
		e.logger.Error("EarnPoints fetch customer failed", zap.Error(err))
		return nil, fmt.Errorf("customer not found: %w", err)
	}

	if c.GdprStatus == GDPRStatusErased {
		return nil, fmt.Errorf("cannot earn points for erased customer")
	}

	pointsEarned := CalculatePointsEarned(spendCents, c.Tier)
	if pointsEarned <= 0 {
		return nil, nil // Nothing to award
	}

	newBalance := c.LoyaltyPoints + pointsEarned

	tx := &PointsTransaction{
		ID:         uuid.NewString(),
		CustomerID: customerID,
		Delta:      pointsEarned,
		Balance:    newBalance,
		Reason:     fmt.Sprintf("Purchase: earned %d points for %d cents spent", pointsEarned, spendCents),
		SourceID:   sourceID,
		CreatedAt:  time.Now().UTC(),
	}

	if err := e.repo.AddPointsTransaction(ctx, tx); err != nil {
		e.logger.Error("EarnPoints transaction failed", zap.Error(err))
		return nil, fmt.Errorf("record points: %w", err)
	}

	// Update customer points and recalculate tier
	newTier := CalculateTier(newBalance)
	c.LoyaltyPoints = newBalance
	c.Tier = newTier
	c.UpdatedAt = time.Now().UTC()

	if err := e.repo.UpdateCustomer(ctx, c); err != nil {
		e.logger.Warn("EarnPoints customer update failed", zap.Error(err))
	}

	e.logger.Info("Points earned",
		zap.String("customer_id", customerID),
		zap.Int64("earned", pointsEarned),
		zap.Int64("new_balance", newBalance),
		zap.String("tier", string(newTier)),
	)
	return tx, nil
}

// RedeemPoints redeems points from a customer's balance.
func (e *LoyaltyEngine) RedeemPoints(ctx context.Context, customerID string, points int64, reason string, sourceID string) (*PointsTransaction, error) {
	if customerID == "" {
		return nil, fmt.Errorf("customer_id is required")
	}
	if points <= 0 {
		return nil, fmt.Errorf("points to redeem must be positive")
	}

	c, err := e.repo.GetCustomer(ctx, customerID)
	if err != nil {
		e.logger.Error("RedeemPoints fetch customer failed", zap.Error(err))
		return nil, fmt.Errorf("customer not found: %w", err)
	}

	if err := IsRedeemable(c.LoyaltyPoints, points); err != nil {
		return nil, err
	}

	newBalance := c.LoyaltyPoints - points

	tx := &PointsTransaction{
		ID:         uuid.NewString(),
		CustomerID: customerID,
		Delta:      -points,
		Balance:    newBalance,
		Reason:     reason,
		SourceID:   sourceID,
		CreatedAt:  time.Now().UTC(),
	}

	if err := e.repo.AddPointsTransaction(ctx, tx); err != nil {
		e.logger.Error("RedeemPoints transaction failed", zap.Error(err))
		return nil, fmt.Errorf("record redemption: %w", err)
	}

	// Update customer points and recalculate tier
	newTier := CalculateTier(newBalance)
	c.LoyaltyPoints = newBalance
	c.Tier = newTier
	c.UpdatedAt = time.Now().UTC()

	if err := e.repo.UpdateCustomer(ctx, c); err != nil {
		e.logger.Warn("RedeemPoints customer update failed", zap.Error(err))
	}

	e.logger.Info("Points redeemed",
		zap.String("customer_id", customerID),
		zap.Int64("redeemed", points),
		zap.Int64("new_balance", newBalance),
		zap.String("tier", string(newTier)),
	)
	return tx, nil
}

// GetTierBenefits returns benefits for a given tier.
func (e *LoyaltyEngine) GetTierBenefits(tier LoyaltyTier) TierBenefits {
	benefits, ok := DefaultTierBenefits[tier]
	if !ok {
		return DefaultTierBenefits[LoyaltyTierBronze]
	}
	return benefits
}

// GetProgress returns the customer's current tier progress info.
func (e *LoyaltyEngine) GetProgress(ctx context.Context, customerID string) (*TierProgress, error) {
	if customerID == "" {
		return nil, fmt.Errorf("customer_id is required")
	}
	c, err := e.repo.GetCustomer(ctx, customerID)
	if err != nil {
		e.logger.Error("GetProgress fetch failed", zap.Error(err))
		return nil, fmt.Errorf("customer not found: %w", err)
	}

	nextTier, needed := PointsToNextTier(c.LoyaltyPoints)
	benefits := e.GetTierBenefits(c.Tier)

	return &TierProgress{
		CurrentTier:      c.Tier,
		CurrentPoints:    c.LoyaltyPoints,
		NextTier:         nextTier,
		PointsNeeded:     needed,
		Benefits:         benefits,
		PointsMultiplier: benefits.PointsMultiplier,
	}, nil
}

// TierProgress shows a customer's loyalty progression.
type TierProgress struct {
	CurrentTier      LoyaltyTier  `json:"current_tier"`
	CurrentPoints    int64        `json:"current_points"`
	NextTier         LoyaltyTier  `json:"next_tier"`
	PointsNeeded     int64        `json:"points_needed"`
	Benefits         TierBenefits `json:"benefits"`
	PointsMultiplier float64      `json:"points_multiplier"`
}

// ExpireOldPoints removes points older than the retention period.
// This is a maintenance operation that should be run periodically.
func (e *LoyaltyEngine) ExpireOldPoints(ctx context.Context, customerID string, olderThan time.Time) (int64, error) {
	transactions, err := e.repo.ListPointsTransactions(ctx, customerID)
	if err != nil {
		e.logger.Error("ExpireOldPoints list failed", zap.Error(err))
		return 0, fmt.Errorf("list transactions: %w", err)
	}

	var totalExpired int64
	for _, tx := range transactions {
		if tx.CreatedAt.Before(olderThan) && tx.Delta > 0 {
			// This is an earned point transaction older than retention
			totalExpired += tx.Delta
		}
	}

	if totalExpired > 0 {
		expireTx := &PointsTransaction{
			ID:         uuid.NewString(),
			CustomerID: customerID,
			Delta:      -totalExpired,
			Reason:     fmt.Sprintf("Points expired: older than %s", olderThan.Format(time.RFC3339)),
			CreatedAt:  time.Now().UTC(),
		}
		if err := e.repo.AddPointsTransaction(ctx, expireTx); err != nil {
			e.logger.Error("ExpireOldPoints transaction failed", zap.Error(err))
			return 0, fmt.Errorf("record expiration: %w", err)
		}

		// Recalculate balance
		c, err := e.repo.GetCustomer(ctx, customerID)
		if err == nil {
			newBalance, _ := e.repo.GetPointsBalance(ctx, customerID)
			c.LoyaltyPoints = newBalance
			c.Tier = CalculateTier(newBalance)
			c.UpdatedAt = time.Now().UTC()
			if err := e.repo.UpdateCustomer(ctx, c); err != nil {
				e.logger.Warn("ExpireOldPoints customer update failed", zap.Error(err))
			}
		}

		e.logger.Info("Points expired",
			zap.String("customer_id", customerID),
			zap.Int64("expired", totalExpired),
			zap.Time("older_than", olderThan),
		)
	}

	return totalExpired, nil
}
