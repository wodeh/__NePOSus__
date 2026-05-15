package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// CashMovement records cash entering or leaving the register outside
// of normal transactions (float, safe drop, payout).
type CashMovement struct {
	ent.Schema
}

// Mixin of the CashMovement.
func (CashMovement) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the CashMovement.
func (CashMovement) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("shift_id").
			MaxLen(64).
			NotEmpty().
			Comment("Shift during which the movement occurred."),
		field.String("employee_id").
			MaxLen(64).
			NotEmpty().
			Comment("Employee who performed the movement."),
		field.Enum("movement_type").
			Values("cash_in", "cash_out", "float", "safe_drop").
			NotEmpty().
			Comment("Type of cash movement."),
		field.Int64("amount_cents").
			Comment("Movement amount in cents (positive for in, negative for out)."),
		field.String("currency").
			MaxLen(3).
			Default("USD").
			Comment("ISO-4217 currency code."),
		field.String("reason").
			MaxLen(255).
			NotEmpty().
			Comment("Reason for the movement."),
		field.Text("notes").
			Optional().
			Nillable().
			Comment("Additional notes."),
		field.String("reference_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("External reference."),
		field.Time("movement_time").
			Default(time.Now).
			Immutable().
			Comment("Timestamp of the movement."),
		field.Int64("running_balance_cents").
			Default(0).
			Comment("Running cash balance after this movement in cents."),
		field.Bool("requires_manager_approval").
			Default(false).
			Comment("Whether manager sign-off is required."),
		field.String("approved_by").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Manager who approved the movement."),
		field.Time("approved_at").
			Optional().
			Nillable().
			Comment("Approval timestamp."),
		field.Bool("is_synced").
			Default(true).
			Comment("Sync status."),
		field.JSON("denominations", map[string]int{}).
			Optional().
			Default(map[string]int{}).
			Comment("Cash denomination breakdown."),
	}
}

// Edges of the CashMovement.
func (CashMovement) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("shift", Shift.Type).
			Ref("cash_movements").
			Field("shift_id").
			Unique().
			Required(),
		edge.From("employee", Employee.Type).
			Ref("cash_movements").
			Field("employee_id").
			Unique().
			Required(),
	}
}

// Indexes of the CashMovement.
func (CashMovement) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("shift_id"),
		index.Fields("employee_id"),
		index.Fields("movement_type"),
		index.Fields("movement_time"),
		index.Fields("is_synced"),
	}
}
