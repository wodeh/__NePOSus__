package restaurant

import (
	"time"

	"github.com/nexus/pos/internal/pms"
)

// TableStatus represents the current state of a table.
type TableStatus string

const (
	TableStatusAvailable TableStatus = "AVAILABLE"
	TableStatusOccupied  TableStatus = "OCCUPIED"
	TableStatusReserved  TableStatus = "RESERVED"
	TableStatusDirty     TableStatus = "DIRTY"
	TableStatusCombined  TableStatus = "COMBINED"
	TableStatusClosed    TableStatus = "CLOSED"
)

// TableShape describes the visual layout of a table.
type TableShape string

const (
	TableShapeRound    TableShape = "ROUND"
	TableShapeSquare   TableShape = "SQUARE"
	TableShapeRect     TableShape = "RECTANGLE"
	TableShapeBar      TableShape = "BAR"
	TableShapeBooth    TableShape = "BOOTH"
	TableShapeOutdoor  TableShape = "OUTDOOR"
)

// Table represents a dining table in the floor plan.
type Table struct {
	ID           string      `json:"id" db:"id"`
	Number       string      `json:"number" db:"number"`
	Name         string      `json:"name,omitempty" db:"name"`
	Status       TableStatus `json:"status" db:"status"`
	Shape        TableShape  `json:"shape" db:"shape"`
	Capacity     int         `json:"capacity" db:"capacity"`
	Floor        string      `json:"floor" db:"floor"`
	Area         string      `json:"area,omitempty" db:"area"`        // e.g., "main", "patio", "private"
	X            float64     `json:"x" db:"x"`                        // Floor plan X coordinate
	Y            float64     `json:"y" db:"y"`                        // Floor plan Y coordinate
	Width        float64     `json:"width" db:"width"`
	Height       float64     `json:"height" db:"height"`
	Rotation     float64     `json:"rotation,omitempty" db:"rotation"`
	IsActive     bool        `json:"is_active" db:"is_active"`
	ParentTableID *string    `json:"parent_table_id,omitempty" db:"parent_table_id"`
	CurrentOrderID *string   `json:"current_order_id,omitempty" db:"current_order_id"`
	PropertyID   string      `json:"property_id" db:"property_id"`
	OutletID     string      `json:"outlet_id" db:"outlet_id"`
	CreatedAt    time.Time   `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at" db:"updated_at"`
}

// IsAvailable returns true if the table can be seated.
func (t *Table) IsAvailable() bool {
	return t.Status == TableStatusAvailable && t.IsActive
}

// FloorPlan represents the layout of tables across floors/areas.
type FloorPlan struct {
	ID         string  `json:"id" db:"id"`
	Name       string  `json:"name" db:"name"`
	Floor      string  `json:"floor" db:"floor"`
	Area       string  `json:"area" db:"area"`
	PropertyID string  `json:"property_id" db:"property_id"`
	Tables     []Table `json:"tables" db:"-"`
}

// OrderStatus represents the lifecycle state of a restaurant order.
type OrderStatus string

const (
	OrderStatusOpen       OrderStatus = "OPEN"
	OrderStatusSent       OrderStatus = "SENT"
	OrderStatusPreparing  OrderStatus = "PREPARING"
	OrderStatusReady      OrderStatus = "READY"
	OrderStatusServed     OrderStatus = "SERVED"
	OrderStatusPaid       OrderStatus = "PAID"
	OrderStatusPartialPaid OrderStatus = "PARTIAL_PAID"
	OrderStatusCancelled  OrderStatus = "CANCELLED"
	OrderStatusVoid       OrderStatus = "VOID"
)

// OrderType distinguishes dine-in, takeaway, and delivery orders.
type OrderType string

const (
	OrderTypeDineIn   OrderType = "DINE_IN"
	OrderTypeTakeaway OrderType = "TAKEAWAY"
	OrderTypeDelivery OrderType = "DELIVERY"
	OrderTypeWalkIn   OrderType = "WALK_IN"
)

// OrderItemStatus tracks the kitchen state of each line item.
type OrderItemStatus string

