package restaurant

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"
)

// TableRepository abstracts persistence for tables.
type TableRepository interface {
	GetByID(ctx context.Context, id string) (*Table, error)
	GetByProperty(ctx context.Context, propertyID, outletID string) ([]Table, error)
	GetByFloor(ctx context.Context, propertyID, floor string) ([]Table, error)
	Update(ctx context.Context, table *Table) error
	UpdateStatus(ctx context.Context, id string, status TableStatus) error
	GetChildren(ctx context.Context, parentID string) ([]Table, error)
}

// tableService manages table operations including floor plan, seating, and combining.
type tableService struct {
	repo   TableRepository
	logger *zap.Logger
}

// newTableService creates a table management service.
func newTableService(repo TableRepository, logger *zap.Logger) *tableService {
	return &tableService{repo: repo, logger: logger}
}

// GetTables retrieves all active tables for a property/outlet.
func (s *tableService) GetTables(ctx context.Context, propertyID, outletID string) ([]Table, error) {
	tables, err := s.repo.GetByProperty(ctx, propertyID, outletID)
	if err != nil {
		return nil, fmt.Errorf("get tables: %w", err)
	}

	var active []Table
	for _, t := range tables {
		if t.IsActive {
			active = append(active, t)
		}
	}

	s.logger.Debug("tables retrieved", zap.Int("count", len(active)), zap.String("property", propertyID))
	return active, nil
}

// GetTable retrieves a single table by ID.
func (s *tableService) GetTable(ctx context.Context, tableID string) (*Table, error) {
	table, err := s.repo.GetByID(ctx, tableID)
	if err != nil {
		return nil, fmt.Errorf("get table %s: %w", tableID, err)
	}
	if table == nil {
		return nil, fmt.Errorf("table %s not found", tableID)
	}
	return table, nil
}

// GetFloorPlan returns tables organized by floor and area.
func (s *tableService) GetFloorPlan(ctx context.Context, propertyID, floor string) (*FloorPlan, error) {
	tables, err := s.repo.GetByFloor(ctx, propertyID, floor)
	if err != nil {
		return nil, fmt.Errorf("get floor plan: %w", err)
	}

	fp := &FloorPlan{
		ID:         fmt.Sprintf("%s-%s", propertyID, floor),
		Name:       fmt.Sprintf("Floor %s", floor),
		Floor:      floor,
		PropertyID: propertyID,
		Tables:     tables,
	}

	s.logger.Debug("floor plan retrieved", zap.Int("table_count", len(tables)), zap.String("floor", floor))
	return fp, nil
}

// SeatTable marks a table as occupied.
func (s *tableService) SeatTable(ctx context.Context, tableID string, guestCount int) (*Table, error) {
	if guestCount <= 0 {
		return nil, fmt.Errorf("guest count must be positive")
	}

	table, err := s.repo.GetByID(ctx, tableID)
	if err != nil {
		return nil, fmt.Errorf("seat table: %w", err)
	}
	if table == nil {
		return nil, fmt.Errorf("table %s not found", tableID)
	}
	if !table.IsAvailable() {
		return nil, fmt.Errorf("table %s is not available (status=%s)", tableID, table.Status)
	}

	table.Status = TableStatusOccupied
	table.Capacity = guestCount
	table.UpdatedAt = time.Now()

	if err := s.repo.Update(ctx, table); err != nil {
		return nil, fmt.Errorf("seat table %s: %w", tableID, err)
	}

	s.logger.Info("table seated",
		zap.String("table_id", tableID),
		zap.Int("guest_count", guestCount),
		zap.String("table_number", table.Number),
	)
	return table, nil
}

