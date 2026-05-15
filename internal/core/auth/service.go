package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

const (
	maxPINAttempts       = 3
	pinLockoutBaseDelay  = 30 * time.Second
	pinLockoutMaxDelay   = 30 * time.Minute
	blacklistKeyPrefix   = "auth:blacklist:"
	pinLockoutKeyPrefix  = "auth:pin_lockout:"
	pinLockoutTTL        = 1 * time.Hour
	tokenCleanupInterval = 1 * time.Hour
)

// Common authentication errors.
var (
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrUserNotFound        = errors.New("user not found")
	ErrEmployeeNotFound    = errors.New("employee not found")
	ErrInvalidToken        = errors.New("invalid or expired token")
	ErrTokenBlacklisted    = errors.New("token has been revoked")
	ErrInvalidPassword     = errors.New("invalid password")
	ErrPINLocked           = errors.New("PIN is temporarily locked due to too many failed attempts")
	ErrWeakPassword        = errors.New("password does not meet strength requirements")
	ErrUserExists          = errors.New("user already exists")
	ErrEmailExists         = errors.New("email already registered")
	ErrPhoneExists         = errors.New("phone already registered")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrInvalidPIN          = errors.New("invalid PIN")
	ErrSamePassword        = errors.New("new password must be different from old password")
	ErrEmployeeInactive    = errors.New("employee account is inactive")
	ErrContextCanceled     = errors.New("operation canceled")
)

// UserStore defines the persistence interface for users and employees.
type UserStore interface {
	// User operations
	CreateUser(ctx context.Context, user *User, passwordHash string) error
	GetUserByID(ctx context.Context, userID string) (*User, error)
	GetUserByEmail(ctx context.Context, tenantID, email string) (*User, string, error) // returns user + password hash
	GetUserByPhone(ctx context.Context, tenantID, phone string) (*User, error)
	UpdateUser(ctx context.Context, user *User) error
	UpdateUserPassword(ctx context.Context, userID, passwordHash string) error
	UpdateLastLogin(ctx context.Context, userID string) error
	DeactivateUser(ctx context.Context, userID string) error

	// Employee operations
	CreateEmployee(ctx context.Context, emp *Employee, pinHash string) error
	GetEmployeeByCode(ctx context.Context, tenantID, employeeCode string) (*Employee, string, error) // returns emp + PIN hash
	GetEmployeeByID(ctx context.Context, employeeID string) (*Employee, error)
	UpdateEmployee(ctx context.Context, emp *Employee) error
	UpdateEmployeePIN(ctx context.Context, employeeID, pinHash string) error
	DeactivateEmployee(ctx context.Context, employeeID string) error
}

// Service implements the authentication service interface.
type Service struct {
	store        UserStore
	tokenManager *TokenManager
	redis        *redis.Client
	logger       *zap.Logger
	mu           sync.RWMutex
}

// NewService creates a new authentication service.
func NewService(store UserStore, tokenManager *TokenManager, redisClient *redis.Client, logger *zap.Logger) *Service {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Service{
		store:        store,
		tokenManager: tokenManager,
		redis:        redisClient,
		logger:       logger,
	}
}

