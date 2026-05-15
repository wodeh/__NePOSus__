// internal/core/inventory/service.go
package inventory

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Repository defines the persistence interface for inventory data.
type Repository interface {
	CreateProduct(ctx context.Context, p *Product) error
	GetProduct(ctx context.Context, id string) (*Product, error)
	UpdateProduct(ctx context.Context, p *Product) error
	DeleteProduct(ctx context.Context, id string) error
	ListProducts(ctx context.Context, filter ProductFilter) ([]Product, int64, error)
	SearchProducts(ctx context.Context, tenantID, query string, limit int) ([]Product, error)
	GetProductByBarcode(ctx context.Context, tenantID, barcode string) (*Product, error)

	CreateCategory(ctx context.Context, c *Category) error
	ListCategories(ctx context.Context, tenantID string) ([]Category, error)

	GetInventory(ctx context.Context, productID, locationID string) (*Inventory, error)
	UpsertInventory(ctx context.Context, inv *Inventory) error
	AdjustInventoryQty(ctx context.Context, productID, locationID string, delta float64) error
	ReserveStock(ctx context.Context, productID, locationID string, qty float64) error
	ReleaseStock(ctx context.Context, productID, locationID string, qty float64) error
	DeductStock(ctx context.Context, productID, locationID string, qty float64) error
	ListLowStock(ctx context.Context, tenantID string, threshold float64) ([]Inventory, error)

	CreateStockAdjustment(ctx context.Context, adj *StockAdjustment) error
	GetProductInventoryByLocation(ctx context.Context, productID string) ([]Inventory, error)
}

// RedisClient defines a minimal Redis interface for pub/sub.
type RedisClient interface {
	Publish(ctx context.Context, channel string, message interface{}) error
}

// Service is the inventory service interface.
type Service interface {
	CreateProduct(ctx context.Context, req CreateProductRequest) (*Product, error)
	GetProduct(ctx context.Context, id string) (*Product, error)
	UpdateProduct(ctx context.Context, id string, req UpdateProductRequest) (*Product, error)
	DeleteProduct(ctx context.Context, id string) error
	ListProducts(ctx context.Context, filter ProductFilter) ([]Product, int64, error)
	SearchProducts(ctx context.Context, query string, limit int) ([]Product, error)
	GetProductByBarcode(ctx context.Context, barcode string) (*Product, error)

	CreateCategory(ctx context.Context, req CreateCategoryRequest) (*Category, error)
	ListCategories(ctx context.Context) ([]Category, error)

	GetStock(ctx context.Context, productID string) (*Inventory, error)
	AdjustStock(ctx context.Context, req AdjustStockRequest) (*StockAdjustment, error)
	TransferStock(ctx context.Context, req TransferStockRequest) error
	GetLowStock(ctx context.Context, threshold float64) ([]InventoryAlert, error)
	ReserveStock(ctx context.Context, productID string, qty float64) error
	ReleaseStock(ctx context.Context, productID string, qty float64) error
	DeductStock(ctx context.Context, productID string, qty float64) error
}

type service struct {
	repo       Repository
	redis      RedisClient
	logger     *zap.Logger
	validator  *validator.Validate
	tenantID   string // resolved from context middleware
	locationID string // resolved from context middleware
}

// NewService creates an inventory service.
func NewService(repo Repository, redis RedisClient, logger *zap.Logger, tenantID, locationID string) Service {
	return &service{
		repo:       repo,
		redis:      redis,
		logger:     logger,
		validator:  validator.New(),
		tenantID:   tenantID,
		locationID: locationID,
	}
}

// ---------- Products ----------

