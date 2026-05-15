package auth

import (
	"time"
)

// User represents an authenticated user in the system.
type User struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenant_id"`
	Email        string     `json:"email"`
	Phone        string     `json:"phone"`
	FirstName    string     `json:"first_name"`
	LastName     string     `json:"last_name"`
	DisplayName  string     `json:"display_name"`
	Roles        []string   `json:"roles"`
	Permissions  []string   `json:"permissions"`
	Active       bool       `json:"active"`
	EmailVerified bool      `json:"email_verified"`
	PhoneVerified bool      `json:"phone_verified"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// Employee represents a staff member with POS access.
type Employee struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenant_id"`
	UserID       string     `json:"user_id"`
	EmployeeCode string     `json:"employee_code"`
	PINHash      string     `json:"-"` // never serialized
	Roles        []string   `json:"roles"`
	OutletIDs    []string   `json:"outlet_ids"`
	MaxDiscount  float64    `json:"max_discount"` // percentage, 0-100
	Active       bool       `json:"active"`
	LastClockIn  *time.Time `json:"last_clock_in,omitempty"`
	LastClockOut *time.Time `json:"last_clock_out,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// TokenPair contains both access and refresh tokens.
type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type"`
	ExpiresIn    int64     `json:"expires_in"`   // seconds
	ExpiresAt    time.Time `json:"expires_at"`
}

// TokenClaims represents the custom JWT claims for NeXuS POS.
type TokenClaims struct {
	TokenID    string   `json:"jti"`               // unique token ID
	UserID     string   `json:"sub"`
	TenantID   string   `json:"tid"`
	Email      string   `json:"email"`
	Roles      []string `json:"roles"`
	OutletID   string   `json:"outlet_id,omitempty"`
	EmployeeID string   `json:"employee_id,omitempty"`
	Type       TokenType `json:"type"`             // access or refresh
	IssuedAt   time.Time `json:"iat"`
	ExpiresAt  time.Time `json:"exp"`
}

// TokenType distinguishes between access and refresh tokens.
type TokenType string

const (
	TokenTypeAccess  TokenType = "access"
	TokenTypeRefresh TokenType = "refresh"
)

// BiometricCredential stores registered biometric data for a user.
type BiometricCredential struct {
	ID           string    `json:"id"`
	UserID       string    `json:"user_id"`
	TenantID     string    `json:"tenant_id"`
	DeviceID     string    `json:"device_id"`     // unique device identifier
	PublicKey    []byte    `json:"public_key"`    // stored public key
	CredentialID []byte    `json:"credential_id"` // WebAuthn credential ID
	AAGUID       string    `json:"aaguid"`        // authenticator attestation GUID
	SignCount    uint32    `json:"sign_count"`    // counter for replay detection
	Transports   []string  `json:"transports"`    // usb, nfc, ble, hybrid, internal
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
	LastUsedAt   time.Time `json:"last_used_at"`
}

// BiometricChallenge holds a generated challenge for authentication.
type BiometricChallenge struct {
	ID           string    `json:"id"`
	UserID       string    `json:"user_id"`
	TenantID     string    `json:"tenant_id"`
	Challenge    []byte    `json:"challenge"`
	RpID         string    `json:"rp_id"`         // relying party ID (e.g., pos.nexus.com)
	RpOrigin     string    `json:"rp_origin"`     // relying party origin
	Timeout      int       `json:"timeout"`       // seconds
	ExpiresAt    time.Time `json:"expires_at"`
	Used         bool      `json:"used"`
	CreatedAt    time.Time `json:"created_at"`
}

// RegisterRequest contains the data needed to register a new user.
type RegisterRequest struct {
	TenantID  string `json:"tenant_id" validate:"required"`
	Email     string `json:"email" validate:"required,email"`
	Password  string `json:"password" validate:"required,min=8,max=128"`
	Phone     string `json:"phone" validate:"omitempty,e164"`
	FirstName string `json:"first_name" validate:"required,min=1,max=100"`
	LastName  string `json:"last_name" validate:"required,min=1,max=100"`
}

// LoginRequest contains the data needed for email/password login.
type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
	TenantID string `json:"tenant_id" validate:"required"`
}

// PINLoginRequest contains the data needed for PIN-based employee login.
type PINLoginRequest struct {
	EmployeeCode string `json:"employee_code" validate:"required"`
	PIN          string `json:"pin" validate:"required,len=4,numeric"`
	TenantID     string `json:"tenant_id" validate:"required"`
	OutletID     string `json:"outlet_id" validate:"required"`
	RegisterID   string `json:"register_id" validate:"required"`
}

// PINResetRequest contains the data needed to reset an employee PIN.
type PINResetRequest struct {
	EmployeeCode string `json:"employee_code" validate:"required"`
	TenantID     string `json:"tenant_id" validate:"required"`
	// Admin credentials for authorization
	AdminID string `json:"admin_id" validate:"required"`
}