// Register creates a new user account.
func (s *Service) Register(ctx context.Context, req RegisterRequest) (*User, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	// Validate request
	if err := s.validateRegisterRequest(req); err != nil {
		return nil, err
	}

	// Check for existing user by email
	if _, _, err := s.store.GetUserByEmail(ctx, req.TenantID, strings.ToLower(req.Email)); err == nil {
		return nil, ErrEmailExists
	}

	// Check for existing user by phone
	if req.Phone != "" {
		if _, err := s.store.GetUserByPhone(ctx, req.TenantID, req.Phone); err == nil {
			return nil, ErrPhoneExists
		}
	}

	// Hash password
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Error("failed to hash password", zap.Error(err))
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	// Create user
	user := &User{
		ID:            uuid.New().String(),
		TenantID:      req.TenantID,
		Email:         strings.ToLower(req.Email),
		Phone:         req.Phone,
		FirstName:     req.FirstName,
		LastName:      req.LastName,
		DisplayName:   req.FirstName + " " + req.LastName,
		Roles:         []string{"owner"}, // First user is owner
		Active:        true,
		EmailVerified: false,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	if err := s.store.CreateUser(ctx, user, string(passwordHash)); err != nil {
		s.logger.Error("failed to create user", zap.Error(err))
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	s.logger.Info("user registered",
		zap.String("user_id", user.ID),
		zap.String("tenant_id", user.TenantID),
		zap.String("email", user.Email),
	)

	return user, nil
}

// Login authenticates a user with email and password.
func (s *Service) Login(ctx context.Context, req LoginRequest) (*TokenPair, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if req.Email == "" || req.Password == "" {
		return nil, ErrInvalidCredentials
	}

	// Find user by email
	user, passwordHash, err := s.store.GetUserByEmail(ctx, req.TenantID, strings.ToLower(req.Email))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.logger.Warn("login attempt for non-existent user",
				zap.String("email", req.Email),
				zap.String("tenant_id", req.TenantID),
			)
			return nil, ErrInvalidCredentials
		}
		s.logger.Error("failed to get user by email", zap.Error(err))
		return nil, fmt.Errorf("login failed: %w", err)
	}

	// Check if user is active
	if !user.Active {
		s.logger.Warn("login attempt for inactive user",
			zap.String("user_id", user.ID),
		)
		return nil, ErrUserNotFound
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		s.logger.Warn("invalid password attempt",
			zap.String("user_id", user.ID),
			zap.String("ip", ctx.Value("client_ip").(string)),
		)
		return nil, ErrInvalidCredentials
	}

	// Update last login
	now := time.Now().UTC()
	user.LastLoginAt = &now
	if err := s.store.UpdateLastLogin(ctx, user.ID); err != nil {
		s.logger.Warn("failed to update last login", zap.Error(err))
	}

	// Generate token pair
	tokenPair, err := s.tokenManager.GenerateTokenPair(user)
	if err != nil {
		s.logger.Error("failed to generate token pair", zap.Error(err))
		return nil, fmt.Errorf("failed to generate tokens: %w", err)
	}

	s.logger.Info("user logged in",
		zap.String("user_id", user.ID),
		zap.String("tenant_id", user.TenantID),
	)

	return tokenPair, nil
}

// LoginWithPIN authenticates an employee with their employee code and PIN.
// Implements 3-attempt lockout with exponential backoff.
func (s *Service) LoginWithPIN(ctx context.Context, employeeID, pin string) (*TokenPair, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if employeeID == "" || pin == "" {
		return nil, ErrInvalidCredentials
	}

	// Check PIN lockout status
	lockout, err := s.getPINLockout(ctx, employeeID)
	if err != nil {
		s.logger.Warn("failed to get PIN lockout status", zap.Error(err))
	}
	if lockout != nil && lockout.LockedUntil != nil && time.Now().UTC().Before(*lockout.LockedUntil) {
		remaining := time.Until(*lockout.LockedUntil)
		s.logger.Warn("PIN login blocked by lockout",
			zap.String("employee_code", employeeID),
			zap.Duration("remaining", remaining),
		)
		return nil, fmt.Errorf("%w: try again in %v", ErrPINLocked, remaining.Round(time.Second))
	}

	// Get employee by code
	emp, pinHash, err := s.store.GetEmployeeByCode(ctx, "", employeeID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.logger.Warn("PIN login for non-existent employee",
				zap.String("employee_code", employeeID),
			)
			return nil, ErrInvalidCredentials
		}
		s.logger.Error("failed to get employee", zap.Error(err))
		return nil, fmt.Errorf("PIN login failed: %w", err)
	}

	// Check if employee is active
	if !emp.Active {
		s.logger.Warn("PIN login for inactive employee",
			zap.String("employee_id", emp.ID),
		)
		return nil, ErrEmployeeInactive
	}

	// Verify PIN
	if err := bcrypt.CompareHashAndPassword([]byte(pinHash), []byte(pin)); err != nil {
		// Increment failed attempts
		if lockoutErr := s.recordPINFailure(ctx, employeeID); lockoutErr != nil {
			s.logger.Warn("failed to record PIN failure", zap.Error(lockoutErr))
		}

		s.logger.Warn("invalid PIN attempt",
			zap.String("employee_code", employeeID),
			zap.Int("failed_count", lockout.FailedCount+1),
		)
		return nil, ErrInvalidPIN
	}

	// Clear lockout on successful login
	if err := s.clearPINLockout(ctx, employeeID); err != nil {
		s.logger.Warn("failed to clear PIN lockout", zap.Error(err))
	}

	// Create a synthetic user for token generation
	user := &User{
		ID:         emp.UserID,
		TenantID:   emp.TenantID,
		FirstName:  "",
		LastName:   "",
		DisplayName: emp.EmployeeCode,
		Roles:      emp.Roles,
		Active:     true,
		CreatedAt:  emp.CreatedAt,
	}

	// Generate token pair with employee context
	tokenPair, err := s.tokenManager.GenerateTokenPair(user)
	if err != nil {
		s.logger.Error("failed to generate employee token pair", zap.Error(err))
		return nil, fmt.Errorf("failed to generate tokens: %w", err)
	}

	s.logger.Info("employee logged in with PIN",
		zap.String("employee_id", emp.ID),
		zap.String("employee_code", emp.EmployeeCode),
		zap.String("tenant_id", emp.TenantID),
	)

	return tokenPair, nil
}

