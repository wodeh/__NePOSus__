// internal/core/employee/rbac.go
package employee

import (
	"fmt"
	"strings"
)

// PermissionMatrix maps each role to its permissions.
// A role inherits all permissions from roles below it in the hierarchy.
var PermissionMatrix = map[Role][]Permission{
	RoleCashier: {
		{Resource: "transactions", Action: "create"},
		{Resource: "transactions", Action: "read"},
		{Resource: "transactions", Action: "void"},
		{Resource: "products", Action: "read"},
		{Resource: "inventory", Action: "read"},
		{Resource: "customers", Action: "create"},
		{Resource: "customers", Action: "read"},
		{Resource: "shifts", Action: "create"},
		{Resource: "shifts", Action: "read"},
		{Resource: "shifts", Action: "update"},
		{Resource: "cash_movements", Action: "create"},
		{Resource: "cash_movements", Action: "read"},
		{Resource: "receipts", Action: "read"},
		{Resource: "receipts", Action: "print"},
	},
	RoleWaiter: {
		{Resource: "transactions", Action: "create"},
		{Resource: "transactions", Action: "read"},
		{Resource: "products", Action: "read"},
		{Resource: "inventory", Action: "read"},
		{Resource: "customers", Action: "create"},
		{Resource: "customers", Action: "read"},
		{Resource: "tables", Action: "read"},
		{Resource: "tables", Action: "update"},
		{Resource: "orders", Action: "create"},
		{Resource: "orders", Action: "read"},
		{Resource: "orders", Action: "update"},
	},
	RoleKitchenStaff: {
		{Resource: "orders", Action: "read"},
		{Resource: "orders", Action: "update"},
		{Resource: "inventory", Action: "read"},
		{Resource: "products", Action: "read"},
	},
	RoleAuditor: {
		{Resource: "transactions", Action: "read"},
		{Resource: "transactions", Action: "void"},
		{Resource: "shifts", Action: "read"},
		{Resource: "cash_movements", Action: "read"},
		{Resource: "reports", Action: "read"},
		{Resource: "audit_log", Action: "read"},
		{Resource: "employees", Action: "read"},
		{Resource: "inventory", Action: "read"},
		{Resource: "products", Action: "read"},
	},
	RoleShiftSupervisor: {
		{Resource: "transactions", Action: "create"},
		{Resource: "transactions", Action: "read"},
		{Resource: "transactions", Action: "update"},
		{Resource: "transactions", Action: "void"},
		{Resource: "transactions", Action: "approve"},
		{Resource: "products", Action: "read"},
		{Resource: "products", Action: "update"},
		{Resource: "inventory", Action: "read"},
		{Resource: "inventory", Action: "update"},
		{Resource: "customers", Action: "create"},
		{Resource: "customers", Action: "read"},
		{Resource: "customers", Action: "update"},
		{Resource: "employees", Action: "read"},
		{Resource: "shifts", Action: "create"},
		{Resource: "shifts", Action: "read"},
		{Resource: "shifts", Action: "update"},
		{Resource: "shifts", Action: "close"},
		{Resource: "cash_movements", Action: "create"},
		{Resource: "cash_movements", Action: "read"},
		{Resource: "cash_movements", Action: "approve"},
		{Resource: "discounts", Action: "create"},
		{Resource: "discounts", Action: "read"},
		{Resource: "discounts", Action: "apply"},
		{Resource: "reports", Action: "read"},
		{Resource: "refunds", Action: "create"},
		{Resource: "refunds", Action: "read"},
		{Resource: "refunds", Action: "approve"},
	},
	RoleLocationManager: {
		{Resource: "transactions", Action: "create"},
		{Resource: "transactions", Action: "read"},
		{Resource: "transactions", Action: "update"},
		{Resource: "transactions", Action: "delete"},
		{Resource: "transactions", Action: "void"},
		{Resource: "transactions", Action: "approve"},
		{Resource: "products", Action: "create"},
		{Resource: "products", Action: "read"},
		{Resource: "products", Action: "update"},
		{Resource: "products", Action: "delete"},
		{Resource: "inventory", Action: "create"},
		{Resource: "inventory", Action: "read"},
		{Resource: "inventory", Action: "update"},
		{Resource: "inventory", Action: "delete"},
		{Resource: "customers", Action: "create"},
		{Resource: "customers", Action: "read"},
		{Resource: "customers", Action: "update"},
		{Resource: "customers", Action: "delete"},
		{Resource: "employees", Action: "create"},
		{Resource: "employees", Action: "read"},
		{Resource: "employees", Action: "update"},
		{Resource: "employees", Action: "deactivate"},
		{Resource: "shifts", Action: "create"},
		{Resource: "shifts", Action: "read"},
		{Resource: "shifts", Action: "update"},
		{Resource: "shifts", Action: "delete"},
		{Resource: "shifts", Action: "close"},
		{Resource: "cash_movements", Action: "create"},
		{Resource: "cash_movements", Action: "read"},
		{Resource: "cash_movements", Action: "delete"},
		{Resource: "cash_movements", Action: "approve"},
		{Resource: "discounts", Action: "create"},
		{Resource: "discounts", Action: "read"},
		{Resource: "discounts", Action: "update"},
		{Resource: "discounts", Action: "delete"},
		{Resource: "discounts", Action: "apply"},
		{Resource: "reports", Action: "create"},
		{Resource: "reports", Action: "read"},
		{Resource: "reports", Action: "update"},
		{Resource: "reports", Action: "delete"},
		{Resource: "refunds", Action: "create"},
		{Resource: "refunds", Action: "read"},
		{Resource: "refunds", Action: "update"},
		{Resource: "refunds", Action: "delete"},
		{Resource: "refunds", Action: "approve"},
		{Resource: "settings", Action: "read"},
		{Resource: "settings", Action: "update"},
		{Resource: "categories", Action: "create"},
		{Resource: "categories", Action: "read"},
		{Resource: "categories", Action: "update"},
		{Resource: "categories", Action: "delete"},
	},
	RoleTenantAdmin: {
		{Resource: "*", Action: "*"}, // Full access
	},
	RoleSuperAdmin: {
		{Resource: "*", Action: "*"}, // Full access
	},
}

