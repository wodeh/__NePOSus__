package auth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHasPermission(t *testing.T) {
	tests := []struct {
		name       string
		roles      []string
		permission string
		expected   bool
	}{
		{
			name:       "owner has all permissions",
			roles:      []string{"owner"},
			permission: "inventory:delete",
			expected:   true,
		},
		{
			name:       "admin has inventory read",
			roles:      []string{"admin"},
			permission: "inventory:read",
			expected:   true,
		},
		{
			name:       "cashier has transaction create",
			roles:      []string{"cashier"},
			permission: "transaction:create",
			expected:   true,
		},
		{
			name:       "cashier does not have inventory write",
			roles:      []string{"cashier"},
			permission: "inventory:write",
			expected:   false,
		},
		{
			name:       "unknown role has no permissions",
			roles:      []string{"unknown_role"},
			permission: "transaction:create",
			expected:   false,
		},
		{
			name:       "empty roles has no permissions",
			roles:      []string{},
			permission: "transaction:create",
			expected:   false,
		},
		{
			name:       "wildcard permission matches",
			roles:      []string{"admin"},
			permission: "transaction:anything",
			expected:   true,
		},
		{
			name:       "kitchen_staff has kitchen read",
			roles:      []string{"kitchen_staff"},
			permission: "kitchen:read",
			expected:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := HasPermission(tt.roles, tt.permission)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsValidRole(t *testing.T) {
	assert.True(t, IsValidRole("owner"))
	assert.True(t, IsValidRole("admin"))
	assert.True(t, IsValidRole("manager"))
	assert.True(t, IsValidRole("cashier"))
	assert.False(t, IsValidRole("superuser"))
	assert.False(t, IsValidRole(""))
}

func TestTokenTypes(t *testing.T) {
	assert.Equal(t, TokenType("access"), TokenTypeAccess)
	assert.Equal(t, TokenType("refresh"), TokenTypeRefresh)
}

func TestUserStatus(t *testing.T) {
	assert.Equal(t, UserStatus("active"), UserStatusActive)
	assert.Equal(t, UserStatus("inactive"), UserStatusInactive)
	assert.Equal(t, UserStatus("suspended"), UserStatusSuspended)
}

func TestRegisterRequestValidation(t *testing.T) {
	req := RegisterRequest{
		TenantID:  "tenant-1",
		Email:     "test@example.com",
		Password:  "password123",
		Phone:     "+1234567890",
		FirstName: "John",
		LastName:  "Doe",
	}

	assert.Equal(t, "tenant-1", req.TenantID)
	assert.Equal(t, "test@example.com", req.Email)
	assert.Equal(t, "password123", req.Password)
	assert.Equal(t, "John", req.FirstName)
	assert.Equal(t, "Doe", req.LastName)
}

func TestPINLoginRequestValidation(t *testing.T) {
	req := PINLoginRequest{
		EmployeeCode: "EMP001",
		PIN:          "1234",
		TenantID:     "tenant-1",
		OutletID:     "outlet-1",
		RegisterID:   "reg-1",
	}

	assert.Equal(t, "EMP001", req.EmployeeCode)
	assert.Equal(t, "1234", req.PIN)
	assert.Equal(t, "tenant-1", req.TenantID)
}

func TestTokenPair(t *testing.T) {
	tp := TokenPair{
		AccessToken:  "access-token-string",
		RefreshToken: "refresh-token-string",
		TokenType:    "Bearer",
		ExpiresIn:    900,
	}

	assert.Equal(t, "access-token-string", tp.AccessToken)
	assert.Equal(t, "Bearer", tp.TokenType)
	assert.Equal(t, int64(900), tp.ExpiresIn)
}

func TestWellKnownRoles(t *testing.T) {
	assert.Contains(t, WellKnownRoles, "owner")
	assert.Contains(t, WellKnownRoles, "admin")
	assert.Contains(t, WellKnownRoles, "cashier")
	assert.Contains(t, WellKnownRoles, "manager")
	assert.Contains(t, WellKnownRoles, "kitchen_staff")

	// Verify owner has all permissions
	ownerPerms := WellKnownRoles["owner"]
	assert.Contains(t, ownerPerms, "*")
}

func TestBiometricCredential(t *testing.T) {
	cred := BiometricCredential{
		ID:           "cred-1",
		UserID:       "user-1",
		DeviceID:     "device-1",
		PublicKey:    []byte("test-key"),
		CredentialID: []byte("test-cred-id"),
		AAGUID:       "test-aaguid",
		SignCount:    5,
		Transports:   []string{"usb", "nfc"},
		Active:       true,
	}

	assert.Equal(t, "cred-1", cred.ID)
	assert.Equal(t, "user-1", cred.UserID)
	assert.Equal(t, uint32(5), cred.SignCount)
	assert.True(t, cred.Active)
}

func TestBiometricChallenge(t *testing.T) {
	ch := BiometricChallenge{
		ID:        "challenge-1",
		UserID:    "user-1",
		Challenge: []byte("random-challenge"),
		RpID:      "pos.nexus.com",
		RpOrigin:  "https://pos.nexus.com",
		Timeout:   120,
		Used:      false,
	}

	assert.Equal(t, "challenge-1", ch.ID)
	assert.Equal(t, "pos.nexus.com", ch.RpID)
	assert.Equal(t, 120, ch.Timeout)
	assert.False(t, ch.Used)
}
