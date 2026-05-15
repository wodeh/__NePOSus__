package shared

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// ---------------------------------------------------------------------------
// Identity types
// ---------------------------------------------------------------------------

// ID is the primary identifier type used across all domain entities.
// It is stored as a string (UUID v7) in the database.
type ID string

// String returns the string representation of the ID.
func (id ID) String() string {
	return string(id)
}

// IsEmpty returns true if the ID has not been set.
func (id ID) IsEmpty() bool {
	return id == ""
}

// TenantID is a type alias for tenant identifiers.
type TenantID string

// String returns the string representation of the TenantID.
func (t TenantID) String() string {
	return string(t)
}

// ---------------------------------------------------------------------------
// Money — amount stored as the smallest currency unit (e.g., cents).
// ---------------------------------------------------------------------------

// Money represents a monetary amount in the smallest currency unit
// (cents for USD, yen for JPY, etc.).  This avoids floating-point
// rounding issues.
type Money int64

// Cents returns the amount as a cent integer.
func (m Money) Cents() int64 {
	return int64(m)
}

// Float64 returns the amount as a decimal value (e.g., 1000 cents
// becomes 10.00).
func (m Money) Float64() float64 {
	return float64(m) / 100.0
}

// String returns the amount formatted as a decimal string.
func (m Money) String() string {
	dollars := m / 100
	cents := m % 100
	if cents < 0 {
		cents = -cents
	}
	return fmt.Sprintf("%d.%02d", dollars, cents)
}

// Add returns the sum of two Money values.
func (m Money) Add(other Money) Money {
	return m + other
}

// Sub returns the difference of two Money values.
func (m Money) Sub(other Money) Money {
	return m - other
}

// Mul returns the product of Money and a scalar.
func (m Money) Mul(factor int64) Money {
	return m * Money(factor)
}

// IsZero returns true if the amount is zero.
func (m Money) IsZero() bool {
	return m == 0
}

// IsNegative returns true if the amount is negative.
func (m Money) IsNegative() bool {
	return m < 0
}

// IsPositive returns true if the amount is positive.
func (m Money) IsPositive() bool {
	return m > 0
}

// Absolute returns the absolute value of the money amount.
func (m Money) Absolute() Money {
	if m < 0 {
		return -m
	}
	return m
}

// FromCents creates a Money value from a cent amount.
func FromCents(cents int64) Money {
	return Money(cents)
}

// FromFloat64 creates a Money value from a float64 amount.
// Use with caution — prefer cent-based constructors.
func FromFloat64(amount float64) Money {
	return Money(int64(amount * 100))
}

// ---------------------------------------------------------------------------
// JSONMap — generic JSON column type
// ---------------------------------------------------------------------------

// JSONMap is a map that can be stored as JSON in PostgreSQL.
type JSONMap map[string]interface{}

// Value implements the driver.Valuer interface.
func (j JSONMap) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

// Scan implements the sql.Scanner interface.
func (j *JSONMap) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}
	switch v := value.(type) {
	case []byte:
		return json.Unmarshal(v, j)
	case string:
		return json.Unmarshal([]byte(v), j)
	default:
		return fmt.Errorf("cannot scan type %T into JSONMap", value)
	}
}

// MarshalJSON implements json.Marshaler.
func (j JSONMap) MarshalJSON() ([]byte, error) {
	return json.Marshal((map[string]interface{})(j))
}

// UnmarshalJSON implements json.Unmarshaler.
func (j *JSONMap) UnmarshalJSON(data []byte) error {
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*j = m
	return nil
}

// ---------------------------------------------------------------------------
// Timestamps — convenience wrapper for created_at / updated_at.
// ---------------------------------------------------------------------------

