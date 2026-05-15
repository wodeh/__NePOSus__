package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Shift tracks a single employee's working session at a register.
type Shift struct {
	ent.Schema
}

// Mixin of the Shift.
func (Shift) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the Shift.
func (Shift) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("employee_id").
			MaxLen(64).
			NotEmpty().
			Comment("Employee who opened the shift."),
		field.Int("register_number").
			Default(1).
			Comment("POS register number."),
		field.String("location_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Store location."),
		field.Enum("status").
			Values("open", "closed", "paused", "reconciled").
			Default("open").
			Comment("Shift state."),
		field.Time("opened_at").
			Default(time.Now).
			Immutable().
			Comment("Shift open timestamp."),
		field.Time("closed_at").
			Optional().
			Nillable().
			Comment("Shift close timestamp."),
		field.Time("paused_at").
			Optional().
			Nillable().
			Comment("Last pause timestamp."),
		field.Time("resumed_at").
			Optional().
			Nillable().
			Comment("Last resume timestamp."),
		field.Int64("opening_float_cents").
			Default(0).
			Comment("Cash float at shift start in cents."),
		field.Int64("expected_float_cents").
			Default(0).
			Comment("Expected cash on hand in cents."),
		field.Int64("actual_float_cents").
			Default(0).
			Comment("Counted cash at shift close in cents."),
		field.Int64("discrepancy_cents").
			Default(0).
			Comment("Difference between expected and actual."),
		field.Int64("total_sales_cents").
			Default(0).
			Comment("Total sales during shift in cents."),
		field.Int64("total_refunds_cents").
			Default(0).
			Comment("Total refunds during shift in cents."),
		field.Int64("total_payouts_cents").
			Default(0).
			Comment("Total payouts during shift in cents."),
		field.Int("total_transactions").
			Default(0).
			Comment("Number of transactions."),
		field.Int64("cash_sales_cents").
			Default(0).
			Comment("Cash sales total in cents."),
		field.Int64("card_sales_cents").
			Default(0).
			Comment("Card sales total in cents."),
		field.Int64("other_sales_cents").
			Default(0).
			Comment("Other payment method sales in cents."),
		field.Int64("total_tips_cents").
			Default(0).
			Comment("Total tips collected in cents."),
		field.Text("notes").
			Optional().
			Nillable().
			Comment("Shift notes."),
		field.Text("discrepancy_reason").
			Optional().
			Nillable().
			Comment("Explanation for any discrepancy."),
		field.String("closed_by").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Employee who closed the shift (if different)."),
		field.Bool("is_synced").
			Default(true).
			Comment("Sync status."),
		field.JSON("metadata", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
	}
}

// Edges of the Shift.
func (Shift) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("employee", Employee.Type).
			Ref("shifts").
			Field("employee_id").
			Unique().
			Required(),
		edge.To("transactions", Transaction.Type).
			Comment("Transactions during this shift."),
		edge.To("cash_movements", CashMovement.Type).
			Comment("Cash movements during this shift."),
	}
}

// Indexes of the Shift.
func (Shift) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("employee_id"),
		index.Fields("status"),
		index.Fields("opened_at"),
		index.Fields("register_number"),
		index.Fields("tenant_id", "employee_id", "status"),
	}
}
