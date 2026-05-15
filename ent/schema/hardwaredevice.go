package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// HardwareDevice tracks connected POS hardware (printers, scanners,
// terminals, cash drawers, etc.).
type HardwareDevice struct {
	ent.Schema
}

// Mixin of the HardwareDevice.
func (HardwareDevice) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the HardwareDevice.
func (HardwareDevice) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("name").
			MaxLen(128).
			NotEmpty().
			Comment("Human-readable device name."),
		field.String("serial_number").
			Optional().
			MaxLen(128).
			Nillable().
			Comment("Device serial number."),
		field.String("model").
			Optional().
			MaxLen(128).
			Nillable().
			Comment("Device model name."),
		field.String("manufacturer").
			Optional().
			MaxLen(128).
			Nillable().
			Comment("Device manufacturer."),
		field.String("firmware_version").
			Optional().
			MaxLen(32).
			Nillable().
			Comment("Current firmware version."),
		field.String("driver_version").
			Optional().
			MaxLen(32).
			Nillable().
			Comment("Driver version."),
		field.Enum("device_type").
			Values("printer", "scanner", "scale", "terminal", "cash_drawer", "kds", "customer_display", "router").
			NotEmpty().
			Comment("Device category."),
		field.Enum("status").
			Values("online", "offline", "error", "maintenance", "unknown").
			Default("unknown").
			Comment("Current device status."),
		field.String("connection_type").
			MaxLen(16).
			Default("usb").
			Comment("Connection method: usb, ethernet, wifi, bluetooth, serial."),
		field.String("address").
			Optional().
			MaxLen(256).
			Nillable().
			Comment("Network address / port path."),
		field.String("mac_address").
			Optional().
			MaxLen(17).
			Nillable().
			Comment("MAC address."),
		field.Int("port").
			Optional().
			Nillable().
			Min(1).
			Max(65535).
			Comment("Network port."),
		field.String("location_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Physical location / register assignment."),
		field.Int("register_number").
			Default(1).
			Comment("Register number this device is assigned to."),
		field.Bool("is_primary").
			Default(false).
			Comment("Whether this is the primary device of its type."),
		field.Bool("auto_connect").
			Default(true).
			Comment("Whether to auto-connect on startup."),
		field.Int("paper_width_mm").
			Optional().
			Nillable().
			Comment("For printers: paper width in mm."),
		field.Int("characters_per_line").
			Optional().
			Nillable().
			Comment("For printers: characters per line."),
		field.JSON("capabilities", map[string]bool{}).
			Optional().
			Default(map[string]bool{}).
			Comment("Device capability flags."),
		field.JSON("settings", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Device-specific configuration."),
		field.Time("last_online_at").
			Optional().
			Nillable().
			Comment("Last time device was seen online."),
		field.Time("last_error_at").
			Optional().
			Nillable().
			Comment("Last error timestamp."),
		field.String("last_error_message").
			Optional().
			MaxLen(500).
			Nillable().
			Comment("Last error description."),
		field.Int("error_count").
			Default(0).
			Comment("Cumulative error count."),
		field.Int("print_count").
			Optional().
			Nillable().
			Comment("For printers: total print count."),
		field.Int("scan_count").
			Optional().
			Nillable().
			Comment("For scanners: total scan count."),
		field.Bool("is_synced").
			Default(true).
			Comment("Sync status."),
	}
}

// Indexes of the HardwareDevice.
func (HardwareDevice) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("device_type"),
		index.Fields("status"),
		index.Fields("serial_number").
			Unique(),
		index.Fields("mac_address").
			Unique(),
		index.Fields("location_id"),
		index.Fields("register_number"),
		index.Fields("tenant_id", "serial_number").
			Unique(),
	}
}
