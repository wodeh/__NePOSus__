package payment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Wallet-related errors.
var (
	ErrGiftCardNotFound       = errors.New("gift card not found")
	ErrGiftCardExpired        = errors.New("gift card has expired")
	ErrGiftCardInactive       = errors.New("gift card is inactive")
	ErrGiftCardInsufficient   = errors.New("insufficient gift card balance")
	ErrGiftCardAlreadyUsed    = errors.New("gift card already redeemed")
	ErrLoyaltyNotFound        = errors.New("loyalty account not found")
	ErrLoyaltyInsufficient    = errors.New("insufficient loyalty points")
	ErrLoyaltyInactive        = errors.New("loyalty account is inactive")
	ErrWalletAlreadyProcessed = errors.New("wallet payment already processed")
	ErrInvalidGiftCardCode    = errors.New("invalid gift card code")
	ErrGiftCardEmptyBalance   = errors.New("gift card has zero balance")
)

// GiftCard represents a stored-value gift card.
type GiftCard struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenant_id"`
	Code         string     `json:"code"`          // unique card code
	MaskedCode   string     `json:"masked_code"`   // masked for display (e.g., ****1234)
	Balance      int64      `json:"balance"`       // cents
	InitialValue int64      `json:"initial_value"` // cents
	Currency     string     `json:"currency"`
	Status       string     `json:"status"`        // active, inactive, expired, depleted
	IssuedAt     time.Time  `json:"issued_at"`
	IssuedBy     string     `json:"issued_by"`
	IssuedTo     *string    `json:"issued_to,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	CustomerID   *string    `json:"customer_id,omitempty"`
	Notes        string     `json:"notes"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// GiftCardTransaction represents a single transaction on a gift card.
type GiftCardTransaction struct {
	ID          string    `json:"id"`
	GiftCardID  string    `json:"gift_card_id"`
	TenantID    string    `json:"tenant_id"`
	Type        string    `json:"type"`        // issue, load, redeem, refund, adjust
	Amount      int64     `json:"amount"`      // cents, positive for load, negative for redeem
	Balance     int64     `json:"balance"`     // running balance after transaction
	ReferenceID string    `json:"reference_id"` // transaction ID
	ReferenceType string  `json:"reference_type"` // sale, refund, manual
	Notes       string    `json:"notes"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

// LoyaltyAccount represents a customer's loyalty points account.
type LoyaltyAccount struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenant_id"`
	CustomerID    string    `json:"customer_id"`
	Points        int64     `json:"points"`         // current balance
	LifetimePoints int64    `json:"lifetime_points"` // total earned
	RedeemedPoints int64    `json:"redeemed_points"` // total redeemed
	Tier          string    `json:"tier"`           // bronze, silver, gold, platinum
	Status        string    `json:"status"`         // active, inactive, suspended
	LastActivity  time.Time `json:"last_activity"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// LoyaltyTransaction represents a single loyalty points transaction.
type LoyaltyTransaction struct {
	ID          string    `json:"id"`
	AccountID   string    `json:"account_id"`
	TenantID    string    `json:"tenant_id"`
	Type        string    `json:"type"`        // earn, redeem, bonus, expire, adjust
	Points      int64     `json:"points"`      // positive for earn, negative for redeem
	Balance     int64     `json:"balance"`     // running balance
	ReferenceID string    `json:"reference_id"`
	ReferenceType string  `json:"reference_type"`
	Description string    `json:"description"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

// WalletStore defines persistence for gift cards and loyalty accounts.
type WalletStore interface {
	// Gift card operations
	CreateGiftCard(ctx context.Context, card *GiftCard) error
	GetGiftCardByCode(ctx context.Context, tenantID, code string) (*GiftCard, error)
	GetGiftCardByID(ctx context.Context, tenantID, cardID string) (*GiftCard, error)
	UpdateGiftCardBalance(ctx context.Context, cardID string, newBalance int64) error
	ListGiftCardTransactions(ctx context.Context, cardID string) ([]*GiftCardTransaction, error)
	AddGiftCardTransaction(ctx context.Context, tx *GiftCardTransaction) error

	// Loyalty operations
	CreateLoyaltyAccount(ctx context.Context, account *LoyaltyAccount) error
	GetLoyaltyAccount(ctx context.Context, tenantID, customerID string) (*LoyaltyAccount, error)
	UpdateLoyaltyPoints(ctx context.Context, accountID string, newPoints int64) error
	ListLoyaltyTransactions(ctx context.Context, accountID string) ([]*LoyaltyTransaction, error)
	AddLoyaltyTransaction(ctx context.Context, tx *LoyaltyTransaction) error
}

// WalletService handles gift card and loyalty payment processing.
type WalletService struct {
	store  WalletStore
	logger *zap.Logger
}

// NewWalletService creates a new WalletService.
func NewWalletService(store WalletStore, logger *zap.Logger) *WalletService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &WalletService{
		store:  store,
		logger: logger,
	}
}

