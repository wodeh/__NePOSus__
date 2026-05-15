package checkout

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransactionTypes(t *testing.T) {
	assert.Equal(t, TransactionType("sale"), TransactionTypeSale)
	assert.Equal(t, TransactionType("refund"), TransactionTypeRefund)
	assert.Equal(t, TransactionType("exchange"), TransactionTypeExchange)
}

func TestTransactionStatuses(t *testing.T) {
	assert.Equal(t, TransactionStatus("draft"), TransactionStatusDraft)
	assert.Equal(t, TransactionStatus("suspended"), TransactionStatusSuspended)
	assert.Equal(t, TransactionStatus("completed"), TransactionStatusCompleted)
	assert.Equal(t, TransactionStatus("voided"), TransactionStatusVoided)
}

func TestDiscountTypes(t *testing.T) {
	assert.Equal(t, DiscountType("percentage"), DiscountTypePercentage)
	assert.Equal(t, DiscountType("fixed_amount"), DiscountTypeFixedAmount)
	assert.Equal(t, DiscountType("buy_x_get_y"), DiscountTypeBuyXGetY)
}

func TestSuspendToken_IsExpired(t *testing.T) {
	token := SuspendToken{
		Token:     "test-token",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	assert.False(t, token.IsExpired())

	expiredToken := SuspendToken{
		Token:     "expired-token",
		ExpiresAt: time.Now().UTC().Add(-time.Hour),
	}
	assert.True(t, expiredToken.IsExpired())
}

func TestDefaultTransactionFilter(t *testing.T) {
	filter := DefaultTransactionFilter("tenant-1")

	assert.Equal(t, "tenant-1", filter.TenantID)
	assert.Equal(t, 20, filter.Limit)
	assert.Equal(t, 0, filter.Offset)
	assert.Equal(t, "created_at", filter.SortBy)
	assert.Equal(t, "desc", filter.SortOrder)
}

func TestTransaction_CalculateTotals(t *testing.T) {
	tx := &Transaction{
		Items: []TransactionItem{
			{
				ProductID:   "prod-1",
				ProductName: "Burger",
				Quantity:    2,
				UnitPrice:   850, // $8.50
				TaxRate:     8.5,
			},
			{
				ProductID:   "prod-2",
				ProductName: "Fries",
				Quantity:    1,
				UnitPrice:   450, // $4.50
				TaxRate:     8.5,
			},
		},
	}

	tx.CalculateTotals()

	// Subtotal: 2 * 850 + 1 * 450 = 1700 + 450 = 2150
	assert.Equal(t, int64(2150), tx.Subtotal)

	// Tax: 2150 * 0.085 = 182.75, rounded to 183
	assert.GreaterOrEqual(t, tx.TaxTotal, int64(180))
	assert.LessOrEqual(t, tx.TaxTotal, int64(190))

	// Grand total = 2150 + 183 = 2333
	expectedGrand := tx.Subtotal + tx.TaxTotal
	assert.Equal(t, expectedGrand, tx.GrandTotal)
}

func TestTransaction_CalculateTotals_WithDiscounts(t *testing.T) {
	tx := &Transaction{
		Items: []TransactionItem{
			{
				ProductID:   "prod-1",
				ProductName: "Burger",
				Quantity:    2,
				UnitPrice:   850,
				DiscountAmt: 100, // $1.00 discount
				TaxRate:     8.5,
			},
		},
	}

	tx.CalculateTotals()

	// Subtotal: 2 * 850 = 1700
	assert.Equal(t, int64(1700), tx.Subtotal)

	// Discount: 100
	assert.Equal(t, int64(100), tx.DiscountTotal)

	// Tax on (1700 - 100) = 1600 * 0.085 = 136
	assert.Equal(t, int64(136), tx.TaxTotal)

	// Grand total = 1700 - 100 + 136 = 1736
	assert.Equal(t, int64(1736), tx.GrandTotal)
}

func TestTransaction_CalculateTotals_WithReturnedItems(t *testing.T) {
	tx := &Transaction{
		Items: []TransactionItem{
			{
				ProductID:   "prod-1",
				ProductName: "Burger",
				Quantity:    2,
				UnitPrice:   850,
				TaxRate:     8.5,
				IsReturned:  true,
			},
			{
				ProductID:   "prod-2",
				ProductName: "Fries",
				Quantity:    1,
				UnitPrice:   450,
				TaxRate:     8.5,
				IsReturned:  false,
			},
		},
	}

	tx.CalculateTotals()

	// Only the fries should count
	assert.Equal(t, int64(450), tx.Subtotal)
	assert.Greater(t, tx.GrandTotal, int64(450))
}

func TestPaymentInfo(t *testing.T) {
	now := time.Now().UTC()
	payment := PaymentInfo{
		ID:          "pay-1",
		Method:      "card",
		Amount:      10000,
		Status:      "completed",
		Gateway:     "stripe",
		CardLast4:   "4242",
		CardBrand:   "visa",
		ProcessedAt: &now,
	}

	assert.Equal(t, "pay-1", payment.ID)
	assert.Equal(t, "card", payment.Method)
	assert.Equal(t, int64(10000), payment.Amount)
	assert.Equal(t, "completed", payment.Status)
}

func TestTransactionItem_WithModifiers(t *testing.T) {
	item := TransactionItem{
		ID:          "item-1",
		ProductID:   "prod-1",
		ProductName: "Custom Pizza",
		Quantity:    1,
		UnitPrice:   1200,
		Modifiers: []ItemModifier{
			{ID: "mod-1", Name: "Extra Cheese", Price: 150, Quantity: 1, GroupID: "toppings"},
			{ID: "mod-2", Name: "Pepperoni", Price: 200, Quantity: 1, GroupID: "toppings"},
		},
	}

	assert.Len(t, item.Modifiers, 2)
	assert.Equal(t, "Extra Cheese", item.Modifiers[0].Name)
	assert.Equal(t, int64(150), item.Modifiers[0].Price)
}

func TestVoidRequest(t *testing.T) {
	req := VoidRequest{
		TransactionID: "tx-1",
		Reason:        "Customer changed their mind",
		VoidedBy:      "user-1",
	}

	assert.Equal(t, "tx-1", req.TransactionID)
	assert.Equal(t, "Customer changed their mind", req.Reason)
	assert.Equal(t, "user-1", req.VoidedBy)
}

func TestTransactionStats(t *testing.T) {
	stats := TransactionStats{
		TotalTransactions: 100,
		TotalSales:        500000,
		TotalRefunds:      25000,
		TotalDiscounts:    15000,
		AverageOrderValue: 5000,
		VoidCount:         3,
	}

	assert.Equal(t, int64(100), stats.TotalTransactions)
	assert.Equal(t, int64(500000), stats.TotalSales)
	assert.Equal(t, int64(3), stats.VoidCount)
}

func TestAuditEntry(t *testing.T) {
	entry := AuditEntry{
		ID:            "audit-1",
		TransactionID: "tx-1",
		TenantID:      "tenant-1",
		Action:        "complete",
		ActorID:       "user-1",
		ActorRole:     "cashier",
		Details:       "Transaction completed successfully",
		IPAddress:     "192.168.1.1",
	}

	assert.Equal(t, "complete", entry.Action)
	assert.Equal(t, "user-1", entry.ActorID)
	assert.Equal(t, "cashier", entry.ActorRole)
}
