package retail

import (
	"time"

	"github.com/nexus/pos/internal/pms"
)

// WeightUnit represents the unit of measurement for weighed items.
type WeightUnit string

const (
	WeightUnitGram     WeightUnit = "g"
	WeightUnitKilogram WeightUnit = "kg"
	WeightUnitOunce    WeightUnit = "oz"
	WeightUnitPound    WeightUnit = "lb"
)

// WeightEntry captures a raw weight reading from a scale with all metadata needed
// for price calculation.
type WeightEntry struct {
	ID          string     `json:"id" db:"id"`
	ScaleID     string     `json:"scale_id" db:"scale_id"`
	TerminalID  string     `json:"terminal_id" db:"terminal_id"`
	ProductID   string     `json:"product_id" db:"product_id"`
	ProductName string     `json:"product_name,omitempty" db:"product_name"`
	GrossWeight float64    `json:"gross_weight" db:"gross_weight"`     // Weight including container
	TareWeight  float64    `json:"tare_weight" db:"tare_weight"`       // Container weight to subtract
	NetWeight   float64    `json:"net_weight" db:"net_weight"`         // Gross - Tare
	Unit        WeightUnit `json:"unit" db:"unit"`
	UnitPrice   float64    `json:"unit_price" db:"unit_price"`         // Price per weight unit
	TotalPrice  float64    `json:"total_price" db:"total_price"`       // NetWeight * UnitPrice
	Currency    string     `json:"currency" db:"currency"`
	IsManual    bool       `json:"is_manual" db:"is_manual"`           // True if weight was entered manually
	Readings    []float64  `json:"readings,omitempty" db:"-"`          // Raw scale readings for audit
	StaffID     string     `json:"staff_id" db:"staff_id"`
	PropertyID  string     `json:"property_id" db:"property_id"`
	OutletID    string     `json:"outlet_id" db:"outlet_id"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
}

// CalculatePrice computes net weight and total price from gross weight, tare, and unit price.
func (we *WeightEntry) CalculatePrice() {
	we.NetWeight = we.GrossWeight - we.TareWeight
	if we.NetWeight < 0 {
		we.NetWeight = 0
	}
	we.TotalPrice = we.NetWeight * we.UnitPrice
}

// LabelType distinguishes the purpose of a label.
type LabelType string

const (
	LabelTypeShelf     LabelType = "SHELF"
	LabelTypeBatch     LabelType = "BATCH"
	LabelTypeDiscount  LabelType = "DISCOUNT"
	LabelTypePromo     LabelType = "PROMO"
	LabelTypeWeight    LabelType = "WEIGHT"
)

// LabelData holds all fields needed to print a shelf or batch label.
type LabelData struct {
	ID           string    `json:"id" db:"id"`
	Type         LabelType `json:"type" db:"type"`
	ProductID    string    `json:"product_id" db:"product_id"`
	ProductName  string    `json:"product_name" db:"product_name"`
	SKU          string    `json:"sku" db:"sku"`
	Barcode      string    `json:"barcode" db:"barcode"`              // EAN/UPC
	Price        float64   `json:"price" db:"price"`
	Currency     string    `json:"currency" db:"currency"`
	UnitOfSale   string    `json:"unit_of_sale,omitempty" db:"unit_of_sale"` // e.g., "each", "per kg"
	WasPrice     float64   `json:"was_price,omitempty" db:"was_price"`       // For discount labels
	DiscountPct  float64   `json:"discount_pct,omitempty" db:"discount_pct"`
	ValidFrom    *time.Time `json:"valid_from,omitempty" db:"valid_from"`
	ValidTo      *time.Time `json:"valid_to,omitempty" db:"valid_to"`
	BatchNumber  string    `json:"batch_number,omitempty" db:"batch_number"`
	ExpiryDate   *time.Time `json:"expiry_date,omitempty" db:"expiry_date"`
	Origin       string    `json:"origin,omitempty" db:"origin"`             // Country of origin
	Weight       float64   `json:"weight,omitempty" db:"weight"`
	WeightUnit   WeightUnit `json:"weight_unit,omitempty" db:"weight_unit"`
	PropertyID   string    `json:"property_id" db:"property_id"`
	OutletID     string    `json:"outlet_id" db:"outlet_id"`
	PrintedAt    *time.Time `json:"printed_at,omitempty" db:"printed_at"`
	PrintedCount int       `json:"printed_count" db:"printed_count"`
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
}

// IsDiscounted returns true if the label represents a discounted price.
func (ld *LabelData) IsDiscounted() bool {
	return ld.WasPrice > 0 && ld.Price < ld.WasPrice
}

// DiscountAmount returns the monetary discount amount.
func (ld *LabelData) DiscountAmount() float64 {
	if !ld.IsDiscounted() {
		return 0
	}
	return ld.WasPrice - ld.Price
}

// WarrantyStatus tracks the lifecycle of a product warranty.
type WarrantyStatus string

const (
	WarrantyStatusActive    WarrantyStatus = "ACTIVE"
	WarrantyStatusExpired   WarrantyStatus = "EXPIRED"
	WarrantyStatusClaimed   WarrantyStatus = "CLAIMED"
	WarrantyStatusVoid      WarrantyStatus = "VOID"
	WarrantyStatusPending   WarrantyStatus = "PENDING"
)

// Warranty represents a product warranty attached to a transaction.
type Warranty struct {
	ID            string         `json:"id" db:"id"`
	ProductID     string         `json:"product_id" db:"product_id"`
	ProductName   string         `json:"product_name" db:"product_name"`
	TransactionID string         `json:"transaction_id" db:"transaction_id"`
	SerialNumber  string         `json:"serial_number,omitempty" db:"serial_number"`
	CustomerName  string         `json:"customer_name" db:"customer_name"`
	CustomerEmail string         `json:"customer_email,omitempty" db:"customer_email"`
	CustomerPhone string         `json:"customer_phone,omitempty" db:"customer_phone"`
	DurationMonths int           `json:"duration_months" db:"duration_months"`
	Status        WarrantyStatus `json:"status" db:"status"`
	PurchasedAt   time.Time      `json:"purchased_at" db:"purchased_at"`
	ExpiresAt     time.Time      `json:"expires_at" db:"expires_at"`
	ClaimedAt     *time.Time     `json:"claimed_at,omitempty" db:"claimed_at"`
	ClaimReason   string         `json:"claim_reason,omitempty" db:"claim_reason"`
	ClaimStatus   string         `json:"claim_status,omitempty" db:"claim_status"`
	Notes         string         `json:"notes,omitempty" db:"notes"`
	PropertyID    string         `json:"property_id" db:"property_id"`
	OutletID      string         `json:"outlet_id" db:"outlet_id"`
	CreatedAt     time.Time      `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at" db:"updated_at"`
}