// RedeemGiftCard redeems an amount from a gift card.
func (ws *WalletService) RedeemGiftCard(ctx context.Context, tenantID, cardCode string, amount int64, transactionID string) (*PaymentResult, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if amount <= 0 {
		return nil, ErrInvalidAmount
	}

	// Get gift card
	card, err := ws.store.GetGiftCardByCode(ctx, tenantID, cardCode)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrGiftCardNotFound
		}
		return nil, fmt.Errorf("failed to get gift card: %w", err)
	}

	// Validate card
	if err := ws.validateGiftCard(card); err != nil {
		return nil, err
	}

	// Check balance
	if card.Balance < amount {
		return nil, fmt.Errorf("%w: balance %d, requested %d", ErrGiftCardInsufficient, card.Balance, amount)
	}

	// Deduct balance
	newBalance := card.Balance - amount
	if err := ws.store.UpdateGiftCardBalance(ctx, card.ID, newBalance); err != nil {
		ws.logger.Error("failed to update gift card balance", zap.Error(err))
		return nil, fmt.Errorf("failed to redeem gift card: %w", err)
	}

	// Record transaction
	gcTx := &GiftCardTransaction{
		ID:          uuid.New().String(),
		GiftCardID:  card.ID,
		TenantID:    tenantID,
		Type:        "redeem",
		Amount:      -amount,
		Balance:     newBalance,
		ReferenceID: transactionID,
		ReferenceType: "sale",
		Notes:       fmt.Sprintf("Redeemed at transaction %s", transactionID),
		CreatedBy:   "system",
		CreatedAt:   time.Now().UTC(),
	}

	if err := ws.store.AddGiftCardTransaction(ctx, gcTx); err != nil {
		ws.logger.Warn("failed to record gift card transaction", zap.Error(err))
	}

	result := &PaymentResult{
		PaymentID:      gcTx.ID,
		Gateway:        "wallet",
		Status:         PaymentStatusCompleted,
		Amount:         amount,
		Currency:       card.Currency,
		Method:         PaymentMethodGiftCard,
		Reference:      card.ID,
		CreatedAt:      time.Now().UTC(),
		ReceiptURL:     "",
	}

	ws.logger.Info("gift card redeemed",
		zap.String("card_id", card.ID),
		zap.Int64("amount", amount),
		zap.Int64("new_balance", newBalance),
	)

	return result, nil
}

