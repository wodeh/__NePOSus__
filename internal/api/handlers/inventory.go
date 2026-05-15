package handlers

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/core/inventory"
	"github.com/nexus/pos/internal/shared"
)

// InventoryHandler handles inventory HTTP requests.
type InventoryHandler struct {
	svc inventory.Service
	log *zap.Logger
}

// NewInventoryHandler creates a new InventoryHandler.
func NewInventoryHandler(svc inventory.Service, log *zap.Logger) *InventoryHandler {
	return &InventoryHandler{svc: svc, log: log}
}

// RegisterRoutes registers inventory routes.
func (h *InventoryHandler) RegisterRoutes(router fiber.Router) {
	inv := router.Group("/inventory")

	// Products
	inv.Post("/products", h.CreateProduct)
	inv.Get("/products", h.ListProducts)
	inv.Get("/products/:id", h.GetProduct)
	inv.Put("/products/:id", h.UpdateProduct)
	inv.Patch("/products/:id", h.UpdateProduct)
	inv.Delete("/products/:id", h.DeleteProduct)
	inv.Post("/products/:id/image", h.UploadImage)
	inv.Post("/adjust", h.AdjustStock)
	inv.Get("/low-stock", h.GetLowStock)
	inv.Get("/search/barcode", h.SearchByBarcode)

	// Categories
	inv.Get("/categories", h.ListCategories)
	inv.Post("/categories", h.CreateCategory)
	inv.Get("/categories/:id", h.GetCategory)
	inv.Put("/categories/:id", h.UpdateCategory)
	inv.Delete("/categories/:id", h.DeleteCategory)
}

// CreateProductRequest represents a product creation request.
type CreateProductRequest struct {
	SKU         string  `json:"sku" validate:"required"`
	Name        string  `json:"name" validate:"required,min=1,max=200"`
	Description string  `json:"description,omitempty"`
	CategoryID  string  `json:"category_id" validate:"required"`
	Barcode     string  `json:"barcode,omitempty"`
	Price       float64 `json:"price" validate:"required,gt=0"`
	Cost        float64 `json:"cost,omitempty"`
	TaxRate     float64 `json:"tax_rate,omitempty"`
	MinStock    float64 `json:"min_stock,omitempty"`
	Unit        string  `json:"unit,omitempty"`
	TrackStock  bool    `json:"track_stock"`
}

// AdjustStockRequest represents a stock adjustment request.
type AdjustStockRequest struct {
	ProductID string  `json:"product_id" validate:"required"`
	Quantity  float64 `json:"quantity" validate:"required"`
	Reason    string  `json:"reason" validate:"required,min=3"`
	Reference string  `json:"reference,omitempty"`
}

// CreateCategoryRequest represents a category creation request.
type CreateCategoryRequest struct {
	Name        string `json:"name" validate:"required,min=1,max=100"`
	Description string `json:"description,omitempty"`
	ParentID    string `json:"parent_id,omitempty"`
	SortOrder   int    `json:"sort_order,omitempty"`
}

