package shared

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// ---------------------------------------------------------------------------
// Response envelope
// ---------------------------------------------------------------------------

// Response is the standard JSON envelope returned by every API endpoint.
type Response struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   *AppError   `json:"error,omitempty"`
	Meta    *ResponseMeta `json:"meta,omitempty"`
}

// ResponseMeta holds pagination and cursor metadata.
type ResponseMeta struct {
	Page       int    `json:"page,omitempty"`
	PageSize   int    `json:"page_size,omitempty"`
	Total      int64  `json:"total,omitempty"`
	TotalPages int64  `json:"total_pages,omitempty"`
	NextCursor string `json:"next_cursor,omitempty"`
	PrevCursor string `json:"prev_cursor,omitempty"`
	HasMore    bool   `json:"has_more,omitempty"`
}

// NewSuccessResponse creates a successful response envelope wrapping data.
func NewSuccessResponse(data interface{}) Response {
	return Response{
		Success: true,
		Data:    data,
	}
}

// NewSuccessResponseWithMeta creates a successful response with metadata.
func NewSuccessResponseWithMeta(data interface{}, meta *ResponseMeta) Response {
	return Response{
		Success: true,
		Data:    data,
		Meta:    meta,
	}
}

// NewErrorResponse creates an error response envelope.
func NewErrorResponse(err *AppError) Response {
	return Response{
		Success: false,
		Error:   err,
	}
}

// ---------------------------------------------------------------------------
// Pagination helpers
// ---------------------------------------------------------------------------

// Paginate calculates pagination metadata from total count, current page
// and page size.
func Paginate(total int64, page, pageSize int) *ResponseMeta {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	totalPages := int64(math.Ceil(float64(total) / float64(pageSize)))
	if totalPages < 1 {
		totalPages = 1
	}

	return &ResponseMeta{
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: totalPages,
		HasMore:    int64(page) < totalPages,
	}
}

// PaginateFromParams builds pagination metadata from request parameters.
// page and pageSize are validated and clamped to safe defaults.
func PaginateFromParams(total int64, page, pageSize int) *ResponseMeta {
	return Paginate(total, page, pageSize)
}

// Offset returns the SQL OFFSET value for the current page.
func (m *ResponseMeta) Offset() int {
	if m == nil || m.Page < 1 {
		return 0
	}
	return (m.Page - 1) * m.PageSize
}

// Limit returns the SQL LIMIT value (page size).
func (m *ResponseMeta) Limit() int {
	if m == nil || m.PageSize < 1 {
		return 20
	}
	return m.PageSize
}

// ---------------------------------------------------------------------------
// Fiber JSON response helpers
// ---------------------------------------------------------------------------

// JSON writes a successful JSON response with HTTP 200.
func JSON(c *fiber.Ctx, data interface{}) error {
	return c.Status(fiber.StatusOK).JSON(Response{
		Success: true,
		Data:    data,
	})
}

// JSONCreated writes a successful JSON response with HTTP 201.
func JSONCreated(c *fiber.Ctx, data interface{}) error {
	return c.Status(fiber.StatusCreated).JSON(Response{
		Success: true,
		Data:    data,
	})
}

// JSONAccepted writes a JSON response with HTTP 202.
func JSONAccepted(c *fiber.Ctx, data interface{}) error {
	return c.Status(fiber.StatusAccepted).JSON(Response{
		Success: true,
		Data:    data,
	})
}

// JSONPaginated writes a paginated JSON response with HTTP 200.
func JSONPaginated(c *fiber.Ctx, data interface{}, meta *ResponseMeta) error {
	return c.Status(fiber.StatusOK).JSON(Response{
		Success: true,
		Data:    data,
		Meta:    meta,
	})
}

// JSONError writes a domain error as a JSON response with the appropriate
// HTTP status code.
func JSONError(c *fiber.Ctx, err error) error {
	var appErr *AppError
	if !errors.As(err, &appErr) {
		appErr = NewInternalError("").WithCause(err)
	}

	return c.Status(appErr.Status).JSON(Response{
		Success: false,
		Error:   appErr,
	})
}

// JSONErrorWithStatus writes an error response with an explicit status code.
func JSONErrorWithStatus(c *fiber.Ctx, status int, code ErrorCode, message string) error {
	appErr := NewAppError(code, message, status)
	return c.Status(status).JSON(Response{
		Success: false,
		Error:   appErr,
	})
}

// JSONBadRequest writes a 400 Bad Request response.
func JSONBadRequest(c *fiber.Ctx, message string) error {
	return JSONErrorWithStatus(c, fiber.StatusBadRequest, CodeBadRequest, message)
}

// JSONNotFound writes a 404 Not Found response.
func JSONNotFound(c *fiber.Ctx, resource string) error {
	err := NewNotFoundError(resource, "")
	return JSONError(c, err)
}

// JSONUnauthorized writes a 401 Unauthorized response.
func JSONUnauthorized(c *fiber.Ctx, message string) error {
	if message == "" {
		message = "authentication required"
	}
	return JSONErrorWithStatus(c, fiber.StatusUnauthorized, CodeUnauthorized, message)
}

// JSONForbidden writes a 403 Forbidden response.
func JSONForbidden(c *fiber.Ctx, message string) error {
	if message == "" {
		message = "insufficient permissions"
	}
	return JSONErrorWithStatus(c, fiber.StatusForbidden, CodeForbidden, message)

}

// JSONConflict writes a 409 Conflict response.
func JSONConflict(c *fiber.Ctx, message string) error {
	return JSONErrorWithStatus(c, fiber.StatusConflict, CodeConflict, message)
}

// JSONValidationError writes a 422 Unprocessable Entity response with
// validation details.
func JSONValidationError(c *fiber.Ctx, message string, details map[string]interface{}) error {
	appErr := NewValidationError(message)
	if details != nil {
		appErr.Details = details
	}
	return c.Status(fiber.StatusUnprocessableEntity).JSON(Response{
		Success: false,
		Error:   appErr,
	})
}

// JSONNoContent writes a 204 No Content response.
func JSONNoContent(c *fiber.Ctx) error {
	return c.SendStatus(fiber.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Cursor-based pagination
// ---------------------------------------------------------------------------

// CursorPaginatedResponse wraps data for cursor-based pagination.
type CursorPaginatedResponse struct {
	Data       interface{} `json:"data"`
	NextCursor string      `json:"next_cursor,omitempty"`
	HasMore    bool        `json:"has_more"`
	Total      int64       `json:"total,omitempty"`
}

// NewCursorPaginatedResponse creates a cursor-based paginated response.
func NewCursorPaginatedResponse(data interface{}, nextCursor string, hasMore bool, total int64) CursorPaginatedResponse {
	return CursorPaginatedResponse{
		Data:       data,
		NextCursor: nextCursor,
		HasMore:    hasMore,
		Total:      total,
	}
}

// EncodeCursor creates a cursor string from an ID and sort value.
func EncodeCursor(id string, sortValue interface{}) string {
	return base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s|%v", id, sortValue)))
}

// DecodeCursor decodes a cursor string into ID and sort value.
func DecodeCursor(cursor string) (id string, sortValue string, err error) {
	decoded, err := base64.StdEncoding.DecodeString(cursor)
	if err != nil {
		return "", "", fmt.Errorf("invalid cursor: %w", err)
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid cursor format")
	}
	return parts[0], parts[1], nil
}
