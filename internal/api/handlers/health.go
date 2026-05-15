package handlers

import (
	"context"
	"runtime"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/nexus/pos/internal/shared"
)

// HealthHandler handles health check HTTP requests.
type HealthHandler struct {
	version   string
	startTime time.Time
	dbChecker func(ctx context.Context) error
}

// NewHealthHandler creates a new HealthHandler.
func NewHealthHandler(version string, dbChecker func(ctx context.Context) error) *HealthHandler {
	return &HealthHandler{
		version:   version,
		startTime: time.Now(),
		dbChecker: dbChecker,
	}
}

// RegisterRoutes registers health routes.
func (h *HealthHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/health", h.Health)
	router.Get("/health/live", h.Liveness)
	router.Get("/health/ready", h.Readiness)
}

// HealthResponse represents a health check response.
type HealthResponse struct {
	Status    string            `json:"status"`
	Version   string            `json:"version"`
	Uptime    string            `json:"uptime"`
	Timestamp string            `json:"timestamp"`
	Checks    map[string]string `json:"checks,omitempty"`
	Runtime   RuntimeInfo       `json:"runtime"`
}

// RuntimeInfo contains runtime information.
type RuntimeInfo struct {
	GoVersion    string `json:"go_version"`
	NumGoroutine int    `json:"num_goroutine"`
	NumCPU       int    `json:"num_cpu"`
	MemAllocMB   uint64 `json:"mem_alloc_mb"`
}

// Health returns comprehensive health status.
func (h *HealthHandler) Health(c *fiber.Ctx) error {
	ctx := c.UserContext()

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	checks := map[string]string{}

	// Check DB
	if h.dbChecker != nil {
		if err := h.dbChecker(ctx); err != nil {
			checks["database"] = "unhealthy: " + err.Error()
		} else {
			checks["database"] = "healthy"
		}
	}

	status := "healthy"
	for _, v := range checks {
		if v != "healthy" {
			status = "degraded"
			break
		}
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data: HealthResponse{
			Status:    status,
			Version:   h.version,
			Uptime:    time.Since(h.startTime).String(),
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			Checks:    checks,
			Runtime: RuntimeInfo{
				GoVersion:    runtime.Version(),
				NumGoroutine: runtime.NumGoroutine(),
				NumCPU:       runtime.NumCPU(),
				MemAllocMB:   m.Alloc / 1024 / 1024,
			},
		},
		Meta: &shared.Meta{Timestamp: time.Now().Unix()},
	})
}

// Liveness returns liveness probe status.
func (h *HealthHandler) Liveness(c *fiber.Ctx) error {
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data: map[string]string{
			"status": "alive",
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		},
	})
}

// Readiness returns readiness probe status.
func (h *HealthHandler) Readiness(c *fiber.Ctx) error {
	ctx := c.UserContext()

	ready := true
	if h.dbChecker != nil {
		if err := h.dbChecker(ctx); err != nil {
			ready = false
		}
	}

	if !ready {
		return c.Status(fiber.StatusServiceUnavailable).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "NOT_READY", Message: "Service is not ready"},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data: map[string]string{
			"status": "ready",
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		},
	})
}
