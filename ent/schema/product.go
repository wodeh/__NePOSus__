package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Product represents a sellable item or service in the catalog.
type Product struct {
	ent.Schema
}

// Mixin of the Product.
func (Product) Mixin() []ent.Mixin {
	return BaseMixinWithSoftDelete()
}

// Fields of the Product.
func (Product) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable().
			Comment("Unique product identifier."),
		field.String("sku").
			MaxLen(128).
			NotEmpty().
			Comment("Stock-keeping unit — unique within tenant."),
		field.String("barcode").
			MaxLen(128).
			Optional().
			Nillable().
			Comment("EAN/UPC barcode."),
		field.String("name").
			MaxLen(255).
			NotEmpty().
			Comment("Product display name."),
		field.Text("description").
			Optional().
			Nillable().
			Comment("Long product description."),
		field.Int64("price_cents").
			Min(0).
			Default(0).
			Comment("Base unit price in cents."),
		field.Int64("cost_cents").
			Min(0).
			Default(0).
			Comment("Unit cost in cents (for margin reporting)."),
		field.Int64("compare_at_price_cents").
			Min(0).
			Default(0).
			Optional().
			Comment("Original / MSRP price in cents for display."),
		field.Enum("type").
			Values("physical", "digital", "service", "composite", "variant").
			Default("physical").
			Comment("Product type classification."),
		field.Enum("status").
			Values("active", "draft", "archived", "discontinued").
			Default("draft").
			Comment("Product lifecycle status."),
		field.Bool("is_taxable").
			Default(true).
			Comment("Whether the product is subject to tax."),
		field.Int("tax_category_id").
			Optional().
			Comment("Reference to a tax category override."),
		field.Bool("track_inventory").
			Default(true).
			Comment("Whether inventory is tracked for this product."),
		field.Int("stock_quantity").
			Default(0).
			Comment("Current on-hand quantity."),
		field.Int("low_stock_threshold").
			Default(5).
			Comment("Quantity that triggers low-stock alert."),
		field.Bool("allow_backorder").
			Default(false).
			Comment("Whether sales are allowed when stock is 0."),
		field.Float("weight_kg").
			Optional().
			Nillable().
			Comment("Product weight in kilograms."),
		field.JSON("dimensions_cm", map[string]float64{}).
			Optional().
			Default(map[string]float64{}).
			Comment("Product dimensions: {length, width, height}."),
		field.JSON("images", []string{}).
			Optional().
			Default([]string{}).
			Comment("URLs to product images."),
		field.String("image_url").
			MaxLen(512).
			Optional().
			Nillable().
			Comment("Primary product image URL."),
		field.JSON("attributes", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Flexible product attributes / metadata."),
		field.JSON("tags", []string{}).
			Optional().
			Default([]string{}).
			Comment("Searchable product tags."),
		field.Bool("is_featured").
			Default(false).
			Comment("Whether the product appears on featured lists."),
		field.Int("display_order").
			Default(0).
			Comment("Display ordering within category."),
		field.String("category_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Primary category reference."),
		field.String("parent_product_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Parent product for variant relationships."),
		field.Int("variant_count").
			Default(0).
			Comment("Number of child variants."),
		field.Bool("sellable").
			Default(true).
			Comment("Whether the product can be sold."),
		field.Bool("purchasable").
			Default(true).
			Comment("Whether the product can be purchased/replenished."),
	}
}

// Edges of the Product.
func (Product) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("category", Category.Type).
			Field("category_id").
			Unique().
			Comment("The primary category this product belongs to."),
		edge.To("inventory", Inventory.Type).
			Unique().
			Comment("Inventory record for this product."),
		edge.To("transaction_items", TransactionItem.Type).
			Comment("Transaction line items referencing this product."),
		edge.From("parent_product", Product.Type).
			Ref("variants").
			Field("parent_product_id").
			Unique().
			Comment("Parent product this variant belongs to."),
		edge.To("variants", Product.Type).
			Field("parent_product_id").
			Comment("Child variant products."),
		edge.To("inventory_adjustments", InventoryAdjustment.Type).
			Comment("Inventory adjustment history for this product."),
	}
}

// Indexes of the Product.
func (Product) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("sku").
			Unique(),
		index.Fields("barcode").
			Unique(),
		index.Fields("category_id"),
		index.Fields("status"),
		index.Fields("type"),
		index.Fields("name"),
		index.Fields("tenant_id", "sku").
			Unique(),
	}
}
