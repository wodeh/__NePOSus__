package retail

import (
	"context"
	"time"

	"github.com/nexus/pos/internal/pms"
)

// Service defines the contract for all retail vertical operations including
// weight-based pricing, label generation, warranty tracking, and self-checkout.
type Service interface {
	// === Weight / Scale ===

	// GetWeightReading returns the current reading from a connected scale.
	GetWeightReading(ctx context.Context, scaleID string) (*WeightEntry, error)

	// RecordWeightEntry saves a weight entry with tare deduction and price calculation.
	RecordWeightEntry(ctx context.Context, entry *WeightEntry) (*WeightEntry, error)

	// GetWeightHistory retrieves weight entries matching the filter.
	GetWeightHistory(ctx context.Context, filter WeightEntryFilter) ([]WeightEntry, int, error)

	// SetTare configures the tare weight for a scale.
	SetTare(ctx context.Context, scaleID string, tareWeight float64) error

	// CalibrateScale records a calibration event for a scale.
	CalibrateScale(ctx context.Context, scaleID string) error

	// GetScaleConfig retrieves scale configuration.
	GetScaleConfig(ctx context.Context, scaleID string) (*ScaleConfig, error)

	// UpdateScaleConfig updates scale settings.
	UpdateScaleConfig(ctx context.Context, config *ScaleConfig) (*ScaleConfig, error)

	// ConvertWeight converts a weight value between units.
	ConvertWeight(ctx context.Context, value float64, fromUnit, toUnit WeightUnit) (float64, error)

	// === Labels ===

	// GenerateShelfLabel creates a shelf label for a product.
	GenerateShelfLabel(ctx context.Context, productID string) (*LabelData, error)

	// GenerateBatchLabel creates a batch label with expiry and origin data.
	GenerateBatchLabel(ctx context.Context, productID, batchNumber string, expiryDate *time.Time) (*LabelData, error)

	// GenerateDiscountLabel creates a promotional discount label.
	GenerateDiscountLabel(ctx context.Context, productID string, newPrice, wasPrice float64, validFrom, validTo *time.Time) (*LabelData, error)

	// GetLabelHistory retrieves previously generated labels.
	GetLabelHistory(ctx context.Context, productID string, limit int) ([]LabelData, error)

	// MarkLabelPrinted records that a label has been physically printed.
	MarkLabelPrinted(ctx context.Context, labelID string) (*LabelData, error)

	// === Warranty ===

	// RegisterWarranty creates a new warranty record for a product purchase.
	RegisterWarranty(ctx context.Context, warranty *Warranty) (*Warranty, error)

	// GetWarranty retrieves a warranty by ID.
	GetWarranty(ctx context.Context, warrantyID string) (*Warranty, error)

	// SearchWarranties searches warranties by customer, product, or status.
	SearchWarranties(ctx context.Context, filter WarrantyFilter) ([]Warranty, int, error)

	// GetExpiringWarranties returns warranties nearing expiration.
	GetExpiringWarranties(ctx context.Context, daysAhead int) ([]Warranty, error)

	// UpdateWarrantyStatus changes the warranty status (e.g., to CLAIMED).
	UpdateWarrantyStatus(ctx context.Context, warrantyID string, status WarrantyStatus) (*Warranty, error)

	// ClaimWarranty processes a warranty claim.
	ClaimWarranty(ctx context.Context, warrantyID string, reason string) (*Warranty, error)

	// GetWarrantyExpiryAlerts returns all warranties grouped by alert level.
	GetWarrantyExpiryAlerts(ctx context.Context) (map[ExpiryAlertLevel][]Warranty, error)

	// === Self-Checkout ===

	// StartSelfCheckoutSession initializes a new self-checkout session.
	StartSelfCheckoutSession(ctx context.Context, terminalID string) (*SelfCheckoutSession, error)

	// AddScannedItem adds a product scan to an active self-checkout session.
	AddScannedItem(ctx context.Context, sessionID, productID string, quantity int) (*SelfCheckoutSession, error)

	// CompleteSelfCheckoutSession finalizes a self-checkout session and posts to folio.
	CompleteSelfCheckoutSession(ctx context.Context, sessionID string, folioID string) (*SelfCheckoutSession, *pms.FolioCharge, error)

	// AbandonSelfCheckoutSession marks a session as abandoned.
	AbandonSelfCheckoutSession(ctx context.Context, sessionID string) error

	// === Folio Integration ===

	// PostRetailCharge charges a retail transaction to a guest folio.
	PostRetailCharge(ctx context.Context, folioID string, description string, amount float64, outletID string) (*pms.FolioCharge, error)
}