const (
	OrderItemStatusPending    OrderItemStatus = "PENDING"
	OrderItemStatusPreparing  OrderItemStatus = "PREPARING"
	OrderItemStatusReady      OrderItemStatus = "READY"
	OrderItemStatusServed     OrderItemStatus = "SERVED"
	OrderItemStatusCancelled  OrderItemStatus = "CANCELLED"
)

// OrderItem represents a single line item in a restaurant order.
type OrderItem struct {
	ID           string          `json:"id" db:"id"`
	OrderID      string          `json:"order_id" db:"order_id"`
	MenuItemID   string          `json:"menu_item_id" db:"menu_item_id"`
	Name         string          `json:"name" db:"name"`
	Description  string          `json:"description,omitempty" db:"description"`
	Quantity     int             `json:"quantity" db:"quantity"`
	UnitPrice    float64         `json:"unit_price" db:"unit_price"`
	TotalPrice   float64         `json:"total_price" db:"total_price"`
	Status       OrderItemStatus `json:"status" db:"status"`
	Course       string          `json:"course,omitempty" db:"course"`       // appetizer, main, dessert
	SeatNumber   int             `json:"seat_number,omitempty" db:"seat_number"`
	Modifications string         `json:"modifications,omitempty" db:"modifications"`
	SpecialRequests string       `json:"special_requests,omitempty" db:"special_requests"`
	SentToKDS    bool            `json:"sent_to_kds" db:"sent_to_kds"`
	SentAt       *time.Time      `json:"sent_at,omitempty" db:"sent_at"`
	PreparedAt   *time.Time      `json:"prepared_at,omitempty" db:"prepared_at"`
	ServedAt     *time.Time      `json:"served_at,omitempty" db:"served_at"`
}

// CalculateTotal recalculates the total for this line item.
func (i *OrderItem) CalculateTotal() {
	i.TotalPrice = i.UnitPrice * float64(i.Quantity)
}

// Order represents a restaurant table order.
type Order struct {
	ID              string       `json:"id" db:"id"`
	TableID         *string      `json:"table_id,omitempty" db:"table_id"`
	TableNumber     string       `json:"table_number,omitempty" db:"table_number"`
	GuestCount      int          `json:"guest_count" db:"guest_count"`
	FolioID         string       `json:"folio_id,omitempty" db:"folio_id"`
	GuestName       string       `json:"guest_name,omitempty" db:"guest_name"`
	RoomNumber      string       `json:"room_number,omitempty" db:"room_number"`
	OrderType       OrderType    `json:"order_type" db:"order_type"`
	Status          OrderStatus  `json:"status" db:"status"`
	Items           []OrderItem  `json:"items" db:"-"`
	Subtotal        float64      `json:"subtotal" db:"subtotal"`
	Tax             float64      `json:"tax" db:"tax"`
	ServiceCharge   float64      `json:"service_charge" db:"service_charge"`
	Discount        float64      `json:"discount" db:"discount"`
	Total           float64      `json:"total" db:"total"`
	Currency        string       `json:"currency" db:"currency"`
	Tip             float64      `json:"tip,omitempty" db:"tip"`
	StaffID         string       `json:"staff_id" db:"staff_id"`
	StaffName       string       `json:"staff_name,omitempty" db:"staff_name"`
	Notes           string       `json:"notes,omitempty" db:"notes"`
	KDSStation      string       `json:"kds_station,omitempty" db:"kds_station"`
	PMSChargeID     string       `json:"pms_charge_id,omitempty" db:"pms_charge_id"`
	ChargeStatus    pms.ChargeStatus `json:"charge_status,omitempty" db:"charge_status"`
	PropertyID      string       `json:"property_id" db:"property_id"`
	OutletID        string       `json:"outlet_id" db:"outlet_id"`
	CreatedAt       time.Time    `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at" db:"updated_at"`
}

// CalculateTotals recalculates all monetary fields.
func (o *Order) CalculateTotals(taxRate float64) {
	o.Subtotal = 0
	for i := range o.Items {
		o.Items[i].CalculateTotal()
		o.Subtotal += o.Items[i].TotalPrice
	}
	o.Tax = o.Subtotal * taxRate
	o.Total = o.Subtotal + o.Tax - o.Discount + o.ServiceCharge + o.Tip
}

