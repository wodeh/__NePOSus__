package feature

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

// FeatureGuard returns a Fiber middleware handler that checks if a module
// is active and optionally if specific feature flags are enabled.
//
// Usage:
//
//	app.Get("/kitchen", FeatureGuard("kitchen_display"), kitchenHandler)
//	app.Get("/reports", FeatureGuard("core", "advanced_reporting"), reportsHandler)
func FeatureGuard(module string, features ...string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		// Get the registry from context (injected during app setup)
		registry, ok := c.Locals("feature_registry").(Registry)
		if !ok {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"success": false,
				"error":   "Feature registry not available",
			})
		}

		// Check if the required module is active
		if !registry.IsModuleActive(module) {
			logger, _ := c.Locals("logger").(*zap.Logger)
			if logger != nil {
				logger.Warn("module access denied",
					zap.String("module", module),
					zap.String("path", c.Path()),
					zap.String("ip", c.IP()),
				)
			}
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"success": false,
				"error":   "Module not active: " + module,
				"code":    "MODULE_INACTIVE",
			})
		}

		// Check additional feature flags if specified
		if len(features) > 0 {
			ctx := extractFeatureContext(c)
			for _, featureKey := range features {
				if !registry.IsFeatureEnabled(featureKey, ctx) {
					logger, _ := c.Locals("logger").(*zap.Logger)
					if logger != nil {
						logger.Warn("feature access denied",
							zap.String("feature", featureKey),
							zap.String("path", c.Path()),
							zap.String("user_id", ctx.UserID),
						)
					}
					return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
						"success": false,
						"error":   "Feature not enabled: " + featureKey,
						"code":    "FEATURE_DISABLED",
					})
				}
			}
		}

		return c.Next()
	}
}

// RequireBusinessType returns middleware that only allows requests
// for tenants with the specified business type.
func RequireBusinessType(businessType string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		registry, ok := c.Locals("feature_registry").(Registry)
		if !ok {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"success": false,
				"error":   "Feature registry not available",
			})
		}

		if !strings.EqualFold(registry.GetBusinessType(), businessType) {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"success": false,
				"error":   "This feature is not available for your business type",
				"code":    "WRONG_BUSINESS_TYPE",
			})
		}

		return c.Next()
	}
}

// RequireModules returns middleware that requires ALL of the specified
// modules to be active.
func RequireModules(modules ...string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		registry, ok := c.Locals("feature_registry").(Registry)
		if !ok {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"success": false,
				"error":   "Feature registry not available",
			})
		}

		for _, module := range modules {
			if !registry.IsModuleActive(module) {
				return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
					"success": false,
					"error":   "Required module not active: " + module,
					"code":    "MODULE_REQUIRED",
				})
			}
		}

		return c.Next()
	}
}

// extractFeatureContext extracts user context from the Fiber request
// for feature flag evaluation.
func extractFeatureContext(c *fiber.Ctx) FeatureContext {
	ctx := FeatureContext{}

	// Extract user ID from JWT context (set by auth middleware)
	if userID, ok := c.Locals("user_id").(string); ok {
		ctx.UserID = userID
	}

	// Extract outlet ID from context or header
	if outletID, ok := c.Locals("outlet_id").(string); ok {
		ctx.OutletID = outletID
	} else {
		ctx.OutletID = c.Get("X-Outlet-ID")
	}

	// Extract roles from JWT context
	if roles, ok := c.Locals("roles").([]string); ok {
		ctx.Roles = roles
	}

	return ctx
}
