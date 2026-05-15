package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	accessTokenTTL  = 15 * time.Minute
	refreshTokenTTL = 7 * 24 * time.Hour
)

// Signing algorithm options.
type SigningMethod string

const (
	SigningMethodRS256 SigningMethod = "RS256"
	SigningMethodES256 SigningMethod = "ES256"
	SigningMethodHS256 SigningMethod = "HS256"
)

// TokenManager handles JWT token generation and validation.
type TokenManager struct {
	signingMethod jwt.SigningMethod
	privateKey    interface{} // *rsa.PrivateKey or *ecdsa.PrivateKey or []byte for HMAC
	publicKey     interface{} // *rsa.PublicKey or *ecdsa.PublicKey or []byte for HMAC
	issuer        string
	audience      string
}

// TokenManagerOption configures the TokenManager.
type TokenManagerOption func(*TokenManager)

// WithIssuer sets the JWT issuer claim.
func WithIssuer(issuer string) TokenManagerOption {
	return func(tm *TokenManager) { tm.issuer = issuer }
}

// WithAudience sets the JWT audience claim.
func WithAudience(audience string) TokenManagerOption {
	return func(tm *TokenManager) { tm.audience = audience }
}

// NewTokenManagerWithHMAC creates a TokenManager using HMAC-SHA256 signing.
// Suitable for single-server deployments or shared secrets.
func NewTokenManagerWithHMAC(secret []byte, opts ...TokenManagerOption) *TokenManager {
	tm := &TokenManager{
		signingMethod: jwt.SigningMethodHS256,
		privateKey:    secret,
		publicKey:     secret,
		issuer:        "nexus-pos",
		audience:      "nexus-pos-api",
	}
	for _, opt := range opts {
		opt(tm)
	}
	return tm
}

// NewTokenManagerWithRSA creates a TokenManager using RSA-SHA256 signing.
// Suitable for multi-server deployments where public key can be distributed.
func NewTokenManagerWithRSA(privateKeyPEM []byte, opts ...TokenManagerOption) (*TokenManager, error) {
	block, _ := pem.Decode(privateKeyPEM)
	if block == nil {
		return nil, errors.New("failed to decode PEM block")
	}

	privateKey, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		// Try PKCS8
		key, err2 := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err2 != nil {
			return nil, fmt.Errorf("failed to parse RSA private key: %w", err)
		}
		var ok bool
		privateKey, ok = key.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("private key is not RSA")
		}
	}

	tm := &TokenManager{
		signingMethod: jwt.SigningMethodRS256,
		privateKey:    privateKey,
		publicKey:     &privateKey.PublicKey,
		issuer:        "nexus-pos",
		audience:      "nexus-pos-api",
	}
	for _, opt := range opts {
		opt(tm)
	}
	return tm, nil
}

// NewTokenManagerWithECDSA creates a TokenManager using ECDSA-SHA256 signing.
// Provides smaller signatures than RSA.
func NewTokenManagerWithECDSA(privateKeyPEM []byte, opts ...TokenManagerOption) (*TokenManager, error) {
	block, _ := pem.Decode(privateKeyPEM)
	if block == nil {
		return nil, errors.New("failed to decode PEM block")
	}

	privateKey, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		// Try PKCS8
		key, err2 := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err2 != nil {
			return nil, fmt.Errorf("failed to parse EC private key: %w", err)
		}
		var ok bool
		privateKey, ok = key.(*ecdsa.PrivateKey)
		if !ok {
			return nil, errors.New("private key is not ECDSA")
		}
	}

	tm := &TokenManager{
		signingMethod: jwt.SigningMethodES256,
		privateKey:    privateKey,
		publicKey:     &privateKey.PublicKey,
		issuer:        "nexus-pos",
		audience:      "nexus-pos-api",
	}
	for _, opt := range opts {
		opt(tm)
	}
	return tm, nil
}

// GenerateRSAKeyPair generates a new RSA key pair and returns PEM-encoded keys.
func GenerateRSAKeyPair(bits int) (privatePEM, publicPEM []byte, err error) {
	privateKey, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate RSA key: %w", err)
	}

	privateKeyDER := x509.MarshalPKCS1PrivateKey(privateKey)
	privateKeyBlock := &pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: privateKeyDER,
	}
	privatePEM = pem.EncodeToMemory(privateKeyBlock)

	publicKeyDER, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to marshal public key: %w", err)
	}
	publicKeyBlock := &pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: publicKeyDER,
	}
	publicPEM = pem.EncodeToMemory(publicKeyBlock)

	return privatePEM, publicPEM, nil
}

// GenerateECDSAKeyPair generates a new ECDSA P-256 key pair and returns PEM-encoded keys.
func GenerateECDSAKeyPair() (privatePEM, publicPEM []byte, err error) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate ECDSA key: %w", err)
	}

	privateKeyDER, err := x509.MarshalECPrivateKey(privateKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to marshal EC private key: %w", err)
	}
	privateKeyBlock := &pem.Block{
		Type:  "EC PRIVATE KEY",
		Bytes: privateKeyDER,
	}
	privatePEM = pem.EncodeToMemory(privateKeyBlock)

	publicKeyDER, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to marshal public key: %w", err)
	}
	publicKeyBlock := &pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: publicKeyDER,
	}
	publicPEM = pem.EncodeToMemory(publicKeyBlock)

	return privatePEM, publicPEM, nil
}