func (s *service) CreateProduct(ctx context.Context, req CreateProductRequest) (*Product, error) {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("CreateProduct validation failed", zap.Error(err))
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	now := time.Now().UTC()
	p := &Product{
		ID:           uuid.NewString(),
		TenantID:     s.tenantID,
		SKU:          req.SKU,
		Name:         req.Name,
		CategoryID:   req.CategoryID,
		Description:  req.Description,
		Price:        req.Price,
		Cost:         req.Cost,
		TaxRate:      req.TaxRate,
		TrackStock:   req.TrackStock,
		EnableWeight: req.EnableWeight,
		WeightUnit:   req.WeightUnit,
		Barcode:      req.Barcode,
		ImageURL:     req.ImageURL,
		Metadata:     req.Metadata,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.repo.CreateProduct(ctx, p); err != nil {
		s.logger.Error("CreateProduct failed", zap.Error(err), zap.String("sku", req.SKU))
		return nil, fmt.Errorf("create product: %w", err)
	}

	s.logger.Info("Product created", zap.String("product_id", p.ID), zap.String("sku", p.SKU))
	return p, nil
}

func (s *service) GetProduct(ctx context.Context, id string) (*Product, error) {
	if id == "" {
		return nil, fmt.Errorf("product id is required")
	}
	p, err := s.repo.GetProduct(ctx, id)
	if err != nil {
		s.logger.Error("GetProduct failed", zap.Error(err), zap.String("id", id))
		return nil, fmt.Errorf("get product: %w", err)
	}
	return p, nil
}

func (s *service) UpdateProduct(ctx context.Context, id string, req UpdateProductRequest) (*Product, error) {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("UpdateProduct validation failed", zap.Error(err))
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	p, err := s.repo.GetProduct(ctx, id)
	if err != nil {
		s.logger.Error("UpdateProduct fetch failed", zap.Error(err), zap.String("id", id))
		return nil, fmt.Errorf("product not found: %w", err)
	}

	if req.Name != nil { p.Name = *req.Name }
	if req.CategoryID != nil { p.CategoryID = req.CategoryID }
	if req.Description != nil { p.Description = *req.Description }
	if req.Price != nil { p.Price = *req.Price }
	if req.Cost != nil { p.Cost = *req.Cost }
	if req.TaxRate != nil { p.TaxRate = *req.TaxRate }
	if req.TrackStock != nil { p.TrackStock = *req.TrackStock }
	if req.EnableWeight != nil { p.EnableWeight = *req.EnableWeight }
	if req.WeightUnit != nil { p.WeightUnit = *req.WeightUnit }
	if req.Barcode != nil { p.Barcode = *req.Barcode }
	if req.ImageURL != nil { p.ImageURL = *req.ImageURL }
	if req.Metadata != nil { p.Metadata = req.Metadata }
	p.UpdatedAt = time.Now().UTC()

	if err := s.repo.UpdateProduct(ctx, p); err != nil {
		s.logger.Error("UpdateProduct failed", zap.Error(err), zap.String("id", id))
		return nil, fmt.Errorf("update product: %w", err)
	}

	s.logger.Info("Product updated", zap.String("product_id", id))
	return p, nil
}

func (s *service) DeleteProduct(ctx context.Context, id string) error {
	now := time.Now().UTC()
	// Soft-delete by setting DeletedAt
	p, err := s.repo.GetProduct(ctx, id)
	if err != nil {
		s.logger.Error("DeleteProduct fetch failed", zap.Error(err), zap.String("id", id))
		return fmt.Errorf("product not found: %w", err)
	}
	p.DeletedAt = &now
	p.UpdatedAt = now
	if err := s.repo.UpdateProduct(ctx, p); err != nil {
		s.logger.Error("DeleteProduct failed", zap.Error(err), zap.String("id", id))
		return fmt.Errorf("delete product: %w", err)
	}
	s.logger.Info("Product soft-deleted", zap.String("product_id", id))
	return nil
}

func (s *service) ListProducts(ctx context.Context, filter ProductFilter) ([]Product, int64, error) {
	filter.TenantID = s.tenantID
	if filter.Limit <= 0 { filter.Limit = 20 }
	if filter.Limit > 200 { filter.Limit = 200 }
	if filter.Offset < 0 { filter.Offset = 0 }

	products, total, err := s.repo.ListProducts(ctx, filter)
	if err != nil {
		s.logger.Error("ListProducts failed", zap.Error(err))
		return nil, 0, fmt.Errorf("list products: %w", err)
	}
	return products, total, nil
}

func (s *service) SearchProducts(ctx context.Context, query string, limit int) ([]Product, error) {
	if limit <= 0 { limit = 10 }
	if limit > 100 { limit = 100 }
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("query cannot be empty")
	}
	products, err := s.repo.SearchProducts(ctx, s.tenantID, q, limit)
	if err != nil {
		s.logger.Error("SearchProducts failed", zap.Error(err), zap.String("query", q))
		return nil, fmt.Errorf("search products: %w", err)
	}
	return products, nil
}

