package shared

import (
	"errors"
	"fmt"
	"net/http"
)

// ---------------------------------------------------------------------------
// Sentinel domain errors — these can be compared with errors.Is.
// ---------------------------------------------------------------------------

var (
	ErrNotFound         = errors.New("resource not found")
	ErrUnauthorized     = errors.New("unauthorized")
	ErrForbidden        = errors.New("forbidden")
	ErrConflict         = errors.New("resource conflict")
	ErrValidation       = errors.New("validation failed")
	ErrTenantNotFound   = errors.New("tenant not found")
	ErrModuleInactive   = errors.New("module is inactive")
	ErrFeatureDisabled  = errors.New("feature is disabled")
	ErrIdempotency      = errors.New("idempotency key conflict")
	ErrPaymentFailed    = errors.New("payment processing failed")
	ErrOfflineQueue     = errors.New("item queued for offline sync")
	ErrRateLimit        = errors.New("rate limit exceeded")
	ErrServiceUnavailable = errors.New("service unavailable")
	ErrInternal         = errors.New("internal server error")
	ErrBadRequest       = errors.New("bad request")
	ErrDatabase         = errors.New("database error")
	ErrExternalService  = errors.New("external service error")
	ErrTimeout          = errors.New("request timeout")
	ErrUnprocessable    = errors.New("unprocessable entity")
	ErrTooManyRequests  = errors.New("too many requests")
	ErrGone             = errors.New("resource gone")
	ErrNotImplemented   = errors.New("not implemented")
	ErrAlreadyExists    = errors.New("resource already exists")
)

// ---------------------------------------------------------------------------
// AppError — structured application error with code, message, HTTP status
// and optional underlying cause.
// ---------------------------------------------------------------------------

// ErrorCode is a machine-readable error identifier.
type ErrorCode string

const (
	CodeNotFound         ErrorCode = "NOT_FOUND"
	CodeUnauthorized     ErrorCode = "UNAUTHORIZED"
	CodeForbidden        ErrorCode = "FORBIDDEN"
	CodeConflict         ErrorCode = "CONFLICT"
	CodeValidation       ErrorCode = "VALIDATION_ERROR"
	CodeTenantNotFound   ErrorCode = "TENANT_NOT_FOUND"
	CodeModuleInactive   ErrorCode = "MODULE_INACTIVE"
	CodeFeatureDisabled  ErrorCode = "FEATURE_DISABLED"
	CodeIdempotency      ErrorCode = "IDEMPOTENCY_ERROR"
	CodePaymentFailed    ErrorCode = "PAYMENT_FAILED"
	CodeOfflineQueue     ErrorCode = "OFFLINE_QUEUED"
	CodeRateLimit        ErrorCode = "RATE_LIMITED"
	CodeServiceUnavailable ErrorCode = "SERVICE_UNAVAILABLE"
	CodeInternal         ErrorCode = "INTERNAL_ERROR"
	CodeBadRequest       ErrorCode = "BAD_REQUEST"
	CodeDatabase         ErrorCode = "DATABASE_ERROR"
	CodeExternalService  ErrorCode = "EXTERNAL_SERVICE_ERROR"
	CodeTimeout          ErrorCode = "TIMEOUT"
	CodeUnprocessable    ErrorCode = "UNPROCESSABLE_ENTITY"
	CodeTooManyRequests  ErrorCode = "TOO_MANY_REQUESTS"
	CodeGone             ErrorCode = "GONE"
	CodeNotImplemented   ErrorCode = "NOT_IMPLEMENTED"
	CodeAlreadyExists    ErrorCode = "ALREADY_EXISTS"
)

// AppError is the primary error type used across the application.
type AppError struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
	Status  int       `json:"status"`
	Cause   error     `json:"-"`
	Details map[string]interface{} `json:"details,omitempty"`
}

// NewAppError creates a new AppError with the provided code, message
// and HTTP status.
func NewAppError(code ErrorCode, message string, status int) *AppError {
	return &AppError{
		Code:    code,
		Message: message,
		Status:  status,
		Details: make(map[string]interface{}),
	}
}

// Error implements the error interface.
func (e *AppError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap returns the underlying cause for errors.Is/As support.
func (e *AppError) Unwrap() error {
	return e.Cause
}

// WithCause attaches an underlying error to the AppError.
func (e *AppError) WithCause(err error) *AppError {
	e.Cause = err
	return e
}

// WithDetail adds a key-value detail to the error response.
func (e *AppError) WithDetail(key string, value interface{}) *AppError {
	e.Details[key] = value
	return e
}

// IsNotFound returns true if err (or any wrapped error) is ErrNotFound.
func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound)
}

