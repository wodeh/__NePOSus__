package middleware

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/nexus/pos/internal/db"
	"github.com/nexus/pos/internal/shared"
	"go.uber.org/zap"
)

// TenantExtractor extracts tenant information from the incoming request
// and stores it in the request context.  It validates the tenant
// against the registry and ensures the tenant schema exists.
func TenantExtractor(resolver *db.TenantResolver, pool *sql.DB, logger *zap.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()

		tenantID, schema, err := resolver.ResolveTenant(c)
		if err != nil {
			logger.Warn("tenant resolution failed",
				zap.String("host", c.Hostname()),
				zap.Error(err),
			)
			return shared.JSONError(c, err)
		}

		// Validate tenant exists and is active.
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		err = db.ValidateTenant(ctx, pool, tenantID)
		if err != nil {
			logger.Warn("tenant validation failed",
				zap.String("tenant_id", tenantID),
				zap.Error(err),
			)
			return shared.JSONError(c, err)
		}

		// Store tenant info in Fiber locals (fast retrieval within handlers).
		c.Locals(db.TenantCtxKey, tenantID)
		c.Locals(db.TenantSchemaCtxKey, schema)
		c.Locals(db.TenantInfoCtxKey, &db.TenantInfo{
			ID:         tenantID,
			SchemaName: schema,
		})

		// Also propagate to Go context for use in service layers.
		ctx = db.WithTenantSchema(c.UserContext(), schema)
		ctx = shared.WithTenantID(ctx, tenantID)
		c.SetUserContext(ctx)

		logger.Debug("tenant resolved",
			zap.String("tenant_id", tenantID),
			zap.String("schema", schema),
			zap.Duration("elapsed", time.Since(start)),
		)

		return c.Next()
	}
}

// RequireTenant ensures that a tenant has been resolved by a previous
// middleware.  It returns 403 if no tenant is present.
func RequireTenant() fiber.Handler {
	return func(c *fiber.Ctx) error {
		tenantID, ok := c.Locals(db.TenantCtxKey).(string)
		if !ok || tenantID == "" {
			return shared.JSONForbidden(c, "tenant identifier is required")
		}
		return c.Next()
	}
}

// TenantID returns the resolved tenant ID from the Fiber context.
// It returns an empty string if no tenant is present.
func TenantID(c *fiber.Ctx) string {
	v, _ := c.Locals(db.TenantCtxKey).(string)
	return v
}

// TenantSchema returns the resolved tenant schema from the Fiber context.
func TenantSchema(c *fiber.Ctx) string {
	v, _ := c.Locals(db.TenantSchemaCtxKey).(string)
	return v
}

// TenantInfo returns the resolved tenant metadata from the Fiber context.
func TenantInfo(c *fiber.Ctx) *db.TenantInfo {
	v, _ := c.Locals(db.TenantInfoCtxKey).(*db.TenantInfo)
	return v
}

// TenantFromContext is a convenience wrapper for service-layer code that
// needs the tenant ID from a Go context.
func TenantFromContext(ctx context.Context) (string, bool) {
	return shared.TenantIDFromContext(ctx)
}

// IsSuperTenant returns true if the tenant ID matches the super-admin
// tenant identifier.  Super-tenant requests bypass some tenant-level
// restrictions for cross-tenant operations.
func IsSuperTenant(tenantID string) bool {
	return strings.EqualFold(tenantID, "super") || strings.EqualFold(tenantID, "admin")
}

// SuperTenantGuard allows the request only if the tenant is the super tenant.
func SuperTenantGuard() fiber.Handler {
	return func(c *fiber.Ctx) error {
		tenantID := TenantID(c)
		if !IsSuperTenant(tenantID) {
			return shared.JSONForbidden(c, "this endpoint is restricted to super-tenant access")
		}
		return c.Next()
	}
}
