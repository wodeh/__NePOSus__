package checkout

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewDiscountEngine(t *testing.T) {
	de := NewDiscountEngine()
	require.NotNil(t, de)
}

func TestValidateDiscount_Percentage(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:  DiscountTypePercentage,
		Value: 10.0, // 10%
	}

	err := de.ValidateDiscount(discount, []string{"cashier"}, 10000)
	assert.NoError(t, err)
}

func TestValidateDiscount_PercentageTooHigh(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:  DiscountTypePercentage,
		Value: 20.0, // 20% exceeds cashier 15% limit
	}

	err := de.ValidateDiscount(discount, []string{"cashier"}, 10000)
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrDiscountLimitExceeded)
}

func TestValidateDiscount_FixedAmount(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:  DiscountTypeFixedAmount,
		Value: 500, // $5.00
	}

	err := de.ValidateDiscount(discount, []string{"cashier"}, 10000)
	assert.NoError(t, err)
}

func TestValidateDiscount_InvalidType(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:  "",
		Value: 10.0,
	}

	err := de.ValidateDiscount(discount, []string{"cashier"}, 10000)
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidDiscount)
}

func TestValidateDiscount_NegativeValue(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:  DiscountTypePercentage,
		Value: -10.0,
	}

	err := de.ValidateDiscount(discount, []string{"cashier"}, 10000)
	assert.Error(t, err)
}

func TestCalculateDiscount_Percentage(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:  DiscountTypePercentage,
		Value: 10.0,
	}

	tx := &Transaction{
		Subtotal: 10000, // $100.00
	}

	amount, err := de.CalculateDiscount(discount, tx)
	require.NoError(t, err)
	assert.Equal(t, int64(1000), amount) // 10% of $100 = $10.00
}

func TestCalculateDiscount_FixedAmount(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:  DiscountTypeFixedAmount,
		Value: 1500, // $15.00
	}

	tx := &Transaction{
		Subtotal: 10000,
	}

	amount, err := de.CalculateDiscount(discount, tx)
	require.NoError(t, err)
	assert.Equal(t, int64(1500), amount)
}

func TestCalculateDiscount_FixedAmountExceedsSubtotal(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:  DiscountTypeFixedAmount,
		Value: 15000, // $150.00 exceeds subtotal
	}

	tx := &Transaction{
		Subtotal: 10000, // $100.00
	}

	amount, err := de.CalculateDiscount(discount, tx)
	require.NoError(t, err)
	assert.Equal(t, int64(10000), amount) // capped at subtotal
}

func TestCalculateDiscount_BuyXGetY(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:   DiscountTypeBuyXGetY,
		BuyQty:  2,
		GetQty:  1,
	}

	tx := &Transaction{
		Items: []TransactionItem{
			{ProductID: "prod-1", UnitPrice: 500, Quantity: 3, TotalAmt: 1500},
		},
	}

	amount, err := de.CalculateDiscount(discount, tx)
	require.NoError(t, err)
	assert.Greater(t, amount, int64(0)) // Should get 1 free when buying 2
}

func TestCalculateDiscount_ZeroSubtotal(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:  DiscountTypePercentage,
		Value: 10.0,
	}

	tx := &Transaction{
		Subtotal: 0,
	}

	amount, err := de.CalculateDiscount(discount, tx)
	require.NoError(t, err)
	assert.Equal(t, int64(0), amount)
}

func TestCalculateDiscount_NilTransaction(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:  DiscountTypePercentage,
		Value: 10.0,
	}

	_, err := de.CalculateDiscount(discount, nil)
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrDiscountNotApplicable)
}

func TestRequiresApproval(t *testing.T) {
	de := NewDiscountEngine()

	tests := []struct {
		name     string
		discount Discount
		roles    []string
		expected bool
	}{
		{
			name:     "low percentage for cashier no approval",
			discount: Discount{Type: DiscountTypePercentage, Value: 5.0},
			roles:    []string{"cashier"},
			expected: false,
		},
		{
			name:     "high percentage for cashier requires approval",
			discount: Discount{Type: DiscountTypePercentage, Value: 10.0},
			roles:    []string{"cashier"},
			expected: true,
		},
		{
			name:     "large fixed amount requires approval",
			discount: Discount{Type: DiscountTypeFixedAmount, Value: 50000},
			roles:    []string{"manager"},
			expected: true,
		},
		{
			name:     "manager can approve high discount",
			discount: Discount{Type: DiscountTypePercentage, Value: 40.0},
			roles:    []string{"manager"},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := de.RequiresApproval(tt.discount, tt.roles)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetMaxDiscountForRoles(t *testing.T) {
	de := NewDiscountEngine()

	assert.Equal(t, 15.0, de.getMaxDiscountForRoles([]string{"cashier"}))
	assert.Equal(t, 50.0, de.getMaxDiscountForRoles([]string{"manager"}))
	assert.Equal(t, 100.0, de.getMaxDiscountForRoles([]string{"admin"}))
	assert.Equal(t, 100.0, de.getMaxDiscountForRoles([]string{"owner"}))
	assert.Equal(t, 100.0, de.getMaxDiscountForRoles([]string{"owner", "cashier"}))
	assert.Equal(t, RoleMaxDiscount["default"], de.getMaxDiscountForRoles([]string{"unknown"}))
}

func TestCanApplyDiscount(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:             DiscountTypePercentage,
		Value:            5.0,
		RequiresApproval: false,
	}

	err := de.CanApplyDiscount(discount, []string{"cashier"}, 10000)
	assert.NoError(t, err)
}

func TestCanApplyDiscount_RequiresApproval(t *testing.T) {
	de := NewDiscountEngine()

	discount := Discount{
		Type:             DiscountTypePercentage,
		Value:            10.0,
		RequiresApproval: true,
	}

	err := de.CanApplyDiscount(discount, []string{"cashier"}, 10000)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "manager approval")
}

func TestSummarizeDiscounts(t *testing.T) {
	de := NewDiscountEngine()

	discounts := []Discount{
		{Type: DiscountTypePercentage, Amount: 1000, Name: "10% off"},
		{Type: DiscountTypeFixedAmount, Amount: 500, Name: "$5 off"},
	}

	summary := de.SummarizeDiscounts(discounts)
	assert.Equal(t, int64(1500), summary.TotalDiscounts)
	assert.Equal(t, 2, summary.DiscountCount)
	assert.Equal(t, int64(1000), summary.ByType[string(DiscountTypePercentage)])
	assert.Equal(t, int64(500), summary.ByType[string(DiscountTypeFixedAmount)])
}
