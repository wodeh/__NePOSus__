package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/mixin"
)

// ---------------------------------------------------------------------------
// TenantMixin — adds a tenant_id field to every entity for multi-tenant
// row-level security and schema isolation.
// ---------------------------------------------------------------------------

// TenantMixin adds tenant identification to an entity.
type TenantMixin struct {
	mixin.Schema
}

// Fields returns the tenant-related fields.
func (TenantMixin) Fields() []ent.Field {
	return []ent.Field{
		field.String("tenant_id").
			MaxLen(64).
			NotEmpty().
			Comment("Tenant identifier — used for RLS policies and schema routing."),
	}
}

// ---------------------------------------------------------------------------
// TimeMixin — adds created_at and updated_at timestamps to every entity.
// ---------------------------------------------------------------------------

// TimeMixin adds automatic timestamp fields.
type TimeMixin struct {
	mixin.Schema
}

// Fields returns the time-tracking fields.
func (TimeMixin) Fields() []ent.Field {
	return []ent.Field{
		field.Time("created_at").
			Default(time.Now).
			Immutable().
			Comment("Timestamp when the record was created."),
		field.Time("updated_at").
			Default(time.Now).
			UpdateDefault(time.Now).
			Comment("Timestamp when the record was last updated."),
	}
}

// ---------------------------------------------------------------------------
// AuditMixin — adds created_by and updated_by audit fields.
// ---------------------------------------------------------------------------

// AuditMixin adds user-audit fields to track who created and last
// modified a record.
type AuditMixin struct {
	mixin.Schema
}

// Fields returns the audit fields.
func (AuditMixin) Fields() []ent.Field {
	return []ent.Field{
		field.String("created_by").
			Optional().
			MaxLen(64).
			Comment("ID of the user who created this record."),
		field.String("updated_by").
			Optional().
			MaxLen(64).
			Comment("ID of the user who last updated this record."),
	}
}

// ---------------------------------------------------------------------------
// SoftDeleteMixin — adds a deleted_at timestamp for soft-delete support.
// ---------------------------------------------------------------------------

// SoftDeleteMixin adds soft-delete capability to an entity.
type SoftDeleteMixin struct {
	mixin.Schema
}

// Fields returns the soft-delete field.
func (SoftDeleteMixin) Fields() []ent.Field {
	return []ent.Field{
		field.Time("deleted_at").
			Optional().
			Nillable().
			Comment("Timestamp when the record was soft-deleted; nil if active."),
	}
}

// ---------------------------------------------------------------------------
// Mixin convenience constructors
// ---------------------------------------------------------------------------

// BaseMixin returns the set of mixins used by most entities:
// TimeMixin + AuditMixin + TenantMixin.
func BaseMixin() []ent.Mixin {
	return []ent.Mixin{
		TenantMixin{},
		TimeMixin{},
		AuditMixin{},
	}
}

// BaseMixinWithSoftDelete returns the full set of mixins including
// soft-delete support.
func BaseMixinWithSoftDelete() []ent.Mixin {
	return []ent.Mixin{
		TenantMixin{},
		TimeMixin{},
		AuditMixin{},
		SoftDeleteMixin{},
	}
}
