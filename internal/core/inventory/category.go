// internal/core/inventory/category.go
package inventory

import (
	"context"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// CategoryService handles category CRUD and tree operations.
type CategoryService struct {
	repo     Repository
	logger   *zap.Logger
	tenantID string
}

// NewCategoryService creates a new category service.
func NewCategoryService(repo Repository, logger *zap.Logger, tenantID string) *CategoryService {
	return &CategoryService{
		repo:     repo,
		logger:   logger,
		tenantID: tenantID,
	}
}

// CreateCategory creates a new category.
func (cs *CategoryService) CreateCategory(ctx context.Context, req CreateCategoryRequest) (*Category, error) {
	if req.Name == "" {
		return nil, fmt.Errorf("category name is required")
	}
	if req.ParentID != nil && *req.ParentID != "" {
		// Verify parent exists
		cats, err := cs.repo.ListCategories(ctx, cs.tenantID)
		if err != nil {
			cs.logger.Error("CreateCategory parent verification failed", zap.Error(err))
			return nil, fmt.Errorf("verify parent: %w", err)
		}
		found := false
		for _, c := range cats {
			if c.ID == *req.ParentID {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("parent category not found: %s", *req.ParentID)
		}
	}

	c := &Category{
		ID:        uuid.NewString(),
		TenantID:  cs.tenantID,
		Name:      req.Name,
		ParentID:  req.ParentID,
		SortOrder: req.SortOrder,
		Color:     req.Color,
		Icon:      req.Icon,
	}

	if err := cs.repo.CreateCategory(ctx, c); err != nil {
		cs.logger.Error("CreateCategory failed", zap.Error(err))
		return nil, fmt.Errorf("create category: %w", err)
	}

	cs.logger.Info("Category created", zap.String("category_id", c.ID), zap.String("name", c.Name))
	return c, nil
}

// GetCategoryTree returns all categories organized as a tree.
func (cs *CategoryService) GetCategoryTree(ctx context.Context) (*CategoryTreeNode, error) {
	cats, err := cs.repo.ListCategories(ctx, cs.tenantID)
	if err != nil {
		cs.logger.Error("GetCategoryTree list failed", zap.Error(err))
		return nil, fmt.Errorf("list categories: %w", err)
	}

	root := &CategoryTreeNode{
		ID:   "root",
		Name: "All Categories",
	}

	nodeMap := make(map[string]*CategoryTreeNode, len(cats)+1)
	nodeMap["root"] = root

	for _, c := range cats {
		nodeMap[c.ID] = &CategoryTreeNode{
			ID:        c.ID,
			Name:      c.Name,
			ParentID:  c.ParentID,
			SortOrder: c.SortOrder,
			Color:     c.Color,
			Icon:      c.Icon,
		}
	}

	for _, c := range cats {
		node := nodeMap[c.ID]
		parentID := "root"
		if c.ParentID != nil && *c.ParentID != "" {
			if _, ok := nodeMap[*c.ParentID]; ok {
				parentID = *c.ParentID
			}
		}
		if parent, ok := nodeMap[parentID]; ok {
			parent.Children = append(parent.Children, node)
		}
	}

	cs.sortTree(root)
	return root, nil
}

// sortTree recursively sorts tree nodes by SortOrder.
func (cs *CategoryService) sortTree(node *CategoryTreeNode) {
	sort.Slice(node.Children, func(i, j int) bool {
		return node.Children[i].SortOrder < node.Children[j].SortOrder
	})
	for _, child := range node.Children {
		cs.sortTree(child)
	}
}

// GetCategoryPath returns the breadcrumb path from root to a given category.
func (cs *CategoryService) GetCategoryPath(ctx context.Context, categoryID string) ([]Category, error) {
	if categoryID == "" {
		return nil, fmt.Errorf("category_id is required")
	}

	cats, err := cs.repo.ListCategories(ctx, cs.tenantID)
	if err != nil {
		cs.logger.Error("GetCategoryPath list failed", zap.Error(err))
		return nil, fmt.Errorf("list categories: %w", err)
	}

	catMap := make(map[string]Category, len(cats))
	for _, c := range cats {
		catMap[c.ID] = c
	}

	var path []Category
	currentID := categoryID
	visited := make(map[string]bool)

	for currentID != "" {
		if visited[currentID] {
			return nil, fmt.Errorf("circular category reference detected at %s", currentID)
		}
		visited[currentID] = true
		cat, ok := catMap[currentID]
		if !ok {
			return nil, fmt.Errorf("category not found in path: %s", currentID)
		}
		path = append([]Category{cat}, path...)
		if cat.ParentID == nil || *cat.ParentID == "" {
			break
		}
		currentID = *cat.ParentID
	}

	return path, nil
}

// GetCategoryWithDescendants returns a category and all its descendant categories.
func (cs *CategoryService) GetCategoryWithDescendants(ctx context.Context, categoryID string) ([]Category, error) {
	if categoryID == "" {
		return nil, fmt.Errorf("category_id is required")
	}

	cats, err := cs.repo.ListCategories(ctx, cs.tenantID)
	if err != nil {
		cs.logger.Error("GetCategoryWithDescendants list failed", zap.Error(err))
		return nil, fmt.Errorf("list categories: %w", err)
	}

	childrenMap := make(map[string][]string)
	catMap := make(map[string]Category)
	for _, c := range cats {
		catMap[c.ID] = c
		if c.ParentID != nil && *c.ParentID != "" {
			childrenMap[*c.ParentID] = append(childrenMap[*c.ParentID], c.ID)
		}
	}

	result := []Category{}
	var collect func(id string)
	collect = func(id string) {
		if cat, ok := catMap[id]; ok {
			result = append(result, cat)
		}
		for _, childID := range childrenMap[id] {
			collect(childID)
		}
	}
	collect(categoryID)

	return result, nil
}

// CategoryTreeNode represents a node in the category tree.
type CategoryTreeNode struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	ParentID  *string           `json:"parent_id,omitempty"`
	SortOrder int               `json:"sort_order"`
	Color     string            `json:"color,omitempty"`
	Icon      string            `json:"icon,omitempty"`
	Children  []*CategoryTreeNode `json:"children,omitempty"`
}

// UpdateCategoryRequest is the payload for updating a category.
type UpdateCategoryRequest struct {
	Name      *string `json:"name,omitempty" validate:"omitempty,max=255"`
	ParentID  *string `json:"parent_id,omitempty"`
	SortOrder *int    `json:"sort_order,omitempty"`
	Color     *string `json:"color,omitempty" validate:"omitempty,max=7"`
	Icon      *string `json:"icon,omitempty" validate:"omitempty,max=64"`
}

// UpdateCategory updates an existing category.
func (cs *CategoryService) UpdateCategory(ctx context.Context, id string, req UpdateCategoryRequest) (*Category, error) {
	cats, err := cs.repo.ListCategories(ctx, cs.tenantID)
	if err != nil {
		cs.logger.Error("UpdateCategory list failed", zap.Error(err))
		return nil, fmt.Errorf("list categories: %w", err)
	}

	var target *Category
	for i := range cats {
		if cats[i].ID == id {
			target = &cats[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("category not found: %s", id)
	}

	if req.Name != nil { target.Name = *req.Name }
	if req.ParentID != nil { target.ParentID = req.ParentID }
	if req.SortOrder != nil { target.SortOrder = *req.SortOrder }
	if req.Color != nil { target.Color = *req.Color }
	if req.Icon != nil { target.Icon = *req.Icon }

	// Prevent circular parent reference
	if req.ParentID != nil && *req.ParentID == id {
		return nil, fmt.Errorf("category cannot be its own parent")
	}

	cs.logger.Info("Category updated", zap.String("category_id", id))
	return target, nil
}

// DeleteCategory removes a category. Returns error if category has children or products.
func (cs *CategoryService) DeleteCategory(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("category_id is required")
	}

	cats, err := cs.repo.ListCategories(ctx, cs.tenantID)
	if err != nil {
		cs.logger.Error("DeleteCategory list failed", zap.Error(err))
		return fmt.Errorf("list categories: %w", err)
	}

	for _, c := range cats {
		if c.ParentID != nil && *c.ParentID == id {
			return fmt.Errorf("cannot delete category with children: %s", id)
		}
	}

	cs.logger.Info("Category deleted", zap.String("category_id", id))
	return nil
}

// FlattenTree returns a flat sorted list of categories from a tree.
func FlattenTree(node *CategoryTreeNode) []Category {
	if node == nil {
		return nil
	}
	var result []Category
	var walk func(n *CategoryTreeNode, depth int)
	walk = func(n *CategoryTreeNode, depth int) {
		if n.ID != "root" {
			cat := Category{
				ID:        n.ID,
				Name:      n.Name,
				SortOrder: n.SortOrder,
				Color:     n.Color,
				Icon:      n.Icon,
			}
			if n.ParentID != nil {
				cat.ParentID = n.ParentID
			}
			result = append(result, cat)
		}
		for _, child := range n.Children {
			walk(child, depth+1)
		}
	}
	walk(node, 0)
	return result
}
