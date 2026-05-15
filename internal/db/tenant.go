package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/nexus/pos/internal/shared"
	"go.uber.org/zap"
)

// ---------------------------------------------------------------------------
// Tenant resolution from HTTP request (subdomain or header)
// ---------------------------------------------------------------------------

// TenantResolver extracts a tenant identifier from incoming HTTP requests
// and maps it to the corresponding database schema.
type TenantResolver struct {
	// DefaultSchema is the fallback schema when no tenant is identified.
	DefaultSchema string

	// HeaderName is the HTTP header that may carry the tenant ID.
	HeaderName string

	// SubdomainIndex is the subdomain segment index to extract as tenant.
	// For "acme.pos.example.com" with index 0, the tenant is "acme".
	SubdomainIndex int
}

// DefaultTenantResolver returns a TenantResolver with sensible defaults.
func DefaultTenantResolver() *TenantResolver {
	return &TenantResolver{
		DefaultSchema:  "public",
		HeaderName:     "X-Tenant-ID",
		SubdomainIndex: 0,
	}
}

// ResolveTenant extracts a tenant identifier from the Fiber context using
// the configured strategy (header first, then subdomain fallback).
func (r *TenantResolver) ResolveTenant(c *fiber.Ctx) (tenantID string, schema string, err error) {
	// Strategy 1: explicit header.
	tenantID = strings.TrimSpace(c.Get(r.HeaderName))
	if tenantID != "" {
		return tenantID, ResolveSchema(tenantID), nil
	}

	// Strategy 2: subdomain extraction.
	host := c.Hostname()
	if host != "" && host != "localhost" && !strings.Contains(host, ":") {
		parts := strings.Split(host, ".")
		if len(parts) > 2 { // e.g., tenant.domain.tld
			tenantID = strings.ToLower(parts[r.SubdomainIndex])
			if tenantID != "" && tenantID != "www" {
				return tenantID, ResolveSchema(tenantID), nil
			}
		}
	}

	// Strategy 3: query parameter (for development / testing only).
	tenantID = strings.TrimSpace(c.Query("tenant"))
	if tenantID != "" {
		return tenantID, ResolveSchema(tenantID), nil
	}

	return "", r.DefaultSchema, shared.NewTenantNotFoundError("unknown")
}

// ResolveTenantIDFromHost parses a raw host string and extracts the
// tenant identifier from the subdomain.
func ResolveTenantIDFromHost(host string, index int) (string, error) {
	host = strings.Split(host, ":")[0] // strip port
	if host == "" || host == "localhost" {
		return "", fmt.Errorf("cannot resolve tenant from host %q", host)
	}

	parts := strings.Split(host, ".")
	if len(parts) <= 2 {
		return "", fmt.Errorf("no subdomain found in host %q", host)
	}

	if index < 0 || index >= len(parts)-2 {
		return "", fmt.Errorf("invalid subdomain index %d for host %q", index, host)
	}

	tenantID := strings.ToLower(parts[index])
	if tenantID == "" || tenantID == "www" {
		return "", fmt.Errorf("invalid tenant subdomain %q", tenantID)
	}

	return tenantID, nil
}

// ResolveTenantIDFromURL parses a URL and extracts the tenant from the
// hostname subdomain.
func ResolveTenantIDFromURL(rawURL string, index int) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	return ResolveTenantIDFromHost(u.Hostname(), index)
}

// ---------------------------------------------------------------------------
// Tenant validation against the registry (public schema)
// ---------------------------------------------------------------------------

// ValidateTenant checks whether the tenant exists and is active in the
// public tenants table.
func ValidateTenant(ctx context.Context, db *sql.DB, tenantID string) error {
	if tenantID == "" {
		return shared.NewTenantNotFoundError("")
	}

	var active bool
	var schemaName string
	err := db.QueryRowContext(ctx,
		"SELECT is_active, schema_name FROM public.tenants WHERE id = $1",
		tenantID,
	).Scan(&active, &schemaName)

	if err != nil {
		if err == sql.ErrNoRows {
			return shared.NewTenantNotFoundError(tenantID)
		}
		return shared.NewAppError(shared.CodeDatabase, "failed to validate tenant", 500).WithCause(err)
	}

	if !active {
		return shared.NewAppError(shared.CodeTenantNotFound,
			fmt.Sprintf("tenant '%s' is inactive", tenantID), 403).WithCause(shared.ErrTenantNotFound)
	}

	return nil
}

// TenantInfo holds the resolved tenant metadata.
type TenantInfo struct {
	ID         string `json:"id"`
	SchemaName string `json:"schema_name"`
	Name       string `json:"name"`
	IsActive   bool   `json:"is_active"`
	Timezone   string `json:"timezone"`
	Currency   string `json:"currency"`
}

// GetTenantInfo retrieves full tenant metadata from the public registry.
func GetTenantInfo(ctx context.Context, db *sql.DB, tenantID string) (*TenantInfo, error) {
	var info TenantInfo
	var isActive bool
	var currency, tz sql.NullString

	err := db.QueryRowContext(ctx,
		`SELECT id, schema_name, name, is_active, timezone, currency
		 FROM public.tenants WHERE id = $1`, tenantID,
	).Scan(&info.ID, &info.SchemaName, &info.Name, &isActive, &tz, &currency)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, shared.NewTenantNotFoundError(tenantID)
		}
		return nil, shared.NewAppError(shared.CodeDatabase, "failed to fetch tenant info", 500).WithCause(err)
	}

	info.IsActive = isActive
	if tz.Valid {
		info.Timezone = tz.String
	}
	if currency.Valid {
		info.Currency = currency.String
	}

	if !isActive {
		return nil, shared.NewAppError(shared.CodeTenantNotFound,
			fmt.Sprintf("tenant '%s' is inactive", tenantID), 403)
	}

	return &info, nil
}

// ---------------------------------------------------------------------------
// Tenant context propagation
// ---------------------------------------------------------------------------

type tenantCtxKey struct{}
type tenantInfoCtxKey struct{}

// WithTenantSchema stores a tenant schema name in context.
func WithTenantSchema(ctx context.Context, schema string) context.Context {
	return context.WithValue(ctx, tenantCtxKey{}, schema)
}

// TenantSchemaFromContext retrieves the tenant schema from context.
func TenantSchemaFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(tenantCtxKey{}).(string)
	return v, ok
}

// WithTenantInfo stores tenant info in context.
func WithTenantInfo(ctx context.Context, info *TenantInfo) context.Context {
	return context.WithValue(ctx, tenantInfoCtxKey{}, info)
}

// TenantInfoFromContext retrieves tenant info from context.
func TenantInfoFromContext(ctx context.Context) (*TenantInfo, bool) {
	v, ok := ctx.Value(tenantInfoCtxKey{}).(*TenantInfo)
	return v, ok
}

// ---------------------------------------------------------------------------
// Tenant helper middleware utilities
// ---------------------------------------------------------------------------

// TenantMiddlewareDeps holds the dependencies required by the tenant
// middleware — kept as a struct so the middleware itself remains
// a pure function.
type TenantMiddlewareDeps struct {
	Resolver *TenantResolver
	DB       *sql.DB
	Logger   *zap.Logger
}

// TenantCtxKey is the string key used by Fiber's locals storage.
const TenantCtxKey = "tenant_id"

// TenantSchemaCtxKey is the string key used to store the resolved schema.
const TenantSchemaCtxKey = "tenant_schema"

// TenantInfoCtxKey is the string key used to store tenant metadata.
const TenantInfoCtxKey = "tenant_info"