// IsExpired returns true if the warranty has passed its expiration date.
func (w *Warranty) IsExpired() bool {
	return time.Now().After(w.ExpiresAt)
}

// DaysUntilExpiry returns the number of days until warranty expires.
// Negative values mean the warranty is already expired.
func (w *Warranty) DaysUntilExpiry() int {
	diff := w.ExpiresAt.Sub(time.Now()).Hours() / 24
	return int(diff)
}

// ExpiryAlertLevel returns the alert severity based on days until expiry.
type ExpiryAlertLevel string

const (
	ExpiryAlertNone     ExpiryAlertLevel = "NONE"
	ExpiryAlertInfo     ExpiryAlertLevel = "INFO"     // > 30 days
	ExpiryAlertWarning  ExpiryAlertLevel = "WARNING"  // 8-30 days
	ExpiryAlertCritical ExpiryAlertLevel = "CRITICAL" // 1-7 days
	ExpiryAlertExpired  ExpiryAlertLevel = "EXPIRED"  // <= 0 days
)

// GetExpiryAlertLevel returns the alert level based on days until expiry.
func (w *Warranty) GetExpiryAlertLevel() ExpiryAlertLevel {
	days := w.DaysUntilExpiry()
	switch {
	case days <= 0:
		return ExpiryAlertExpired
	case days <= 7:
		return ExpiryAlertCritical
	case days <= 30:
		return ExpiryAlertWarning
	default:
		return ExpiryAlertInfo
	}
}

