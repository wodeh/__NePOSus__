package feature

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const (
	defaultCacheTTL = 60 * time.Second
	cacheKeyPrefix  = "feature:profile:"
	lockKeyPrefix   = "feature:lock:"
	lockTTL         = 10 * time.Second
)

// ErrProfileNotFound is returned when no business profile exists for a tenant.
var ErrProfileNotFound = errors.New("business profile not found for tenant")

// ErrInvalidTenantID is returned when the tenant ID is empty or invalid.
var ErrInvalidTenantID = errors.New("invalid tenant ID")

// Service implements the Registry interface using Redis for L1 cache
// and PostgreSQL for persistent storage.
type Service struct {
	redis      *redis.Client
	db         *sql.DB
	logger     *zap.Logger
	graph      *DependencyGraph
	cacheTTL   time.Duration

	// in-memory cache for the currently loaded profile
	mu       sync.RWMutex
	profile  *BusinessProfile
	loadedAt time.Time
}

// NewService creates a new feature registry service.
func NewService(redisClient *redis.Client, db *sql.DB, logger *zap.Logger) (*Service, error) {
	if redisClient == nil {
		return nil, errors.New("redis client is required")
	}
	if db == nil {
		return nil, errors.New("database connection is required")
	}
	if logger == nil {
		logger = zap.NewNop()
	}

	graph := NewDependencyGraph()
	if err := RegisterWellKnownModules(graph); err != nil {
		return nil, fmt.Errorf("failed to register well-known modules: %w", err)
	}

	return &Service{
		redis:    redisClient,
		db:       db,
		logger:   logger,
		graph:    graph,
		cacheTTL: defaultCacheTTL,
	}, nil
}