// ClearTable resets a table to available after guests leave.
func (s *tableService) ClearTable(ctx context.Context, tableID string) (*Table, error) {
	table, err := s.repo.GetByID(ctx, tableID)
	if err != nil {
		return nil, fmt.Errorf("clear table: %w", err)
	}
	if table == nil {
		return nil, fmt.Errorf("table %s not found", tableID)
	}

	// If this is a combined table, split it first.
	if table.Status == TableStatusCombined {
		_, err := s.SplitTable(ctx, tableID)
		if err != nil {
			return nil, fmt.Errorf("clear combined table: %w", err)
		}
		table, _ = s.repo.GetByID(ctx, tableID)
	}

	children, _ := s.repo.GetChildren(ctx, tableID)
	if len(children) > 0 {
		// Parent table with children - split first.
		_, err := s.SplitTable(ctx, tableID)
		if err != nil {
			return nil, fmt.Errorf("clear parent table: %w", err)
		}
	}

	table.Status = TableStatusAvailable
	table.CurrentOrderID = nil
	table.UpdatedAt = time.Now()

	if err := s.repo.Update(ctx, table); err != nil {
		return nil, fmt.Errorf("clear table %s: %w", tableID, err)
	}

	s.logger.Info("table cleared", zap.String("table_id", tableID), zap.String("table_number", table.Number))
	return table, nil
}

// CombineTables merges multiple tables into a single combined table.
func (s *tableService) CombineTables(ctx context.Context, tableIDs []string) ([]Table, error) {
	if len(tableIDs) < 2 {
		return nil, fmt.Errorf("at least 2 tables required for combining")
	}

	// Use the first table as the parent.
	parentID := tableIDs[0]
	parent, err := s.repo.GetByID(ctx, parentID)
	if err != nil {
		return nil, fmt.Errorf("combine tables: %w", err)
	}
	if parent == nil {
		return nil, fmt.Errorf("parent table %s not found", parentID)
	}

	var totalCapacity int
	var combined []Table

	for _, id := range tableIDs {
		t, err := s.repo.GetByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("combine tables: %w", err)
		}
		if t == nil {
			return nil, fmt.Errorf("table %s not found", id)
		}
		if !t.IsAvailable() && t.ID != parentID {
			return nil, fmt.Errorf("table %s is not available for combining (status=%s)", id, t.Status)
		}

		totalCapacity += t.Capacity

		if id == parentID {
			// Parent table becomes the combined table.
			parent.Capacity = totalCapacity
			parent.Status = TableStatusCombined
			parent.UpdatedAt = time.Now()
			if err := s.repo.Update(ctx, parent); err != nil {
				return nil, fmt.Errorf("update parent table: %w", err)
			}
			combined = append(combined, *parent)
		} else {
			// Child tables point to parent and become closed.
			t.ParentTableID = &parentID
			t.Status = TableStatusCombined
			t.IsActive = false
			t.UpdatedAt = time.Now()
			if err := s.repo.Update(ctx, t); err != nil {
				return nil, fmt.Errorf("update child table: %w", err)
			}
			combined = append(combined, *t)
		}
	}

	// Update parent capacity.
	parent.Capacity = totalCapacity
	if err := s.repo.Update(ctx, parent); err != nil {
		return nil, fmt.Errorf("update combined table capacity: %w", err)
	}

	s.logger.Info("tables combined",
		zap.Strings("table_ids", tableIDs),
		zap.String("parent_id", parentID),
		zap.Int("total_capacity", totalCapacity),
	)
	return combined, nil
}

// SplitTable reverts a combined table to individual tables.
func (s *tableService) SplitTable(ctx context.Context, parentTableID string) ([]Table, error) {
	parent, err := s.repo.GetByID(ctx, parentTableID)
	if err != nil {
		return nil, fmt.Errorf("split table: %w", err)
	}
	if parent == nil {
		return nil, fmt.Errorf("parent table %s not found", parentTableID)
	}

	children, err := s.repo.GetChildren(ctx, parentTableID)
	if err != nil {
		return nil, fmt.Errorf("get child tables: %w", err)
	}

	now := time.Now()

	// Restore parent to individual state.
	parent.Status = TableStatusAvailable
	parent.UpdatedAt = now
	if err := s.repo.Update(ctx, parent); err != nil {
		return nil, fmt.Errorf("restore parent table: %w", err)
	}

	var restored []Table
	restored = append(restored, *parent)

	// Restore each child table.
	for _, child := range children {
		child.ParentTableID = nil
		child.Status = TableStatusAvailable
		child.IsActive = true
		child.UpdatedAt = now
		if err := s.repo.Update(ctx, &child); err != nil {
			return nil, fmt.Errorf("restore child table %s: %w", child.ID, err)
		}
		restored = append(restored, child)
	}

	s.logger.Info("table split",
		zap.String("parent_id", parentTableID),
		zap.Int("restored_count", len(restored)),
	)
	return restored, nil
}