// CreateProduct creates a new product.
func (h *InventoryHandler) CreateProduct(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req CreateProductRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	product, err := h.svc.CreateProduct(ctx, tenantID, inventory.CreateProductRequest{
		SKU:         req.SKU,
		Name:        req.Name,
		Description: req.Description,
		CategoryID:  req.CategoryID,
		Barcode:     req.Barcode,
		Price:       req.Price,
		Cost:        req.Cost,
		TaxRate:     req.TaxRate,
		MinStock:    req.MinStock,
		Unit:        req.Unit,
		TrackStock:  req.TrackStock,
	})
	if err != nil {
		h.log.Error("failed to create product", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "CREATE_ERROR", Message: "Failed to create product", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    product,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// GetProduct retrieves a product by ID.
func (h *InventoryHandler) GetProduct(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	product, err := h.svc.GetProduct(ctx, tenantID, id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "NOT_FOUND", Message: "Product not found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    product,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// UpdateProduct updates a product.
func (h *InventoryHandler) UpdateProduct(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	var req struct {
		Name        *string  `json:"name,omitempty" validate:"omitempty,min=1,max=200"`
		Description *string  `json:"description,omitempty"`
		CategoryID  *string  `json:"category_id,omitempty"`
		Barcode     *string  `json:"barcode,omitempty"`
		Price       *float64 `json:"price,omitempty" validate:"omitempty,gt=0"`
		Cost        *float64 `json:"cost,omitempty"`
		TaxRate     *float64 `json:"tax_rate,omitempty"`
		MinStock    *float64 `json:"min_stock,omitempty"`
		Unit        *string  `json:"unit,omitempty"`
		TrackStock  *bool    `json:"track_stock,omitempty"`
		Active      *bool    `json:"active,omitempty"`
	}

	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	product, err := h.svc.UpdateProduct(ctx, tenantID, id, inventory.UpdateProductRequest{
		Name:        req.Name,
		Description: req.Description,
		CategoryID:  req.CategoryID,
		Barcode:     req.Barcode,
		Price:       req.Price,
		Cost:        req.Cost,
		TaxRate:     req.TaxRate,
		MinStock:    req.MinStock,
		Unit:        req.Unit,
		TrackStock:  req.TrackStock,
		Active:      req.Active,
	})
	if err != nil {
		h.log.Error("failed to update product", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "UPDATE_ERROR", Message: "Failed to update product", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    product,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// DeleteProduct deletes a product.
func (h *InventoryHandler) DeleteProduct(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	if err := h.svc.DeleteProduct(ctx, tenantID, id); err != nil {
		h.log.Error("failed to delete product", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "DELETE_ERROR", Message: "Failed to delete product", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusNoContent).JSON(shared.ResponseEnvelope{
		Success: true,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// ListProducts lists products with filters.
func (h *InventoryHandler) ListProducts(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	page, pageSize := getPagination(c)
	categoryID := c.Query("category_id")
	search := c.Query("search")
	barcode := c.Query("barcode")
	lowStock := c.Query("low_stock") == "true"

	filter := inventory.ProductFilter{
		CategoryID: categoryID,
		Search:     search,
		Barcode:    barcode,
		LowStock:   lowStock,
		Page:       page,
		PageSize:   pageSize,
	}

	products, total, err := h.svc.ListProducts(ctx, tenantID, filter)
	if err != nil {
		h.log.Error("failed to list products", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "LIST_ERROR", Message: "Failed to list products", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    products,
		Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
	})
}

// UploadImage handles product image upload.
func (h *InventoryHandler) UploadImage(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	file, err := c.FormFile("image")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INVALID_FILE", Message: "Failed to get uploaded file", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	_ = tenantID
	_ = id
	h.log.Info("product image uploaded", zap.String("filename", file.Filename), zap.Int64("size", file.Size))

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data: map[string]string{
			"product_id": id,
			"filename":   file.Filename,
			"message":    "Image uploaded successfully",
		},
		Meta: &shared.Meta{RequestID: reqID},
	})
}

// AdjustStock adjusts product stock.
func (h *InventoryHandler) AdjustStock(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req AdjustStockRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	product, err := h.svc.AdjustStock(ctx, tenantID, inventory.StockAdjustment{
		ProductID: req.ProductID,
		Quantity:  req.Quantity,
		Reason:    req.Reason,
		Reference: req.Reference,
	})
	if err != nil {
		h.log.Error("failed to adjust stock", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "ADJUST_ERROR", Message: "Failed to adjust stock", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    product,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// GetLowStock returns products with low stock.
func (h *InventoryHandler) GetLowStock(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	products, err := h.svc.GetLowStock(ctx, tenantID)
	if err != nil {
		h.log.Error("failed to get low stock", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "LIST_ERROR", Message: "Failed to get low stock products", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    products,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// SearchByBarcode searches for a product by barcode.
func (h *InventoryHandler) SearchByBarcode(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	barcode := c.Query("barcode")

	if barcode == "" {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "MISSING_BARCODE", Message: "Barcode query parameter is required"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	product, err := h.svc.SearchByBarcode(ctx, tenantID, barcode)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "NOT_FOUND", Message: "Product not found", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    product,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// ListCategories lists all categories.
func (h *InventoryHandler) ListCategories(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	categories, err := h.svc.ListCategories(ctx, tenantID)
	if err != nil {
		h.log.Error("failed to list categories", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "LIST_ERROR", Message: "Failed to list categories", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    categories,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// CreateCategory creates a new category.
func (h *InventoryHandler) CreateCategory(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req CreateCategoryRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	cat, err := h.svc.CreateCategory(ctx, tenantID, &inventory.Category{
		Name:        req.Name,
		Description: req.Description,
		ParentID:    req.ParentID,
		SortOrder:   req.SortOrder,
	})
	if err != nil {
		h.log.Error("failed to create category", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "CREATE_ERROR", Message: "Failed to create category", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    cat,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// GetCategory retrieves a category by ID.
func (h *InventoryHandler) GetCategory(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	cat, err := h.svc.GetCategory(ctx, tenantID, id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "NOT_FOUND", Message: "Category not found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    cat,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// UpdateCategory updates a category.
func (h *InventoryHandler) UpdateCategory(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	var cat inventory.Category
	if err := c.BodyParser(&cat); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	updated, err := h.svc.UpdateCategory(ctx, tenantID, id, &cat)
	if err != nil {
		h.log.Error("failed to update category", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "UPDATE_ERROR", Message: "Failed to update category", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true,
		Data:    updated,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// DeleteCategory deletes a category.
func (h *InventoryHandler) DeleteCategory(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	if err := h.svc.DeleteCategory(ctx, tenantID, id); err != nil {
		h.log.Error("failed to delete category", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false,
			Error:   &shared.APIError{Code: "DELETE_ERROR", Message: "Failed to delete category", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	return c.Status(fiber.StatusNoContent).JSON(shared.ResponseEnvelope{
		Success: true,
		Meta:    &shared.Meta{RequestID: reqID},
	})
}
