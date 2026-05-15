package retail

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// LabelProductRepository provides product data for label generation.
type LabelProductRepository interface {
	GetProductByID(ctx context.Context, productID string) (*ProductInfo, error)
}

// ProductInfo holds the retail product data needed for label generation.
type ProductInfo struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	SKU         string  `json:"sku"`
	Barcode     string  `json:"barcode"`
	Price       float64 `json:"price"`
	Currency    string  `json:"currency"`
	UnitOfSale  string  `json:"unit_of_sale"`
	Origin      string  `json:"origin"`
	Category    string  `json:"category"`
	IsActive    bool    `json:"is_active"`
}

// LabelRepository abstracts persistence for generated labels.
type LabelRepository interface {
	CreateLabel(ctx context.Context, label *LabelData) error
	GetByProductID(ctx context.Context, productID string, limit int) ([]LabelData, error)
	GetByID(ctx context.Context, id string) (*LabelData, error)
	MarkPrinted(ctx context.Context, id string) error
}

// labelService handles label data generation for shelf and batch printing.
type labelService struct {
	productRepo LabelProductRepository
	labelRepo   LabelRepository
	logger      *zap.Logger
}

// newLabelService creates a new label generation service.
func newLabelService(productRepo LabelProductRepository, labelRepo LabelRepository, logger *zap.Logger) *labelService {
	return &labelService{
		productRepo: productRepo,
		labelRepo:   labelRepo,
		logger:      logger,
	}
}

// GenerateShelfLabel creates a standard shelf label for a product.
func (s *labelService) GenerateShelfLabel(ctx context.Context, productID string) (*LabelData, error) {
	product, err := s.productRepo.GetProductByID(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("generate shelf label: %w", err)
	}
	if product == nil {
		return nil, fmt.Errorf("product %s not found", productID)
	}
	if !product.IsActive {
		return nil, fmt.Errorf("product %s is not active", productID)
	}

	label := &LabelData{
		ID:          uuid.New().String(),
		Type:        LabelTypeShelf,
		ProductID:   product.ID,
		ProductName: product.Name,
		SKU:         product.SKU,
		Barcode:     product.Barcode,
		Price:       product.Price,
		Currency:    product.Currency,
		UnitOfSale:  product.UnitOfSale,
		Origin:      product.Origin,
		PrintedCount: 0,
		CreatedAt:   time.Now(),
	}

	if err := s.labelRepo.CreateLabel(ctx, label); err != nil {
		return nil, fmt.Errorf("save shelf label: %w", err)
	}

	s.logger.Info("shelf label generated",
		zap.String("label_id", label.ID),
		zap.String("product_id", productID),
		zap.String("product_name", product.Name),
	)

	return label, nil
}

// GenerateBatchLabel creates a batch label with expiry date and origin data.
func (s *labelService) GenerateBatchLabel(ctx context.Context, productID, batchNumber string, expiryDate *time.Time) (*LabelData, error) {
	if batchNumber == "" {
		return nil, fmt.Errorf("batch_number is required")
	}

	product, err := s.productRepo.GetProductByID(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("generate batch label: %w", err)
	}
	if product == nil {
		return nil, fmt.Errorf("product %s not found", productID)
	}

	label := &LabelData{
		ID:          uuid.New().String(),
		Type:        LabelTypeBatch,
		ProductID:   product.ID,
		ProductName: product.Name,
		SKU:         product.SKU,
		Barcode:     product.Barcode,
		Price:       product.Price,
		Currency:    product.Currency,
		UnitOfSale:  product.UnitOfSale,
		Origin:      product.Origin,
		BatchNumber: batchNumber,
		ExpiryDate:  expiryDate,
		PrintedCount: 0,
		CreatedAt:   time.Now(),
	}

	if err := s.labelRepo.CreateLabel(ctx, label); err != nil {
		return nil, fmt.Errorf("save batch label: %w", err)
	}

	s.logger.Info("batch label generated",
		zap.String("label_id", label.ID),
		zap.String("product_id", productID),
		zap.String("batch", batchNumber),
		zap.Timep("expiry", expiryDate),
	)

	return label, nil
}

// GenerateDiscountLabel creates a promotional discount label.
func (s *labelService) GenerateDiscountLabel(ctx context.Context, productID string, newPrice, wasPrice float64, validFrom, validTo *time.Time) (*LabelData, error) {
	if newPrice <= 0 || wasPrice <= 0 {
		return nil, fmt.Errorf("prices must be positive")
	}
	if newPrice >= wasPrice {
		return nil, fmt.Errorf("new price must be less than was price for a discount label")
	}

	product, err := s.productRepo.GetProductByID(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("generate discount label: %w", err)
	}
	if product == nil {
		return nil, fmt.Errorf("product %s not found", productID)
	}

	discountPct := ((wasPrice - newPrice) / wasPrice) * 100.0

	label := &LabelData{
		ID:          uuid.New().String(),
		Type:        LabelTypeDiscount,
		ProductID:   product.ID,
		ProductName: product.Name,
		SKU:         product.SKU,
		Barcode:     product.Barcode,
		Price:       newPrice,
		Currency:    product.Currency,
		UnitOfSale:  product.UnitOfSale,
		WasPrice:    wasPrice,
		DiscountPct: discountPct,
		ValidFrom:   validFrom,
		ValidTo:     validTo,
		PrintedCount: 0,
		CreatedAt:   time.Now(),
	}

	if err := s.labelRepo.CreateLabel(ctx, label); err != nil {
		return nil, fmt.Errorf("save discount label: %w", err)
	}

	s.logger.Info("discount label generated",
		zap.String("label_id", label.ID),
		zap.String("product_id", productID),
		zap.Float64("was_price", wasPrice),
		zap.Float64("new_price", newPrice),
		zap.Float64("discount_pct", discountPct),
	)

	return label, nil
}

// GetLabelHistory retrieves previously generated labels for a product.
func (s *labelService) GetLabelHistory(ctx context.Context, productID string, limit int) ([]LabelData, error) {
	if limit <= 0 {
		limit = 50
	}

	labels, err := s.labelRepo.GetByProductID(ctx, productID, limit)
	if err != nil {
		return nil, fmt.Errorf("get label history: %w", err)
	}
	return labels, nil
}

// MarkLabelPrinted records that a label has been physically printed.
func (s *labelService) MarkLabelPrinted(ctx context.Context, labelID string) (*LabelData, error) {
	label, err := s.labelRepo.GetByID(ctx, labelID)
	if err != nil {
		return nil, fmt.Errorf("mark label printed: %w", err)
	}
	if label == nil {
		return nil, fmt.Errorf("label %s not found", labelID)
	}

	now := time.Now()
	label.PrintedAt = &now
	label.PrintedCount++

	if err := s.labelRepo.MarkPrinted(ctx, labelID); err != nil {
		return nil, fmt.Errorf("mark label %s printed: %w", labelID, err)
	}

	s.logger.Info("label marked printed",
		zap.String("label_id", labelID),
		zap.Int("print_count", label.PrintedCount),
	)

	return label, nil
}