// Timestamps holds the standard audit timestamps for an entity.
type Timestamps struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SoftDeleteTimestamps extends Timestamps with soft-delete support.
type SoftDeleteTimestamps struct {
	Timestamps
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

// ---------------------------------------------------------------------------
// Transaction enums
// ---------------------------------------------------------------------------

// TransactionType represents the kind of transaction.
type TransactionType string

const (
	TransactionTypeSale       TransactionType = "sale"
	TransactionTypeRefund     TransactionType = "refund"
	TransactionTypeExchange   TransactionType = "exchange"
	TransactionTypeVoid       TransactionType = "void"
	TransactionTypeDeposit    TransactionType = "deposit"
	TransactionTypeWithdrawal TransactionType = "withdrawal"
	TransactionTypePayout     TransactionType = "payout"
	TransactionTypeAdjustment TransactionType = "adjustment"
)

// Valid returns true if the transaction type is a known value.
func (t TransactionType) Valid() bool {
	switch t {
	case TransactionTypeSale, TransactionTypeRefund, TransactionTypeExchange,
		TransactionTypeVoid, TransactionTypeDeposit, TransactionTypeWithdrawal,
		TransactionTypePayout, TransactionTypeAdjustment:
		return true
	}
	return false
}

// String returns the string representation.
func (t TransactionType) String() string {
	return string(t)
}

// TransactionStatus represents the lifecycle state of a transaction.
type TransactionStatus string

const (
	TransactionStatusPending   TransactionStatus = "pending"
	TransactionStatusCompleted TransactionStatus = "completed"
	TransactionStatusFailed    TransactionStatus = "failed"
	TransactionStatusVoided    TransactionStatus = "voided"
	TransactionStatusRefunded  TransactionStatus = "refunded"
	TransactionStatusPartiallyRefunded TransactionStatus = "partially_refunded"
	TransactionStatusCancelled TransactionStatus = "cancelled"
)

// Valid returns true if the transaction status is a known value.
func (s TransactionStatus) Valid() bool {
	switch s {
	case TransactionStatusPending, TransactionStatusCompleted,
		TransactionStatusFailed, TransactionStatusVoided,
		TransactionStatusRefunded, TransactionStatusPartiallyRefunded,
		TransactionStatusCancelled:
		return true
	}
	return false
}

// String returns the string representation.
func (s TransactionStatus) String() string {
	return string(s)
}

// ---------------------------------------------------------------------------
// Payment enums
// ---------------------------------------------------------------------------

// PaymentMethod represents the payment instrument used.
type PaymentMethod string

const (
	PaymentMethodCash        PaymentMethod = "cash"
	PaymentMethodCard        PaymentMethod = "card"
	PaymentMethodCardChip    PaymentMethod = "card_chip"
	PaymentMethodCardSwipe   PaymentMethod = "card_swipe"
	PaymentMethodCardContactless PaymentMethod = "card_contactless"
	PaymentMethodCardManual  PaymentMethod = "card_manual"
	PaymentMethodMobile      PaymentMethod = "mobile"
	PaymentMethodQRCode      PaymentMethod = "qr_code"
	PaymentMethodBankTransfer PaymentMethod = "bank_transfer"
	PaymentMethodCheck       PaymentMethod = "check"
	PaymentMethodGiftCard    PaymentMethod = "gift_card"
	PaymentMethodStoreCredit PaymentMethod = "store_credit"
	PaymentMethodLoyalty     PaymentMethod = "loyalty"
	PaymentMethodSplit       PaymentMethod = "split"
	PaymentMethodOther       PaymentMethod = "other"
)

// Valid returns true if the payment method is known.
func (p PaymentMethod) Valid() bool {
	switch p {
	case PaymentMethodCash, PaymentMethodCard, PaymentMethodCardChip,
		PaymentMethodCardSwipe, PaymentMethodCardContactless, PaymentMethodCardManual,
		PaymentMethodMobile, PaymentMethodQRCode, PaymentMethodBankTransfer,
		PaymentMethodCheck, PaymentMethodGiftCard, PaymentMethodStoreCredit,
		PaymentMethodLoyalty, PaymentMethodSplit, PaymentMethodOther:
		return true
	}
	return false
}

// String returns the string representation.
func (p PaymentMethod) String() string {
	return string(p)
}

// CardBrand represents the card network brand.
type CardBrand string

const (
	CardBrandVisa       CardBrand = "visa"
	CardBrandMastercard CardBrand = "mastercard"
	CardBrandAmex       CardBrand = "amex"
	CardBrandDiscover   CardBrand = "discover"
	CardBrandJCB        CardBrand = "jcb"
	CardBrandDiners     CardBrand = "diners"
	CardBrandUnionPay   CardBrand = "unionpay"
	CardBrandUnknown    CardBrand = "unknown"
)

// ---------------------------------------------------------------------------
// Synchronization enums
// ---------------------------------------------------------------------------

// SyncStatus represents the state of a sync queue item.
type SyncStatus string

const (
	SyncStatusPending    SyncStatus = "pending"
	SyncStatusProcessing SyncStatus = "processing"
	SyncStatusCompleted  SyncStatus = "completed"
	SyncStatusFailed     SyncStatus = "failed"
	SyncStatusRetrying   SyncStatus = "retrying"
	SyncStatusConflict   SyncStatus = "conflict"
)

// Valid returns true if the sync status is known.
func (s SyncStatus) Valid() bool {
	switch s {
	case SyncStatusPending, SyncStatusProcessing, SyncStatusCompleted,
		SyncStatusFailed, SyncStatusRetrying, SyncStatusConflict:
		return true
	}
	return false
}

// String returns the string representation.
func (s SyncStatus) String() string {
	return string(s)
}

// SyncConflictMode determines how sync conflicts are resolved.
type SyncConflictMode string

const (
	SyncConflictModeServerWins SyncConflictMode = "server_wins"
	SyncConflictModeClientWins SyncConflictMode = "client_wins"
	SyncConflictModeLastWrite  SyncConflictMode = "last_write"
	SyncConflictModeManual     SyncConflictMode = "manual"
)

// ---------------------------------------------------------------------------
// Shift enums
// ---------------------------------------------------------------------------

// ShiftStatus represents the state of an employee shift.
type ShiftStatus string

const (
	ShiftStatusOpen     ShiftStatus = "open"
	ShiftStatusClosed   ShiftStatus = "closed"
	ShiftStatusPaused   ShiftStatus = "paused"
	ShiftStatusReconciled ShiftStatus = "reconciled"
)

// CashMovementType represents the direction of a cash movement.
type CashMovementType string

const (
	CashMovementTypeIn    CashMovementType = "cash_in"
	CashMovementTypeOut   CashMovementType = "cash_out"
	CashMovementTypeFloat CashMovementType = "float"
	CashMovementTypeDrop  CashMovementType = "safe_drop"
)

// ---------------------------------------------------------------------------
// Inventory enums
// ---------------------------------------------------------------------------

// InventoryAdjustmentReason describes why inventory was adjusted.
type InventoryAdjustmentReason string

const (
	AdjustmentReasonSale       InventoryAdjustmentReason = "sale"
	AdjustmentReasonRefund     InventoryAdjustmentReason = "refund"
	AdjustmentReasonReceived   InventoryAdjustmentReason = "received"
	AdjustmentReasonDamaged    InventoryAdjustmentReason = "damaged"
	AdjustmentReasonExpired    InventoryAdjustmentReason = "expired"
	AdjustmentReasonLost       InventoryAdjustmentReason = "lost"
	AdjustmentReasonFound      InventoryAdjustmentReason = "found"
	AdjustmentReasonTransferIn InventoryAdjustmentReason = "transfer_in"
	AdjustmentReasonTransferOut InventoryAdjustmentReason = "transfer_out"
	AdjustmentReasonCount      InventoryAdjustmentReason = "count"
	AdjustmentReasonManual     InventoryAdjustmentReason = "manual"
)

// ---------------------------------------------------------------------------
// Role / Permission enums
// ---------------------------------------------------------------------------

// Role represents a user role in the system.
type Role string

const (
	RoleSuperAdmin Role = "super_admin"
	RoleAdmin      Role = "admin"
	RoleManager    Role = "manager"
	RoleCashier    Role = "cashier"
	RoleWaiter     Role = "waiter"
	RoleKitchen    Role = "kitchen"
	RoleInventory  Role = "inventory"
	RoleReadOnly   Role = "readonly"
)

// Valid returns true if the role is known.
func (r Role) Valid() bool {
	switch r {
	case RoleSuperAdmin, RoleAdmin, RoleManager, RoleCashier,
		RoleWaiter, RoleKitchen, RoleInventory, RoleReadOnly:
		return true
	}
	return false
}

// String returns the string representation.
func (r Role) String() string {
	return string(r)
}

// Permission represents a granular permission in the RBAC system.
type Permission string

const (
	// Transaction permissions
	PermTransactionCreate Permission = "transaction:create"
	PermTransactionRead   Permission = "transaction:read"
	PermTransactionVoid   Permission = "transaction:void"
	PermTransactionRefund Permission = "transaction:refund"

	// Product permissions
	PermProductCreate Permission = "product:create"
	PermProductRead   Permission = "product:read"
	PermProductUpdate Permission = "product:update"
	PermProductDelete Permission = "product:delete"

	// Inventory permissions
	PermInventoryRead       Permission = "inventory:read"
	PermInventoryAdjust     Permission = "inventory:adjust"
	PermInventoryTransfer   Permission = "inventory:transfer"

	// Customer permissions
	PermCustomerCreate Permission = "customer:create"
	PermCustomerRead   Permission = "customer:read"
	PermCustomerUpdate Permission = "customer:update"

	// Employee permissions
	PermEmployeeCreate Permission = "employee:create"
	PermEmployeeRead   Permission = "employee:read"
	PermEmployeeUpdate Permission = "employee:update"
	PermEmployeeDelete Permission = "employee:delete"

	// Shift permissions
	PermShiftOpen   Permission = "shift:open"
	PermShiftClose  Permission = "shift:close"
	PermShiftManage Permission = "shift:manage"

	// Report permissions
	PermReportRead     Permission = "report:read"
	PermReportExport   Permission = "report:export"

	// Admin permissions
	PermAdminSettings  Permission = "admin:settings"
	PermAdminBilling   Permission = "admin:billing"
	PermAdminTenants   Permission = "admin:tenants"
	PermAdminUsers     Permission = "admin:users"

	// PMS permissions
	PermPMSRead    Permission = "pms:read"
	PermPMSWrite   Permission = "pms:write"
	PermPMSPost    Permission = "pms:post"
)

// RolePermissions maps each role to its granted permissions.
var RolePermissions = map[Role][]Permission{
	RoleSuperAdmin: {
		PermTransactionCreate, PermTransactionRead, PermTransactionVoid, PermTransactionRefund,
		PermProductCreate, PermProductRead, PermProductUpdate, PermProductDelete,
		PermInventoryRead, PermInventoryAdjust, PermInventoryTransfer,
		PermCustomerCreate, PermCustomerRead, PermCustomerUpdate,
		PermEmployeeCreate, PermEmployeeRead, PermEmployeeUpdate, PermEmployeeDelete,
		PermShiftOpen, PermShiftClose, PermShiftManage,
		PermReportRead, PermReportExport,
		PermAdminSettings, PermAdminBilling, PermAdminTenants, PermAdminUsers,
		PermPMSRead, PermPMSWrite, PermPMSPost,
	},
	RoleAdmin: {
		PermTransactionCreate, PermTransactionRead, PermTransactionVoid, PermTransactionRefund,
		PermProductCreate, PermProductRead, PermProductUpdate, PermProductDelete,
		PermInventoryRead, PermInventoryAdjust, PermInventoryTransfer,
		PermCustomerCreate, PermCustomerRead, PermCustomerUpdate,
		PermEmployeeCreate, PermEmployeeRead, PermEmployeeUpdate,
		PermShiftOpen, PermShiftClose, PermShiftManage,
		PermReportRead, PermReportExport,
		PermAdminSettings, PermAdminBilling, PermAdminUsers,
		PermPMSRead, PermPMSWrite, PermPMSPost,
	},
	RoleManager: {
		PermTransactionCreate, PermTransactionRead, PermTransactionVoid, PermTransactionRefund,
		PermProductRead, PermProductUpdate,
		PermInventoryRead, PermInventoryAdjust,
		PermCustomerCreate, PermCustomerRead, PermCustomerUpdate,
		PermEmployeeRead,
		PermShiftOpen, PermShiftClose, PermShiftManage,
		PermReportRead, PermReportExport,
		PermPMSRead, PermPMSWrite,
	},
	RoleCashier: {
		PermTransactionCreate, PermTransactionRead,
		PermProductRead,
		PermCustomerCreate, PermCustomerRead,
		PermShiftOpen, PermShiftClose,
	},
	RoleWaiter: {
		PermTransactionCreate, PermTransactionRead,
		PermProductRead,
		PermCustomerCreate, PermCustomerRead,
	},
	RoleKitchen: {
		PermProductRead,
		PermInventoryRead,
	},
	RoleInventory: {
		PermProductRead, PermProductUpdate,
		PermInventoryRead, PermInventoryAdjust, PermInventoryTransfer,
	},
	RoleReadOnly: {
		PermTransactionRead,
		PermProductRead,
		PermInventoryRead,
		PermCustomerRead,
		PermReportRead,
	},
}

// HasPermission checks if a role has a specific permission.
func HasPermission(role Role, perm Permission) bool {
	perms, ok := RolePermissions[role]
	if !ok {
		return false
	}
	for _, p := range perms {
		if p == perm {
			return true
		}
	}
	return false
}

// RoleHierarchy defines which roles can manage which other roles.
// A role can assign roles at its level or below.
var RoleHierarchy = map[Role]int{
	RoleSuperAdmin: 100,
	RoleAdmin:      80,
	RoleManager:    60,
	RoleCashier:    40,
	RoleWaiter:     40,
	RoleKitchen:    40,
	RoleInventory:  40,
	RoleReadOnly:   20,
}

// CanManageRole returns true if managerRole can assign/modify targetRole.
func CanManageRole(managerRole, targetRole Role) bool {
	managerLevel, ok1 := RoleHierarchy[managerRole]
	targetLevel, ok2 := RoleHierarchy[targetRole]
	if !ok1 || !ok2 {
		return false
	}
	return managerLevel > targetLevel
}

// ---------------------------------------------------------------------------
// Webhook enums
// ---------------------------------------------------------------------------

// WebhookStatus represents the delivery status of a webhook.
type WebhookStatus string

const (
	WebhookStatusPending    WebhookStatus = "pending"
	WebhookStatusDelivered  WebhookStatus = "delivered"
	WebhookStatusFailed     WebhookStatus = "failed"
	WebhookStatusRetrying   WebhookStatus = "retrying"
)

// ---------------------------------------------------------------------------
// Device / Hardware enums
// ---------------------------------------------------------------------------

// DeviceType represents the type of hardware device.
type DeviceType string

const (
	DeviceTypePrinter    DeviceType = "printer"
	DeviceTypeScanner    DeviceType = "scanner"
	DeviceTypeScale      DeviceType = "scale"
	DeviceTypeTerminal   DeviceType = "terminal"
	DeviceTypeCashDrawer DeviceType = "cash_drawer"
	DeviceTypeKDS        DeviceType = "kds"
	DeviceTypeDisplay    DeviceType = "customer_display"
	DeviceTypeRouter     DeviceType = "router"
)

// DeviceStatus represents the current state of a hardware device.
type DeviceStatus string

const (
	DeviceStatusOnline     DeviceStatus = "online"
	DeviceStatusOffline    DeviceStatus = "offline"
	DeviceStatusError      DeviceStatus = "error"
	DeviceStatusMaintenance DeviceStatus = "maintenance"
	DeviceStatusUnknown    DeviceStatus = "unknown"
)

// ---------------------------------------------------------------------------
// PMS enums
// ---------------------------------------------------------------------------

// FolioStatus represents the state of a guest folio.
type FolioStatus string

const (
	FolioStatusActive    FolioStatus = "active"
	FolioStatusCheckedOut FolioStatus = "checked_out"
	FolioStatusClosed    FolioStatus = "closed"
	FolioStatusNoShow    FolioStatus = "no_show"
)