// LoadGiftCard adds value to a gift card.
func (ws *WalletService) LoadGiftCard(ctx context.Context, tenantID, cardID string, amount int64, loadedBy string) (*GiftCard, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if amount <= 0 {
		return nil, ErrInvalidAmount
	}

	card, err := ws.store.GetGiftCardByID(ctx, tenantID, cardID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrGiftCardNotFound
		}
		return nil, fmt.Errorf("failed to get gift card: %w", err)
	}

	if card.Status != "active" {
		return nil, ErrGiftCardInactive
	}

	newBalance := card.Balance + amount
	if err := ws.store.UpdateGiftCardBalance(ctx, card.ID, newBalance); err != nil {
		ws.logger.Error("failed to load gift card", zap.Error(err))
		return nil, fmt.Errorf("failed to load gift card: %w", err)
	}

	gcTx := &GiftCardTransaction{
		ID:          uuid.New().String(),
		GiftCardID:  card.ID,
		TenantID:    tenantID,
		Type:        "load",
		Amount:      amount,
		Balance:     newBalance,
		ReferenceType: "manual",
		Notes:       fmt.Sprintf("Loaded by %s", loadedBy),
		CreatedBy:   loadedBy,
		CreatedAt:   time.Now().UTC(),
	}

	if err := ws.store.AddGiftCardTransaction(ctx, gcTx); err != nil {
		ws.logger.Warn("failed to record gift card load transaction", zap.Error(err))
	}

	card.Balance = newBalance
	card.UpdatedAt = time.Now().UTC()

	ws.logger.Info("gift card loaded",
		zap.String("card_id", card.ID),
		zap.Int64("amount", amount),
		zap.Int64("new_balance", newBalance),
	)

	return card, nil
}

// IssueGiftCard creates a new gift card.
func (ws *WalletService) IssueGiftCard(ctx context.Context, tenantID string, initialValue int64, currency string, issuedBy string, issuedTo, customerID *string, expiresAt *time.Time) (*GiftCard, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if initialValue <= 0 {
		return nil, ErrInvalidAmount
	}

	// Generate unique card code
	code := ws.generateGiftCardCode()

	card := &GiftCard{
		ID:           uuid.New().String(),
		TenantID:     tenantID,
		Code:         code,
		MaskedCode:   ws.maskGiftCardCode(code),
		Balance:      initialValue,
		InitialValue: initialValue,
		Currency:     currency,
		Status:       "active",
		IssuedAt:     time.Now().UTC(),
		IssuedBy:     issuedBy,
		IssuedTo:     issuedTo,
		ExpiresAt:    expiresAt,
		CustomerID:   customerID,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}

	if err := ws.store.CreateGiftCard(ctx, card); err != nil {
		ws.logger.Error("failed to create gift card", zap.Error(err))
		return nil, fmt.Errorf("failed to issue gift card: %w", err)
	}

	// Record issue transaction
	gcTx := &GiftCardTransaction{
		ID:          uuid.New().String(),
		GiftCardID:  card.ID,
		TenantID:    tenantID,
		Type:        "issue",
		Amount:      initialValue,
		Balance:     initialValue,
		ReferenceType: "issue",
		Notes:       fmt.Sprintf("Issued by %s", issuedBy),
		CreatedBy:   issuedBy,
		CreatedAt:   time.Now().UTC(),
	}

	if err := ws.store.AddGiftCardTransaction(ctx, gcTx); err != nil {
		ws.logger.Warn("failed to record gift card issue transaction", zap.Error(err))
	}

	ws.logger.Info("gift card issued",
		zap.String("card_id", card.ID),
		zap.Int64("initial_value", initialValue),
	)

	return card, nil
}