// ScaleConfig holds calibration and configuration for a connected weighing scale.
type ScaleConfig struct {
	ID           string     `json:"id" db:"id"`
	ScaleID      string     `json:"scale_id" db:"scale_id"`           // Hardware identifier
	Name         string     `json:"name" db:"name"`
	TerminalID   string     `json:"terminal_id" db:"terminal_id"`
	Brand        string     `json:"brand" db:"brand"`                 // e.g., "Mettler Toledo"
	Model        string     `json:"model" db:"model"`
	SerialNumber string     `json:"serial_number" db:"serial_number"`
	MaxCapacity  float64    `json:"max_capacity" db:"max_capacity"`   // Maximum weight capacity
	Precision    float64    `json:"precision" db:"precision"`         // Smallest measurable increment
	Unit         WeightUnit `json:"unit" db:"unit"`                   // Default unit
	TarePreset   float64    `json:"tare_preset" db:"tare_preset"`     // Default tare weight
	IsActive     bool       `json:"is_active" db:"is_active"`
	LastCalibratedAt *time.Time `json:"last_calibrated_at,omitempty" db:"last_calibrated_at"`
	PropertyID   string     `json:"property_id" db:"property_id"`
	OutletID     string     `json:"outlet_id" db:"outlet_id"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at" db:"updated_at"`
}

// IsOverdueForCalibration returns true if the scale hasn't been calibrated in over 30 days.
func (sc *ScaleConfig) IsOverdueForCalibration() bool {
	if sc.LastCalibratedAt == nil {
		return true
	}
	return time.Since(*sc.LastCalibratedAt) > 30*24*time.Hour
}

// SelfCheckoutSession represents a self-checkout terminal session.
type SelfCheckoutSession struct {
	ID           string    `json:"id" db:"id"`
	TerminalID   string    `json:"terminal_id" db:"terminal_id"`
	CustomerID   string    `json:"customer_id,omitempty" db:"customer_id"`
	Status       string    `json:"status" db:"status"`          // ACTIVE, COMPLETED, ABANDONED
	ScannedItems []string  `json:"scanned_items" db:"scanned_items"`
	TotalAmount  float64   `json:"total_amount" db:"total_amount"`
	Currency     string    `json:"currency" db:"currency"`
	StartedAt    time.Time `json:"started_at" db:"started_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty" db:"completed_at"`
	PropertyID   string    `json:"property_id" db:"property_id"`
	OutletID     string    `json:"outlet_id" db:"outlet_id"`
}

// WarrantyFilter provides query parameters for warranty search.
type WarrantyFilter struct {
	Status       []WarrantyStatus `json:"status,omitempty"`
	ProductID    string           `json:"product_id,omitempty"`
	CustomerName string           `json:"customer_name,omitempty"`
	ExpiresBefore *time.Time      `json:"expires_before,omitempty"`
	ExpiresAfter  *time.Time      `json:"expires_after,omitempty"`
	AlertLevel   ExpiryAlertLevel `json:"alert_level,omitempty"`
	Limit        int              `json:"limit,omitempty"`
	Offset       int              `json:"offset,omitempty"`
}

// WeightEntryFilter provides query parameters for weight entry search.
type WeightEntryFilter struct {
	ScaleID    string     `json:"scale_id,omitempty"`
	ProductID  string     `json:"product_id,omitempty"`
	StaffID    string     `json:"staff_id,omitempty"`
	From       *time.Time `json:"from,omitempty"`
	To         *time.Time `json:"to,omitempty"`
	Limit      int        `json:"limit,omitempty"`
	Offset     int        `json:"offset,omitempty"`
}