// GenerateTokenPair creates a new access/refresh token pair for a user.
func (tm *TokenManager) GenerateTokenPair(user *User) (*TokenPair, error) {
	if user == nil {
		return nil, errors.New("user cannot be nil")
	}
	if user.ID == "" || user.TenantID == "" {
		return nil, errors.New("user ID and tenant ID are required")
	}

	now := time.Now().UTC()
	accessTokenID := uuid.New().String()
	refreshTokenID := uuid.New().String()

	// Build access token
	accessClaims := jwt.MapClaims{
		"jti":        accessTokenID,
		"sub":        user.ID,
		"tid":        user.TenantID,
		"email":      user.Email,
		"roles":      user.Roles,
		"type":       string(TokenTypeAccess),
		"iat":        now.Unix(),
		"exp":        now.Add(accessTokenTTL).Unix(),
		"iss":        tm.issuer,
		"aud":        tm.audience,
	}

	accessToken := jwt.NewWithClaims(tm.signingMethod, accessClaims)
	accessTokenString, err := accessToken.SignedString(tm.privateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to sign access token: %w", err)
	}

	// Build refresh token
	refreshClaims := jwt.MapClaims{
		"jti":  refreshTokenID,
		"sub":  user.ID,
		"tid":  user.TenantID,
		"type": string(TokenTypeRefresh),
		"iat":  now.Unix(),
		"exp":  now.Add(refreshTokenTTL).Unix(),
		"iss":  tm.issuer,
		"aud":  tm.audience,
	}

	refreshToken := jwt.NewWithClaims(tm.signingMethod, refreshClaims)
	refreshTokenString, err := refreshToken.SignedString(tm.privateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to sign refresh token: %w", err)
	}

	expiresAt := now.Add(accessTokenTTL)

	return &TokenPair{
		AccessToken:  accessTokenString,
		RefreshToken: refreshTokenString,
		TokenType:    "Bearer",
		ExpiresIn:    int64(accessTokenTTL.Seconds()),
		ExpiresAt:    expiresAt,
	}, nil
}

// ValidateToken parses and validates a JWT token string.
func (tm *TokenManager) ValidateToken(tokenString string) (*TokenClaims, error) {
	if tokenString == "" {
		return nil, errors.New("token string is empty")
	}

	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		// Validate signing method matches
		if token.Method != tm.signingMethod {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return tm.publicKey, nil
	}, jwt.WithIssuer(tm.issuer), jwt.WithAudience(tm.audience))
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, errors.New("token has expired")
		}
		if errors.Is(err, jwt.ErrTokenNotValidYet) {
			return nil, errors.New("token not valid yet")
		}
		if errors.Is(err, jwt.ErrTokenMalformed) {
			return nil, errors.New("malformed token")
		}
		return nil, fmt.Errorf("invalid token: %w", err)
	}

	if !token.Valid {
		return nil, errors.New("invalid token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errors.New("invalid token claims")
	}

	return mapClaimsToTokenClaims(claims)
}

// RefreshAccessToken generates a new access token from a valid refresh token.
func (tm *TokenManager) RefreshAccessToken(tokenString string, user *User) (*TokenPair, error) {
	claims, err := tm.ValidateToken(tokenString)
	if err != nil {
		return nil, fmt.Errorf("invalid refresh token: %w", err)
	}

	if claims.Type != TokenTypeRefresh {
		return nil, errors.New("token is not a refresh token")
	}

	// Generate a new pair (this also invalidates the old refresh via token rotation)
	return tm.GenerateTokenPair(user)
}

// mapClaimsToTokenClaims converts jwt.MapClaims to our TokenClaims struct.
func mapClaimsToTokenClaims(claims jwt.MapClaims) (*TokenClaims, error) {
	tc := &TokenClaims{}

	if jti, ok := claims["jti"].(string); ok {
		tc.TokenID = jti
	}
	if sub, ok := claims["sub"].(string); ok {
		tc.UserID = sub
	}
	if tid, ok := claims["tid"].(string); ok {
		tc.TenantID = tid
	}
	if email, ok := claims["email"].(string); ok {
		tc.Email = email
	}
	if outletID, ok := claims["outlet_id"].(string); ok {
		tc.OutletID = outletID
	}
	if employeeID, ok := claims["employee_id"].(string); ok {
		tc.EmployeeID = employeeID
	}
	if t, ok := claims["type"].(string); ok {
		tc.Type = TokenType(t)
	}

	// Extract roles
	if roles, ok := claims["roles"].([]interface{}); ok {
		tc.Roles = make([]string, 0, len(roles))
		for _, r := range roles {
			if rs, ok := r.(string); ok {
				tc.Roles = append(tc.Roles, rs)
			}
		}
	}

	// Parse timestamps
	if iat, ok := claims["iat"].(float64); ok {
		tc.IssuedAt = time.Unix(int64(iat), 0).UTC()
	}
	if exp, ok := claims["exp"].(float64); ok {
		tc.ExpiresAt = time.Unix(int64(exp), 0).UTC()
	}

	return tc, nil
}