// RoleHierarchy defines the inheritance chain. Higher roles inherit from lower roles.
// Index 0 is the lowest role, last index is the highest.
var RoleHierarchy = [][]Role{
	{RoleKitchenStaff},
	{RoleWaiter},
	{RoleCashier},
	{RoleAuditor},
	{RoleShiftSupervisor},
	{RoleLocationManager},
	{RoleTenantAdmin},
	{RoleSuperAdmin},
}

// GetRolePermissions returns the effective permissions for a role including inherited ones.
func GetRolePermissions(role Role) []Permission {
	effective := make(map[string]bool)
	result := []Permission{}

	// Collect all roles this role inherits from
	inheritedRoles := GetInheritedRoles(role)

	for _, r := range inheritedRoles {
		perms := PermissionMatrix[r]
		for _, p := range perms {
			key := fmt.Sprintf("%s:%s", p.Resource, p.Action)
			if !effective[key] {
				effective[key] = true
				result = append(result, p)
			}
		}
	}

	return result
}

// GetInheritedRoles returns the role and all roles it inherits from.
func GetInheritedRoles(role Role) []Role {
	result := []Role{role}
	found := false

	for _, level := range RoleHierarchy {
		for _, r := range level {
			if r == role {
				found = true
				break
			}
		}
		if found {
			// Add all roles at this level and above
			for i := len(RoleHierarchy) - 1; i >= 0; i-- {
				for _, r := range RoleHierarchy[i] {
					// Only include if this role is at or above the current role's level
					if isRoleAtOrAbove(role, r) {
						// Avoid duplicates
						found := false
						for _, existing := range result {
							if existing == r {
								found = true
								break
							}
						}
						if !found {
							result = append(result, r)
						}
					}
				}
			}
			break
		}
	}

	return result
}

