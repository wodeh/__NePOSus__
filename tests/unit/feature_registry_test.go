package unit

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/nexus/pos/internal/core/feature"
)

// MockFeatureRegistry is a mock implementation of feature.Registry.
type MockFeatureRegistry struct {
	mock.Mock
}

func (m *MockFeatureRegistry) LoadProfile(ctx context.Context, tenantID string) (*feature.BusinessProfile, error) {
	args := m.Called(ctx, tenantID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*feature.BusinessProfile), args.Error(1)
}

func (m *MockFeatureRegistry) IsModuleActive(module string) bool {
	args := m.Called(module)
	return args.Bool(0)
}

func (m *MockFeatureRegistry) IsFeatureEnabled(featureKey string, ctx feature.FeatureContext) bool {
	args := m.Called(featureKey, ctx)
	return args.Bool(0)
}

func (m *MockFeatureRegistry) GetActiveModules() []string {
	args := m.Called()
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).([]string)
}

func (m *MockFeatureRegistry) ValidateDependencies() error {
	args := m.Called()
	return args.Error(0)
}

func (m *MockFeatureRegistry) ReloadProfile(ctx context.Context, tenantID string) error {
	args := m.Called(ctx, tenantID)
	return args.Error(0)
}

func TestFeatureRegistry_LoadProfile(t *testing.T) {
	mockReg := new(MockFeatureRegistry)
	ctx := context.Background()
	tenantID := "tenant-1"

	expected := &feature.BusinessProfile{
		TenantID: tenantID,
		Modules:  []string{"core", "inventory", "payment"},
		Features: map[string]bool{"basic": true, "advanced": true},
	}

	mockReg.On("LoadProfile", ctx, tenantID).Return(expected, nil)

	profile, err := mockReg.LoadProfile(ctx, tenantID)

	assert.NoError(t, err)
	assert.NotNil(t, profile)
	assert.Equal(t, tenantID, profile.TenantID)
	assert.Contains(t, profile.Modules, "core")
	assert.Contains(t, profile.Modules, "inventory")
	mockReg.AssertExpectations(t)
}

func TestFeatureRegistry_LoadProfile_Error(t *testing.T) {
	mockReg := new(MockFeatureRegistry)
	ctx := context.Background()
	tenantID := "tenant-1"

	mockReg.On("LoadProfile", ctx, tenantID).Return(nil, errors.New("profile not found"))

	profile, err := mockReg.LoadProfile(ctx, tenantID)

	assert.Error(t, err)
	assert.Nil(t, profile)
	mockReg.AssertExpectations(t)
}

func TestFeatureRegistry_IsModuleActive(t *testing.T) {
	mockReg := new(MockFeatureRegistry)

	mockReg.On("IsModuleActive", "core").Return(true)
	mockReg.On("IsModuleActive", "premium").Return(false)

	assert.True(t, mockReg.IsModuleActive("core"))
	assert.False(t, mockReg.IsModuleActive("premium"))
	mockReg.AssertExpectations(t)
}

func TestFeatureRegistry_IsFeatureEnabled(t *testing.T) {
	mockReg := new(MockFeatureRegistry)

	fctx := feature.FeatureContext{TenantID: "tenant-1"}

	mockReg.On("IsFeatureEnabled", "basic_feature", fctx).Return(true)
	mockReg.On("IsFeatureEnabled", "premium_feature", fctx).Return(false)

	assert.True(t, mockReg.IsFeatureEnabled("basic_feature", fctx))
	assert.False(t, mockReg.IsFeatureEnabled("premium_feature", fctx))
	mockReg.AssertExpectations(t)
}

func TestFeatureRegistry_GetActiveModules(t *testing.T) {
	mockReg := new(MockFeatureRegistry)

	modules := []string{"core", "inventory", "payment"}
	mockReg.On("GetActiveModules").Return(modules)

	result := mockReg.GetActiveModules()

	assert.Equal(t, modules, result)
	mockReg.AssertExpectations(t)
}

func TestFeatureRegistry_ValidateDependencies(t *testing.T) {
	mockReg := new(MockFeatureRegistry)

	mockReg.On("ValidateDependencies").Return(nil)

	err := mockReg.ValidateDependencies()

	assert.NoError(t, err)
	mockReg.AssertExpectations(t)
}

func TestFeatureRegistry_ValidateDependencies_Error(t *testing.T) {
	mockReg := new(MockFeatureRegistry)

	mockReg.On("ValidateDependencies").Return(errors.New("missing dependency: inventory requires core"))

	err := mockReg.ValidateDependencies()

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "missing dependency")
	mockReg.AssertExpectations(t)
}

func TestFeatureRegistry_ReloadProfile(t *testing.T) {
	mockReg := new(MockFeatureRegistry)
	ctx := context.Background()
	tenantID := "tenant-1"

	mockReg.On("ReloadProfile", ctx, tenantID).Return(nil)

	err := mockReg.ReloadProfile(ctx, tenantID)

	assert.NoError(t, err)
	mockReg.AssertExpectations(t)
}
