package middleware

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/nexus/pos/internal/config"
	"github.com/nexus/pos/internal/shared"
	"go.uber.org/zap"
)

// ---------------------------------------------------------------------------
// JWT claims
// ---------------------------------------------------------------------------

// TokenClaims represents the custom claims embedded in each JWT access token.
type TokenClaims struct {
	jwt.RegisteredClaims
	UserID    string        `json:"user_id"`
	Email     string        `json:"email"`
	Role      shared.Role   `json:"role"`
	TenantID  string        `json:"tenant_id"`
	SessionID string        `json:"session_id"`
	DeviceID  string        `json:"device_id,omitempty"`
}

// IsExpired returns true if the token's expiration time has passed.
func (tc *TokenClaims) IsExpired() bool {
	if tc.ExpiresAt == nil {
		return true
	}
	return tc.ExpiresAt.Before(time.Now())
}

// RemainingTTL returns the duration until the token expires, or 0 if expired.
func (tc *TokenClaims) RemainingTTL() time.Duration {
	if tc.ExpiresAt == nil {
		return 0
	}
	rem := time.Until(tc.ExpiresAt.Time)
	if rem < 0 {
		return 0
	}
	return rem
}

// ---------------------------------------------------------------------------
// JWT middleware
// ---------------------------------------------------------------------------

// JWTMiddlewareDeps holds the dependencies required by the auth middleware.
type JWTMiddlewareDeps struct {
	JWTConfig *config.JWTConfig
	Logger    *zap.Logger
}

// RequireAuth extracts and validates a Bearer JWT from the Authorization
// header, attaches the claims to the Fiber locals and Go context, and
// refreshes the expiry check.
func RequireAuth(deps *JWTMiddlewareDeps) fiber.Handler {
	return func(c *fiber.Ctx) error {
		tokenString := extractBearerToken(c)
		if tokenString == "" {
			return shared.JSONUnauthorized(c, "missing or malformed authorization token")
		}

		claims, err := parseAndValidateToken(tokenString, deps.JWTConfig)
		if err != nil {
			deps.Logger.Warn("token validation failed", zap.Error(err))
			return shared.JSONUnauthorized(c, err.Error())
		}

		// Attach claims to Fiber locals for fast handler access.
		c.Locals("claims", claims)
		c.Locals("user_id", claims.UserID)
		c.Locals("role", claims.Role)

		// Attach to Go context for service-layer usage.
		ctx := c.UserContext()
		ctx = withClaims(ctx, claims)
		ctx = shared.WithUserID(ctx, claims.UserID)
		ctx = shared.WithTenantID(ctx, claims.TenantID)
		c.SetUserContext(ctx)

		return c.Next()
	}
}

// OptionalAuth extracts the token if present but does not reject requests
// without one.  This is useful for endpoints that serve both authenticated
// and anonymous traffic.
func OptionalAuth(deps *JWTMiddlewareDeps) fiber.Handler {
	return func(c *fiber.Ctx) error {
		tokenString := extractBearerToken(c)
		if tokenString == "" {
			return c.Next()
		}

		claims, err := parseAndValidateToken(tokenString, deps.JWTConfig)
		if err != nil {
			// Invalid token on optional auth: continue without claims.
			deps.Logger.Debug("optional auth: invalid token", zap.Error(err))
			return c.Next()
		}

		c.Locals("claims", claims)
		c.Locals("user_id", claims.UserID)
		c.Locals("role", claims.Role)

		ctx := c.UserContext()
		ctx = withClaims(ctx, claims)
		ctx = shared.WithUserID(ctx, claims.UserID)
		ctx = shared.WithTenantID(ctx, claims.TenantID)
		c.SetUserContext(ctx)

		return c.Next()
	}
}

// ---------------------------------------------------------------------------
// Token generation helpers
// ---------------------------------------------------------------------------

// GenerateAccessToken creates a signed JWT access token for the given user.
func GenerateAccessToken(cfg *config.JWTConfig, userID, email string, role shared.Role, tenantID, sessionID string) (string, error) {
	now := time.Now().UTC()

	claims := TokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(cfg.AccessTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    cfg.Issuer,
			Audience:  cfg.Audience,
			Subject:   userID,
		},
		UserID:    userID,
		Email:     email,
		Role:      role,
		TenantID:  tenantID,
		SessionID: sessionID,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(cfg.Secret))
	if err != nil {
		return "", shared.NewAppError(shared.CodeInternal, "failed to sign access token", 500).WithCause(err)
	}
	return signed, nil
}

// GenerateRefreshToken creates a signed JWT refresh token.
func GenerateRefreshToken(cfg *config.JWTConfig, userID, tenantID, sessionID string) (string, error) {
	now := time.Now().UTC()

	claims := jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(now.Add(cfg.RefreshTokenTTL)),
		IssuedAt:  jwt.NewNumericDate(now),
		Issuer:    cfg.Issuer,
		Subject:   userID,
		ID:        sessionID,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(cfg.Secret))
	if err != nil {
		return "", shared.NewAppError(shared.CodeInternal, "failed to sign refresh token", 500).WithCause(err)
	}
	return signed, nil
}

