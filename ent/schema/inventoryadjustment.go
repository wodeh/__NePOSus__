package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// InventoryAdjustment records every change to inventory levels,
// providing a full audit trail of stock movements.
type InventoryAdjustment struct {
	ent.Schema
}

// Mixin of the InventoryAdjustment.
func (InventoryAdjustment) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the InventoryAdjustment.
func (InventoryAdjustment) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("product_id").
			MaxLen(64).
			NotEmpty().
			Comment("Product whose inventory was adjusted."),
		field.String("inventory_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Reference to the inventory snapshot."),
		field.Int("previous_quantity").
			Comment("Stock quantity before adjustment."),
		field.Int("new_quantity").
			Comment("Stock quantity after adjustment."),
		field.Int("delta").
			Comment("Net change (new - previous)."),
		field.String("reason").
			MaxLen(32).
			NotEmpty().
			Comment("Adjustment reason code."),
		field.Text("notes").
			Optional().
			Nillable().
			Comment("Free-text explanation of the adjustment."),
		field.String("reference_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("External reference (transaction ID, PO number, etc.)."),
		field.String("reference_type").
			Optional().
			MaxLen(32).
			Nillable().
			Comment("Type of external reference."),
		field.String("location_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Location where adjustment occurred."),
		field.Int64("cost_cents").
			Default(0).
			Comment("Cost value of the adjustment in cents."),
		field.Bool("is_synced").
			Default(false).
			Comment("Whether the adjustment has been synced offline."),
		field.JSON("metadata", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
	}
}

// Edges of the InventoryAdjustment.
func (InventoryAdjustment) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("product", Product.Type).
			Ref("inventory_adjustments").
			Field("product_id").
			Unique().
			Required(),
		edge.From("inventory", Inventory.Type).
			Ref("adjustments").
			Field("inventory_id").
			Unique(),
	}
}

// Indexes of the InventoryAdjustment.
func (InventoryAdjustment) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("product_id"),
		index.Fields("reason"),
		index.Fields("reference_id"),
		index.Fields("is_synced"),
	}
}
