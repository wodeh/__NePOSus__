package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// PMSGuest represents a hotel guest profile linked from an external PMS.
// It mirrors guest data from the PMS for local reference and POS posting.
type PMSGuest struct {
	ent.Schema
}

// Mixin of the PMSGuest.
func (PMSGuest) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the PMSGuest.
func (PMSGuest) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("pms_guest_id").
			MaxLen(64).
			NotEmpty().
			Comment("External PMS guest identifier."),
		field.String("folio_id").
			MaxLen(64).
			NotEmpty().
			Comment("Current active folio reference."),
		field.String("first_name").
			MaxLen(128).
			NotEmpty().
			Comment("Guest first name."),
		field.String("last_name").
			MaxLen(128).
			Optional().
			Nillable().
			Comment("Guest last name."),
		field.String("email").
			Optional().
			MaxLen(255).
			Nillable().
			Comment("Guest email."),
		field.String("phone").
			Optional().
			MaxLen(32).
			Nillable().
			Comment("Guest phone."),
		field.String("room_number").
			MaxLen(16).
			NotEmpty().
			Comment("Assigned room number."),
		field.String("room_type").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Room type / category."),
		field.String("reservation_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("PMS reservation reference."),
		field.String("vip_status").
			Optional().
			MaxLen(32).
			Nillable().
			Comment("VIP level."),
		field.Int("adult_count").
			Default(1).
			Min(1).
			Comment("Number of adults."),
		field.Int("child_count").
			Default(0).
			Min(0).
			Comment("Number of children."),
		field.Time("check_in_at").
			Optional().
			Nillable().
			Comment("Check-in timestamp."),
		field.Time("check_out_at").
			Optional().
			Nillable().
			Comment("Expected check-out timestamp."),
		field.Enum("status").
			Values("checked_in", "checked_out", "no_show", "reserved", "in_house").
			Default("checked_in").
			Comment("Guest stay status."),
		field.String("nationality").
			Optional().
			MaxLen(2).
			Nillable().
			Comment("ISO-3166 nationality code."),
		field.String("passport_number").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Passport number."),
		field.String("company_name").
			Optional().
			MaxLen(255).
			Nillable().
			Comment("Company / group name."),
		field.Text("special_requests").
			Optional().
			Nillable().
			Comment("Special requests / preferences."),
		field.Text("notes").
			Optional().
			Nillable().
			Comment("Staff notes."),
		field.Time("last_synced_at").
			Optional().
			Nillable().
			Comment("Last PMS sync timestamp."),
		field.String("sync_status").
			MaxLen(16).
			Default("pending").
			Comment("Sync status."),
		field.JSON("pms_raw_data", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Raw PMS guest data."),
		field.Bool("allow_post_to_room").
			Default(true).
			Comment("Whether POS charges can be posted to room."),
		field.Int64("posted_total_cents").
			Default(0).
			Comment("Total POS charges posted in cents."),
		field.String("customer_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Linked local customer record."),
	}
}

// Indexes of the PMSGuest.
func (PMSGuest) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("pms_guest_id").
			Unique(),
		index.Fields("folio_id"),
		index.Fields("room_number"),
		index.Fields("reservation_id"),
		index.Fields("status"),
		index.Fields("sync_status"),
		index.Fields("tenant_id", "pms_guest_id").
			Unique(),
	}
}
