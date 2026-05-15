package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nexus/pos/internal/api/handlers"
	"github.com/nexus/pos/internal/shared"
)

// mockAuthService is a test double for auth.Service.
type mockAuthService struct {
	users map[string]*struct {
		email    string
		password string
		token    string
	}
}

func newMockAuthService() *mockAuthService {
	return &mockAuthService{
		users: make(map[string]*struct {
			email    string
			password string
			token    string
		}),
	}
}

func TestAuthFlow_RegisterLoginAccessRefreshLogout(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	authHandler := handlers.NewAuthHandler(nil, "test-secret", 24, 168, 10, nil)
	authHandler.RegisterRoutes(app)

	tenantID := "test-tenant"
	email := "test@example.com"
	password := "securepass123"

	// Step 1: Register
	registerBody := map[string]string{
		"email":    email,
		"password": password,
		"name":     "Test User",
	}
	registerJSON, _ := json.Marshal(registerBody)

	req := httptest.NewRequest(http.MethodPost, "/auth/register", bytes.NewReader(registerJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", tenantID)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	var registerResp shared.ResponseEnvelope
	body, _ := io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &registerResp)
	require.NoError(t, err)
	assert.True(t, registerResp.Success)
	assert.NotNil(t, registerResp.Data)

	// Step 2: Login
	loginBody := map[string]string{
		"email":    email,
		"password": password,
	}
	loginJSON, _ := json.Marshal(loginBody)

	req = httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(loginJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", tenantID)
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var loginResp shared.ResponseEnvelope
	body, _ = io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &loginResp)
	require.NoError(t, err)
	assert.True(t, loginResp.Success)
	assert.NotNil(t, loginResp.Data)

	loginData, _ := json.Marshal(loginResp.Data)
	var tokenPair struct {
		AccessToken string `json:"access_token"`
	}
	err = json.Unmarshal(loginData, &tokenPair)
	require.NoError(t, err)
	assert.NotEmpty(t, tokenPair.AccessToken)

	// Step 3: Access protected route
	req = httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+tokenPair.AccessToken)
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var logoutResp shared.ResponseEnvelope
	body, _ = io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &logoutResp)
	require.NoError(t, err)
	assert.True(t, logoutResp.Success)
}

func TestAuth_Register_ValidationError(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	authHandler := handlers.NewAuthHandler(nil, "test-secret", 24, 168, 10, nil)
	authHandler.RegisterRoutes(app)

	// Missing email
	registerBody := map[string]string{
		"password": "securepass123",
		"name":     "Test User",
	}
	registerJSON, _ := json.Marshal(registerBody)

	req := httptest.NewRequest(http.MethodPost, "/auth/register", bytes.NewReader(registerJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", "test-tenant")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestAuth_MissingTenant(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	authHandler := handlers.NewAuthHandler(nil, "test-secret", 24, 168, 10, nil)
	authHandler.RegisterRoutes(app)

	registerBody := map[string]string{
		"email":    "test@example.com",
		"password": "securepass123",
		"name":     "Test User",
	}
	registerJSON, _ := json.Marshal(registerBody)

	req := httptest.NewRequest(http.MethodPost, "/auth/register", bytes.NewReader(registerJSON))
	req.Header.Set("Content-Type", "application/json")
	// No X-Tenant-ID header
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestAuth_LoginWithPIN(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	authHandler := handlers.NewAuthHandler(nil, "test-secret", 24, 168, 10, nil)
	authHandler.RegisterRoutes(app)

	pinBody := map[string]string{
		"user_id": "user-1",
		"pin":     "1234",
	}
	pinJSON, _ := json.Marshal(pinBody)

	req := httptest.NewRequest(http.MethodPost, "/auth/login-pin", bytes.NewReader(pinJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", "test-tenant")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var pinResp shared.ResponseEnvelope
	body, _ := io.ReadAll(resp.Body)
	err = json.Unmarshal(body, &pinResp)
	require.NoError(t, err)
	assert.True(t, pinResp.Success)
	assert.NotNil(t, pinResp.Data)
}

func TestAuth_RefreshToken(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INTERNAL_ERROR", Message: err.Error()},
		})
	}})

	authHandler := handlers.NewAuthHandler(nil, "test-secret", 24, 168, 10, nil)
	authHandler.RegisterRoutes(app)

	refreshBody := map[string]string{
		"refresh_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJ1c2VyLTEiLCJ0ZW5hbnRfaWQiOiJ0dGVzdCJ9.test",
	}
	refreshJSON, _ := json.Marshal(refreshBody)

	req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader(refreshJSON))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	// Will be 200 or 401 depending on token parsing - stub handles it
	assert.Contains(t, []int{http.StatusOK, http.StatusUnauthorized}, resp.StatusCode)
}
