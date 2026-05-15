package middleware

import (
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/nexus/pos/internal/shared"
	"go.uber.org/zap"
)

// ---------------------------------------------------------------------------
// Centralised error handler
//
// ErrorHandler is designed to be used as Fiber's app-level error handler
// (app.Settings.ErrorHandler).  It maps domain errors to structured HTTP
// responses and ensures every error path returns a JSON envelope.
// ---------------------------------------------------------------------------

// ErrorHandlerConfig allows customisation of the error handler.
type ErrorHandlerConfig struct {
	// Logger is used for error logging.  If nil, errors are not logged.
	Logger *zap.Logger

	// IncludeStacktrace, when true, includes the error chain in the
	// response for non-production environments.
	IncludeStacktrace bool

	// GenericMessage is the message returned for 500 errors in production.
	GenericMessage string
}

// DefaultErrorHandlerConfig returns sensible defaults.
func DefaultErrorHandlerConfig(logger *zap.Logger) ErrorHandlerConfig {
	return ErrorHandlerConfig{
		Logger:            logger,
		IncludeStacktrace: false,
		GenericMessage:    "An internal error occurred. Please try again later.",
	}
}

// ErrorHandler returns a Fiber error handler that converts Go errors
// into standardised JSON responses.
func ErrorHandler(cfg ErrorHandlerConfig) fiber.ErrorHandler {
	logger := cfg.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	return func(c *fiber.Ctx, err error) error {
		if err == nil {
			return nil
		}

		// Determine HTTP status code from the error.
		status := shared.HTTPStatusFromError(err)

		// Extract or build an AppError.
		var appErr *shared.AppError
		if !errors.As(err, &appErr) {
			// Check for Fiber-specific errors.
			var fiberErr *fiber.Error
			if errors.As(err, &fiberErr) {
				appErr = shared.NewAppError(
					errorCodeFromFiberStatus(fiberErr.Code),
					fiberErr.Message,
					fiberErr.Code,
				)
			} else {
				appErr = shared.NewInternalError(err.Error()).WithCause(err)
			}
		}

		// Override the generic 500 message in production.
		if status == fiber.StatusInternalServerError && !cfg.IncludeStacktrace {
			appErr.Message = cfg.GenericMessage
		}

		// Log the error with appropriate severity.
		logError(c, logger, status, err, appErr)

		// Build the response envelope.
		resp := shared.Response{
			Success: false,
			Error:   appErr,
		}

		// Add stacktrace info in debug mode.
		if cfg.IncludeStacktrace {
			appErr.Details["debug"] = fmt.Sprintf("%+v", err)
		}

		// Ensure we don't double-write the response.
		if c.Response().StatusCode() == fiber.StatusOK {
			return c.Status(status).JSON(resp)
		}
		return c.JSON(resp)
	}
}

// ---------------------------------------------------------------------------
// Domain-aware error handler (for use with business-logic errors)
// ---------------------------------------------------------------------------

// DomainErrorHandler returns a middleware that wraps handler execution
// and converts any returned error into a JSON response using the
// shared response envelope format.
func DomainErrorHandler(logger *zap.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		err := c.Next()
		if err == nil {
			return nil
		}

		// Skip if the response has already been written.
		if c.Response().StatusCode() != fiber.StatusOK {
			return err
		}

		status := shared.HTTPStatusFromError(err)

		var appErr *shared.AppError
		if !errors.As(err, &appErr) {
			appErr = shared.NewInternalError("").WithCause(err)
		}

		if status >= 500 {
			logger.Error("domain error",
				zap.Error(err),
				zap.String("method", c.Method()),
				zap.String("path", c.Path()),
				zap.Int("status", status),
				zap.String("tenant_id", TenantID(c)),
				zap.String("user_id", UserIDFromFiber(c)),
			)
		} else if status >= 400 {
			logger.Warn("domain error",
				zap.Error(err),
				zap.String("method", c.Method()),
				zap.String("path", c.Path()),
				zap.Int("status", status),
				zap.String("tenant_id", TenantID(c)),
			)
		}

		return shared.JSONError(c, appErr)
	}
}

// ---------------------------------------------------------------------------
// Validation error builder
// ---------------------------------------------------------------------------

// ValidationError builds a validation error response from a map of field
// errors.  This is typically used by handler input validators.
func ValidationError(c *fiber.Ctx, fieldErrors map[string]string) error {
	details := make(map[string]interface{}, len(fieldErrors))
	for k, v := range fieldErrors {
		details[k] = v
	}
	return shared.JSONValidationError(c, "validation failed", details)
}

// ---------------------------------------------------------------------------
// Recovery middleware
// ---------------------------------------------------------------------------

// Recovery recovers from panics in handlers, logs the stack trace, and
// returns a 500 response.
func Recovery(logger *zap.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		defer func() {
			if r := recover(); r != nil {
				logger.Error("panic recovered",
					zap.Any("panic", r),
					zap.String("method", c.Method()),
					zap.String("path", c.Path()),
					zap.String("tenant_id", TenantID(c)),
				)

				appErr := shared.NewInternalError("an unexpected error occurred")
				_ = c.Status(fiber.StatusInternalServerError).JSON(shared.Response{
					Success: false,
					Error:   appErr,
				})
			}
		}()

		return c.Next()
	}
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// logError logs an HTTP error with the appropriate severity based on status.
func logError(c *fiber.Ctx, logger *zap.Logger, status int, err error, appErr *shared.AppError) {
	fields := []zap.Field{
		zap.Error(err),
		zap.Int("status", status),
		zap.String("method", c.Method()),
		zap.String("path", c.Path()),
		zap.String("code", string(appErr.Code)),
		zap.String("message", appErr.Message),
	}
	if tenantID := TenantID(c); tenantID != "" {
		fields = append(fields, zap.String("tenant_id", tenantID))
	}
	if userID := UserIDFromFiber(c); userID != "" {
		fields = append(fields, zap.String("user_id", userID))
	}

	if status >= 500 {
		logger.Error("HTTP error", fields...)
	} else if status >= 400 {
		logger.Warn("HTTP error", fields...)
	} else {
		logger.Info("HTTP error", fields...)
	}
}

// errorCodeFromFiberStatus maps a Fiber HTTP status code to an ErrorCode.
func errorCodeFromFiberStatus(status int) shared.ErrorCode {
	switch status {
	case fiber.StatusBadRequest:
		return shared.CodeBadRequest
	case fiber.StatusUnauthorized:
		return shared.CodeUnauthorized
	case fiber.StatusForbidden:
		return shared.CodeForbidden
	case fiber.StatusNotFound:
		return shared.CodeNotFound
	case fiber.StatusConflict:
		return shared.CodeConflict
	case fiber.StatusUnprocessableEntity:
		return shared.CodeValidation
	case fiber.StatusTooManyRequests:
		return shared.CodeRateLimit
	case fiber.StatusInternalServerError:
		return shared.CodeInternal
	case fiber.StatusNotImplemented:
		return shared.CodeNotImplemented
	case fiber.StatusServiceUnavailable:
		return shared.CodeServiceUnavailable
	default:
		return shared.CodeInternal
	}
}
