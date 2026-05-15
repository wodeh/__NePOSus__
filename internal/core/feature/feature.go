package feature

import "context"

// Registry defines the interface for feature and module management.
// It provides methods to load business profiles, check module/feature
// availability, and validate module dependencies.
type Registry interface {
	// LoadProfile loads the business profile for a tenant from cache or DB.
	LoadProfile(ctx context.Context, tenantID string) (*BusinessProfile, error)
	// IsModuleActive reports whether a module is currently active.
	IsModuleActive(module string) bool
	// IsFeatureEnabled reports whether a feature is enabled for the given context.
	IsFeatureEnabled(featureKey string, ctx FeatureContext) bool
	// GetFeatureConfig returns the raw configuration for a feature.
	GetFeatureConfig(featureKey string) interface{}
	// GetActiveModules returns all currently active module names.
	GetActiveModules() []string
	// GetBusinessType returns the current business type.
	GetBusinessType() string
	// ValidateDependencies validates that all module dependencies are satisfied.
	ValidateDependencies() error
	// ReloadProfile forces a cache invalidation and reloads the profile from DB.
	ReloadProfile(ctx context.Context, tenantID string) error
}

// FeatureContext provides contextual information for feature flag evaluation.
// Features can be gated by user, outlet, or role.
type FeatureContext struct {
	UserID   string
	OutletID string
	Roles    []string
}

// BusinessProfile represents the complete feature and configuration profile
// for a tenant's POS system.
type BusinessProfile struct {
	TenantID      string            `json:"tenant_id"`
	BusinessType  string            `json:"business_type"`
	ActiveModules []string          `json:"active_modules"`
	Features      FeatureConfig     `json:"features"`
	PMSConfig     *PMSConfig        `json:"pms_config,omitempty"`
	Hardware      HardwareProfile   `json:"hardware"`
	Integrations  IntegrationConfig `json:"integrations"`
	Branding      BrandingConfig    `json:"branding"`
}

// ValidBusinessTypes lists all supported business verticals.
var ValidBusinessTypes = []string{
	"restaurant",
	"retail",
	"hospitality",
	"service",
	"generic",
}

// IsValidBusinessType checks if the given type is supported.
func IsValidBusinessType(businessType string) bool {
	for _, t := range ValidBusinessTypes {
		if t == businessType {
			return true
		}
	}
	return false
}
