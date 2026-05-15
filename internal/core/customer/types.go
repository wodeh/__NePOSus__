// internal/core/customer/types.go
package customer

import (
	"time"
)

// CustomerType classifies the customer record.
type CustomerType string

const (
	CustomerTypeGuest     CustomerType = "guest"
	CustomerTypeLoyalty   CustomerType = "loyalty"
	CustomerTypeWalkIn    CustomerType = "walk_in"
	CustomerTypeCorporate CustomerType = "corporate"
)

// LoyaltyTier represents a loyalty tier level.
type LoyaltyTier string

const (
	LoyaltyTierBronze   LoyaltyTier = "bronze"
	LoyaltyTierSilver   LoyaltyTier = "silver"
	LoyaltyTierGold     LoyaltyTier = "gold"
	LoyaltyTierPlatinum LoyaltyTier = "platinum"
)

// GDPRStatus tracks the customer's data privacy status.
type GDPRStatus string

const (
	GDPRStatusActive    GDPRStatus = "active"
	GDPRStatusErasureRequested GDPRStatus = "erasure_requested"
	GDPRStatusErased    GDPRStatus = "erased"
	GDPRStatusRestricted GDPRStatus = "restricted"
)

// Customer represents a customer record.
type Customer struct {
	ID            string
	TenantID      string
	Type          CustomerType
	FirstName     string
	LastName      string
	Email         string
	Phone         string
	LoyaltyPoints int64
	Tier          LoyaltyTier
	Consent       map[string]bool // GDPR consent tracking
	GdprStatus    GDPRStatus
	Metadata      map[string]interface{}
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// FullName returns the customer's full name.
func (c *Customer) FullName() string {
	if c.LastName != "" {
		return c.FirstName + " " + c.LastName
	}
	return c.FirstName
}

// PointsTransaction records a loyalty points change.
type PointsTransaction struct {
	ID         string
	CustomerID string
	Delta      int64 // positive = earned, negative = redeemed
	Balance    int64
	Reason     string
	SourceID   string // e.g., transaction ID or promotion ID
	CreatedAt  time.Time
}

// CustomerExport contains all customer data for GDPR export.
type CustomerExport struct {
	Customer         Customer             `json:"customer"`
	PointsHistory    []PointsTransaction  `json:"points_history"`
	ConsentHistory   []ConsentSnapshot    `json:"consent_history"`
	ExportedAt       time.Time            `json:"exported_at"`
}

// ConsentSnapshot captures consent state at a point in time.
type ConsentSnapshot struct {
	Consent   map[string]bool `json:"consent"`
	Timestamp time.Time       `json:"timestamp"`
}

// ErasureRequest tracks a GDPR right-to-erasure request.
type ErasureRequest struct {
	ID          string    `json:"id"`
	CustomerID  string    `json:"customer_id"`
	Status      string    `json:"status"` // pending, in_progress, completed, denied
	RequestedAt time.Time `json:"requested_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Reason      string    `json:"reason,omitempty"`
}

// CreateCustomerRequest is the payload for creating a customer.
type CreateCustomerRequest struct {
	Type      string                 `json:"type" validate:"required,oneof=guest loyalty walk_in corporate"`
	FirstName string                 `json:"first_name" validate:"required,max=255"`
	LastName  string                 `json:"last_name" validate:"max=255"`
	Email     string                 `json:"email,omitempty" validate:"omitempty,email,max=255"`
	Phone     string                 `json:"phone,omitempty" validate:"omitempty,max=32"`
	Consent   map[string]bool        `json:"consent,omitempty"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// UpdateCustomerRequest is the payload for updating a customer.
type UpdateCustomerRequest struct {
	Type      *string                `json:"type,omitempty" validate:"omitempty,oneof=guest loyalty walk_in corporate"`
	FirstName *string                `json:"first_name,omitempty" validate:"omitempty,max=255"`
	LastName  *string                `json:"last_name,omitempty" validate:"omitempty,max=255"`
	Email     *string                `json:"email,omitempty" validate:"omitempty,email,max=255"`
	Phone     *string                `json:"phone,omitempty" validate:"omitempty,max=32"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// CustomerFilter provides filtering and pagination for customer listings.
type CustomerFilter struct {
	TenantID string
	Type     *string
	Query    string
	Tier     *string
	Limit    int
	Offset   int
}
