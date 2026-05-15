package shared

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// loggerKey is the type used for logger storage in context.
type loggerKey struct{}

// NewLogger creates a production-ready zap logger configured for the
// given environment.  In development mode it uses a human-readable
// console encoder; in production it uses JSON.
func NewLogger(env string) *zap.Logger {
	var cfg zap.Config

	if env == "development" || env == "dev" {
		cfg = zap.NewDevelopmentConfig()
		cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
		cfg.EncoderConfig.EncodeTime = zapcore.TimeEncoderOfLayout(time.RFC3339)
		cfg.EncoderConfig.CallerKey = "caller"
		cfg.EncoderConfig.StacktraceKey = "stacktrace"
	} else {
		cfg = zap.NewProductionConfig()
		cfg.EncoderConfig.TimeKey = "timestamp"
		cfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
		cfg.EncoderConfig.CallerKey = "caller"
		cfg.EncoderConfig.StacktraceKey = "stacktrace"
		cfg.DisableStacktrace = false
	}

	level := zapcore.InfoLevel
	if lvl := os.Getenv("LOG_LEVEL"); lvl != "" {
		if l, err := zapcore.ParseLevel(lvl); err == nil {
			level = l
		}
	}
	cfg.Level = zap.NewAtomicLevelAt(level)

	logger, err := cfg.Build(
		zap.AddCaller(),
		zap.AddCallerSkip(0),
		zap.AddStacktrace(zapcore.ErrorLevel),
	)
	if err != nil {
		// Fall back to a basic production logger.
		logger = zap.New(zapcore.NewCore(
			zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()),
			zapcore.AddSync(os.Stderr),
			zapcore.InfoLevel,
		))
	}

	return logger
}

// WithLogger stores a logger inside a context.
func WithLogger(ctx context.Context, logger *zap.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger)
}

// Logger extracts a zap.Logger from the context.  If none is found it
// returns a no-op logger so callers never have to check for nil.
func Logger(ctx context.Context) *zap.Logger {
	if l, ok := ctx.Value(loggerKey{}).(*zap.Logger); ok && l != nil {
		return l
	}
	return zap.NewNop()
}

// LogError logs an error with contextual fields extracted from the context.
func LogError(ctx context.Context, msg string, err error, fields ...zap.Field) {
	logger := Logger(ctx)
	allFields := appendContextFields(ctx, fields...)
	if err != nil {
		allFields = append(allFields, zap.Error(err))
	}
	logger.Error(msg, allFields...)
}

// LogInfo logs an info-level message with contextual fields.
func LogInfo(ctx context.Context, msg string, fields ...zap.Field) {
	logger := Logger(ctx)
	allFields := appendContextFields(ctx, fields...)
	logger.Info(msg, allFields...)
}

// LogDebug logs a debug-level message with contextual fields.
func LogDebug(ctx context.Context, msg string, fields ...zap.Field) {
	logger := Logger(ctx)
	allFields := appendContextFields(ctx, fields...)
	logger.Debug(msg, allFields...)
}

// LogWarn logs a warning-level message with contextual fields.
func LogWarn(ctx context.Context, msg string, fields ...zap.Field) {
	logger := Logger(ctx)
	allFields := appendContextFields(ctx, fields...)
	logger.Warn(msg, allFields...)
}

// LogFatal logs a fatal-level message and then exits.
func LogFatal(ctx context.Context, msg string, err error, fields ...zap.Field) {
	logger := Logger(ctx)
	allFields := appendContextFields(ctx, fields...)
	if err != nil {
		allFields = append(allFields, zap.Error(err))
	}
	logger.Fatal(msg, allFields...)
}

// Sync flushes any buffered log entries.  It should be called before
// the application exits.
func Sync(logger *zap.Logger) {
	_ = logger.Sync()
}

// appendContextFields adds request-scoped fields (tenant, request-id,
// user-id) when they are present in the context.
func appendContextFields(ctx context.Context, fields ...zap.Field) []zap.Field {
	result := make([]zap.Field, 0, len(fields)+4)
	result = append(result, fields...)

	if tenantID, ok := TenantIDFromContext(ctx); ok && tenantID != "" {
		result = append(result, zap.String("tenant_id", tenantID))
	}
	if reqID, ok := RequestIDFromContext(ctx); ok && reqID != "" {
		result = append(result, zap.String("request_id", reqID))
	}
	if userID, ok := UserIDFromContext(ctx); ok && userID != "" {
		result = append(result, zap.String("user_id", userID))
	}

	return result
}

// ---- Context key types (used by appendContextFields) ----

type tenantIDKey struct{}
type requestIDKey struct{}
type userIDKey struct{}

// TenantIDFromContext extracts the tenant identifier from ctx.
func TenantIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(tenantIDKey{}).(string)
	return v, ok
}

// WithTenantID injects a tenant identifier into ctx.
func WithTenantID(ctx context.Context, tenantID string) context.Context {
	return context.WithValue(ctx, tenantIDKey{}, tenantID)
}

// RequestIDFromContext extracts the request correlation id from ctx.
func RequestIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(requestIDKey{}).(string)
	return v, ok
}

// WithRequestID injects a request correlation id into ctx.
func WithRequestID(ctx context.Context, reqID string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, reqID)
}

// UserIDFromContext extracts the authenticated user identifier from ctx.
func UserIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(userIDKey{}).(string)
	return v, ok
}

// WithUserID injects an authenticated user identifier into ctx.
func WithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userIDKey{}, userID)
}

// LoggerSugar returns a sugared logger from the context for quick
// printf-style logging.
func LoggerSugar(ctx context.Context) *zap.SugaredLogger {
	return Logger(ctx).Sugar()
}

// Named returns a named logger derived from the context logger.
func Named(ctx context.Context, name string) *zap.Logger {
	return Logger(ctx).Named(name)
}

// Duration returns a human-readable duration string.
func Duration(d time.Duration) string {
	return fmt.Sprintf("%.3fms", float64(d.Nanoseconds())/1e6)
}
