package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AuditLog captures every significant data mutation for compliance,
// debugging, and security auditing.  Each entry is immutable.
type AuditLog struct {
	ent.Schema
}

// Mixin of the AuditLog.
func (AuditLog) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TenantMixin{},
		// No TimeMixin — we define our own precise timestamp.
	}
}

// Fields of the AuditLog.
func (AuditLog) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.Time("recorded_at").
			Default(time.Now).
			Immutable().
			Comment("Timestamp when the audit record was created."),
		field.String("action").
			MaxLen(32).
			NotEmpty().
			Comment("Action type: create, update, delete, login, logout, export, etc."),
		field.String("entity_type").
			MaxLen(64).
			NotEmpty().
			Comment("Name of the entity/table affected."),
		field.String("entity_id").
			MaxLen(64).
			Optional().
			Nillable().
			Comment("Identifier of the affected record."),
		field.String("user_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("ID of the user who performed the action."),
		field.String("user_email").
			Optional().
			MaxLen(255).
			Nillable().
			Comment("Email of the acting user."),
		field.String("user_role").
			Optional().
			MaxLen(32).
			Nillable().
			Comment("Role of the acting user."),
		field.String("ip_address").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Client IP address."),
		field.String("user_agent").
			Optional().
			MaxLen(512).
			Nillable().
			Comment("Client user-agent string."),
		field.String("request_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Request correlation ID."),
		field.String("session_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Session identifier."),
		field.JSON("before", map[string]interface{}{}).
			Optional().
			Nillable().
			Comment("Snapshot of the record before the change."),
		field.JSON("after", map[string]interface{}{}).
			Optional().
			Nillable().
			Comment("Snapshot of the record after the change."),
		field.JSON("diff", map[string]interface{}{}).
			Optional().
			Nillable().
			Comment("Computed diff between before and after."),
		field.Text("details").
			Optional().
			Nillable().
			Comment("Human-readable description of the change."),
		field.String("status").
			MaxLen(16).
			Default("success").
			Comment("Outcome: success, failure, denied."),
		field.String("failure_reason").
			Optional().
			MaxLen(500).
			Nillable().
			Comment("Reason if the action failed."),
	}
}

// Indexes of the AuditLog.
func (AuditLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("recorded_at"),
		index.Fields("action"),
		index.Fields("entity_type"),
		index.Fields("entity_id"),
		index.Fields("user_id"),
		index.Fields("tenant_id", "recorded_at"),
		index.Fields("tenant_id", "entity_type", "entity_id"),
		index.Fields("request_id"),
	}
}