// isRoleAtOrAbove checks if checkRole is at the same level or above baseRole in the hierarchy.
func isRoleAtOrAbove(baseRole, checkRole Role) bool {
	baseIdx := -1
	checkIdx := -1
	for i, level := range RoleHierarchy {
		for _, r := range level {
			if r == baseRole {
				baseIdx = i
			}
			if r == checkRole {
				checkIdx = i
			}
		}
	}
	if baseIdx == -1 || checkIdx == -1 {
		return false
	}
	return checkIdx >= baseIdx
}

// CheckPermission checks if a role (with explicit permissions) has a specific permission.
// Explicit permissions on the employee override role defaults.
func CheckPermission(role Role, explicitPerms []Permission, resource, action string) bool {
	// Super admin and tenant admin have wildcard access
	if role == RoleSuperAdmin || role == RoleTenantAdmin {
		return true
	}

	// Check explicit permissions first
	for _, p := range explicitPerms {
		if matchesPermission(p, resource, action) {
			return true
		}
	}

	// Check role-based permissions including inherited ones
	allPerms := GetRolePermissions(role)
	for _, p := range allPerms {
		if matchesPermission(p, resource, action) {
			return true
		}
	}

	return false
}

// matchesPermission checks if a permission matches the requested resource and action.
// Supports wildcard matching.
func matchesPermission(p Permission, resource, action string) bool {
	// Wildcard resource
	if p.Resource == "*" {
		return p.Action == "*" || p.Action == action
	}
	// Exact resource match
	if p.Resource != resource {
		return false
	}
	// Wildcard action
	if p.Action == "*" {
		return true
	}
	return p.Action == action
}

// CheckPermissionError checks permission and returns an error if denied.
func CheckPermissionError(role Role, explicitPerms []Permission, resource, action string) error {
	if CheckPermission(role, explicitPerms, resource, action) {
		return nil
	}
	return fmt.Errorf("permission denied: %s:%s for role %s", resource, action, role)
}

// IsRoleHigherThan checks if roleA is higher than roleB in the hierarchy.
func IsRoleHigherThan(roleA, roleB Role) bool {
	idxA := -1
	idxB := -1
	for i, level := range RoleHierarchy {
		for _, r := range level {
			if r == roleA {
				idxA = i
			}
			if r == roleB {
				idxB = i
			}
		}
	}
	if idxA == -1 || idxB == -1 {
		return false
	}
	return idxA > idxB
}

// GetAssignableRoles returns roles that can be assigned by a given role.
func GetAssignableRoles(role Role) []Role {
	// A role can assign roles at or below its own level
	var result []Role
	found := false
	for _, level := range RoleHierarchy {
		for _, r := range level {
			if r == role {
				found = true
			}
			if found {
				result = append(result, level...)
				break
			}
		}
		if found {
			break
		}
	}
	return result
}

// GrantPermission grants an additional permission to a permission list.
func GrantPermission(perms []Permission, resource, action string) []Permission {
	for _, p := range perms {
		if p.Resource == resource && p.Action == action {
			return perms // Already exists
		}
	}
	return append(perms, Permission{Resource: resource, Action: action})
}

// RevokePermission removes a permission from a permission list.
func RevokePermission(perms []Permission, resource, action string) []Permission {
	result := make([]Permission, 0, len(perms))
	for _, p := range perms {
		if !(p.Resource == resource && p.Action == action) {
			result = append(result, p)
		}
	}
	return result
}

// NormalizeResource normalizes a resource name for consistent permission checking.
func NormalizeResource(resource string) string {
	return strings.ToLower(strings.TrimSpace(resource))
}

// NormalizeAction normalizes an action name for consistent permission checking.
func NormalizeAction(action string) string {
	return strings.ToLower(strings.TrimSpace(action))
}
