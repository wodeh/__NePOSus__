package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Customer represents a patron of the business — either a walk-in guest
// or a registered loyalty member.
type Customer struct {
	ent.Schema
}

// Mixin of the Customer.
func (Customer) Mixin() []ent.Mixin {
	return BaseMixinWithSoftDelete()
}

// Fields of the Customer.
func (Customer) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("first_name").
			MaxLen(128).
			NotEmpty().
			Comment("Customer first name."),
		field.String("last_name").
			MaxLen(128).
			Optional().
			Nillable().
			Comment("Customer last name."),
		field.String("email").
			MaxLen(255).
			Optional().
			Nillable().
			Comment("Customer email address."),
		field.String("phone").
			MaxLen(32).
			Optional().
			Nillable().
			Comment("Customer phone number."),
		field.String("tax_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Customer tax / VAT ID for invoicing."),
		field.Enum("type").
			Values("walk_in", "registered", "loyalty", "corporate").
			Default("walk_in").
			Comment("Customer classification."),
		field.Int64("loyalty_points").
			Default(0).
			Comment("Current loyalty point balance."),
		field.Int64("total_spent_cents").
			Default(0).
			Comment("Lifetime spend in cents."),
		field.Int("visit_count").
			Default(0).
			Comment("Number of completed visits."),
		field.Time("last_visit_at").
			Optional().
			Nillable().
			Comment("Timestamp of last visit."),
		field.String("preferred_language").
			MaxLen(8).
			Default("en").
			Comment("Preferred ISO-639-1 language code."),
		field.String("notes").
			Optional().
			MaxLen(2000).
			Nillable().
			Comment("Internal staff notes about the customer."),
		field.JSON("addresses", []map[string]interface{}{}).
			Optional().
			Default([]map[string]interface{}{}).
			Comment("Customer addresses."),
		field.JSON("custom_fields", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Tenant-defined custom fields."),
		field.String("gdpr_consent_status").
			MaxLen(16).
			Default("pending").
			Comment("GDPR consent state: pending, granted, withdrawn."),
		field.Time("gdpr_consent_at").
			Optional().
			Nillable().
			Comment("Timestamp of GDPR consent."),
	}
}

// Edges of the Customer.
func (Customer) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("transactions", Transaction.Type).
			Comment("Transactions made by this customer."),
		edge.To("pms_folios", PMSFolio.Type).
			Comment("PMS folios linked to this customer."),
	}
}

// Indexes of the Customer.
func (Customer) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("email"),
		index.Fields("phone"),
		index.Fields("type"),
		index.Fields("tenant_id", "email").
			Unique(),
		index.Fields("tenant_id", "phone").
			Unique(),
	}
}