// LoadProfile loads the business profile for a tenant.
// It checks the in-memory cache first, then Redis, then falls back to PostgreSQL.
func (s *Service) LoadProfile(ctx context.Context, tenantID string) (*BusinessProfile, error) {
	if strings.TrimSpace(tenantID) == "" {
		return nil, ErrInvalidTenantID
	}

	// Check in-memory cache
	s.mu.RLock()
	if s.profile != nil && s.profile.TenantID == tenantID && time.Since(s.loadedAt) < s.cacheTTL {
		prof := *s.profile
		s.mu.RUnlock()
		s.logger.Debug("profile loaded from in-memory cache", zap.String("tenant_id", tenantID))
		return &prof, nil
	}
	s.mu.RUnlock()

	// Check Redis cache
	cacheKey := cacheKeyPrefix + tenantID
	cached, err := s.redis.Get(ctx, cacheKey).Result()
	if err == nil && cached != "" {
		var profile BusinessProfile
		if err := json.Unmarshal([]byte(cached), &profile); err == nil {
			s.mu.Lock()
			s.profile = &profile
			s.loadedAt = time.Now()
			s.mu.Unlock()
			s.logger.Debug("profile loaded from Redis cache", zap.String("tenant_id", tenantID))
			return &profile, nil
		}
		s.logger.Warn("failed to unmarshal cached profile, falling back to DB", zap.Error(err))
	} else if !errors.Is(err, redis.Nil) {
		s.logger.Warn("redis get failed, falling back to DB", zap.Error(err))
	}

	// Load from PostgreSQL
	profile, err := s.loadProfileFromDB(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	// Validate dependencies
	if err := s.graph.ValidateDependencies(profile.ActiveModules); err != nil {
		s.logger.Warn("module dependency validation failed",
			zap.String("tenant_id", tenantID),
			zap.Error(err),
		)
		// Don't fail loading; log the issue and continue
	}

	// Cache in Redis
	profileJSON, err := json.Marshal(profile)
	if err != nil {
		s.logger.Error("failed to marshal profile for caching", zap.Error(err))
	} else {
		if err := s.redis.Set(ctx, cacheKey, string(profileJSON), s.cacheTTL).Err(); err != nil {
			s.logger.Warn("failed to cache profile in Redis", zap.Error(err))
		}
	}

	// Cache in memory
	s.mu.Lock()
	s.profile = profile
	s.loadedAt = time.Now()
	s.mu.Unlock()

	s.logger.Info("profile loaded from database",
		zap.String("tenant_id", tenantID),
		zap.Strings("active_modules", profile.ActiveModules),
	)

	return profile, nil
}

// loadProfileFromDB loads the business profile from PostgreSQL.
func (s *Service) loadProfileFromDB(ctx context.Context, tenantID string) (*BusinessProfile, error) {
	query := `
		SELECT tenant_id, business_type, active_modules, features,
		       pms_config, hardware_profile, integrations, branding
		FROM business_profiles
		WHERE tenant_id = $1
	`

	var profile BusinessProfile
	var activeModulesJSON, featuresJSON, pmsJSON, hardwareJSON, integrationsJSON, brandingJSON sql.NullString

	err := s.db.QueryRowContext(ctx, query, tenantID).Scan(
		&profile.TenantID,
		&profile.BusinessType,
		&activeModulesJSON,
		&featuresJSON,
		&pmsJSON,
		&hardwareJSON,
		&integrationsJSON,
		&brandingJSON,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrProfileNotFound
		}
		return nil, fmt.Errorf("failed to load profile from database: %w", err)
	}

	// Unmarshal JSON fields
	if activeModulesJSON.Valid && activeModulesJSON.String != "" {
		if err := json.Unmarshal([]byte(activeModulesJSON.String), &profile.ActiveModules); err != nil {
			s.logger.Warn("failed to unmarshal active_modules", zap.Error(err))
			profile.ActiveModules = []string{"core"}
		}
	} else {
		profile.ActiveModules = []string{"core"}
	}

	if featuresJSON.Valid && featuresJSON.String != "" {
		if err := json.Unmarshal([]byte(featuresJSON.String), &profile.Features); err != nil {
			s.logger.Warn("failed to unmarshal features", zap.Error(err))
			profile.Features = DefaultFeatureConfig()
		}
	} else {
		profile.Features = DefaultFeatureConfig()
	}

	if pmsJSON.Valid && pmsJSON.String != "" {
		var pms PMSConfig
		if err := json.Unmarshal([]byte(pmsJSON.String), &pms); err == nil {
			profile.PMSConfig = &pms
		}
	}

	if hardwareJSON.Valid && hardwareJSON.String != "" {
		if err := json.Unmarshal([]byte(hardwareJSON.String), &profile.Hardware); err != nil {
			s.logger.Warn("failed to unmarshal hardware profile", zap.Error(err))
		}
	}

	if integrationsJSON.Valid && integrationsJSON.String != "" {
		if err := json.Unmarshal([]byte(integrationsJSON.String), &profile.Integrations); err != nil {
			s.logger.Warn("failed to unmarshal integrations", zap.Error(err))
		}
	}

	if brandingJSON.Valid && brandingJSON.String != "" {
		if err := json.Unmarshal([]byte(brandingJSON.String), &profile.Branding); err != nil {
			s.logger.Warn("failed to unmarshal branding", zap.Error(err))
		}
	}

	return &profile, nil
}

// IsModuleActive reports whether a module is active on the currently loaded profile.
func (s *Service) IsModuleActive(module string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.profile == nil {
		return false
	}

	for _, m := range s.profile.ActiveModules {
		if m == module {
			return true
		}
	}
	return false
}

// IsFeatureEnabled reports whether a feature is enabled.
// It supports context-aware gating by roles, user, or outlet.
func (s *Service) IsFeatureEnabled(featureKey string, ctx FeatureContext) bool {
	s.mu.RLock()
	profile := s.profile
	s.mu.RUnlock()

	if profile == nil {
		return false
	}

	enabled := s.checkFeatureFlag(profile, featureKey)
	if !enabled {
		return false
	}

	// Role-based gating for admin-only features
	adminOnlyFeatures := map[string]bool{
		"advanced_reporting": true,
		"multi_location":     true,
		"employee_scheduling": true,
		"purchase_ordering":  true,
	}

	if adminOnlyFeatures[featureKey] {
		hasAdminRole := false
		for _, role := range ctx.Roles {
			if strings.EqualFold(role, "admin") || strings.EqualFold(role, "owner") || strings.EqualFold(role, "manager") {
				hasAdminRole = true
				break
			}
		}
		if !hasAdminRole {
			return false
		}
	}

	return true
}

