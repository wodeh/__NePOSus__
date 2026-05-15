package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// PMSFolio represents a hotel guest folio for PMS integration.
// Charges can be posted from the POS to the guest's room folio.
type PMSFolio struct {
	ent.Schema
}

// Mixin of the PMSFolio.
func (PMSFolio) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the PMSFolio.
func (PMSFolio) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("pms_reference").
			MaxLen(64).
			NotEmpty().
			Comment("PMS system folio reference number."),
		field.String("guest_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Linked guest/customer."),
		field.String("room_number").
			MaxLen(16).
			NotEmpty().
			Comment("Room number."),
		field.String("room_type").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Room type."),
		field.String("reservation_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("PMS reservation reference."),
		field.Enum("status").
			Values("active", "checked_out", "closed", "no_show").
			Default("active").
			Comment("Folio status."),
		field.Time("check_in_at").
			Optional().
			Nillable().
			Comment("Check-in timestamp."),
		field.Time("check_out_at").
			Optional().
			Nillable().
			Comment("Expected/actual check-out timestamp."),
		field.Int64("balance_cents").
			Default(0).
			Comment("Current folio balance in cents."),
		field.Int64("total_charges_cents").
			Default(0).
			Comment("Total charges posted in cents."),
		field.Int64("total_payments_cents").
			Default(0).
			Comment("Total payments applied in cents."),
		field.Int64("credit_limit_cents").
			Optional().
			Nillable().
			Comment("Credit limit in cents."),
		field.String("currency").
			MaxLen(3).
			Default("USD").
			Comment("Folio currency."),
		field.String("company_name").
			Optional().
			MaxLen(255).
			Nillable().
			Comment("Company/group name."),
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
			Comment("Sync status with PMS."),
		field.JSON("pms_raw_data", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Raw PMS data for debugging."),
		field.Bool("is_synced").
			Default(true).
			Comment("Whether the folio data is synced."),
	}
}

// Edges of the PMSFolio.
func (PMSFolio) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("guest", Customer.Type).
			Ref("pms_folios").
			Field("guest_id").
			Unique(),
		edge.To("charges", PMSGuestCharge.Type).
			Comment("Charges posted to this folio."),
	}
}

// Indexes of the PMSFolio.
func (PMSFolio) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("pms_reference").
			Unique(),
		index.Fields("guest_id"),
		index.Fields("room_number"),
		index.Fields("status"),
		index.Fields("is_synced"),
	}
}

// PMSGuestCharge represents a single charge posted from POS to a folio.
type PMSGuestCharge struct {
	ent.Schema
}

// Mixin of PMSGuestCharge.
func (PMSGuestCharge) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of PMSGuestCharge.
func (PMSGuestCharge) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("folio_id").
			MaxLen(64).
			NotEmpty().
			Comment("Parent folio."),
		field.String("transaction_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Linked POS transaction."),
		field.Int64("amount_cents").
			Comment("Charge amount in cents."),
		field.String("description").
			MaxLen(255).
			NotEmpty().
			Comment("Charge description."),
		field.String("charge_code").
			Optional().
			MaxLen(32).
			Nillable().
			Comment("PMS charge code."),
		field.Time("posted_at").
			Default(time.Now).
			Comment("Timestamp of charge posting."),
		field.Bool("is_reversed").
			Default(false).
			Comment("Whether the charge was reversed."),
		field.Time("reversed_at").
			Optional().
			Nillable().
			Comment("Reversal timestamp."),
		field.String("reversal_reason").
			Optional().
			MaxLen(255).
			Nillable().
			Comment("Reason for reversal."),
		field.String("pms_charge_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("PMS-assigned charge ID."),
		field.String("sync_status").
			MaxLen(16).
			Default("pending").
			Comment("Sync status with PMS."),
	}
}

// Edges of PMSGuestCharge.
func (PMSGuestCharge) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("folio", PMSFolio.Type).
			Ref("charges").
			Field("folio_id").
			Unique().
			Required(),
	}
}

// Indexes of PMSGuestCharge.
func (PMSGuestCharge) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("folio_id"),
		index.Fields("transaction_id"),
		index.Fields("sync_status"),
	}
}