// ---------------------------------------------------------------------------
// Context helpers
// ---------------------------------------------------------------------------

type claimsContextKey struct{}

// withClaims stores TokenClaims inside a context.
func withClaims(ctx context.Context, claims *TokenClaims) context.Context {
	return context.WithValue(ctx, claimsContextKey{}, claims)
}

// ClaimsFromContext retrieves TokenClaims from a context.
func ClaimsFromContext(ctx context.Context) (*TokenClaims, bool) {
	v, ok := ctx.Value(claimsContextKey{}).(*TokenClaims)
	return v, ok
}

// ClaimsFromFiber extracts TokenClaims from the Fiber context.
func ClaimsFromFiber(c *fiber.Ctx) (*TokenClaims, bool) {
	v, ok := c.Locals("claims").(*TokenClaims)
	return v, ok
}

// UserIDFromFiber extracts the authenticated user ID from the Fiber context.
func UserIDFromFiber(c *fiber.Ctx) string {
	v, _ := c.Locals("user_id").(string)
	return v
}

// RoleFromFiber extracts the authenticated user's role from the Fiber context.
func RoleFromFiber(c *fiber.Ctx) shared.Role {
	v, _ := c.Locals("role").(shared.Role)
	return v
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// extractBearerToken pulls the JWT string from the Authorization header.
func extractBearerToken(c *fiber.Ctx) string {
	auth := c.Get("Authorization")
	if auth == "" {
		return ""
	}
	const prefix = "Bearer "
	if len(auth) < len(prefix) || !strings.EqualFold(auth[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(auth[len(prefix):])
}

// parseAndValidateToken verifies a JWT string and returns the claims.
func parseAndValidateToken(tokenString string, cfg *config.JWTConfig) (*TokenClaims, error) {
	keyFunc := func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, shared.NewUnauthorizedError("unexpected signing method")
		}
		return []byte(cfg.Secret), nil
	}

	token, err := jwt.ParseWithClaims(tokenString, &TokenClaims{}, keyFunc, jwt.WithAudience(cfg.Audience[0]))
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, shared.NewUnauthorizedError("token has expired")
		}
		if errors.Is(err, jwt.ErrTokenSignatureInvalid) {
			return nil, shared.NewUnauthorizedError("invalid token signature")
		}
		if errors.Is(err, jwt.ErrTokenMalformed) {
			return nil, shared.NewUnauthorizedError("malformed token")
		}
		return nil, shared.NewUnauthorizedError("invalid token")
	}

	if !token.Valid {
		return nil, shared.NewUnauthorizedError("token validation failed")
	}

	claims, ok := token.Claims.(*TokenClaims)
	if !ok {
		return nil, shared.NewUnauthorizedError("invalid token claims")
	}

	return claims, nil
}

// ---------------------------------------------------------------------------
// Token blacklist / revocation (placeholder interface for service wiring)
// ---------------------------------------------------------------------------

// TokenBlacklist allows the auth middleware to check whether a token
// has been revoked before its natural expiry.
type TokenBlacklist interface {
	IsRevoked(ctx context.Context, jti string) (bool, error)
	Revoke(ctx context.Context, jti string, ttl time.Duration) error
}

// RequireAuthWithBlacklist extends RequireAuth with a blacklist check.
func RequireAuthWithBlacklist(deps *JWTMiddlewareDeps, blacklist TokenBlacklist) fiber.Handler {
	return func(c *fiber.Ctx) error {
		tokenString := extractBearerToken(c)
		if tokenString == "" {
			return shared.JSONUnauthorized(c, "missing or malformed authorization token")
		}

		claims, err := parseAndValidateToken(tokenString, deps.JWTConfig)
		if err != nil {
			return shared.JSONUnauthorized(c, err.Error())
		}

		// Check blacklist.
		if claims.ID != "" {
			revoked, err := blacklist.IsRevoked(c.UserContext(), claims.ID)
			if err != nil {
				deps.Logger.Error("blacklist check failed", zap.Error(err))
				return shared.JSONErrorWithStatus(c, fiber.StatusInternalServerError, shared.CodeInternal, "authentication service error")
			}
			if revoked {
				return shared.JSONUnauthorized(c, "token has been revoked")
			}
		}

		c.Locals("claims", claims)
		c.Locals("user_id", claims.UserID)
		c.Locals("role", claims.Role)

		ctx := c.UserContext()
		ctx = withClaims(ctx, claims)
		ctx = shared.WithUserID(ctx, claims.UserID)
		ctx = shared.WithTenantID(ctx, claims.TenantID)
		c.SetUserContext(ctx)

		return c.Next()
	}
}