// PasswordChangeRequest contains the data for changing a password.
type PasswordChangeRequest struct {
	UserID      string `json:"user_id" validate:"required"`
	OldPassword string `json:"old_password" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8,max=128"`
}

// PINSetupRequest contains the data to set up a new PIN for an employee.
type PINSetupRequest struct {
	EmployeeID string `json:"employee_id" validate:"required"`
	PIN        string `json:"pin" validate:"required,len=4,numeric"`
	AdminID    string `json:"admin_id" validate:"required"`
}

// PINLockout tracks failed PIN attempts for rate limiting.
type PINLockout struct {
	EmployeeCode string    `json:"employee_code"`
	TenantID     string    `json:"tenant_id"`
	FailedCount  int       `json:"failed_count"`
	LockedUntil  *time.Time `json:"locked_until,omitempty"`
	LastAttempt  time.Time `json:"last_attempt"`
}

// BiometricRegisterRequest contains data for registering a biometric credential.
type BiometricRegisterRequest struct {
	UserID       string `json:"user_id" validate:"required"`
	TenantID     string `json:"tenant_id" validate:"required"`
	DeviceID     string `json:"device_id" validate:"required"`
	ClientData   []byte `json:"client_data" validate:"required"`
	Attestation  []byte `json:"attestation" validate:"required"`
}

// BiometricAuthenticateRequest contains data for biometric authentication.
type BiometricAuthenticateRequest struct {
	CredentialID string `json:"credential_id" validate:"required"`
	ClientData   []byte `json:"client_data" validate:"required"`
	Assertion    []byte `json:"assertion" validate:"required"`
	Signature    []byte `json:"signature" validate:"required"`
}

// TokenBlacklistEntry represents a blacklisted token for logout handling.
type TokenBlacklistEntry struct {
	TokenID   string    `json:"token_id"`
	UserID    string    `json:"user_id"`
	TenantID  string    `json:"tenant_id"`
	Type      TokenType `json:"type"`
	ExpiresAt time.Time `json:"expires_at"`
	BlacklistedAt time.Time `json:"blacklisted_at"`
}

// Session represents an active user session.
type Session struct {
	ID           string    `json:"id"`
	UserID       string    `json:"user_id"`
	TenantID     string    `json:"tenant_id"`
	TokenID      string    `json:"token_id"`
	DeviceInfo   string    `json:"device_info"`
	IPAddress    string    `json:"ip_address"`
	OutletID     string    `json:"outlet_id"`
	RegisterID   string    `json:"register_id"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
	LastActiveAt time.Time `json:"last_active_at"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// UserStatus represents the possible states of a user account.
type UserStatus string

const (
	UserStatusActive     UserStatus = "active"
	UserStatusInactive   UserStatus = "inactive"
	UserStatusSuspended  UserStatus = "suspended"
	UserStatusPending    UserStatus = "pending_verification"
)

// Permission represents a named permission in the RBAC system.
type Permission struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Resource    string `json:"resource"`    // e.g., "transaction", "inventory"
	Action      string `json:"action"`      // e.g., "create", "read", "update", "delete"
	Description string `json:"description"`
}

// Role represents a role definition with associated permissions.
type Role struct {
	ID          string   `json:"id"`
	TenantID    string   `json:"tenant_id"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"` // list of permission IDs
	IsSystem    bool     `json:"is_system"`   // true for built-in roles
	Description string   `json:"description"`
}

// WellKnownRoles defines the built-in system roles.
var WellKnownRoles = map[string][]string{
	"owner": {
		"*", // all permissions
	},
	"admin": {
		"transaction:*",
		"inventory:*",
		"customer:*",
		"employee:read", "employee:write",
		"report:*",
		"setting:*",
		"audit:read",
	},
	"manager": {
		"transaction:*",
		"inventory:read", "inventory:write",
		"customer:*",
		"employee:read",
		"report:read",
		"setting:read",
		"audit:read",
	},
	"cashier": {
		"transaction:create", "transaction:read", "transaction:void",
		"inventory:read",
		"customer:read", "customer:write",
		"report:read:own",
	},
	"kitchen_staff": {
		"kitchen:read", "kitchen:update",
	},
	"inventory_clerk": {
		"inventory:read", "inventory:write",
		"report:read:inventory",
	},
}

// HasPermission checks if the given roles contain a specific permission.
func HasPermission(roles []string, permission string) bool {
	for _, role := range roles {
		perms, ok := WellKnownRoles[role]
		if !ok {
			continue
		}
		for _, p := range perms {
			if p == "*" || p == permission {
				return true
			}
			// Check wildcard match (e.g., "transaction:*" matches "transaction:create")
			if len(p) > 2 && p[len(p)-2:] == ":*" {
				prefix := p[:len(p)-1]
				if len(permission) >= len(prefix) && permission[:len(prefix)] == prefix {
					return true
				}
			}
		}
	}
	return false
}

// IsValidRole checks if a role name is a known system role.
func IsValidRole(role string) bool {
	_, ok := WellKnownRoles[role]
	return ok
}