func (s *service) GetProductByBarcode(ctx context.Context, barcode string) (*Product, error) {
	if barcode == "" {
		return nil, fmt.Errorf("barcode is required")
	}
	p, err := s.repo.GetProductByBarcode(ctx, s.tenantID, barcode)
	if err != nil {
		s.logger.Error("GetProductByBarcode failed", zap.Error(err), zap.String("barcode", barcode))
		return nil, fmt.Errorf("get product by barcode: %w", err)
	}
	return p, nil
}

// ---------- Categories ----------

func (s *service) CreateCategory(ctx context.Context, req CreateCategoryRequest) (*Category, error) {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("CreateCategory validation failed", zap.Error(err))
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	c := &Category{
		ID:        uuid.NewString(),
		TenantID:  s.tenantID,
		Name:      req.Name,
		ParentID:  req.ParentID,
		SortOrder: req.SortOrder,
		Color:     req.Color,
		Icon:      req.Icon,
	}

	if err := s.repo.CreateCategory(ctx, c); err != nil {
		s.logger.Error("CreateCategory failed", zap.Error(err))
		return nil, fmt.Errorf("create category: %w", err)
	}

	s.logger.Info("Category created", zap.String("category_id", c.ID))
	return c, nil
}

func (s *service) ListCategories(ctx context.Context) ([]Category, error) {
	cats, err := s.repo.ListCategories(ctx, s.tenantID)
	if err != nil {
		s.logger.Error("ListCategories failed", zap.Error(err))
		return nil, fmt.Errorf("list categories: %w", err)
	}
	return cats, nil
}

// ---------- Inventory / Stock ----------

func (s *service) GetStock(ctx context.Context, productID string) (*Inventory, error) {
	if productID == "" {
		return nil, fmt.Errorf("product_id is required")
	}
	inv, err := s.repo.GetInventory(ctx, productID, s.locationID)
	if err != nil {
		s.logger.Error("GetStock failed", zap.Error(err), zap.String("product_id", productID))
		return nil, fmt.Errorf("get stock: %w", err)
	}
	return inv, nil
}

func (s *service) AdjustStock(ctx context.Context, req AdjustStockRequest) (*StockAdjustment, error) {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("AdjustStock validation failed", zap.Error(err))
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	inv, err := s.repo.GetInventory(ctx, req.ProductID, req.LocationID)
	if err != nil {
		s.logger.Error("AdjustStock inventory fetch failed", zap.Error(err))
		return nil, fmt.Errorf("inventory not found: %w", err)
	}

	qtyBefore := inv.QtyOnHand
	var qtyAfter float64

	switch req.Type {
	case AdjustmentCountIn, AdjustmentReturn, AdjustmentTransferIn:
		qtyAfter = qtyBefore + req.Delta
	case AdjustmentCountOut, AdjustmentDamage, AdjustmentTransferOut:
		qtyAfter = qtyBefore - req.Delta
		if qtyAfter < 0 {
			return nil, fmt.Errorf("insufficient stock for adjustment: on_hand=%.2f, delta=%.2f", qtyBefore, req.Delta)
		}
	default:
		return nil, fmt.Errorf("unknown adjustment type: %s", req.Type)
	}

	adj := &StockAdjustment{
		ID:         uuid.NewString(),
		TenantID:   s.tenantID,
		ProductID:  req.ProductID,
		Type:       req.Type,
		QtyBefore:  qtyBefore,
		QtyAfter:   qtyAfter,
		Reason:     req.Reason,
		AdjustedBy: req.AdjustedBy,
		CreatedAt:  time.Now().UTC(),
	}

	if err := s.repo.CreateStockAdjustment(ctx, adj); err != nil {
		s.logger.Error("AdjustStock create adjustment failed", zap.Error(err))
		return nil, fmt.Errorf("record adjustment: %w", err)
	}

	if err := s.repo.AdjustInventoryQty(ctx, req.ProductID, req.LocationID, qtyAfter-qtyBefore); err != nil {
		s.logger.Error("AdjustStock inventory update failed", zap.Error(err))
		return nil, fmt.Errorf("update inventory: %w", err)
	}

	// Check if low stock after adjustment
	if qtyAfter <= inv.ReorderLevel {
		s.publishLowStockAlert(ctx, req.ProductID, req.LocationID, qtyAfter, inv.ReorderLevel)
	}

	s.logger.Info("Stock adjusted",
		zap.String("product_id", req.ProductID),
		zap.String("type", string(req.Type)),
		zap.Float64("before", qtyBefore),
		zap.Float64("after", qtyAfter),
	)
	return adj, nil
}

