package handlers

import (
	"strconv"
	"strings"
	"sync"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
)

var (
	validate *validator.Validate
	valOnce  sync.Once
)

func getValidator() *validator.Validate {
	valOnce.Do(func() {
		validate = validator.New()
	})
	return validate
}

// validateStruct validates a struct using go-playground/validator.
func validateStruct(s interface{}) []string {
	err := getValidator().Struct(s)
	if err == nil {
		return nil
	}

	var errs []string
	for _, e := range err.(validator.ValidationErrors) {
		errs = append(errs, e.Field() + " failed validation: " + e.Tag())
	}
	return errs
}

// getTenantID extracts the tenant ID from the Fiber context.
func getTenantID(c *fiber.Ctx) string {
	if tid := c.Locals("tenant_id"); tid != nil {
		if s, ok := tid.(string); ok {
			return s
		}
	}
	return c.Get("X-Tenant-ID")
}

// getUserID extracts the user ID from the Fiber context.
func getUserID(c *fiber.Ctx) string {
	if uid := c.Locals("user_id"); uid != nil {
		if s, ok := uid.(string); ok {
			return s
		}
	}
	return ""
}

// getPagination extracts pagination from query params.
func getPagination(c *fiber.Ctx) (page int, pageSize int) {
	page, _ = strconv.Atoi(c.Query("page", "1"))
	if page < 1 {
		page = 1
	}
	pageSize, _ = strconv.Atoi(c.Query("page_size", "20"))
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

// idempotencyKeyFromHeader extracts idempotency key from request header.
func idempotencyKeyFromHeader(c *fiber.Ctx) string {
	key := c.Get("X-Idempotency-Key")
	if key == "" {
		key = c.Get("Idempotency-Key")
	}
	return strings.TrimSpace(key)
}
