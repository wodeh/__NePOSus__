// internal/core/inventory/types.go
package inventory

import (
	"time"
)

// AdjustmentType describes the reason for a stock adjustment.
type AdjustmentType string

const (
	AdjustmentCountIn     AdjustmentType = "count_in"
	AdjustmentCountOut    AdjustmentType = "count_out"
	AdjustmentDamage      AdjustmentType = "damage"
	AdjustmentReturn      AdjustmentType = "return"
	AdjustmentTransferIn  AdjustmentType = "transfer_in"
	AdjustmentTransferOut AdjustmentType = "transfer_out"
)

// Product represents a sellable item in the catalog.
type Product struct {
	ID           string
	TenantID     string
	SKU          string
	Name         string
	CategoryID   *string
	Description  string
	Price        int64 // cents
	Cost         int64 // cents
	TaxRate      float64
	TrackStock   bool
	EnableWeight bool
	WeightUnit   string
	Barcode      string
	ImageURL     string
	Metadata     map[string]interface{}
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DeletedAt    *time.Time
}

// Category represents a product category with optional parent for tree support.
type Category struct {
	ID        string
	TenantID  string
	Name      string
	ParentID  *string
	SortOrder int
	Color     string
	Icon      string
}

// Inventory represents stock levels for a product at a location.
type Inventory struct {
	ID            string
	TenantID      string
	ProductID     string
	LocationID    string
	QtyOnHand     float64
	QtyReserved   float64
	ReorderLevel  float64
	BatchNumber   *string
	ExpiryDate    *time.Time
	SerialNumbers []string
	UpdatedAt     time.Time
}

// StockAdjustment records a single stock-level change event.
type StockAdjustment struct {
	ID         string
	TenantID   string
	ProductID  string
	Type       AdjustmentType
	QtyBefore  float64
	QtyAfter   float64
	Reason     string
	AdjustedBy string
	CreatedAt  time.Time
}

// InventoryAlert is emitted when stock falls below the reorder threshold.
type InventoryAlert struct {
	ProductID    string
	LocationID   string
	QtyOnHand    float64
	ReorderLevel float64
	AlertedAt    time.Time
}

// CreateProductRequest is the payload for creating a new product.
type CreateProductRequest struct {
	SKU          string                 `json:"sku" validate:"required,max=64"`
	Name         string                 `json:"name" validate:"required,max=255"`
	CategoryID   *string                `json:"category_id,omitempty" validate:"omitempty"`
	Description  string                 `json:"description" validate:"max=2000"`
	Price        int64                  `json:"price" validate:"gte=0"`
	Cost         int64                  `json:"cost" validate:"gte=0"`
	TaxRate      float64                `json:"tax_rate" validate:"gte=0,lte=1"`
	TrackStock   bool                   `json:"track_stock"`
	EnableWeight bool                   `json:"enable_weight"`
	WeightUnit   string                 `json:"weight_unit,omitempty" validate:"omitempty,oneof=g kg lb oz"`
	Barcode      string                 `json:"barcode,omitempty" validate:"max=128"`
	ImageURL     string                 `json:"image_url,omitempty" validate:"omitempty,url"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

// UpdateProductRequest is the payload for updating an existing product.
type UpdateProductRequest struct {
	Name         *string                `json:"name,omitempty" validate:"omitempty,max=255"`
	CategoryID   *string                `json:"category_id,omitempty"`
	Description  *string                `json:"description,omitempty" validate:"omitempty,max=2000"`
	Price        *int64                 `json:"price,omitempty" validate:"omitempty,gte=0"`
	Cost         *int64                 `json:"cost,omitempty" validate:"omitempty,gte=0"`
	TaxRate      *float64               `json:"tax_rate,omitempty" validate:"omitempty,gte=0,lte=1"`
	TrackStock   *bool                  `json:"track_stock,omitempty"`
	EnableWeight *bool                  `json:"enable_weight,omitempty"`
	WeightUnit   *string                `json:"weight_unit,omitempty" validate:"omitempty,oneof=g kg lb oz"`
	Barcode      *string                `json:"barcode,omitempty" validate:"omitempty,max=128"`
	ImageURL     *string                `json:"image_url,omitempty" validate:"omitempty,url"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

// ProductFilter provides filtering and pagination for product listings.
type ProductFilter struct {
	TenantID   string
	CategoryID *string
	Query      string
	TrackStock *bool
	Limit      int
	Offset     int
}

// CreateCategoryRequest is the payload for creating a category.
type CreateCategoryRequest struct {
	Name      string  `json:"name" validate:"required,max=255"`
	ParentID  *string `json:"parent_id,omitempty"`
	SortOrder int     `json:"sort_order"`
	Color     string  `json:"color,omitempty" validate:"omitempty,max=7"`
	Icon      string  `json:"icon,omitempty" validate:"omitempty,max=64"`
}

// AdjustStockRequest is the payload for adjusting stock levels.
type AdjustStockRequest struct {
	ProductID  string         `json:"product_id" validate:"required"`
	LocationID string         `json:"location_id" validate:"required"`
	Type       AdjustmentType `json:"type" validate:"required,oneof=count_in count_out damage return transfer_in transfer_out"`
	Delta      float64        `json:"delta" validate:"required"`
	Reason     string         `json:"reason" validate:"max=500"`
	BatchNumber *string       `json:"batch_number,omitempty"`
	AdjustedBy string         `json:"adjusted_by" validate:"required"`
}

// TransferStockRequest is the payload for transferring stock between locations.
type TransferStockRequest struct {
	ProductID    string  `json:"product_id" validate:"required"`
	FromLocation string  `json:"from_location" validate:"required"`
	ToLocation   string  `json:"to_location" validate:"required"`
	Qty          float64 `json:"qty" validate:"gt=0"`
	Reason       string  `json:"reason,omitempty" validate:"max=500"`
	TransferredBy string `json:"transferred_by" validate:"required"`
}
