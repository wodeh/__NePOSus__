package middleware

import (
	"github.com/gofiber/fiber/v2"
	"github.com/nexus/pos/internal/shared"
)

// ---------------------------------------------------------------------------
// RBAC Middleware — Role-Based Access Control
//
// The system defines 8 roles (from shared.Role):
//   - super_admin : Full system access across all tenants.
//   - admin       : Full tenant administration.
//   - manager     : Operational management (transactions, reports).
//   - cashier     : POS operations, shift management.
//   - waiter      : Order taking, table management.
//   - kitchen     : Kitchen display system, inventory viewing.
//   - inventory   : Inventory management.
//   - readonly    : View-only access.
//
// Each middleware in this file returns a fiber.Handler that checks the
// authenticated user's role against the required permission set and
// returns 403 Forbidden when the check fails.
// ---------------------------------------------------------------------------

// RequirePermission checks that the authenticated user has the given
// permission.  It first verifies the claims are present, then delegates
// to the shared.HasPermission helper.
func RequirePermission(perm shared.Permission) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims, ok := ClaimsFromFiber(c)
		if !ok || claims == nil {
			return shared.JSONForbidden(c, "authentication required to access this resource")
		}

		// Super-admin bypasses all permission checks.
		if claims.Role == shared.RoleSuperAdmin {
			return c.Next()
		}

		if !shared.HasPermission(claims.Role, perm) {
			return shared.JSONForbidden(c,
				string("you need permission \""+perm+"\" to perform this action"))
		}

		return c.Next()
	}
}

// RequireAnyPermission checks that the user has at least one of the
// provided permissions.
func RequireAnyPermission(perms ...shared.Permission) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims, ok := ClaimsFromFiber(c)
		if !ok || claims == nil {
			return shared.JSONForbidden(c, "authentication required to access this resource")
		}

		if claims.Role == shared.RoleSuperAdmin {
			return c.Next()
		}

		for _, perm := range perms {
			if shared.HasPermission(claims.Role, perm) {
				return c.Next()
			}
		}

		return shared.JSONForbidden(c, "you do not have permission to perform this action")
	}
}

// RequireAllPermissions checks that the user has every one of the
// provided permissions.
func RequireAllPermissions(perms ...shared.Permission) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims, ok := ClaimsFromFiber(c)
		if !ok || claims == nil {
			return shared.JSONForbidden(c, "authentication required to access this resource")
		}

		if claims.Role == shared.RoleSuperAdmin {
			return c.Next()
		}

		missing := make([]string, 0)
		for _, perm := range perms {
			if !shared.HasPermission(claims.Role, perm) {
				missing = append(missing, string(perm))
			}
		}

		if len(missing) > 0 {
			return shared.JSONForbidden(c,
				"missing required permissions")
		}

		return c.Next()
	}
}

// RequireRole restricts access to users with one of the specified roles.
func RequireRole(roles ...shared.Role) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims, ok := ClaimsFromFiber(c)
		if !ok || claims == nil {
			return shared.JSONForbidden(c, "authentication required to access this resource")
		}

		for _, role := range roles {
			if claims.Role == role {
				return c.Next()
			}
		}

		return shared.JSONForbidden(c, "your role is not authorised for this resource")
	}
}

// RequireRoleLevel restricts access to users whose role level is
// greater than or equal to the minimum required role.  This uses the
// role hierarchy defined in shared.RoleHierarchy.
func RequireRoleLevel(minRole shared.Role) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims, ok := ClaimsFromFiber(c)
		if !ok || claims == nil {
			return shared.JSONForbidden(c, "authentication required to access this resource")
		}

		userLevel, ok1 := shared.RoleHierarchy[claims.Role]
		minLevel, ok2 := shared.RoleHierarchy[minRole]
		if !ok1 || !ok2 {
			return shared.JSONForbidden(c, "invalid role configuration")
		}

		if userLevel < minLevel {
			return shared.JSONForbidden(c, "your role does not meet the required level for this resource")
		}

		return c.Next()
	}
}

