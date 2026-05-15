package restaurant

import (
	"context"

	"github.com/nexus/pos/internal/pms"
)

// Service defines the contract for all restaurant vertical operations.
type Service interface {
	// === Table Management ===

	// GetTables retrieves all tables for a property/outlet.
	GetTables(ctx context.Context, propertyID, outletID string) ([]Table, error)

	// GetTable retrieves a single table by ID.
	GetTable(ctx context.Context, tableID string) (*Table, error)

	// GetFloorPlan returns the full floor plan for a property.
	GetFloorPlan(ctx context.Context, propertyID, floor string) (*FloorPlan, error)

	// SeatTable marks a table as occupied with a guest count.
	SeatTable(ctx context.Context, tableID string, guestCount int) (*Table, error)

	// ClearTable resets a table to available after payment.
	ClearTable(ctx context.Context, tableID string) (*Table, error)

	// CombineTables merges multiple tables for a large party.
	CombineTables(ctx context.Context, tableIDs []string) ([]Table, error)

	// SplitTable reverts a combined table to its original state.
	SplitTable(ctx context.Context, parentTableID string) ([]Table, error)

	// === Order Management ===

	// CreateOrder creates a new restaurant order.
	CreateOrder(ctx context.Context, order *Order) (*Order, error)

	// GetOrder retrieves an order by ID.
	GetOrder(ctx context.Context, orderID string) (*Order, error)

	// GetOrders retrieves orders matching the filter.
	GetOrders(ctx context.Context, filter OrderFilter) ([]Order, int, error)

	// AddOrderItems adds items to an existing open order.
	AddOrderItems(ctx context.Context, orderID string, items []OrderItem) (*Order, error)

	// UpdateOrderItemStatus updates the status of a single order item.
	UpdateOrderItemStatus(ctx context.Context, orderID, itemID string, status OrderItemStatus) (*Order, error)

	// VoidOrderItem removes an item from an order (with reason).
	VoidOrderItem(ctx context.Context, orderID, itemID, reason string) (*Order, error)

	// CloseOrder finalizes an order and optionally posts to folio.
	CloseOrder(ctx context.Context, orderID string, postToFolio bool) (*Order, error)

	// === KDS (Kitchen Display System) ===

	// GetKDSOrders retrieves orders for a specific KDS station.
	GetKDSOrders(ctx context.Context, station string) ([]KDSOrder, error)

	// UpdateKDSItemStatus marks a KDS item as preparing, ready, or served.
	UpdateKDSItemStatus(ctx context.Context, orderID, itemID string, status OrderItemStatus) error

	// GetKDSElapsedColor returns the display color for an elapsed time.
	GetKDSElapsedColor(elapsedSeconds int) KDSElapsedColor

	// SendOrderToKDS dispatches all pending items of an order to the KDS.
	SendOrderToKDS(ctx context.Context, orderID string) error

	// === Bill Splitting ===

	// SplitBillEqual divides a bill equally among N guests.
	SplitBillEqual(ctx context.Context, orderID string, guestCount int) ([]Split, error)

	// SplitBillByItem assigns specific items to each split.
	SplitBillByItem(ctx context.Context, orderID string, itemAssignments map[int][]string) ([]Split, error)

	// SplitBillByPercentage divides a bill by percentage shares.
	SplitBillByPercentage(ctx context.Context, orderID string, percentages []float64) ([]Split, error)

	// GetSplits retrieves all splits for an order.
	GetSplits(ctx context.Context, orderID string) ([]Split, error)

	// MarkSplitPaid marks a split as paid.
	MarkSplitPaid(ctx context.Context, splitID string) (*Split, error)

	// === QR Ordering ===

	// GenerateQRCode creates a QR code payload for a table.
	GenerateQRCode(ctx context.Context, tableID string) (*QRCodeData, error)

	// ValidateQRSession validates a QR code session token.
	ValidateQRSession(ctx context.Context, sessionToken string) (*QRCodeData, error)

	// CreateOrderFromQR creates an order from a QR code session.
	CreateOrderFromQR(ctx context.Context, qrData *QRCodeData, items []OrderItem) (*Order, error)

	// === Folio Integration ===

	// PostOrderToFolio charges a restaurant order to a guest folio.
	PostOrderToFolio(ctx context.Context, orderID string) (*pms.FolioCharge, error)
}
