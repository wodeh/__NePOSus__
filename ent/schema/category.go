package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Category represents a product classification hierarchy.
type Category struct {
	ent.Schema
}

// Mixin of the Category.
func (Category) Mixin() []ent.Mixin {
	return BaseMixinWithSoftDelete()
}

// Fields of the Category.
func (Category) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("name").
			MaxLen(128).
			NotEmpty().
			Comment("Category display name."),
		field.String("slug").
			MaxLen(128).
			NotEmpty().
			Comment("URL-friendly category identifier."),
		field.Text("description").
			Optional().
			Nillable(),
		field.String("parent_category_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Parent category for nested hierarchies."),
		field.String("color").
			MaxLen(7).
			Default("#000000").
			Comment("Display color hex code."),
		field.String("image_url").
			Optional().
			MaxLen(512).
			Nillable().
			Comment("Category image URL."),
		field.Int("sort_order").
			Default(0).
			Comment("Display sort order."),
		field.Bool("is_active").
			Default(true).
			Comment("Whether the category is active."),
		field.Bool("is_visible").
			Default(true).
			Comment("Whether the category is visible on displays."),
	}
}

// Edges of the Category.
func (Category) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("parent", Category.Type).
			Ref("children").
			Field("parent_category_id").
			Unique(),
		edge.To("children", Category.Type).
			Field("parent_category_id").
			Comment("Sub-categories."),
		edge.To("products", Product.Type).
			Comment("Products in this category."),
	}
}

// Indexes of the Category.
func (Category) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("slug").
			Unique(),
		index.Fields("parent_category_id"),
		index.Fields("is_active"),
		index.Fields("tenant_id", "slug").
			Unique(),
	}
}