// RedeemLoyaltyPoints redeems loyalty points for a discount.
func (ws *WalletService) RedeemLoyaltyPoints(ctx context.Context, tenantID, customerID string, points int64, transactionID string) (*PaymentResult, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if points <= 0 {
		return nil, errors.New("points must be positive")
	}

	// Get loyalty account
	account, err := ws.store.GetLoyaltyAccount(ctx, tenantID, customerID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrLoyaltyNotFound
		}
		return nil, fmt.Errorf("failed to get loyalty account: %w", err)
	}

	// Validate account
	if account.Status != "active" {
		return nil, ErrLoyaltyInactive
	}
	if account.Points < points {
		return nil, fmt.Errorf("%w: balance %d, requested %d", ErrLoyaltyInsufficient, account.Points, points)
	}

	// Deduct points
	newBalance := account.Points - points
	if err := ws.store.UpdateLoyaltyPoints(ctx, account.ID, newBalance); err != nil {
		ws.logger.Error("failed to update loyalty points", zap.Error(err))
		return nil, fmt.Errorf("failed to redeem loyalty points: %w", err)
	}

	// Record transaction
	loyaltyTx := &LoyaltyTransaction{
		ID:            uuid.New().String(),
		AccountID:     account.ID,
		TenantID:      tenantID,
		Type:          "redeem",
		Points:        -points,
		Balance:       newBalance,
		ReferenceID:   transactionID,
		ReferenceType: "sale",
		Description:   fmt.Sprintf("Redeemed at transaction %s", transactionID),
		CreatedBy:     "system",
		CreatedAt:     time.Now().UTC(),
	}

	if err := ws.store.AddLoyaltyTransaction(ctx, loyaltyTx); err != nil {
		ws.logger.Warn("failed to record loyalty transaction", zap.Error(err))
	}

	result := &PaymentResult{
		PaymentID:      loyaltyTx.ID,
		Gateway:        "wallet",
		Status:         PaymentStatusCompleted,
		Amount:         points * 100, // 1 point = $1.00
		Currency:       "USD",
		Method:         PaymentMethodLoyalty,
		Reference:      account.ID,
		CreatedAt:      time.Now().UTC(),
	}

	ws.logger.Info("loyalty points redeemed",
		zap.String("account_id", account.ID),
		zap.Int64("points", points),
		zap.Int64("new_balance", newBalance),
	)

	return result, nil
}

// EarnLoyaltyPoints awards loyalty points for a purchase.
func (ws *WalletService) EarnLoyaltyPoints(ctx context.Context, tenantID, customerID string, purchaseAmount int64, transactionID string) (*LoyaltyTransaction, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	// Get or create loyalty account
	account, err := ws.store.GetLoyaltyAccount(ctx, tenantID, customerID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Create new account
			account = &LoyaltyAccount{
				ID:         uuid.New().String(),
				TenantID:   tenantID,
				CustomerID: customerID,
				Points:     0,
				Tier:       "bronze",
				Status:     "active",
				CreatedAt:  time.Now().UTC(),
				UpdatedAt:  time.Now().UTC(),
			}
			if err := ws.store.CreateLoyaltyAccount(ctx, account); err != nil {
				return nil, fmt.Errorf("failed to create loyalty account: %w", err)
			}
		} else {
			return nil, fmt.Errorf("failed to get loyalty account: %w", err)
		}
	}

	if account.Status != "active" {
		return nil, ErrLoyaltyInactive
	}

	// Calculate points: 1 point per $1 spent (amount is in cents)
	pointsEarned := purchaseAmount / 100
	if pointsEarned <= 0 {
		return nil, nil // No points earned for small purchases
	}

	// Apply tier multiplier
	multiplier := ws.getTierMultiplier(account.Tier)
	pointsEarned = int64(float64(pointsEarned) * multiplier)

	newBalance := account.Points + pointsEarned
	newLifetime := account.LifetimePoints + pointsEarned

	if err := ws.store.UpdateLoyaltyPoints(ctx, account.ID, newBalance); err != nil {
		ws.logger.Error("failed to update loyalty points", zap.Error(err))
		return nil, fmt.Errorf("failed to earn loyalty points: %w", err)
	}

	loyaltyTx := &LoyaltyTransaction{
		ID:            uuid.New().String(),
		AccountID:     account.ID,
		TenantID:      tenantID,
		Type:          "earn",
		Points:        pointsEarned,
		Balance:       newBalance,
		ReferenceID:   transactionID,
		ReferenceType: "sale",
		Description:   fmt.Sprintf("Earned from purchase %s", transactionID),
		CreatedBy:     "system",
		CreatedAt:     time.Now().UTC(),
	}

	if err := ws.store.AddLoyaltyTransaction(ctx, loyaltyTx); err != nil {
		ws.logger.Warn("failed to record loyalty earn transaction", zap.Error(err))
	}

	// Update tier
	newTier := ws.calculateTier(newLifetime)
	if newTier != account.Tier {
		account.Tier = newTier
		// Tier update would need a separate store method
	}

	account.Points = newBalance
	account.LifetimePoints = newLifetime
	account.LastActivity = time.Now().UTC()

	ws.logger.Info("loyalty points earned",
		zap.String("account_id", account.ID),
		zap.Int64("points_earned", pointsEarned),
		zap.Int64("new_balance", newBalance),
		zap.String("tier", account.Tier),
	)

	return loyaltyTx, nil
}