// RefreshToken generates a new access token from a valid refresh token.
func (s *Service) RefreshToken(ctx context.Context, refreshToken string) (*TokenPair, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if refreshToken == "" {
		return nil, ErrInvalidToken
	}

	// Validate the refresh token
	claims, err := s.tokenManager.ValidateToken(refreshToken)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	if claims.Type != TokenTypeRefresh {
		return nil, ErrInvalidToken
	}

	// Check blacklist
	isBlacklisted, err := s.isTokenBlacklisted(ctx, claims.TokenID)
	if err != nil {
		s.logger.Warn("failed to check token blacklist", zap.Error(err))
	}
	if isBlacklisted {
		return nil, ErrTokenBlacklisted
	}

	// Get user
	user, err := s.store.GetUserByID(ctx, claims.UserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("refresh failed: %w", err)
	}

	if !user.Active {
		return nil, ErrUserNotFound
	}

	// Rotate: blacklist the old refresh token and issue new pair
	if err := s.blacklistToken(ctx, &TokenBlacklistEntry{
		TokenID:   claims.TokenID,
		UserID:    claims.UserID,
		TenantID:  claims.TenantID,
		Type:      TokenTypeRefresh,
		ExpiresAt: claims.ExpiresAt,
		BlacklistedAt: time.Now().UTC(),
	}); err != nil {
		s.logger.Warn("failed to blacklist old refresh token", zap.Error(err))
	}

	tokenPair, err := s.tokenManager.GenerateTokenPair(user)
	if err != nil {
		s.logger.Error("failed to generate refreshed token pair", zap.Error(err))
		return nil, fmt.Errorf("failed to refresh tokens: %w", err)
	}

	s.logger.Info("token refreshed",
		zap.String("user_id", user.ID),
		zap.String("token_id", claims.TokenID),
	)

	return tokenPair, nil
}

// Logout invalidates a token by adding it to the blacklist.
func (s *Service) Logout(ctx context.Context, tokenID string) error {
	select {
	case <-ctx.Done():
		return ErrContextCanceled
	default:
	}

	if tokenID == "" {
		return errors.New("token ID is required")
	}

	// Add to blacklist with TTL matching token expiry
	entry := &TokenBlacklistEntry{
		TokenID:       tokenID,
		BlacklistedAt: time.Now().UTC(),
	}

	if err := s.blacklistToken(ctx, entry); err != nil {
		s.logger.Error("failed to blacklist token", zap.Error(err))
		return fmt.Errorf("logout failed: %w", err)
	}

	s.logger.Info("user logged out", zap.String("token_id", tokenID))
	return nil
}