func (s *service) TransferStock(ctx context.Context, req TransferStockRequest) error {
	if err := s.validator.Struct(req); err != nil {
		s.logger.Warn("TransferStock validation failed", zap.Error(err))
		return fmt.Errorf("validation failed: %w", err)
	}

	// Validate source has enough stock
	srcInv, err := s.repo.GetInventory(ctx, req.ProductID, req.FromLocation)
	if err != nil {
		s.logger.Error("TransferStock source inventory fetch failed", zap.Error(err))
		return fmt.Errorf("source inventory not found: %w", err)
	}
	if srcInv.QtyOnHand < req.Qty {
		return fmt.Errorf("insufficient stock at source: on_hand=%.2f, requested=%.2f", srcInv.QtyOnHand, req.Qty)
	}

	now := time.Now().UTC()

	// 1. Record transfer-out adjustment
	outAdj := &StockAdjustment{
		ID:         uuid.NewString(),
		TenantID:   s.tenantID,
		ProductID:  req.ProductID,
		Type:       AdjustmentTransferOut,
		QtyBefore:  srcInv.QtyOnHand,
		QtyAfter:   srcInv.QtyOnHand - req.Qty,
		Reason:     fmt.Sprintf("Transfer to %s: %s", req.ToLocation, req.Reason),
		AdjustedBy: req.TransferredBy,
		CreatedAt:  now,
	}
	if err := s.repo.CreateStockAdjustment(ctx, outAdj); err != nil {
		s.logger.Error("TransferStock out-adjustment failed", zap.Error(err))
		return fmt.Errorf("record transfer out: %w", err)
	}

	// 2. Deduct from source
	if err := s.repo.AdjustInventoryQty(ctx, req.ProductID, req.FromLocation, -req.Qty); err != nil {
		s.logger.Error("TransferStock source deduction failed", zap.Error(err))
		return fmt.Errorf("deduct from source: %w", err)
	}

	// 3. Get/add destination inventory
	dstInv, err := s.repo.GetInventory(ctx, req.ProductID, req.ToLocation)
	var dstBefore float64
	if err != nil {
		// Destination may not have inventory record yet; create one
		dstBefore = 0
		dstInv = &Inventory{
			ID:         uuid.NewString(),
			TenantID:   s.tenantID,
			ProductID:  req.ProductID,
			LocationID: req.ToLocation,
			QtyOnHand:  req.Qty,
			UpdatedAt:  now,
		}
		if err := s.repo.UpsertInventory(ctx, dstInv); err != nil {
			s.logger.Error("TransferStock destination upsert failed", zap.Error(err))
			return fmt.Errorf("upsert destination inventory: %w", err)
		}
	} else {
		dstBefore = dstInv.QtyOnHand
		if err := s.repo.AdjustInventoryQty(ctx, req.ProductID, req.ToLocation, req.Qty); err != nil {
			s.logger.Error("TransferStock destination addition failed", zap.Error(err))
			return fmt.Errorf("add to destination: %w", err)
		}
	}

	// 4. Record transfer-in adjustment
	inAdj := &StockAdjustment{
		ID:         uuid.NewString(),
		TenantID:   s.tenantID,
		ProductID:  req.ProductID,
		Type:       AdjustmentTransferIn,
		QtyBefore:  dstBefore,
		QtyAfter:   dstBefore + req.Qty,
		Reason:     fmt.Sprintf("Transfer from %s: %s", req.FromLocation, req.Reason),
		AdjustedBy: req.TransferredBy,
		CreatedAt:  now,
	}
	if err := s.repo.CreateStockAdjustment(ctx, inAdj); err != nil {
		s.logger.Error("TransferStock in-adjustment failed", zap.Error(err))
		return fmt.Errorf("record transfer in: %w", err)
	}

	s.logger.Info("Stock transferred",
		zap.String("product_id", req.ProductID),
		zap.String("from", req.FromLocation),
		zap.String("to", req.ToLocation),
		zap.Float64("qty", req.Qty),
	)
	return nil
}

