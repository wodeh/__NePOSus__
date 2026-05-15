package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// BusinessProfile stores tenant-level business configuration and
// branding settings.  Exactly one profile exists per tenant schema.
type BusinessProfile struct {
	ent.Schema
}

// Mixin of the BusinessProfile.
func (BusinessProfile) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
		AuditMixin{},
	}
}

// Fields of the BusinessProfile.
func (BusinessProfile) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable().
			Comment("Unique business profile identifier."),
		field.String("tenant_id").
			MaxLen(64).
			NotEmpty().
			Immutable().
			Comment("Owning tenant identifier."),
		field.String("business_name").
			MaxLen(255).
			NotEmpty().
			Comment("Registered business / trading name."),
		field.Text("address_line1").
			NotEmpty().
			Comment("First address line."),
		field.Text("address_line2").
			Optional().
			Nillable().
			Comment("Second address line."),
		field.String("city").
			MaxLen(128).
			NotEmpty().
			Comment("City name."),
		field.String("state_province").
			MaxLen(128).
			Optional().
			Nillable().
			Comment("State or province."),
		field.String("postal_code").
			MaxLen(32).
			NotEmpty().
			Comment("Postal / ZIP code."),
		field.String("country_code").
			MaxLen(2).
			NotEmpty().
			Default("US").
			Comment("ISO-3166-1 alpha-2 country code."),
		field.String("phone").
			MaxLen(32).
			Optional().
			Nillable().
			Comment("Business phone number."),
		field.String("email").
			MaxLen(255).
			Optional().
			Nillable().
			Comment("Business email address."),
		field.String("website").
			MaxLen(255).
			Optional().
			Nillable().
			Comment("Business website URL."),
		field.String("tax_id").
			MaxLen(64).
			Optional().
			Nillable().
			Comment("Tax / VAT registration number."),
		field.String("logo_url").
			MaxLen(512).
			Optional().
			Nillable().
			Comment("URL to business logo image."),
		field.String("receipt_header").
			MaxLen(512).
			Optional().
			Nillable().
			Comment("Custom text printed at the top of receipts."),
		field.String("receipt_footer").
			MaxLen(512).
			Optional().
			Nillable().
			Comment("Custom text printed at the bottom of receipts."),
		field.Int("receipt_width_chars").
			Default(48).
			Comment("Receipt print width in characters."),
		field.String("timezone").
			MaxLen(64).
			Default("UTC").
			Comment("Business operating timezone."),
		field.String("default_currency").
			MaxLen(3).
			Default("USD").
			Comment("ISO-4217 default currency."),
		field.Int("tax_rate_basis_points").
			Default(0).
			Comment("Default tax rate in basis points (1 bp = 0.01%)."),
		field.Bool("tax_inclusive").
			Default(false).
			Comment("Whether displayed prices include tax."),
		field.Bool("tip_enabled").
			Default(true).
			Comment("Whether tipping is enabled."),
		field.JSON("tip_presets", []int64{}).
			Optional().
			Default([]int64{100, 150, 200, 250}).
			Comment("Preset tip amounts in cents."),
		field.Bool("rounding_enabled").
			Default(false).
			Comment("Whether cash rounding is enabled."),
		field.Int("rounding_mode").
			Default(0).
			Min(0).
			Max(2).
			Comment("Rounding mode: 0=none, 1=half_up, 2=half_even."),
		field.Bool("kitchen_printer_enabled").
			Default(false).
			Comment("Whether kitchen printing is enabled."),
		field.Bool("customer_display_enabled").
			Default(false).
			Comment("Whether customer-facing display is enabled."),
		field.Int("session_timeout_minutes").
			Default(30).
			Min(1).
			Max(480).
			Comment("Auto-logout timeout in minutes."),
		field.JSON("modules_enabled", map[string]bool{}).
			Optional().
			Default(map[string]bool{}).
			Comment("Per-feature module enable flags."),
	}
}

// Edges of the BusinessProfile.
func (BusinessProfile) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("employees", Employee.Type).
			Comment("Employees belonging to this business profile."),
	}
}

// Indexes of the BusinessProfile.
func (BusinessProfile) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("tenant_id").
			Unique(),
		index.Fields("business_name"),
	}
}
