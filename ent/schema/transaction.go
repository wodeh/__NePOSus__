package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Transaction represents a point-of-sale transaction (sale, refund,
// exchange, etc.).  It is the central entity in the POS system.
type Transaction struct {
	ent.Schema
}

// Mixin of the Transaction.
func (Transaction) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the Transaction.
func (Transaction) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable().
			Comment("Unique transaction identifier."),
		field.Enum("type").
			Values("sale", "refund", "exchange", "void", "deposit", "withdrawal", "payout", "adjustment").
			Default("sale").
			Comment("Transaction classification."),
		field.Enum("status").
			Values("pending", "completed", "failed", "voided", "refunded", "partially_refunded", "cancelled").
			Default("pending").
			Comment("Transaction lifecycle state."),
		field.Int64("subtotal_cents").
			Default(0).
			Comment("Sum of line items before tax/discounts."),
		field.Int64("tax_total_cents").
			Default(0).
			Comment("Total tax amount in cents."),
		field.Int64("discount_total_cents").
			Default(0).
			Comment("Total discount amount in cents."),
		field.Int64("tip_total_cents").
			Default(0).
			Comment("Total tip/gratuity in cents."),
		field.Int64("total_cents").
			Default(0).
			Comment("Final transaction total in cents."),
		field.Int64("amount_paid_cents").
			Default(0).
			Comment("Amount actually paid in cents."),
		field.Int64("change_due_cents").
			Default(0).
			Comment("Change due to customer in cents."),
		field.Int64("rounding_cents").
			Default(0).
			Comment("Rounding adjustment in cents."),
		field.String("currency").
			MaxLen(3).
			Default("USD").
			Comment("ISO-4217 currency code."),
		field.Float("exchange_rate").
			Default(1.0).
			Comment("Exchange rate if multi-currency."),
		field.Int("item_count").
			Default(0).
			Comment("Number of line items."),
		field.String("customer_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Linked customer identifier."),
		field.String("employee_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Employee who processed the transaction."),
		field.String("shift_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Shift during which the transaction occurred."),
		field.String("device_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Terminal/device identifier."),
		field.String("location_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Store/location identifier."),
		field.Int("register_number").
			Default(1).
			Comment("POS register number."),
		field.String("receipt_number").
			MaxLen(64).
			Optional().
			Nillable().
			Comment("Human-readable receipt number."),
		field.String("fiscal_number").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Government fiscal receipt number."),
		field.String("note").
			Optional().
			MaxLen(1000).
			Nillable().
			Comment("Staff note attached to transaction."),
		field.Time("voided_at").
			Optional().
			Nillable().
			Comment("Timestamp when the transaction was voided."),
		field.String("void_reason").
			Optional().
			MaxLen(500).
			Nillable().
			Comment("Reason for void."),
		field.String("voided_by").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Employee who voided the transaction."),
		field.Time("refunded_at").
			Optional().
			Nillable().
			Comment("Timestamp when the transaction was refunded."),
		field.String("refund_reason").
			Optional().
			MaxLen(500).
			Nillable().
			Comment("Reason for refund."),
		field.Int64("refund_total_cents").
			Default(0).
			Comment("Total amount refunded in cents."),
		field.Time("completed_at").
			Optional().
			Nillable().
			Comment("Timestamp when the transaction was completed."),
		field.Bool("is_synced").
			Default(true).
			Comment("Whether the transaction has been synced."),
		field.String("sync_batch_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Batch identifier for offline sync."),
		field.JSON("metadata", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Flexible transaction metadata."),
		field.JSON("tags", []string{}).
			Optional().
			Default([]string{}).
			Comment("Transaction tags."),
		field.String("source").
			MaxLen(16).
			Default("pos").
			Comment("Origin channel: pos, web, mobile, api."),
		field.Time("transaction_date").
			Default(time.Now).
			Immutable().
			Comment("Business date of the transaction."),
	}
}

// Edges of the Transaction.
func (Transaction) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("items", TransactionItem.Type).
			Comment("Line items in this transaction."),
		edge.To("payments", Payment.Type).
			Comment("Payments applied to this transaction."),
		edge.From("customer", Customer.Type).
			Ref("transactions").
			Field("customer_id").
			Unique(),
		edge.From("employee", Employee.Type).
			Ref("transactions").
			Field("employee_id").
			Unique(),
		edge.From("shift", Shift.Type).
			Ref("transactions").
			Field("shift_id").
			Unique(),
	}
}

// Indexes of the Transaction.
func (Transaction) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("type"),
		index.Fields("status"),
		index.Fields("customer_id"),
		index.Fields("employee_id"),
		index.Fields("shift_id"),
		index.Fields("device_id"),
		index.Fields("receipt_number").
			Unique(),
		index.Fields("is_synced"),
		index.Fields("transaction_date"),
		index.Fields("created_at"),
		index.Fields("tenant_id", "receipt_number").
			Unique(),
	}
}
