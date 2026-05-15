package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"entgo.io/ent/schema/mixin"
)

// Tenant holds the master tenant record in the public schema.
// Each tenant gets its own isolated PostgreSQL schema.
type Tenant struct {
	ent.Schema
}

// Mixin of the Tenant.
func (Tenant) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
	}
}

// Fields of the Tenant.
func (Tenant) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable().
			Comment("Unique tenant identifier (e.g., 'acme_corp')."),
		field.String("name").
			MaxLen(255).
			NotEmpty().
			Comment("Human-readable tenant name."),
		field.String("schema_name").
			MaxLen(63).
			Unique().
			NotEmpty().
			Immutable().
			Comment("PostgreSQL schema name for this tenant."),
		field.String("slug").
			MaxLen(128).
			Unique().
			NotEmpty().
			Comment("URL-friendly identifier used in subdomains."),
		field.String("timezone").
			MaxLen(64).
			Default("UTC").
			Comment("Default IANA timezone for this tenant."),
		field.String("currency").
			MaxLen(3).
			Default("USD").
			Comment("ISO-4217 default currency code."),
		field.Text("address").
			Optional().
			Nillable().
			Comment("Business address."),
		field.String("phone").
			MaxLen(32).
			Optional().
			Nillable().
			Comment("Contact phone number."),
		field.String("email").
			MaxLen(255).
			Optional().
			Nillable().
			Comment("Contact email address."),
		field.String("tax_id").
			MaxLen(64).
			Optional().
			Nillable().
			Comment("Tax / VAT identifier."),
		field.Bool("is_active").
			Default(true).
			Comment("Whether the tenant account is active."),
		field.Bool("is_verified").
			Default(false).
			Comment("Whether the tenant email/domain is verified."),
		field.Time("expires_at").
			Optional().
			Nillable().
			Comment("Subscription expiration date."),
		field.JSON("settings", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Tenant-specific settings and feature flags."),
		field.JSON("modules", map[string]bool{}).
			Optional().
			Default(map[string]bool{}).
			Comment("Enabled module flags."),
		field.String("plan").
			MaxLen(32).
			Default("basic").
			Comment("Subscription plan tier."),
		field.String("stripe_customer_id").
			MaxLen(128).
			Optional().
			Nillable().
			Comment("Stripe customer identifier."),
	}
}

// Indexes of the Tenant.
func (Tenant) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("slug").
			Unique(),
		index.Fields("schema_name").
			Unique(),
		index.Fields("is_active"),
	}
}
