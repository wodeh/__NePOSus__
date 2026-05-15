package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTokenManagerWithHMAC(t *testing.T) {
	secret := []byte("test-secret-key-32bytes-long!!")
	tm := NewTokenManagerWithHMAC(secret)

	assert.NotNil(t, tm)
	assert.Equal(t, jwt.SigningMethodHS256, tm.signingMethod)
	assert.Equal(t, "nexus-pos", tm.issuer)
	assert.Equal(t, "nexus-pos-api", tm.audience)
}

func TestNewTokenManagerWithOptions(t *testing.T) {
	secret := []byte("test-secret-key-32bytes-long!!")
	tm := NewTokenManagerWithHMAC(secret,
		WithIssuer("custom-issuer"),
		WithAudience("custom-audience"),
	)

	assert.Equal(t, "custom-issuer", tm.issuer)
	assert.Equal(t, "custom-audience", tm.audience)
}

func TestGenerateTokenPair(t *testing.T) {
	secret := []byte("test-secret-key-32bytes-long!!")
	tm := NewTokenManagerWithHMAC(secret)

	user := &User{
		ID:        "user-1",
		TenantID:  "tenant-1",
		Email:     "test@example.com",
		FirstName: "John",
		LastName:  "Doe",
		Roles:     []string{"cashier"},
		Active:    true,
	}

	pair, err := tm.GenerateTokenPair(user)
	require.NoError(t, err)
	assert.NotEmpty(t, pair.AccessToken)
	assert.NotEmpty(t, pair.RefreshToken)
	assert.Equal(t, "Bearer", pair.TokenType)
	assert.Equal(t, int64(900), pair.ExpiresIn) // 15 minutes in seconds
	assert.True(t, pair.ExpiresAt.After(time.Now()))
}

func TestGenerateTokenPair_NilUser(t *testing.T) {
	secret := []byte("test-secret-key-32bytes-long!!")
	tm := NewTokenManagerWithHMAC(secret)

	_, err := tm.GenerateTokenPair(nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be nil")
}

func TestGenerateTokenPair_EmptyUserID(t *testing.T) {
	secret := []byte("test-secret-key-32bytes-long!!")
	tm := NewTokenManagerWithHMAC(secret)

	user := &User{
		ID:       "",
		TenantID: "tenant-1",
	}

	_, err := tm.GenerateTokenPair(user)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "required")
}

func TestValidateToken(t *testing.T) {
	secret := []byte("test-secret-key-32bytes-long!!")
	tm := NewTokenManagerWithHMAC(secret)

	user := &User{
		ID:        "user-1",
		TenantID:  "tenant-1",
		Email:     "test@example.com",
		Roles:     []string{"cashier", "manager"},
		Active:    true,
	}

	pair, err := tm.GenerateTokenPair(user)
	require.NoError(t, err)

	claims, err := tm.ValidateToken(pair.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, "user-1", claims.UserID)
	assert.Equal(t, "tenant-1", claims.TenantID)
	assert.Equal(t, "test@example.com", claims.Email)
	assert.Equal(t, TokenTypeAccess, claims.Type)
	assert.Len(t, claims.Roles, 2)
	assert.Contains(t, claims.Roles, "cashier")
	assert.Contains(t, claims.Roles, "manager")
}

func TestValidateToken_Empty(t *testing.T) {
	secret := []byte("test-secret-key-32bytes-long!!")
	tm := NewTokenManagerWithHMAC(secret)

	_, err := tm.ValidateToken("")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "empty")
}

func TestValidateToken_Invalid(t *testing.T) {
	secret := []byte("test-secret-key-32bytes-long!!")
	tm := NewTokenManagerWithHMAC(secret)

	_, err := tm.ValidateToken("invalid.token.here")
	assert.Error(t, err)
}

func TestValidateToken_Expired(t *testing.T) {
	secret := []byte("test-secret-key-32bytes-long!!")
	tm := NewTokenManagerWithHMAC(secret)

	// Create a manually expired token
	claims := jwt.MapClaims{
		"jti":   "expired-token",
		"sub":   "user-1",
		"tid":   "tenant-1",
		"email": "test@example.com",
		"roles": []string{"cashier"},
		"type":  string(TokenTypeAccess),
		"iat":   time.Now().Add(-2 * time.Hour).Unix(),
		"exp":   time.Now().Add(-1 * time.Hour).Unix(),
		"iss":   tm.issuer,
		"aud":   tm.audience,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(secret)
	require.NoError(t, err)

	_, err = tm.ValidateToken(tokenString)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "expired")
}

