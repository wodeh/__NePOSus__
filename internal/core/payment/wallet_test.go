package payment

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGiftCardValidation(t *testing.T) {
	now := time.Now().UTC()
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)

	tests := []struct {
		name    string
		card    GiftCard
		wantErr error
	}{
		{
			name: "valid active card",
			card: GiftCard{
				Status:  "active",
				Balance: 5000,
			},
			wantErr: nil,
		},
		{
			name: "inactive card",
			card: GiftCard{
				Status:  "inactive",
				Balance: 5000,
			},
			wantErr: ErrGiftCardInactive,
		},
		{
			name: "expired card",
			card: GiftCard{
				Status:    "active",
				Balance:   5000,
				ExpiresAt: &past,
			},
			wantErr: ErrGiftCardExpired,
		},
		{
			name: "zero balance",
			card: GiftCard{
				Status:  "active",
				Balance: 0,
			},
			wantErr: ErrGiftCardEmptyBalance,
		},
		{
			name: "valid card with future expiry",
			card: GiftCard{
				Status:    "active",
				Balance:   5000,
				ExpiresAt: &future,
			},
			wantErr: nil,
		},
	}

	ws := NewWalletService(nil, nil)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ws.validateGiftCard(&tt.card)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestGenerateGiftCardCode(t *testing.T) {
	ws := NewWalletService(nil, nil)

	code := ws.generateGiftCardCode()
	assert.NotEmpty(t, code)
	assert.Contains(t, code, "GC-")
	assert.Len(t, code, 14) // GC-XXXX-XXXX-XXXX
}

func TestMaskGiftCardCode(t *testing.T) {
	ws := NewWalletService(nil, nil)

	tests := []struct {
		input    string
		expected string
	}{
		{"ABCDEF123456", "****3456"},
		{"1234", "****"},
		{"12", "****"},
		{"", "****"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := ws.maskGiftCardCode(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetTierMultiplier(t *testing.T) {
	ws := NewWalletService(nil, nil)

	assert.Equal(t, 1.0, ws.getTierMultiplier("bronze"))
	assert.Equal(t, 1.25, ws.getTierMultiplier("silver"))
	assert.Equal(t, 1.5, ws.getTierMultiplier("gold"))
	assert.Equal(t, 2.0, ws.getTierMultiplier("platinum"))
	assert.Equal(t, 1.0, ws.getTierMultiplier("unknown"))
}

func TestCalculateTier(t *testing.T) {
	ws := NewWalletService(nil, nil)

	assert.Equal(t, "bronze", ws.calculateTier(0))
	assert.Equal(t, "bronze", ws.calculateTier(500))
	assert.Equal(t, "silver", ws.calculateTier(1000))
	assert.Equal(t, "silver", ws.calculateTier(4999))
	assert.Equal(t, "gold", ws.calculateTier(5000))
	assert.Equal(t, "gold", ws.calculateTier(9999))
	assert.Equal(t, "platinum", ws.calculateTier(10000))
	assert.Equal(t, "platinum", ws.calculateTier(50000))
}

func TestGiftCardStruct(t *testing.T) {
	now := time.Now().UTC()
	card := GiftCard{
		ID:           "gc-1",
		TenantID:     "tenant-1",
		Code:         "GC-ABCD-EFGH-IJKL",
		MaskedCode:   "****IJKL",
		Balance:      5000,
		InitialValue: 10000,
		Currency:     "USD",
		Status:       "active",
		IssuedAt:     now,
		IssuedBy:     "admin-1",
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	assert.Equal(t, "gc-1", card.ID)
	assert.Equal(t, "tenant-1", card.TenantID)
	assert.Equal(t, int64(5000), card.Balance)
	assert.Equal(t, int64(10000), card.InitialValue)
	assert.Equal(t, "USD", card.Currency)
	assert.Equal(t, "active", card.Status)
}

func TestLoyaltyAccountStruct(t *testing.T) {
	now := time.Now().UTC()
	account := LoyaltyAccount{
		ID:             "la-1",
		TenantID:       "tenant-1",
		CustomerID:     "cust-1",
		Points:         1500,
		LifetimePoints: 5000,
		RedeemedPoints: 3500,
		Tier:           "gold",
		Status:         "active",
		LastActivity:   now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	assert.Equal(t, "la-1", account.ID)
	assert.Equal(t, "cust-1", account.CustomerID)
	assert.Equal(t, int64(1500), account.Points)
	assert.Equal(t, "gold", account.Tier)
	assert.Equal(t, "active", account.Status)
}

func TestLoyaltyTransactionStruct(t *testing.T) {
	now := time.Now().UTC()
	tx := LoyaltyTransaction{
		ID:            "lt-1",
		AccountID:     "la-1",
		Type:          "earn",
		Points:        100,
		Balance:       1600,
		ReferenceID:   "tx-1",
		ReferenceType: "sale",
		Description:   "Earned from purchase",
		CreatedAt:     now,
	}

	assert.Equal(t, "lt-1", tx.ID)
	assert.Equal(t, int64(100), tx.Points)
	assert.Equal(t, int64(1600), tx.Balance)
	assert.Equal(t, "earn", tx.Type)
}

func TestGiftCardTransactionStruct(t *testing.T) {
	now := time.Now().UTC()
	tx := GiftCardTransaction{
		ID:            "gct-1",
		GiftCardID:    "gc-1",
		Type:          "redeem",
		Amount:        -2500,
		Balance:       2500,
		ReferenceID:   "tx-1",
		ReferenceType: "sale",
		Notes:         "Redeemed for purchase",
		CreatedBy:     "system",
		CreatedAt:     now,
	}

	assert.Equal(t, "gct-1", tx.ID)
	assert.Equal(t, int64(-2500), tx.Amount)
	assert.Equal(t, int64(2500), tx.Balance)
	assert.Equal(t, "redeem", tx.Type)
}

func TestNewWalletService(t *testing.T) {
	ws := NewWalletService(nil, nil)
	require.NotNil(t, ws)
	assert.NotNil(t, ws.logger)
}

func TestWalletErrors(t *testing.T) {
	assert.NotNil(t, ErrGiftCardNotFound)
	assert.NotNil(t, ErrGiftCardExpired)
	assert.NotNil(t, ErrGiftCardInactive)
	assert.NotNil(t, ErrGiftCardInsufficient)
	assert.NotNil(t, ErrLoyaltyNotFound)
	assert.NotNil(t, ErrLoyaltyInsufficient)
	assert.NotNil(t, ErrLoyaltyInactive)
}