// SuperAdminOnly restricts access to the super_admin role exclusively.
func SuperAdminOnly() fiber.Handler {
	return RequireRole(shared.RoleSuperAdmin)
}

// AdminOrAbove restricts access to admin and super_admin roles.
func AdminOrAbove() fiber.Handler {
	return RequireRole(shared.RoleSuperAdmin, shared.RoleAdmin)
}

// ManagerOrAbove restricts access to manager, admin and super_admin.
func ManagerOrAbove() fiber.Handler {
	return RequireRole(shared.RoleSuperAdmin, shared.RoleAdmin, shared.RoleManager)
}

// TransactionAccess middleware: cashier, waiter, manager, admin, super_admin.
func TransactionAccess() fiber.Handler {
	return RequireAnyPermission(
		shared.PermTransactionCreate,
		shared.PermTransactionRead,
		shared.PermTransactionVoid,
		shared.PermTransactionRefund,
	)
}

// ProductAccess middleware: inventory, cashier, manager, admin, super_admin.
func ProductAccess() fiber.Handler {
	return RequireAnyPermission(
		shared.PermProductRead,
		shared.PermProductCreate,
		shared.PermProductUpdate,
	)
}

// InventoryAccess middleware: inventory, manager, admin, super_admin.
func InventoryAccess() fiber.Handler {
	return RequireAnyPermission(
		shared.PermInventoryRead,
		shared.PermInventoryAdjust,
		shared.PermInventoryTransfer,
	)
}

// CustomerAccess middleware: cashier, waiter, manager, admin, super_admin.
func CustomerAccess() fiber.Handler {
	return RequireAnyPermission(
		shared.PermCustomerRead,
		shared.PermCustomerCreate,
		shared.PermCustomerUpdate,
	)
}

// EmployeeAccess middleware: admin, super_admin.
func EmployeeAccess() fiber.Handler {
	return RequireAnyPermission(
		shared.PermEmployeeRead,
		shared.PermEmployeeCreate,
		shared.PermEmployeeUpdate,
		shared.PermEmployeeDelete,
	)
}

// ShiftAccess middleware: cashier, manager, admin, super_admin.
func ShiftAccess() fiber.Handler {
	return RequireAnyPermission(
		shared.PermShiftOpen,
		shared.PermShiftClose,
		shared.PermShiftManage,
	)
}

// ReportAccess middleware: manager, admin, super_admin, readonly.
func ReportAccess() fiber.Handler {
	return RequireAnyPermission(
		shared.PermReportRead,
		shared.PermReportExport,
	)
}

// AdminAccess middleware: admin, super_admin.
func AdminAccess() fiber.Handler {
	return RequireAnyPermission(
		shared.PermAdminSettings,
		shared.PermAdminBilling,
		shared.PermAdminUsers,
		shared.PermAdminTenants,
	)
}

// PMSAccess middleware: manager, admin, super_admin.
func PMSAccess() fiber.Handler {
	return RequireAnyPermission(
		shared.PermPMSRead,
		shared.PermPMSWrite,
		shared.PermPMSPost,
	)
}

// IsSuperAdmin returns true if the Fiber context carries a super_admin claim.
func IsSuperAdmin(c *fiber.Ctx) bool {
	claims, ok := ClaimsFromFiber(c)
	return ok && claims != nil && claims.Role == shared.RoleSuperAdmin
}

// CurrentRole returns the authenticated user's role from the Fiber context.
// Returns an empty string if no authentication is present.
func CurrentRole(c *fiber.Ctx) shared.Role {
	claims, ok := ClaimsFromFiber(c)
	if !ok || claims == nil {
		return ""
	}
	return claims.Role
}

// CurrentUserID returns the authenticated user's ID from the Fiber context.
// Returns an empty string if no authentication is present.
func CurrentUserID(c *fiber.Ctx) string {
	return UserIDFromFiber(c)
}
