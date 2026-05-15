package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// TransactionItem is a single line item within a transaction.
type TransactionItem struct {
	ent.Schema
}

// Mixin of the TransactionItem.
func (TransactionItem) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the TransactionItem.
func (TransactionItem) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("transaction_id").
			MaxLen(64).
			NotEmpty().
			Immutable().
			Comment("Parent transaction."),
		field.Int("line_number").
			Min(1).
			Comment("Line number within the transaction."),
		field.String("product_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Product reference (nil for ad-hoc items)."),
		field.String("product_name").
			MaxLen(255).
			NotEmpty().
			Comment("Snapshot of product name at time of sale."),
		field.String("product_sku").
			Optional().
			MaxLen(128).
			Nillable().
			Comment("Snapshot of product SKU."),
		field.String("product_barcode").
			Optional().
			MaxLen(128).
			Nillable().
			Comment("Snapshot of product barcode."),
		field.Float("quantity").
			Min(0).
			Default(1).
			Comment("Quantity sold."),
		field.String("unit_of_measure").
			MaxLen(32).
			Default("piece").
			Comment("Unit of measure."),
		field.Int64("unit_price_cents").
			Min(0).
			Comment("Price per unit in cents."),
		field.Int64("unit_cost_cents").
			Default(0).
			Comment("Cost per unit in cents."),
		field.Int64("discount_cents").
			Default(0).
			Comment("Line-level discount in cents."),
		field.Float("discount_percent").
			Default(0).
			Min(0).
			Max(100).
			Comment("Line-level discount percentage."),
		field.Int64("tax_cents").
			Default(0).
			Comment("Line-level tax in cents."),
		field.Float("tax_rate").
			Default(0).
			Comment("Tax rate applied (e.g., 0.20 for 20%)."),
		field.Int64("total_cents").
			Comment("Line total after tax and discount in cents."),
		field.Int64("total_cost_cents").
			Default(0).
			Comment("Line total cost in cents."),
		field.String("discount_reason").
			Optional().
			MaxLen(255).
			Nillable().
			Comment("Reason for discount."),
		field.String("note").
			Optional().
			MaxLen(500).
			Nillable().
			Comment("Staff note on the line item."),
		field.Bool("is_returned").
			Default(false).
			Comment("Whether this item was returned."),
		field.Float("returned_quantity").
			Default(0).
			Comment("Quantity returned."),
		field.Int64("refund_cents").
			Default(0).
			Comment("Amount refunded for this line in cents."),
		field.JSON("modifiers", []map[string]interface{}{}).
			Optional().
			Default([]map[string]interface{}{}).
			Comment("Modifiers/options applied (e.g., extra cheese)."),
		field.JSON("tax_breakdown", []map[string]interface{}{}).
			Optional().
			Default([]map[string]interface{}{}).
			Comment("Per-tax-rate breakdown."),
		field.JSON("metadata", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
	}
}

// Edges of the TransactionItem.
func (TransactionItem) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("transaction", Transaction.Type).
			Ref("items").
			Field("transaction_id").
			Unique().
			Required(),
		edge.From("product", Product.Type).
			Ref("transaction_items").
			Field("product_id").
			Unique(),
	}
}

// Indexes of the TransactionItem.
func (TransactionItem) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("transaction_id"),
		index.Fields("product_id"),
		index.Fields("is_returned"),
	}
}
