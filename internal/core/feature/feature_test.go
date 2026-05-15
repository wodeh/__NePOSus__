package feature

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFeatureContext(t *testing.T) {
	ctx := FeatureContext{
		UserID:   "user-1",
		OutletID: "outlet-1",
		Roles:    []string{"cashier", "manager"},
	}

	assert.Equal(t, "user-1", ctx.UserID)
	assert.Equal(t, "outlet-1", ctx.OutletID)
	assert.Len(t, ctx.Roles, 2)
}

func TestIsValidBusinessType(t *testing.T) {
	assert.True(t, IsValidBusinessType("restaurant"))
	assert.True(t, IsValidBusinessType("retail"))
	assert.True(t, IsValidBusinessType("hospitality"))
	assert.True(t, IsValidBusinessType("service"))
	assert.True(t, IsValidBusinessType("generic"))
	assert.False(t, IsValidBusinessType("invalid"))
	assert.False(t, IsValidBusinessType(""))
}

func TestBusinessProfile(t *testing.T) {
	profile := BusinessProfile{
		TenantID:      "tenant-1",
		BusinessType:  "restaurant",
		ActiveModules: []string{"core", "restaurant"},
		Features:      DefaultFeatureConfig(),
	}

	assert.Equal(t, "tenant-1", profile.TenantID)
	assert.Equal(t, "restaurant", profile.BusinessType)
	assert.True(t, profile.Features.OfflineMode)
	assert.False(t, profile.Features.GiftCards)
}

func TestDefaultFeatureConfig(t *testing.T) {
	cfg := DefaultFeatureConfig()

	assert.True(t, cfg.OfflineMode)
	assert.True(t, cfg.InventoryTracking)
	assert.True(t, cfg.SplitPayments)
	assert.True(t, cfg.Modifiers)
	assert.False(t, cfg.GiftCards)
	assert.False(t, cfg.CustomerLoyalty)
}
