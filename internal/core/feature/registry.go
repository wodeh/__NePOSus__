package feature

import "context"

// BusinessProfile defines the features and modules available for a tenant.
type BusinessProfile struct {
	TenantID string   `json:"tenant_id"`
	Modules  []string `json:"modules"`
	Features map[string]bool `json:"features"`
}

// FeatureContext provides context for feature evaluation.
type FeatureContext struct {
	TenantID   string            `json:"tenant_id"`
	LocationID string            `json:"location_id,omitempty"`
	Params     map[string]interface{} `json:"params,omitempty"`
}

// Registry manages feature flags and business profiles.
type Registry interface {
	LoadProfile(ctx context.Context, tenantID string) (*BusinessProfile, error)
	IsModuleActive(module string) bool
	IsFeatureEnabled(featureKey string, ctx FeatureContext) bool
	GetActiveModules() []string
	ValidateDependencies() error
	ReloadProfile(ctx context.Context, tenantID string) error
}