// IsUnauthorized returns true if err is ErrUnauthorized.
func IsUnauthorized(err error) bool {
	return errors.Is(err, ErrUnauthorized)
}

// IsForbidden returns true if err is ErrForbidden.
func IsForbidden(err error) bool {
	return errors.Is(err, ErrForbidden)
}

// IsConflict returns true if err is ErrConflict.
func IsConflict(err error) bool {
	return errors.Is(err, ErrConflict)
}

// IsValidation returns true if err is ErrValidation.
func IsValidation(err error) bool {
	return errors.Is(err, ErrValidation)
}

// IsTenantNotFound returns true if err is ErrTenantNotFound.
func IsTenantNotFound(err error) bool {
	return errors.Is(err, ErrTenantNotFound)
}

// ---------------------------------------------------------------------------
// Factory helpers — create domain-specific errors pre-configured with
// the correct HTTP status and error code.
// ---------------------------------------------------------------------------

// NewNotFoundError creates a NOT_FOUND AppError.
func NewNotFoundError(resource string, id string) *AppError {
	msg := fmt.Sprintf("%s not found", resource)
	if id != "" {
		msg = fmt.Sprintf("%s with id '%s' not found", resource, id)
	}
	return NewAppError(CodeNotFound, msg, http.StatusNotFound)
}

// NewUnauthorizedError creates an UNAUTHORIZED AppError.
func NewUnauthorizedError(msg string) *AppError {
	if msg == "" {
		msg = "authentication required"
	}
	return NewAppError(CodeUnauthorized, msg, http.StatusUnauthorized).WithCause(ErrUnauthorized)
}

// NewForbiddenError creates a FORBIDDEN AppError.
func NewForbiddenError(msg string) *AppError {
	if msg == "" {
		msg = "you do not have permission to perform this action"
	}
	return NewAppError(CodeForbidden, msg, http.StatusForbidden).WithCause(ErrForbidden)
}

// NewConflictError creates a CONFLICT AppError.
func NewConflictError(msg string) *AppError {
	if msg == "" {
		msg = "resource conflict"
	}
	return NewAppError(CodeConflict, msg, http.StatusConflict).WithCause(ErrConflict)
}

// NewValidationError creates a VALIDATION_ERROR AppError.
func NewValidationError(msg string) *AppError {
	if msg == "" {
		msg = "validation failed"
	}
	return NewAppError(CodeValidation, msg, http.StatusUnprocessableEntity).WithCause(ErrValidation)
}

// NewTenantNotFoundError creates a TENANT_NOT_FOUND AppError.
func NewTenantNotFoundError(tenantID string) *AppError {
	return NewAppError(CodeTenantNotFound,
		fmt.Sprintf("tenant '%s' not found", tenantID),
		http.StatusNotFound,
	).WithCause(ErrTenantNotFound)
}

// NewModuleInactiveError creates a MODULE_INACTIVE AppError.
func NewModuleInactiveError(module string) *AppError {
	return NewAppError(CodeModuleInactive,
		fmt.Sprintf("module '%s' is currently inactive", module),
		http.StatusForbidden,
	).WithCause(ErrModuleInactive)
}

// NewFeatureDisabledError creates a FEATURE_DISABLED AppError.
func NewFeatureDisabledError(feature string) *AppError {
	return NewAppError(CodeFeatureDisabled,
		fmt.Sprintf("feature '%s' is disabled", feature),
		http.StatusForbidden,
	).WithCause(ErrFeatureDisabled)
}

// NewIdempotencyError creates an IDEMPOTENCY_ERROR AppError.
func NewIdempotencyError(msg string) *AppError {
	if msg == "" {
		msg = "idempotency key conflict"
	}
	return NewAppError(CodeIdempotency, msg, http.StatusConflict).WithCause(ErrIdempotency)
}

// NewPaymentFailedError creates a PAYMENT_FAILED AppError.
func NewPaymentFailedError(msg string) *AppError {
	if msg == "" {
		msg = "payment processing failed"
	}
	return NewAppError(CodePaymentFailed, msg, http.StatusPaymentRequired).WithCause(ErrPaymentFailed)
}

// NewOfflineQueueError creates an OFFLINE_QUEUED AppError.
func NewOfflineQueueError(msg string) *AppError {
	if msg == "" {
		msg = "item queued for offline synchronization"
	}
	return NewAppError(CodeOfflineQueue, msg, http.StatusAccepted).WithCause(ErrOfflineQueue)
}

// NewRateLimitError creates a RATE_LIMITED AppError.
func NewRateLimitError(msg string) *AppError {
	if msg == "" {
		msg = "rate limit exceeded"
	}
	return NewAppError(CodeRateLimit, msg, http.StatusTooManyRequests).WithCause(ErrRateLimit)
}