func TestRefreshAccessToken(t *testing.T) {
	secret := []byte("test-secret-key-32bytes-long!!")
	tm := NewTokenManagerWithHMAC(secret)

	user := &User{
		ID:        "user-1",
		TenantID:  "tenant-1",
		Email:     "test@example.com",
		Roles:     []string{"cashier"},
		Active:    true,
	}

	pair, err := tm.GenerateTokenPair(user)
	require.NoError(t, err)

	newPair, err := tm.RefreshAccessToken(pair.RefreshToken, user)
	require.NoError(t, err)
	assert.NotEmpty(t, newPair.AccessToken)
	assert.NotEmpty(t, newPair.RefreshToken)
	assert.NotEqual(t, pair.AccessToken, newPair.AccessToken)
}

func TestRefreshAccessToken_WithWrongType(t *testing.T) {
	secret := []byte("test-secret-key-32bytes-long!!")
	tm := NewTokenManagerWithHMAC(secret)

	user := &User{
		ID:       "user-1",
		TenantID: "tenant-1",
		Active:   true,
	}

	pair, err := tm.GenerateTokenPair(user)
	require.NoError(t, err)

	// Try to use access token as refresh
	_, err = tm.RefreshAccessToken(pair.AccessToken, user)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not a refresh token")
}

func TestGenerateRSAKeyPair(t *testing.T) {
	privatePEM, publicPEM, err := GenerateRSAKeyPair(2048)
	require.NoError(t, err)
	assert.NotNil(t, privatePEM)
	assert.NotNil(t, publicPEM)
	assert.Contains(t, string(privatePEM), "RSA PRIVATE KEY")
	assert.Contains(t, string(publicPEM), "PUBLIC KEY")
}

func TestGenerateECDSAKeyPair(t *testing.T) {
	privatePEM, publicPEM, err := GenerateECDSAKeyPair()
	require.NoError(t, err)
	assert.NotNil(t, privatePEM)
	assert.NotNil(t, publicPEM)
	assert.Contains(t, string(privatePEM), "EC PRIVATE KEY")
	assert.Contains(t, string(publicPEM), "PUBLIC KEY")
}

func TestNewTokenManagerWithRSA(t *testing.T) {
	privatePEM, _, err := GenerateRSAKeyPair(2048)
	require.NoError(t, err)

	tm, err := NewTokenManagerWithRSA(privatePEM)
	require.NoError(t, err)
	assert.NotNil(t, tm)
	assert.Equal(t, jwt.SigningMethodRS256, tm.signingMethod)
}

func TestNewTokenManagerWithECDSA(t *testing.T) {
	privatePEM, _, err := GenerateECDSAKeyPair()
	require.NoError(t, err)

	tm, err := NewTokenManagerWithECDSA(privatePEM)
	require.NoError(t, err)
	assert.NotNil(t, tm)
	assert.Equal(t, jwt.SigningMethodES256, tm.signingMethod)
}

func TestMapClaimsToTokenClaims(t *testing.T) {
	now := time.Now().UTC()
	claims := jwt.MapClaims{
		"jti":          "token-1",
		"sub":          "user-1",
		"tid":          "tenant-1",
		"email":        "test@example.com",
		"roles":        []interface{}{"cashier", "manager"},
		"outlet_id":    "outlet-1",
		"employee_id":  "emp-1",
		"type":         string(TokenTypeAccess),
		"iat":          now.Unix(),
		"exp":          now.Add(time.Hour).Unix(),
	}

	tc, err := mapClaimsToTokenClaims(claims)
	require.NoError(t, err)
	assert.Equal(t, "token-1", tc.TokenID)
	assert.Equal(t, "user-1", tc.UserID)
	assert.Equal(t, "tenant-1", tc.TenantID)
	assert.Equal(t, "outlet-1", tc.OutletID)
	assert.Equal(t, "emp-1", tc.EmployeeID)
	assert.Equal(t, TokenTypeAccess, tc.Type)
	assert.Len(t, tc.Roles, 2)
}
