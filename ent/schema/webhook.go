package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Webhook represents a tenant-configured outgoing webhook endpoint.
type Webhook struct {
	ent.Schema
}

// Mixin of the Webhook.
func (Webhook) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the Webhook.
func (Webhook) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("name").
			MaxLen(128).
			NotEmpty().
			Comment("Human-readable webhook name."),
		field.String("url").
			MaxLen(2048).
			NotEmpty().
			Comment("Target URL for webhook delivery."),
		field.String("secret").
			MaxLen(256).
			Optional().
			Nillable().
			Comment("Shared secret for HMAC signature."),
		field.Enum("method").
			Values("POST", "PUT", "PATCH").
			Default("POST").
			Comment("HTTP method for delivery."),
		field.JSON("events", []string{}).
			Optional().
			Default([]string{}).
			Comment("Event types this webhook subscribes to."),
		field.JSON("headers", map[string]string{}).
			Optional().
			Default(map[string]string{}).
			Comment("Custom HTTP headers."),
		field.Bool("is_active").
			Default(true).
			Comment("Whether the webhook is active."),
		field.Int("timeout_seconds").
			Default(10).
			Min(1).
			Max(60).
			Comment("Request timeout."),
		field.Int("max_retries").
			Default(3).
			Min(0).
			Max(10).
			Comment("Maximum retry attempts."),
		field.Int("retry_interval_seconds").
			Default(60).
			Min(1).
			Comment("Seconds between retries."),
		field.Int("version").
			Default(1).
			Comment("Webhook schema version."),
		field.JSON("filter_expression", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Optional event filter criteria."),
		field.Bool("verify_ssl").
			Default(true).
			Comment("Whether to verify SSL certificates."),
		field.String("description").
			Optional().
			MaxLen(500).
			Nillable().
			Comment("Description of the webhook purpose."),
	}
}

// Edges of the Webhook.
func (Webhook) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("deliveries", WebhookDelivery.Type).
			Comment("Delivery attempt records."),
	}
}

// Indexes of the Webhook.
func (Webhook) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("url"),
		index.Fields("is_active"),
		index.Fields("tenant_id", "url").
			Unique(),
	}
}

// WebhookDelivery records each attempt to deliver a webhook payload.
type WebhookDelivery struct {
	ent.Schema
}

// Mixin of WebhookDelivery.
func (WebhookDelivery) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of WebhookDelivery.
func (WebhookDelivery) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("webhook_id").
			MaxLen(64).
			NotEmpty().
			Comment("Parent webhook."),
		field.String("event_type").
			MaxLen(64).
			NotEmpty().
			Comment("Event type that triggered the delivery."),
		field.String("event_id").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("ID of the entity that triggered the event."),
		field.String("status").
			MaxLen(16).
			Default("pending").
			Comment("Delivery status: pending, delivered, failed, retrying."),
		field.Int("attempt_count").
			Default(0).
			Comment("Number of delivery attempts."),
		field.Int("http_status_code").
			Optional().
			Nillable().
			Comment("HTTP response status code."),
		field.Text("request_body").
			Optional().
			Nillable().
			Comment("Payload sent."),
		field.Text("response_body").
			Optional().
			Nillable().
			Comment("Response body received."),
		field.Text("response_headers").
			Optional().
			Nillable().
			Comment("Response headers."),
		field.Text("error_message").
			Optional().
			Nillable().
			Comment("Error if delivery failed."),
		field.Int64("duration_ms").
			Optional().
			Nillable().
			Comment("Request duration in milliseconds."),
		field.Time("next_retry_at").
			Optional().
			Nillable().
			Comment("Next scheduled retry time."),
		field.Time("delivered_at").
			Optional().
			Nillable().
			Comment("Successful delivery timestamp."),
		field.Bool("is_synced").
			Default(true).
			Comment("Sync status."),
	}
}

// Edges of WebhookDelivery.
func (WebhookDelivery) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("webhook", Webhook.Type).
			Ref("deliveries").
			Field("webhook_id").
			Unique().
			Required(),
	}
}

// Indexes of WebhookDelivery.
func (WebhookDelivery) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("webhook_id"),
		index.Fields("event_type"),
		index.Fields("status"),
		index.Fields("next_retry_at"),
		index.Fields("created_at"),
	}
}
