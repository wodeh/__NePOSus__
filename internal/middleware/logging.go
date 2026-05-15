package middleware

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/nexus/pos/internal/shared"
	"go.uber.org/zap"
)

// ---------------------------------------------------------------------------
// Request logging middleware
// ---------------------------------------------------------------------------

// LoggingMiddlewareConfig allows customisation of the logging behaviour.
type LoggingMiddlewareConfig struct {
	// Logger is the zap logger instance.  If nil, a no-op logger is used.
	Logger *zap.Logger

	// SkipPaths is a list of path prefixes that should not be logged
	// (e.g., /health, /metrics).
	SkipPaths []string

	// IncludeBody, when true, logs the request body (careful with PII).
	IncludeBody bool

	// BodyMaxLen caps the logged body length.
	BodyMaxLen int
}

// DefaultLoggingConfig returns a sensible default configuration.
func DefaultLoggingConfig(logger *zap.Logger) LoggingMiddlewareConfig {
	return LoggingMiddlewareConfig{
		Logger:      logger,
		SkipPaths:   []string{"/health", "/metrics", "/readyz", "/livez"},
		IncludeBody: false,
		BodyMaxLen:  1024,
	}
}

// RequestLogger returns a Fiber middleware that logs every HTTP request
// using zap.  Each log entry includes method, path, status, duration,
// tenant, user, and error details.
func RequestLogger(cfg LoggingMiddlewareConfig) fiber.Handler {
	logger := cfg.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	return func(c *fiber.Ctx) error {
		start := time.Now()
		path := c.Path()

		// Skip logging for health-check and metric endpoints.
		for _, skip := range cfg.SkipPaths {
			if strings.HasPrefix(path, skip) {
				return c.Next()
			}
		}

		err := c.Next()
		duration := time.Since(start)

		status := c.Response().StatusCode()
		method := c.Method()

		// Build log fields.
		fields := []zap.Field{
			zap.String("method", method),
			zap.String("path", path),
			zap.Int("status", status),
			zap.Duration("duration", duration),
			zap.String("duration_ms", shared.Duration(duration)),
			zap.String("ip", c.IP()),
			zap.String("request_id", c.Get("X-Request-ID", "")),
		}

		// Add query string if present.
		if query := string(c.Request().URI().QueryString()); query != "" {
			fields = append(fields, zap.String("query", query))
		}

		// Add tenant if resolved.
		tenantID := TenantID(c)
		if tenantID != "" {
			fields = append(fields, zap.String("tenant_id", tenantID))
		}

		// Add authenticated user if present.
		if userID := UserIDFromFiber(c); userID != "" {
			fields = append(fields, zap.String("user_id", userID))
			fields = append(fields, zap.String("role", string(CurrentRole(c))))
		}

		// Add user-agent.
		if ua := c.Get("User-Agent"); ua != "" {
			fields = append(fields, zap.String("user_agent", ua))
		}

		// Add body if enabled and safe.
		if cfg.IncludeBody && status >= 400 {
			body := string(c.Body())
			if len(body) > cfg.BodyMaxLen {
				body = body[:cfg.BodyMaxLen] + "... [truncated]"
			}
			if body != "" {
				fields = append(fields, zap.ByteString("body", c.Body()))
			}
		}

		// Log at appropriate level based on status code.
		if err != nil {
			fields = append(fields, zap.Error(err))
		}

		switch {
		case status >= 500:
			logger.Error("HTTP request", fields...)
		case status >= 400:
			logger.Warn("HTTP request", fields...)
		case status >= 300:
			logger.Info("HTTP request (redirect)", fields...)
		default:
			logger.Info("HTTP request", fields...)
		}

		return err
	}
}