// VerifyToken checks if a token is valid and not blacklisted.
func (s *Service) VerifyToken(ctx context.Context, token string) (*TokenClaims, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if token == "" {
		return nil, ErrInvalidToken
	}

	// Validate token
	claims, err := s.tokenManager.ValidateToken(token)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	// Check blacklist
	isBlacklisted, err := s.isTokenBlacklisted(ctx, claims.TokenID)
	if err != nil {
		s.logger.Warn("failed to check token blacklist", zap.Error(err))
	}
	if isBlacklisted {
		return nil, ErrTokenBlacklisted
	}

	return claims, nil
}

// ChangePassword changes a user's password after verifying the old password.
func (s *Service) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	select {
	case <-ctx.Done():
		return ErrContextCanceled
	default:
	}

	if userID == "" {
		return errors.New("user ID is required")
	}
	if oldPassword == "" || newPassword == "" {
		return ErrInvalidPassword
	}
	if oldPassword == newPassword {
		return ErrSamePassword
	}
	if len(newPassword) < 8 {
		return ErrWeakPassword
	}

	// Get user
	user, passwordHash, err := s.store.GetUserByEmail(ctx, "", userID)
	if err != nil {
		// Try by ID
		user, err = s.store.GetUserByID(ctx, userID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrUserNotFound
			}
			return fmt.Errorf("failed to get user: %w", err)
		}
		_, passwordHash, err = s.store.GetUserByEmail(ctx, user.TenantID, user.Email)
		if err != nil {
			return fmt.Errorf("failed to get password hash: %w", err)
		}
	}

	// Verify old password
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(oldPassword)); err != nil {
		return ErrInvalidPassword
	}

	// Hash new password
	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Error("failed to hash new password", zap.Error(err))
		return fmt.Errorf("failed to hash password: %w", err)
	}

	// Update password
	if err := s.store.UpdateUserPassword(ctx, user.ID, string(newHash)); err != nil {
		s.logger.Error("failed to update password", zap.Error(err))
		return fmt.Errorf("failed to update password: %w", err)
	}

	s.logger.Info("password changed", zap.String("user_id", user.ID))
	return nil
}

// ResetPIN resets an employee's PIN and returns a new temporary PIN.
func (s *Service) ResetPIN(ctx context.Context, employeeID string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ErrContextCanceled
	default:
	}

	if employeeID == "" {
		return "", errors.New("employee ID is required")
	}

	// Generate a new random 4-digit PIN
	tempPIN := fmt.Sprintf("%04d", rand.Intn(10000))

	// Hash the PIN
	pinHash, err := bcrypt.GenerateFromPassword([]byte(tempPIN), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Error("failed to hash PIN", zap.Error(err))
		return "", fmt.Errorf("failed to hash PIN: %w", err)
	}

	// Update employee PIN
	if err := s.store.UpdateEmployeePIN(ctx, employeeID, string(pinHash)); err != nil {
		s.logger.Error("failed to update employee PIN", zap.Error(err))
		return "", fmt.Errorf("failed to reset PIN: %w", err)
	}

	// Clear any lockout
	emp, err := s.store.GetEmployeeByID(ctx, employeeID)
	if err == nil && emp != nil {
		if err := s.clearPINLockout(ctx, emp.EmployeeCode); err != nil {
			s.logger.Warn("failed to clear PIN lockout after reset", zap.Error(err))
		}
	}

	s.logger.Info("PIN reset for employee", zap.String("employee_id", employeeID))
	return tempPIN, nil
}

// validateRegisterRequest validates the registration request fields.
func (s *Service) validateRegisterRequest(req RegisterRequest) error {
	if req.TenantID == "" {
		return errors.New("tenant ID is required")
	}
	if req.Email == "" {
		return errors.New("email is required")
	}
	if req.Password == "" {
		return errors.New("password is required")
	}
	if len(req.Password) < 8 {
		return ErrWeakPassword
	}
	if req.FirstName == "" || req.LastName == "" {
		return errors.New("first and last name are required")
	}
	return nil
}