// NewInternalError creates an INTERNAL_ERROR AppError.
func NewInternalError(msg string) *AppError {
	if msg == "" {
		msg = "an internal error occurred"
	}
	return NewAppError(CodeInternal, msg, http.StatusInternalServerError).WithCause(ErrInternal)
}

// NewBadRequestError creates a BAD_REQUEST AppError.
func NewBadRequestError(msg string) *AppError {
	if msg == "" {
		msg = "bad request"
	}
	return NewAppError(CodeBadRequest, msg, http.StatusBadRequest).WithCause(ErrBadRequest)
}

// NewTimeoutError creates a TIMEOUT AppError.
func NewTimeoutError(msg string) *AppError {
	if msg == "" {
		msg = "request timed out"
	}
	return NewAppError(CodeTimeout, msg, http.StatusRequestTimeout).WithCause(ErrTimeout)
}

// NewAlreadyExistsError creates an ALREADY_EXISTS AppError.
func NewAlreadyExistsError(resource string) *AppError {
	return NewAppError(CodeAlreadyExists,
		fmt.Sprintf("%s already exists", resource),
		http.StatusConflict,
	).WithCause(ErrAlreadyExists)
}

// ---------------------------------------------------------------------------
// HTTP status helpers
// ---------------------------------------------------------------------------

// HTTPStatusFromError returns the appropriate HTTP status code for an
// error.  Unknown errors map to 500.
func HTTPStatusFromError(err error) int {
	if err == nil {
		return http.StatusOK
	}

	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.Status
	}

	switch {
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, ErrConflict), errors.Is(err, ErrIdempotency):
		return http.StatusConflict
	case errors.Is(err, ErrValidation):
		return http.StatusUnprocessableEntity
	case errors.Is(err, ErrTenantNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrModuleInactive), errors.Is(err, ErrFeatureDisabled):
		return http.StatusForbidden
	case errors.Is(err, ErrPaymentFailed):
		return http.StatusPaymentRequired
	case errors.Is(err, ErrOfflineQueue):
		return http.StatusAccepted
	case errors.Is(err, ErrRateLimit), errors.Is(err, ErrTooManyRequests):
		return http.StatusTooManyRequests
	case errors.Is(err, ErrTimeout):
		return http.StatusRequestTimeout
	case errors.Is(err, ErrBadRequest):
		return http.StatusBadRequest
	case errors.Is(err, ErrAlreadyExists):
		return http.StatusConflict
	case errors.Is(err, ErrNotImplemented):
		return http.StatusNotImplemented
	case errors.Is(err, ErrGone):
		return http.StatusGone
	case errors.Is(err, ErrServiceUnavailable):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// ErrorCodeFromError extracts an ErrorCode from an error value.
func ErrorCodeFromError(err error) ErrorCode {
	if err == nil {
		return ""
	}

	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}

	switch {
	case errors.Is(err, ErrNotFound):
		return CodeNotFound
	case errors.Is(err, ErrUnauthorized):
		return CodeUnauthorized
	case errors.Is(err, ErrForbidden):
		return CodeForbidden
	case errors.Is(err, ErrConflict):
		return CodeConflict
	case errors.Is(err, ErrValidation):
		return CodeValidation
	case errors.Is(err, ErrTenantNotFound):
		return CodeTenantNotFound
	case errors.Is(err, ErrModuleInactive):
		return CodeModuleInactive
	case errors.Is(err, ErrFeatureDisabled):
		return CodeFeatureDisabled
	case errors.Is(err, ErrIdempotency):
		return CodeIdempotency
	case errors.Is(err, ErrPaymentFailed):
		return CodePaymentFailed
	case errors.Is(err, ErrOfflineQueue):
		return CodeOfflineQueue
	case errors.Is(err, ErrRateLimit):
		return CodeRateLimit
	case errors.Is(err, ErrTimeout):
		return CodeTimeout
	case errors.Is(err, ErrBadRequest):
		return CodeBadRequest
	case errors.Is(err, ErrAlreadyExists):
		return CodeAlreadyExists
	case errors.Is(err, ErrNotImplemented):
		return CodeNotImplemented
	case errors.Is(err, ErrServiceUnavailable):
		return CodeServiceUnavailable
	default:
		return CodeInternal
	}
}

// ErrorResponse is the JSON structure returned to clients on error.
type ErrorResponse struct {
	Success bool        `json:"success"`
	Error   *AppError   `json:"error"`
	Meta    *ResponseMeta `json:"meta,omitempty"`
}
