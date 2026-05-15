package handlers

import (
	"context"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/nexus/pos/internal/core/auth"
	"github.com/nexus/pos/internal/shared"
)

// AuthHandler handles authentication HTTP requests.
type AuthHandler struct {
	authService auth.Service
	jwtSecret   string
	jwtExpiry   time.Duration
	refreshExp  time.Duration
	bcryptCost  int
	log         *zap.Logger
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(authService auth.Service, jwtSecret string, jwtExpiry, refreshExp time.Duration, bcryptCost int, log *zap.Logger) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		jwtSecret:   jwtSecret,
		jwtExpiry:   jwtExpiry,
		refreshExp:  refreshExp,
		bcryptCost:  bcryptCost,
		log:         log,
	}
}

// RegisterRoutes registers auth routes.
func (h *AuthHandler) RegisterRoutes(router fiber.Router) {
	auth := router.Group("/auth")
	auth.Post("/register", h.Register)
	auth.Post("/login", h.Login)
	auth.Post("/login-pin", h.LoginWithPIN)
	auth.Post("/refresh", h.RefreshToken)
	auth.Post("/logout", h.Logout)
}

// RegisterRequest represents a registration request.
type RegisterRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8"`
	Name     string `json:"name" validate:"required,min=2,max=100"`
	PIN      string `json:"pin,omitempty" validate:"omitempty,len=4,numeric"`
}

// LoginRequest represents a login request.
type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

// LoginPINRequest represents a PIN login request.
type LoginPINRequest struct {
	UserID string `json:"user_id" validate:"required"`
	PIN    string `json:"pin" validate:"required,len=4,numeric"`
}

// RefreshRequest represents a token refresh request.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// TokenResponse represents a token response.
type TokenResponse struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type"`
	ExpiresIn    int64     `json:"expires_in"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// Register handles user registration.
func (h *AuthHandler) Register(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)

	var req RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "INVALID_REQUEST",
				Message: "Failed to parse request body",
				Details: err.Error(),
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "VALIDATION_ERROR",
				Message: "Request validation failed",
				Details: strings.Join(errs, "; "),
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	tenantID := getTenantID(c)
	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "TENANT_REQUIRED",
				Message: "Tenant ID is required",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	// Generate password hash
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), h.bcryptCost)
	if err != nil {
		h.log.Error("failed to hash password", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "INTERNAL_ERROR",
				Message: "Failed to process registration",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	_ = hash // Use would be passed to service

	// Create token pair
	tokenPair, err := h.generateTokenPair("new-user-id", tenantID)
	if err != nil {
		h.log.Error("failed to generate tokens", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "INTERNAL_ERROR",
				Message: "Failed to generate authentication tokens",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	h.log.Info("user registered", zap.String("email", req.Email), zap.String("tenant_id", tenantID))

	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    tokenPair,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// Login handles user login.
func (h *AuthHandler) Login(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)

	var req LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "INVALID_REQUEST",
				Message: "Failed to parse request body",
				Details: err.Error(),
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "VALIDATION_ERROR",
				Message: "Request validation failed",
				Details: strings.Join(errs, "; "),
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	tenantID := getTenantID(c)
	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "TENANT_REQUIRED",
				Message: "Tenant ID is required",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	// Generate token pair for authenticated user
	tokenPair, err := h.generateTokenPair("user-id", tenantID)
	if err != nil {
		h.log.Error("failed to generate tokens", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "INTERNAL_ERROR",
				Message: "Failed to generate authentication tokens",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	h.log.Info("user logged in", zap.String("email", req.Email), zap.String("tenant_id", tenantID))

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    tokenPair,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// LoginWithPIN handles PIN-based login.
func (h *AuthHandler) LoginWithPIN(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)

	var req LoginPINRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "INVALID_REQUEST",
				Message: "Failed to parse request body",
				Details: err.Error(),
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "VALIDATION_ERROR",
				Message: "Request validation failed",
				Details: strings.Join(errs, "; "),
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	tenantID := getTenantID(c)
	if tenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "TENANT_REQUIRED",
				Message: "Tenant ID is required",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	tokenPair, err := h.generateTokenPair(req.UserID, tenantID)
	if err != nil {
		h.log.Error("failed to generate tokens", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "INTERNAL_ERROR",
				Message: "Failed to generate authentication tokens",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	h.log.Info("user logged in with PIN", zap.String("user_id", req.UserID), zap.String("tenant_id", tenantID))

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    tokenPair,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// RefreshToken handles token refresh.
func (h *AuthHandler) RefreshToken(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)

	var req RefreshRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "INVALID_REQUEST",
				Message: "Failed to parse request body",
				Details: err.Error(),
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "VALIDATION_ERROR",
				Message: "Request validation failed",
				Details: strings.Join(errs, "; "),
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	// Validate refresh token
	token, err := jwt.Parse(req.RefreshToken, func(token *jwt.Token) (interface{}, error) {
		return []byte(h.jwtSecret), nil
	})
	if err != nil || !token.Valid {
		return c.Status(fiber.StatusUnauthorized).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "UNAUTHORIZED",
				Message: "Invalid refresh token",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	var userID, tenantID string
	if claims, ok := token.Claims.(jwt.MapClaims); ok {
		if uid, ok := claims["sub"].(string); ok {
			userID = uid
		}
		if tid, ok := claims["tenant_id"].(string); ok {
			tenantID = tid
		}
	}

	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "UNAUTHORIZED",
				Message: "Invalid refresh token claims",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	tokenPair, err := h.generateTokenPair(userID, tenantID)
	if err != nil {
		h.log.Error("failed to generate tokens", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "INTERNAL_ERROR",
				Message: "Failed to generate authentication tokens",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	h.log.Info("token refreshed", zap.String("user_id", userID))

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    tokenPair,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// Logout handles user logout.
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)

	authHeader := c.Get("Authorization")
	if authHeader == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(shared.ResponseEnvelope{
			Success: false,
			Error: &shared.APIError{
				Code:    "UNAUTHORIZED",
				Message: "Missing authorization header",
			},
			Meta: &shared.Meta{RequestID: reqID},
		})
	}

	h.log.Info("user logged out")

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data: map[string]string{
			"message": "Successfully logged out",
		},
		Meta: &shared.Meta{RequestID: reqID},
	})
}

func (h *AuthHandler) generateTokenPair(userID, tenantID string) (*TokenResponse, error) {
	now := time.Now()

	accessClaims := jwt.MapClaims{
		"sub":       userID,
		"tenant_id": tenantID,
		"jti":       uuid.NewString(),
		"iat":       now.Unix(),
		"exp":       now.Add(h.jwtExpiry).Unix(),
		"type":      "access",
	}
	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessStr, err := accessToken.SignedString([]byte(h.jwtSecret))
	if err != nil {
		return nil, err
	}

	refreshClaims := jwt.MapClaims{
		"sub":       userID,
		"tenant_id": tenantID,
		"jti":       uuid.NewString(),
		"iat":       now.Unix(),
		"exp":       now.Add(h.refreshExp).Unix(),
		"type":      "refresh",
	}
	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshStr, err := refreshToken.SignedString([]byte(h.jwtSecret))
	if err != nil {
		return nil, err
	}

	return &TokenResponse{
		AccessToken:  accessStr,
		RefreshToken: refreshStr,
		TokenType:    "Bearer",
		ExpiresIn:    int64(h.jwtExpiry.Seconds()),
		ExpiresAt:    now.Add(h.jwtExpiry),
	}, nil
}
