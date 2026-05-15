// internal/core/inventory/inventory_test.go
package inventory

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// ---------- Mocks ----------

type mockRepo struct {
	products    map[string]*Product
	categories  map[string]*Category
	inventories map[string]*Inventory
	adjustments map[string]*StockAdjustment
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		products:    make(map[string]*Product),
		categories:  make(map[string]*Category),
		inventories: make(map[string]*Inventory),
		adjustments: make(map[string]*StockAdjustment),
	}
}

func (m *mockRepo) CreateProduct(ctx context.Context, p *Product) error {
	m.products[p.ID] = p
	return nil
}

func (m *mockRepo) GetProduct(ctx context.Context, id string) (*Product, error) {
	p, ok := m.products[id]
	if !ok {
		return nil, assert.AnError
	}
	return p, nil
}

func (m *mockRepo) UpdateProduct(ctx context.Context, p *Product) error {
	m.products[p.ID] = p
	return nil
}

func (m *mockRepo) DeleteProduct(ctx context.Context, id string) error {
	delete(m.products, id)
	return nil
}

func (m *mockRepo) ListProducts(ctx context.Context, filter ProductFilter) ([]Product, int64, error) {
	var result []Product
	for _, p := range m.products {
		if filter.TenantID != "" && p.TenantID != filter.TenantID {
			continue
		}
		if filter.CategoryID != nil && p.CategoryID != filter.CategoryID {
			continue
		}
		if filter.TrackStock != nil && p.TrackStock != *filter.TrackStock {
			continue
		}
		result = append(result, *p)
	}
	return result, int64(len(result)), nil
}

func (m *mockRepo) SearchProducts(ctx context.Context, tenantID, query string, limit int) ([]Product, error) {
	var result []Product
	for _, p := range m.products {
		if p.TenantID == tenantID && (containsStr(p.Name, query) || containsStr(p.SKU, query)) {
			result = append(result, *p)
		}
	}
	return result, nil
}

func (m *mockRepo) GetProductByBarcode(ctx context.Context, tenantID, barcode string) (*Product, error) {
	for _, p := range m.products {
		if p.TenantID == tenantID && p.Barcode == barcode {
			return p, nil
		}
	}
	return nil, assert.AnError
}

func (m *mockRepo) CreateCategory(ctx context.Context, c *Category) error {
	m.categories[c.ID] = c
	return nil
}

func (m *mockRepo) ListCategories(ctx context.Context, tenantID string) ([]Category, error) {
	var result []Category
	for _, c := range m.categories {
		if c.TenantID == tenantID {
			result = append(result, *c)
		}
	}
	return result, nil
}

func (m *mockRepo) GetInventory(ctx context.Context, productID, locationID string) (*Inventory, error) {
	key := productID + ":" + locationID
	inv, ok := m.inventories[key]
	if !ok {
		return nil, assert.AnError
	}
	return inv, nil
}

func (m *mockRepo) UpsertInventory(ctx context.Context, inv *Inventory) error {
	key := inv.ProductID + ":" + inv.LocationID
	m.inventories[key] = inv
	return nil
}

func (m *mockRepo) AdjustInventoryQty(ctx context.Context, productID, locationID string, delta float64) error {
	key := productID + ":" + locationID
	inv, ok := m.inventories[key]
	if !ok {
		return assert.AnError
	}
	inv.QtyOnHand += delta
	inv.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *mockRepo) ReserveStock(ctx context.Context, productID, locationID string, qty float64) error {
	key := productID + ":" + locationID
	inv, ok := m.inventories[key]
	if !ok {
		return assert.AnError
	}
	if inv.QtyOnHand-inv.QtyReserved < qty {
		return assert.AnError
	}
	inv.QtyReserved += qty
	inv.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *mockRepo) ReleaseStock(ctx context.Context, productID, locationID string, qty float64) error {
	key := productID + ":" + locationID
	inv, ok := m.inventories[key]
	if !ok {
		return assert.AnError
	}
	inv.QtyReserved -= qty
	if inv.QtyReserved < 0 {
		inv.QtyReserved = 0
	}
	inv.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *mockRepo) DeductStock(ctx context.Context, productID, locationID string, qty float64) error {
	key := productID + ":" + locationID
	inv, ok := m.inventories[key]
	if !ok {
		return assert.AnError
	}
	inv.QtyOnHand -= qty
	inv.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *mockRepo) ListLowStock(ctx context.Context, tenantID string, threshold float64) ([]Inventory, error) {
	var result []Inventory
	for _, inv := range m.inventories {
		if inv.QtyOnHand <= threshold {
			result = append(result, *inv)
		}
	}
	return result, nil
}