func (s *service) GetLowStock(ctx context.Context, threshold float64) ([]InventoryAlert, error) {
	items, err := s.repo.ListLowStock(ctx, s.tenantID, threshold)
	if err != nil {
		s.logger.Error("GetLowStock failed", zap.Error(err))
		return nil, fmt.Errorf("list low stock: %w", err)
	}

	now := time.Now().UTC()
	alerts := make([]InventoryAlert, len(items))
	for i, item := range items {
		alerts[i] = InventoryAlert{
			ProductID:    item.ProductID,
			LocationID:   item.LocationID,
			QtyOnHand:    item.QtyOnHand,
			ReorderLevel: item.ReorderLevel,
			AlertedAt:    now,
		}
	}
	return alerts, nil
}

func (s *service) ReserveStock(ctx context.Context, productID string, qty float64) error {
	if productID == "" || qty <= 0 {
		return fmt.Errorf("invalid product_id or qty")
	}
	if err := s.repo.ReserveStock(ctx, productID, s.locationID, qty); err != nil {
		s.logger.Error("ReserveStock failed", zap.Error(err), zap.String("product_id", productID), zap.Float64("qty", qty))
		return fmt.Errorf("reserve stock: %w", err)
	}
	s.logger.Info("Stock reserved", zap.String("product_id", productID), zap.Float64("qty", qty))
	return nil
}

func (s *service) ReleaseStock(ctx context.Context, productID string, qty float64) error {
	if productID == "" || qty <= 0 {
		return fmt.Errorf("invalid product_id or qty")
	}
	if err := s.repo.ReleaseStock(ctx, productID, s.locationID, qty); err != nil {
		s.logger.Error("ReleaseStock failed", zap.Error(err), zap.String("product_id", productID), zap.Float64("qty", qty))
		return fmt.Errorf("release stock: %w", err)
	}
	s.logger.Info("Stock released", zap.String("product_id", productID), zap.Float64("qty", qty))
	return nil
}

func (s *service) DeductStock(ctx context.Context, productID string, qty float64) error {
	if productID == "" || qty <= 0 {
		return fmt.Errorf("invalid product_id or qty")
	}

	inv, err := s.repo.GetInventory(ctx, productID, s.locationID)
	if err != nil {
		s.logger.Error("DeductStock inventory fetch failed", zap.Error(err))
		return fmt.Errorf("inventory not found: %w", err)
	}

	available := inv.QtyOnHand - inv.QtyReserved
	if available < qty {
		return fmt.Errorf("insufficient available stock: available=%.2f, requested=%.2f", available, qty)
	}

	if err := s.repo.DeductStock(ctx, productID, s.locationID, qty); err != nil {
		s.logger.Error("DeductStock failed", zap.Error(err))
		return fmt.Errorf("deduct stock: %w", err)
	}

	// Check low stock after deduction
	newOnHand := inv.QtyOnHand - qty
	if newOnHand <= inv.ReorderLevel {
		s.publishLowStockAlert(ctx, productID, s.locationID, newOnHand, inv.ReorderLevel)
	}

	s.logger.Info("Stock deducted", zap.String("product_id", productID), zap.Float64("qty", qty))
	return nil
}

// publishLowStockAlert publishes a low-stock alert to Redis.
func (s *service) publishLowStockAlert(ctx context.Context, productID, locationID string, qtyOnHand, reorderLevel float64) {
	if s.redis == nil {
		return
	}
	msg := fmt.Sprintf(`{"product_id":"%s","location_id":"%s","qty_on_hand":%.2f,"reorder_level":%.2f,"alerted_at":"%s"}`,
		productID, locationID, qtyOnHand, reorderLevel, time.Now().UTC().Format(time.RFC3339))
	channel := fmt.Sprintf("nexus:inventory:low_stock:%s", s.tenantID)
	if err := s.redis.Publish(ctx, channel, msg); err != nil {
		s.logger.Warn("failed to publish low stock alert", zap.Error(err))
	}
}

// Deprecated: direct SQL transaction support for sales completion.
// DeductStockInTx deducts stock within an existing SQL transaction.
func DeductStockInTx(ctx context.Context, tx *sql.Tx, productID, locationID string, qty float64) error {
	if productID == "" || locationID == "" || qty <= 0 {
		return fmt.Errorf("invalid parameters for stock deduction")
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE inventory SET qty_on_hand = qty_on_hand - $1, updated_at = $2 WHERE product_id = $3 AND location_id = $4 AND qty_on_hand - qty_reserved >= $1`,
		qty, time.Now().UTC(), productID, locationID)
	if err != nil {
		return fmt.Errorf("deduct stock in tx: %w", err)
	}
	return nil
}