// KDSOrder represents an order as seen on the Kitchen Display System.
type KDSOrder struct {
	ID           string          `json:"id" db:"id"`
	OrderID      string          `json:"order_id" db:"order_id"`
	TableNumber  string          `json:"table_number,omitempty" db:"table_number"`
	GuestName    string          `json:"guest_name,omitempty" db:"guest_name"`
	Status       OrderItemStatus `json:"status" db:"status"`
	Items        []KDSItem       `json:"items" db:"-"`
	Station      string          `json:"station" db:"station"`       // e.g., "grill", "cold", "pastry"
	Priority     int             `json:"priority" db:"priority"`     // 0=normal, 1=high, 2=urgent
	ElapsedSeconds int           `json:"elapsed_seconds" db:"elapsed_seconds"`
	CreatedAt    time.Time       `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at" db:"updated_at"`
}

// KDSItem represents a single item on a KDS ticket.
type KDSItem struct {
	ID              string    `json:"id"`
	MenuItemName    string    `json:"menu_item_name"`
	Quantity        int       `json:"quantity"`
	Modifications   string    `json:"modifications,omitempty"`
	Course          string    `json:"course"`
	ElapsedSeconds  int       `json:"elapsed_seconds"`
	Status          OrderItemStatus `json:"status"`
}

// KDSElapsedColor returns a display color based on elapsed time.
type KDSElapsedColor string

const (
	KDSColorNormal  KDSElapsedColor = "#4CAF50" // Green - within SLA
	KDSColorWarning KDSElapsedColor = "#FF9800" // Orange - approaching SLA
	KDSColorOverdue KDSElapsedColor = "#F44336" // Red - exceeded SLA
	KDSColorCritical KDSElapsedColor = "#9C27B0" // Purple - critically overdue
)

// SplitType defines how a bill can be divided.
type SplitType string

const (
	SplitTypeEqual      SplitType = "EQUAL"
	SplitTypeByItem     SplitType = "BY_ITEM"
	SplitTypePercentage SplitType = "PERCENTAGE"
	SplitTypeBySeat     SplitType = "BY_SEAT"
)

// Split represents a portion of a split bill.
type Split struct {
	ID          string    `json:"id" db:"id"`
	OrderID     string    `json:"order_id" db:"order_id"`
	SplitNumber int       `json:"split_number" db:"split_number"`    // 1-based index
	SplitType   SplitType `json:"split_type" db:"split_type"`
	Label       string    `json:"label,omitempty" db:"label"`        // e.g., "Guest 1", "Table A"
	ItemIDs     []string  `json:"item_ids,omitempty" db:"item_ids"`  // For BY_ITEM splits
	Percentage  float64   `json:"percentage,omitempty" db:"percentage"` // For PERCENTAGE splits
	Subtotal    float64   `json:"subtotal" db:"subtotal"`
	Tax         float64   `json:"tax" db:"tax"`
	ServiceCharge float64 `json:"service_charge" db:"service_charge"`
	Total       float64   `json:"total" db:"total"`
	Currency    string    `json:"currency" db:"currency"`
	IsPaid      bool      `json:"is_paid" db:"is_paid"`
	PaidAt      *time.Time `json:"paid_at,omitempty" db:"paid_at"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
}

// QRCodeData holds the payload encoded in a table QR code.
type QRCodeData struct {
	TableID      string    `json:"table_id"`
	TableNumber  string    `json:"table_number"`
	PropertyID   string    `json:"property_id"`
	OutletID     string    `json:"outlet_id"`
	BaseURL      string    `json:"base_url"`
	SessionToken string    `json:"session_token,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// OrderFilter provides query parameters for listing orders.
type OrderFilter struct {
	Status     []OrderStatus `json:"status,omitempty"`
	TableID    string        `json:"table_id,omitempty"`
	OrderType  OrderType     `json:"order_type,omitempty"`
	StaffID    string        `json:"staff_id,omitempty"`
	FolioID    string        `json:"folio_id,omitempty"`
	From       *time.Time    `json:"from,omitempty"`
	To         *time.Time    `json:"to,omitempty"`
	Limit      int           `json:"limit,omitempty"`
	Offset     int           `json:"offset,omitempty"`
}