func (m *mockRepo) CreateStockAdjustment(ctx context.Context, adj *StockAdjustment) error {
	m.adjustments[adj.ID] = adj
	return nil
}

func (m *mockRepo) GetProductInventoryByLocation(ctx context.Context, productID string) ([]Inventory, error) {
	var result []Inventory
	for _, inv := range m.inventories {
		if inv.ProductID == productID {
			result = append(result, *inv)
		}
	}
	return result, nil
}

// mockRedis is a no-op Redis client for testing.
type mockRedis struct {
	published []struct {
		channel string
		msg     interface{}
	}
}

func (m *mockRedis) Publish(ctx context.Context, channel string, message interface{}) error {
	m.published = append(m.published, struct {
		channel string
		msg     interface{}
	}{channel, message})
	return nil
}

func containsStr(s, substr string) bool {
	if len(substr) == 0 || len(s) == 0 {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func newTestService() (Service, *mockRepo, *mockRedis) {
	repo := newMockRepo()
	redis := &mockRedis{}
	logger := zap.NewNop()
	svc := NewService(repo, redis, logger, "tenant-1", "loc-1")
	return svc, repo, redis
}

// ---------- Tests ----------

func TestCreateProduct(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	req := CreateProductRequest{
		SKU:        "SKU-001",
		Name:       "Test Product",
		Price:      1000,
		Cost:       500,
		TaxRate:    0.10,
		TrackStock: true,
		Barcode:    "123456789",
	}

	product, err := svc.CreateProduct(ctx, req)
	require.NoError(t, err)
	assert.NotEmpty(t, product.ID)
	assert.Equal(t, "SKU-001", product.SKU)
	assert.Equal(t, "Test Product", product.Name)
	assert.Equal(t, int64(1000), product.Price)
	assert.Equal(t, int64(500), product.Cost)
	assert.Equal(t, 0.10, product.TaxRate)
	assert.True(t, product.TrackStock)
	assert.Equal(t, "tenant-1", product.TenantID)
}

func TestCreateProductValidation(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	// Missing SKU
	req := CreateProductRequest{
		Name:  "No SKU",
		Price: 1000,
	}
	_, err := svc.CreateProduct(ctx, req)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "validation failed")
}

func TestGetProduct(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	product := &Product{
		ID:       "prod-1",
		TenantID: "tenant-1",
		SKU:      "SKU-002",
		Name:     "Widget",
		Price:    2000,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	repo.products["prod-1"] = product

	result, err := svc.GetProduct(ctx, "prod-1")
	require.NoError(t, err)
	assert.Equal(t, "Widget", result.Name)
	assert.Equal(t, int64(2000), result.Price)
}

func TestGetProductNotFound(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	_, err := svc.GetProduct(ctx, "nonexistent")
	assert.Error(t, err)
}

func TestUpdateProduct(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	product := &Product{
		ID:        "prod-1",
		TenantID:  "tenant-1",
		SKU:       "SKU-003",
		Name:      "Original",
		Price:     1000,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	repo.products["prod-1"] = product

	newName := "Updated"
	req := UpdateProductRequest{
		Name: &newName,
	}
	result, err := svc.UpdateProduct(ctx, "prod-1", req)
	require.NoError(t, err)
	assert.Equal(t, "Updated", result.Name)
}

func TestDeleteProduct(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	product := &Product{
		ID:        "prod-1",
		TenantID:  "tenant-1",
		SKU:       "SKU-004",
		Name:      "ToDelete",
		Price:     1000,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	repo.products["prod-1"] = product

	err := svc.DeleteProduct(ctx, "prod-1")
	require.NoError(t, err)

	// Product should be soft-deleted (DeletedAt set)
	p := repo.products["prod-1"]
	require.NotNil(t, p.DeletedAt)
	assert.NotNil(t, p.DeletedAt)
}

func TestListProducts(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.products["p1"] = &Product{ID: "p1", TenantID: "tenant-1", SKU: "A", Name: "Alpha", Price: 100, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	repo.products["p2"] = &Product{ID: "p2", TenantID: "tenant-1", SKU: "B", Name: "Beta", Price: 200, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}

	products, total, err := svc.ListProducts(ctx, ProductFilter{Limit: 10})
	require.NoError(t, err)
	assert.Len(t, products, 2)
	assert.Equal(t, int64(2), total)
}

func TestSearchProducts(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.products["p1"] = &Product{ID: "p1", TenantID: "tenant-1", SKU: "SKU-A1", Name: "Alpha Widget", Price: 100, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	repo.products["p2"] = &Product{ID: "p2", TenantID: "tenant-1", SKU: "SKU-B2", Name: "Beta Gizmo", Price: 200, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}

	results, err := svc.SearchProducts(ctx, "Alpha", 10)
	require.NoError(t, err)
	assert.Len(t, results, 1)
	assert.Equal(t, "Alpha Widget", results[0].Name)
}

func TestGetProductByBarcode(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.products["p1"] = &Product{ID: "p1", TenantID: "tenant-1", SKU: "SKU-BAR", Name: "Barcoded", Barcode: "987654321", Price: 100, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}

	result, err := svc.GetProductByBarcode(ctx, "987654321")
	require.NoError(t, err)
	assert.Equal(t, "Barcoded", result.Name)
}

// ---------- Category Tests ----------

func TestCreateCategory(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	req := CreateCategoryRequest{
		Name:      "Beverages",
		SortOrder: 1,
		Color:     "#FF0000",
		Icon:      "cup",
	}

	cat, err := svc.CreateCategory(ctx, req)
	require.NoError(t, err)
	assert.NotEmpty(t, cat.ID)
	assert.Equal(t, "Beverages", cat.Name)
	assert.Equal(t, 1, cat.SortOrder)
	assert.Equal(t, "#FF0000", cat.Color)
	assert.Equal(t, "tenant-1", cat.TenantID)
}

func TestListCategories(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.categories["c1"] = &Category{ID: "c1", TenantID: "tenant-1", Name: "Food"}
	repo.categories["c2"] = &Category{ID: "c2", TenantID: "tenant-1", Name: "Drinks"}

	cats, err := svc.ListCategories(ctx)
	require.NoError(t, err)
	assert.Len(t, cats, 2)
}

// ---------- Inventory / Stock Tests ----------

func TestGetStock(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.inventories["prod-1:loc-1"] = &Inventory{
		ID:         "inv-1",
		TenantID:   "tenant-1",
		ProductID:  "prod-1",
		LocationID: "loc-1",
		QtyOnHand:  50,
		ReorderLevel: 10,
		UpdatedAt:  time.Now().UTC(),
	}

	inv, err := svc.GetStock(ctx, "prod-1")
	require.NoError(t, err)
	assert.Equal(t, float64(50), inv.QtyOnHand)
	assert.Equal(t, float64(10), inv.ReorderLevel)
}

func TestAdjustStock(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.inventories["prod-1:loc-1"] = &Inventory{
		ID:         "inv-1",
		TenantID:   "tenant-1",
		ProductID:  "prod-1",
		LocationID: "loc-1",
		QtyOnHand:  100,
		ReorderLevel: 10,
		UpdatedAt:  time.Now().UTC(),
	}

	req := AdjustStockRequest{
		ProductID:  "prod-1",
		LocationID: "loc-1",
		Type:       AdjustmentCountIn,
		Delta:      50,
		Reason:     "Received shipment",
		AdjustedBy: "emp-1",
	}

	adj, err := svc.AdjustStock(ctx, req)
	require.NoError(t, err)
	assert.Equal(t, float64(100), adj.QtyBefore)
	assert.Equal(t, float64(150), adj.QtyAfter)
	assert.Equal(t, AdjustmentCountIn, adj.Type)
}

func TestAdjustStockInsufficient(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.inventories["prod-1:loc-1"] = &Inventory{
		ID:         "inv-1",
		TenantID:   "tenant-1",
		ProductID:  "prod-1",
		LocationID: "loc-1",
		QtyOnHand:  10,
		ReorderLevel: 5,
		UpdatedAt:  time.Now().UTC(),
	}

	req := AdjustStockRequest{
		ProductID:  "prod-1",
		LocationID: "loc-1",
		Type:       AdjustmentCountOut,
		Delta:      20,
		Reason:     "Sale",
		AdjustedBy: "emp-1",
	}

	_, err := svc.AdjustStock(ctx, req)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "insufficient stock")
}

func TestReserveStock(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.inventories["prod-1:loc-1"] = &Inventory{
		ID:         "inv-1",
		TenantID:   "tenant-1",
		ProductID:  "prod-1",
		LocationID: "loc-1",
		QtyOnHand:  100,
		QtyReserved: 0,
		UpdatedAt:  time.Now().UTC(),
	}

	err := svc.ReserveStock(ctx, "prod-1", 30)
	require.NoError(t, err)
	assert.Equal(t, float64(30), repo.inventories["prod-1:loc-1"].QtyReserved)
}

func TestReleaseStock(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.inventories["prod-1:loc-1"] = &Inventory{
		ID:         "inv-1",
		TenantID:   "tenant-1",
		ProductID:  "prod-1",
		LocationID: "loc-1",
		QtyOnHand:  100,
		QtyReserved: 30,
		UpdatedAt:  time.Now().UTC(),
	}

	err := svc.ReleaseStock(ctx, "prod-1", 20)
	require.NoError(t, err)
	assert.Equal(t, float64(10), repo.inventories["prod-1:loc-1"].QtyReserved)
}

func TestDeductStock(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.inventories["prod-1:loc-1"] = &Inventory{
		ID:         "inv-1",
		TenantID:   "tenant-1",
		ProductID:  "prod-1",
		LocationID: "loc-1",
		QtyOnHand:  100,
		QtyReserved: 20,
		ReorderLevel: 10,
		UpdatedAt:  time.Now().UTC(),
	}

	err := svc.DeductStock(ctx, "prod-1", 50)
	require.NoError(t, err)
	assert.Equal(t, float64(50), repo.inventories["prod-1:loc-1"].QtyOnHand)
}

func TestDeductStockInsufficient(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.inventories["prod-1:loc-1"] = &Inventory{
		ID:         "inv-1",
		TenantID:   "tenant-1",
		ProductID:  "prod-1",
		LocationID: "loc-1",
		QtyOnHand:  100,
		QtyReserved: 80,
		ReorderLevel: 10,
		UpdatedAt:  time.Now().UTC(),
	}

	// Available = 100 - 80 = 20, request 50
	err := svc.DeductStock(ctx, "prod-1", 50)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "insufficient available stock")
}

func TestGetLowStock(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.inventories["p1:loc-1"] = &Inventory{ID: "i1", TenantID: "tenant-1", ProductID: "p1", LocationID: "loc-1", QtyOnHand: 5, ReorderLevel: 10}
	repo.inventories["p2:loc-1"] = &Inventory{ID: "i2", TenantID: "tenant-1", ProductID: "p2", LocationID: "loc-1", QtyOnHand: 50, ReorderLevel: 10}
	repo.inventories["p3:loc-1"] = &Inventory{ID: "i3", TenantID: "tenant-1", ProductID: "p3", LocationID: "loc-1", QtyOnHand: 8, ReorderLevel: 10}

	alerts, err := svc.GetLowStock(ctx, 10)
	require.NoError(t, err)
	assert.Len(t, alerts, 2) // p1(5) and p3(8)
}

// ---------- Transfer Tests ----------

func TestTransferStock(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	repo.inventories["prod-1:loc-a"] = &Inventory{
		ID: "inv-a", TenantID: "tenant-1", ProductID: "prod-1", LocationID: "loc-a",
		QtyOnHand: 100, UpdatedAt: time.Now().UTC(),
	}

	req := TransferStockRequest{
		ProductID:     "prod-1",
		FromLocation:  "loc-a",
		ToLocation:    "loc-b",
		Qty:           30,
		TransferredBy: "emp-1",
		Reason:        "Restock",
	}

	err := svc.TransferStock(ctx, req)
	require.NoError(t, err)

	// Source should have 70
	assert.Equal(t, float64(70), repo.inventories["prod-1:loc-a"].QtyOnHand)
	// Dest should have 30
	assert.Equal(t, float64(30), repo.inventories["prod-1:loc-b"].QtyOnHand)
}

// ---------- Low Stock Monitor Tests ----------

func TestLowStockMonitor(t *testing.T) {
	repo := newMockRepo()
	redis := &mockRedis{}
	logger := zap.NewNop()

	monitor := NewLowStockMonitor(repo, redis, "tenant-1", 10)

	repo.inventories["p1:loc-1"] = &Inventory{ID: "i1", TenantID: "tenant-1", ProductID: "p1", LocationID: "loc-1", QtyOnHand: 5, ReorderLevel: 10}
	repo.inventories["p2:loc-1"] = &Inventory{ID: "i2", TenantID: "tenant-1", ProductID: "p2", LocationID: "loc-1", QtyOnHand: 50, ReorderLevel: 10}

	ctx := context.Background()
	err := monitor.CheckAll(ctx)
	require.NoError(t, err)
	assert.Len(t, redis.published, 1) // Only p1 is below threshold
}

func TestLowStockMonitorHandleChange(t *testing.T) {
	repo := newMockRepo()
	redis := &mockRedis{}
	logger := zap.NewNop()
	monitor := NewLowStockMonitor(repo, redis, "tenant-1", 10)

	ctx := context.Background()
	// No alert needed - stock is above threshold
	err := monitor.HandleChange(ctx, &StockChangeEvent{
		ProductID:  "p1",
		LocationID: "loc-1",
		QtyOnHand:  50,
	})
	require.NoError(t, err)
	assert.Len(t, redis.published, 0)

	// Alert needed - stock is below threshold
	err = monitor.HandleChange(ctx, &StockChangeEvent{
		ProductID:  "p2",
		LocationID: "loc-1",
		QtyOnHand:  5,
	})
	require.NoError(t, err)
	assert.Len(t, redis.published, 1)
}

// ---------- Category Tree Tests ----------

func TestCategoryTree(t *testing.T) {
	repo := newMockRepo()
	logger := zap.NewNop()
	cs := NewCategoryService(repo, logger, "tenant-1")
	ctx := context.Background()

	parent1 := "parent-1"
	repo.categories["parent-1"] = &Category{ID: "parent-1", TenantID: "tenant-1", Name: "Parent 1", SortOrder: 1}
	repo.categories["child-1"] = &Category{ID: "child-1", TenantID: "tenant-1", Name: "Child 1", ParentID: &parent1, SortOrder: 1}
	repo.categories["child-2"] = &Category{ID: "child-2", TenantID: "tenant-1", Name: "Child 2", ParentID: &parent1, SortOrder: 2}
	repo.categories["standalone"] = &Category{ID: "standalone", TenantID: "tenant-1", Name: "Standalone", SortOrder: 3}

	tree, err := cs.GetCategoryTree(ctx)
	require.NoError(t, err)
	assert.NotNil(t, tree)
	// Root has 3 children (Parent 1 as parent + standalone as root-level)
	assert.GreaterOrEqual(t, len(tree.Children), 1)
}

func TestCategoryPath(t *testing.T) {
	repo := newMockRepo()
	logger := zap.NewNop()
	cs := NewCategoryService(repo, logger, "tenant-1")
	ctx := context.Background()

	grandparent := "gp-1"
	parent := "parent-1"
	repo.categories["gp-1"] = &Category{ID: "gp-1", TenantID: "tenant-1", Name: "Grandparent"}
	repo.categories["parent-1"] = &Category{ID: "parent-1", TenantID: "tenant-1", Name: "Parent", ParentID: &grandparent}
	repo.categories["child-1"] = &Category{ID: "child-1", TenantID: "tenant-1", Name: "Child", ParentID: &parent}

	path, err := cs.GetCategoryPath(ctx, "child-1")
	require.NoError(t, err)
	assert.Len(t, path, 3)
	assert.Equal(t, "Grandparent", path[0].Name)
	assert.Equal(t, "Parent", path[1].Name)
	assert.Equal(t, "Child", path[2].Name)
}

func TestCategoryWithDescendants(t *testing.T) {
	repo := newMockRepo()
	logger := zap.NewNop()
	cs := NewCategoryService(repo, logger, "tenant-1")
	ctx := context.Background()

	parent := "parent-1"
	repo.categories["parent-1"] = &Category{ID: "parent-1", TenantID: "tenant-1", Name: "Parent"}
	repo.categories["child-1"] = &Category{ID: "child-1", TenantID: "tenant-1", Name: "Child 1", ParentID: &parent}
	repo.categories["child-2"] = &Category{ID: "child-2", TenantID: "tenant-1", Name: "Child 2", ParentID: &parent}
	repo.categories["grandchild"] = &Category{ID: "grandchild", TenantID: "tenant-1", Name: "Grandchild"}

	descendants, err := cs.GetCategoryWithDescendants(ctx, "parent-1")
	require.NoError(t, err)
	assert.Len(t, descendants, 3) // Parent + Child 1 + Child 2
}

func TestFlattenTree(t *testing.T) {
	root := &CategoryTreeNode{
		ID:   "root",
		Name: "All",
		Children: []*CategoryTreeNode{
			{ID: "c1", Name: "Food", SortOrder: 1},
			{ID: "c2", Name: "Drinks", SortOrder: 2, Children: []*CategoryTreeNode{
				{ID: "c2-1", Name: "Hot", SortOrder: 1},
				{ID: "c2-2", Name: "Cold", SortOrder: 2},
			}},
		},
	}

	flat := FlattenTree(root)
	assert.Len(t, flat, 4) // Food, Drinks, Hot, Cold
}
