package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// SyncQueueItem represents an individual record that needs to be
// synchronised between offline clients and the central server.
type SyncQueueItem struct {
	ent.Schema
}

// Mixin of the SyncQueueItem.
func (SyncQueueItem) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the SyncQueueItem.
func (SyncQueueItem) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("device_id").
			MaxLen(64).
			NotEmpty().
			Comment("Originating device identifier."),
		field.String("entity_type").
			MaxLen(64).
			NotEmpty().
			Comment("Type of entity being synced."),
		field.String("entity_id").
			MaxLen(64).
			NotEmpty().
			Comment("Identifier of the entity record."),
		field.Enum("operation").
			Values("create", "update", "delete", "upsert").
			NotEmpty().
			Comment("Sync operation type."),
		field.Enum("status").
			Values("pending", "processing", "completed", "failed", "retrying", "conflict").
			Default("pending").
			Comment("Sync processing state."),
		field.Int("attempt_count").
			Default(0).
			Min(0).
			Max(100).
			Comment("Number of processing attempts."),
		field.Int("max_retries").
			Default(3).
			Min(0).
			Max(100).
			Comment("Maximum retry attempts."),
		field.Int("priority").
			Default(0).
			Min(-10).
			Max(10).
			Comment("Priority (higher = processed first)."),
		field.Text("payload").
			Optional().
			Nillable().
			Comment("Serialized entity data (JSON)."),
		field.Text("checksum").
			Optional().
			Nillable().
			Comment("Payload integrity checksum."),
		field.String("conflict_resolution").
			Optional().
			MaxLen(16).
			Nillable().
			Comment("Conflict resolution: server_wins, client_wins, last_write, manual."),
		field.Text("conflict_details").
			Optional().
			Nillable().
			Comment("Details when a conflict was detected."),
		field.Text("error_message").
			Optional().
			Nillable().
			Comment("Last error on processing."),
		field.Time("last_attempt_at").
			Optional().
			Nillable().
			Comment("Timestamp of last processing attempt."),
		field.Time("next_retry_at").
			Optional().
			Nillable().
			Comment("Next scheduled retry."),
		field.Time("completed_at").
			Optional().
			Nillable().
			Comment("Completion timestamp."),
		field.Time("client_created_at").
			Optional().
			Nillable().
			Comment("Timestamp when the client created the change."),
		field.Time("client_updated_at").
			Optional().
			Nillable().
			Comment("Timestamp when the client last updated."),
		field.String("sync_batch_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Batch grouping identifier."),
		field.String("parent_sync_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Parent item for dependent syncs."),
		field.JSON("dependencies", []string{}).
			Optional().
			Default([]string{}).
			Comment("IDs of sync items that must complete first."),
		field.JSON("metadata", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Flexible sync metadata."),
	}
}

// Indexes of the SyncQueueItem.
func (SyncQueueItem) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status"),
		index.Fields("device_id"),
		index.Fields("entity_type"),
		index.Fields("entity_id"),
		index.Fields("priority"),
		index.Fields("next_retry_at"),
		index.Fields("sync_batch_id"),
		index.Fields("created_at"),
		index.Fields("tenant_id", "device_id", "status"),
	}
}