// checkFeatureFlag looks up the feature flag value in the FeatureConfig.
func (s *Service) checkFeatureFlag(profile *BusinessProfile, featureKey string) bool {
	switch featureKey {
	case "multi_currency":
		return profile.Features.MultiCurrency
	case "offline_mode":
		return profile.Features.OfflineMode
	case "advanced_reporting":
		return profile.Features.AdvancedReporting
	case "customer_loyalty":
		return profile.Features.CustomerLoyalty
	case "kitchen_display":
		return profile.Features.KitchenDisplay
	case "table_management":
		return profile.Features.TableManagement
	case "reservation_system":
		return profile.Features.ReservationSystem
	case "inventory_tracking":
		return profile.Features.InventoryTracking
	case "purchase_ordering":
		return profile.Features.PurchaseOrdering
	case "employee_scheduling":
		return profile.Features.EmployeeScheduling
	case "multi_location":
		return profile.Features.MultiLocation
	case "ecommerce_sync":
		return profile.Features.EcommerceSync
	case "gift_cards":
		return profile.Features.GiftCards
	case "split_payments":
		return profile.Features.SplitPayments
	case "open_tickets":
		return profile.Features.OpenTickets
	case "modifiers":
		return profile.Features.Modifiers
	case "combos":
		return profile.Features.Combos
	case "time_based_pricing":
		return profile.Features.TimeBasedPricing
	default:
		// Check vertical-specific features
		if profile.Features.Restaurant != nil {
			switch featureKey {
			case "table_layout":
				return profile.Features.Restaurant.TableLayoutEnabled
			case "course_management":
				return profile.Features.Restaurant.CourseManagement
			case "tip_pooling":
				return profile.Features.Restaurant.TipPooling
			}
		}
		if profile.Features.Retail != nil {
			switch featureKey {
			case "barcode_scanning":
				return profile.Features.Retail.BarcodeScanning
			case "size_color_matrix":
				return profile.Features.Retail.SizeColorMatrix
			case "serial_number_tracking":
				return profile.Features.Retail.SerialNumberTracking
			}
		}
		if profile.Features.Hospitality != nil {
			switch featureKey {
			case "room_charge_posting":
				return profile.Features.Hospitality.RoomChargePosting
			case "folio_splitting":
				return profile.Features.Hospitality.FolioSplitting
			case "night_audit":
				return profile.Features.Hospitality.NightAudit
			}
		}
	}

	return false
}

// GetFeatureConfig returns the raw configuration for a feature.
func (s *Service) GetFeatureConfig(featureKey string) interface{} {
	s.mu.RLock()
	profile := s.profile
	s.mu.RUnlock()

	if profile == nil {
		return nil
	}

	switch featureKey {
	case "pms_config":
		return profile.PMSConfig
	case "hardware":
		return profile.Hardware
	case "integrations":
		return profile.Integrations
	case "branding":
		return profile.Branding
	case "restaurant_features":
		return profile.Features.Restaurant
	case "retail_features":
		return profile.Features.Retail
	case "hospitality_features":
		return profile.Features.Hospitality
	case "service_features":
		return profile.Features.Service
	default:
		return s.checkFeatureFlag(profile, featureKey)
	}
}

// GetActiveModules returns all currently active module names.
func (s *Service) GetActiveModules() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.profile == nil {
		return nil
	}

	result := make([]string, len(s.profile.ActiveModules))
	copy(result, s.profile.ActiveModules)
	return result
}

// GetBusinessType returns the current business type.
func (s *Service) GetBusinessType() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.profile == nil {
		return ""
	}
	return s.profile.BusinessType
}

// ValidateDependencies validates that all module dependencies are satisfied
// for the currently loaded profile.
func (s *Service) ValidateDependencies() error {
	s.mu.RLock()
	profile := s.profile
	s.mu.RUnlock()

	if profile == nil {
		return errors.New("no profile loaded")
	}

	return s.graph.ValidateDependencies(profile.ActiveModules)
}