// getPINLockout retrieves the current PIN lockout status from Redis.
func (s *Service) getPINLockout(ctx context.Context, employeeCode string) (*PINLockout, error) {
	key := pinLockoutKeyPrefix + employeeCode
	data, err := s.redis.HGetAll(ctx, key).Result()
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return &PINLockout{EmployeeCode: employeeCode, FailedCount: 0}, nil
	}

	lockout := &PINLockout{EmployeeCode: employeeCode}
	if v, ok := data["failed_count"]; ok {
		fmt.Sscanf(v, "%d", &lockout.FailedCount)
	}
	if v, ok := data["locked_until"]; ok && v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			lockout.LockedUntil = &t
		}
	}
	if v, ok := data["last_attempt"]; ok && v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			lockout.LastAttempt = t
		}
	}

	return lockout, nil
}

// recordPINFailure increments the failed PIN attempt counter and applies lockout if needed.
func (s *Service) recordPINFailure(ctx context.Context, employeeCode string) error {
	key := pinLockoutKeyPrefix + employeeCode

	lockout, err := s.getPINLockout(ctx, employeeCode)
	if err != nil {
		lockout = &PINLockout{EmployeeCode: employeeCode, FailedCount: 0}
	}

	lockout.FailedCount++
	lockout.LastAttempt = time.Now().UTC()

	// Apply exponential backoff lockout after max attempts
	if lockout.FailedCount >= maxPINAttempts {
		excess := lockout.FailedCount - maxPINAttempts + 1
		delay := time.Duration(math.Min(
			float64(pinLockoutBaseDelay)*math.Pow(2, float64(excess-1)),
			float64(pinLockoutMaxDelay),
		))
		until := time.Now().UTC().Add(delay)
		lockout.LockedUntil = &until

		s.logger.Warn("PIN lockout applied",
			zap.String("employee_code", employeeCode),
			zap.Int("failed_count", lockout.FailedCount),
			zap.Duration("delay", delay),
		)
	}

	// Store in Redis
	pipe := s.redis.Pipeline()
	pipe.HSet(ctx, key, "failed_count", fmt.Sprintf("%d", lockout.FailedCount))
	pipe.HSet(ctx, key, "last_attempt", lockout.LastAttempt.Format(time.RFC3339))
	if lockout.LockedUntil != nil {
		pipe.HSet(ctx, key, "locked_until", lockout.LockedUntil.Format(time.RFC3339))
	}
	pipe.Expire(ctx, key, pinLockoutTTL)
	_, err = pipe.Exec(ctx)
	return err
}

// clearPINLockout resets the PIN failure counter.
func (s *Service) clearPINLockout(ctx context.Context, employeeCode string) error {
	key := pinLockoutKeyPrefix + employeeCode
	return s.redis.Del(ctx, key).Err()
}

// blacklistToken adds a token to the blacklist in Redis.
func (s *Service) blacklistToken(ctx context.Context, entry *TokenBlacklistEntry) error {
	key := blacklistKeyPrefix + entry.TokenID
	data := fmt.Sprintf("%s|%s|%s|%s",
		entry.UserID,
		entry.TenantID,
		entry.Type,
		entry.ExpiresAt.Format(time.RFC3339),
	)

	ttl := time.Until(entry.ExpiresAt)
	if ttl <= 0 {
		ttl = 1 * time.Hour // minimum TTL
	}

	return s.redis.Set(ctx, key, data, ttl).Err()
}

// isTokenBlacklisted checks if a token is in the blacklist.
func (s *Service) isTokenBlacklisted(ctx context.Context, tokenID string) (bool, error) {
	key := blacklistKeyPrefix + tokenID
	exists, err := s.redis.Exists(ctx, key).Result()
	if err != nil {
		return false, err
	}
	return exists > 0, nil
}

// CleanupExpiredTokens periodically removes expired blacklist entries.
// This should be run as a background goroutine.
func (s *Service) CleanupExpiredTokens(ctx context.Context) {
	ticker := time.NewTicker(tokenCleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Redis handles TTL expiration automatically
			s.logger.Debug("token cleanup tick - Redis handles TTL expiration")
		}
	}
}
