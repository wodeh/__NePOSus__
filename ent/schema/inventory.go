package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Inventory tracks the current stock level for each product at a
// specific location / warehouse.
type Inventory struct {
	ent.Schema
}

// Mixin of the Inventory.
func (Inventory) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the Inventory.
func (Inventory) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("product_id").
			MaxLen(64).
			NotEmpty().
			Immutable().
			Comment("Reference to the product."),
		field.String("location_id").
			MaxLen(64).
			Default("default").
			Comment("Warehouse / store location identifier."),
		field.Int("quantity_on_hand").
			Default(0).
			Comment("Actual physical stock quantity."),
		field.Int("quantity_reserved").
			Default(0).
			Comment("Quantity reserved for pending orders."),
		field.Int("quantity_available").
			Default(0).
			Comment("Available for sale = on_hand - reserved."),
		field.Int("reorder_point").
			Default(5).
			Comment("Stock level that triggers reorder alert."),
		field.Int("reorder_quantity").
			Default(10).
			Comment("Suggested reorder quantity."),
		field.String("unit_of_measure").
			MaxLen(32).
			Default("piece").
			Comment("Unit of measure (piece, kg, litre, etc.)."),
		field.String("supplier_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Preferred supplier identifier."),
		field.Time("last_counted_at").
			Optional().
			Nillable().
			Comment("Last physical stock count timestamp."),
		field.Time("last_adjusted_at").
			Optional().
			Nillable().
			Comment("Last adjustment timestamp."),
		field.Int64("last_adjustment_cents").
			Default(0).
			Comment("Value of last adjustment in cents."),
		field.JSON("metadata", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Flexible inventory metadata."),
	}
}

// Edges of the Inventory.
func (Inventory) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("product", Product.Type).
			Ref("inventory").
			Field("product_id").
			Unique().
			Required(),
		edge.To("adjustments", InventoryAdjustment.Type).
			Comment("Stock adjustments for this inventory item."),
	}
}

// Indexes of the Inventory.
func (Inventory) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("product_id").
			Unique(),
		index.Fields("location_id"),
		index.Fields("quantity_on_hand"),
		index.Fields("tenant_id", "product_id", "location_id").
			Unique(),
	}
}