// ReloadProfile invalidates the cache and reloads the profile from the database.
func (s *Service) ReloadProfile(ctx context.Context, tenantID string) error {
	if strings.TrimSpace(tenantID) == "" {
		return ErrInvalidTenantID
	}

	// Acquire distributed lock to prevent concurrent reloads
	lockKey := lockKeyPrefix + tenantID
	acquired, err := s.redis.SetNX(ctx, lockKey, "1", lockTTL).Result()
	if err != nil {
		s.logger.Warn("failed to acquire reload lock", zap.Error(err))
		// Continue anyway - lock is advisory
	} else if !acquired {
		s.logger.Info("reload already in progress", zap.String("tenant_id", tenantID))
		return nil
	}
	defer func() {
		if err := s.redis.Del(ctx, lockKey).Err(); err != nil {
			s.logger.Warn("failed to release reload lock", zap.Error(err))
		}
	}()

	// Invalidate caches
	cacheKey := cacheKeyPrefix + tenantID
	if err := s.redis.Del(ctx, cacheKey).Err(); err != nil {
		s.logger.Warn("failed to invalidate Redis cache", zap.Error(err))
	}

	s.mu.Lock()
	if s.profile != nil && s.profile.TenantID == tenantID {
		s.profile = nil
		s.loadedAt = time.Time{}
	}
	s.mu.Unlock()

	// Reload from database
	_, err = s.LoadProfile(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("failed to reload profile: %w", err)
	}

	s.logger.Info("profile reloaded successfully", zap.String("tenant_id", tenantID))
	return nil
}

// SaveProfile persists a business profile to the database.
// This is primarily used during tenant onboarding or admin updates.
func (s *Service) SaveProfile(ctx context.Context, profile *BusinessProfile) error {
	if profile == nil {
		return errors.New("profile cannot be nil")
	}
	if strings.TrimSpace(profile.TenantID) == "" {
		return ErrInvalidTenantID
	}

	activeModulesJSON, err := json.Marshal(profile.ActiveModules)
	if err != nil {
		return fmt.Errorf("failed to marshal active modules: %w", err)
	}

	featuresJSON, err := json.Marshal(profile.Features)
	if err != nil {
		return fmt.Errorf("failed to marshal features: %w", err)
	}

	var pmsJSON []byte
	if profile.PMSConfig != nil {
		pmsJSON, err = json.Marshal(profile.PMSConfig)
		if err != nil {
			return fmt.Errorf("failed to marshal PMS config: %w", err)
		}
	}

	hardwareJSON, err := json.Marshal(profile.Hardware)
	if err != nil {
		return fmt.Errorf("failed to marshal hardware profile: %w", err)
	}

	integrationsJSON, err := json.Marshal(profile.Integrations)
	if err != nil {
		return fmt.Errorf("failed to marshal integrations: %w", err)
	}

	brandingJSON, err := json.Marshal(profile.Branding)
	if err != nil {
		return fmt.Errorf("failed to marshal branding: %w", err)
	}

	query := `
		INSERT INTO business_profiles (
			tenant_id, business_type, active_modules, features,
			pms_config, hardware_profile, integrations, branding, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (tenant_id) DO UPDATE SET
			business_type = EXCLUDED.business_type,
			active_modules = EXCLUDED.active_modules,
			features = EXCLUDED.features,
			pms_config = EXCLUDED.pms_config,
			hardware_profile = EXCLUDED.hardware_profile,
			integrations = EXCLUDED.integrations,
			branding = EXCLUDED.branding,
			updated_at = NOW()
	`

	_, err = s.db.ExecContext(ctx, query,
		profile.TenantID,
		profile.BusinessType,
		string(activeModulesJSON),
		string(featuresJSON),
		string(pmsJSON),
		string(hardwareJSON),
		string(integrationsJSON),
		string(brandingJSON),
	)
	if err != nil {
		return fmt.Errorf("failed to save profile: %w", err)
	}

	// Invalidate cache after save
	cacheKey := cacheKeyPrefix + profile.TenantID
	if err := s.redis.Del(ctx, cacheKey).Err(); err != nil {
		s.logger.Warn("failed to invalidate cache after save", zap.Error(err))
	}

	s.mu.Lock()
	if s.profile != nil && s.profile.TenantID == profile.TenantID {
		s.profile = nil
		s.loadedAt = time.Time{}
	}
	s.mu.Unlock()

	s.logger.Info("profile saved successfully",
		zap.String("tenant_id", profile.TenantID),
	)

	return nil
}