// GetGiftCardBalance retrieves the current balance of a gift card.
func (ws *WalletService) GetGiftCardBalance(ctx context.Context, tenantID, cardCode string) (*GiftCard, error) {
	card, err := ws.store.GetGiftCardByCode(ctx, tenantID, cardCode)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrGiftCardNotFound
		}
		return nil, fmt.Errorf("failed to get gift card balance: %w", err)
	}
	return card, nil
}

// GetLoyaltyBalance retrieves the current loyalty points balance.
func (ws *WalletService) GetLoyaltyBalance(ctx context.Context, tenantID, customerID string) (*LoyaltyAccount, error) {
	account, err := ws.store.GetLoyaltyAccount(ctx, tenantID, customerID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrLoyaltyNotFound
		}
		return nil, fmt.Errorf("failed to get loyalty balance: %w", err)
	}
	return account, nil
}

// validateGiftCard checks if a gift card is valid for use.
func (ws *WalletService) validateGiftCard(card *GiftCard) error {
	if card.Status != "active" {
		return ErrGiftCardInactive
	}
	if card.Balance <= 0 {
		return ErrGiftCardEmptyBalance
	}
	if card.ExpiresAt != nil && time.Now().UTC().After(*card.ExpiresAt) {
		return ErrGiftCardExpired
	}
	return nil
}

// generateGiftCardCode generates a unique gift card code.
func (ws *WalletService) generateGiftCardCode() string {
	// Format: GC-XXXX-XXXX-XXXX where X is alphanumeric
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // exclude confusing chars (0, O, 1, I)
	var code [3]string
	for i := 0; i < 3; i++ {
		var part [4]byte
		for j := 0; j < 4; j++ {
			part[j] = chars[time.Now().UnixNano()%int64(len(chars))]
			time.Sleep(1 * time.Nanosecond)
		}
		code[i] = string(part[:])
	}
	return fmt.Sprintf("GC-%s-%s-%s", code[0], code[1], code[2])
}

// maskGiftCardCode masks all but the last 4 characters of a gift card code.
func (ws *WalletService) maskGiftCardCode(code string) string {
	if len(code) <= 4 {
		return "****"
	}
	return "****" + code[len(code)-4:]
}

// getTierMultiplier returns the points earning multiplier for a tier.
func (ws *WalletService) getTierMultiplier(tier string) float64 {
	switch tier {
	case "bronze":
		return 1.0
	case "silver":
		return 1.25
	case "gold":
		return 1.5
	case "platinum":
		return 2.0
	default:
		return 1.0
	}
}

// calculateTier determines the loyalty tier based on lifetime points.
func (ws *WalletService) calculateTier(lifetimePoints int64) string {
	switch {
	case lifetimePoints >= 10000:
		return "platinum"
	case lifetimePoints >= 5000:
		return "gold"
	case lifetimePoints >= 1000:
		return "silver"
	default:
		return "bronze"
	}
}
