package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Payment records a payment attempt against a transaction.  A single
// transaction can have multiple payments (split payments).
type Payment struct {
	ent.Schema
}

// Mixin of the Payment.
func (Payment) Mixin() []ent.Mixin {
	return BaseMixin()
}

// Fields of the Payment.
func (Payment) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("transaction_id").
			MaxLen(64).
			NotEmpty().
			Immutable().
			Comment("Parent transaction."),
		field.Enum("method").
			Values("cash", "card", "card_chip", "card_swipe", "card_contactless", "card_manual",
				"mobile", "qr_code", "bank_transfer", "check", "gift_card", "store_credit",
				"loyalty", "split", "other").
			Default("cash").
			Comment("Payment instrument used."),
		field.Enum("status").
			Values("pending", "authorized", "captured", "partially_captured", "failed",
				"refunded", "partially_refunded", "voided", "pending_refund").
			Default("pending").
			Comment("Payment processing state."),
		field.Int64("amount_cents").
			Min(0).
			Comment("Payment amount in cents."),
		field.Int64("tip_cents").
			Default(0).
			Comment("Tip amount in cents."),
		field.Int64("refund_amount_cents").
			Default(0).
			Comment("Amount refunded in cents."),
		field.String("currency").
			MaxLen(3).
			Default("USD").
			Comment("ISO-4217 currency code."),
		field.Float("exchange_rate").
			Default(1.0).
			Comment("Exchange rate applied."),
		field.String("card_brand").
			Optional().
			MaxLen(16).
			Nillable().
			Comment("Card brand (visa, mastercard, etc.)."),
		field.String("card_last_four").
			Optional().
			MaxLen(4).
			Nillable().
			Comment("Last 4 digits of the card."),
		field.String("card_holder_name").
			Optional().
			MaxLen(128).
			Nillable().
			Comment("Cardholder name."),
		field.String("card_token").
			Optional().
			MaxLen(256).
			Nillable().
			Comment("Tokenized card reference (masked)."),
		field.String("auth_code").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Authorization code from processor."),
		field.String("processor_reference").
			Optional().
			MaxLen(128).
			Nillable().
			Comment("Payment processor transaction reference."),
		field.String("processor_response").
			Optional().
			MaxLen(2000).
			Nillable().
			Comment("Raw processor response JSON."),
		field.String("receipt_url").
			Optional().
			MaxLen(512).
			Nillable().
			Comment("URL to payment receipt."),
		field.String("idempotency_key").
			Optional().
			MaxLen(128).
			Nillable().
			Comment("Idempotency key for duplicate prevention."),
		field.Time("authorized_at").
			Optional().
			Nillable().
			Comment("Authorization timestamp."),
		field.Time("captured_at").
			Optional().
			Nillable().
			Comment("Capture timestamp."),
		field.Time("refunded_at").
			Optional().
			Nillable().
			Comment("Refund timestamp."),
		field.Time("voided_at").
			Optional().
			Nillable().
			Comment("Void timestamp."),
		field.String("void_reason").
			Optional().
			MaxLen(500).
			Nillable().
			Comment("Reason for void."),
		field.Bool("is_synced").
			Default(true).
			Comment("Whether the payment record is synced."),
		field.JSON("metadata", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Flexible payment metadata."),
		field.Time("settlement_date").
			Optional().
			Nillable().
			Comment("Expected settlement date."),
	}
}

// Edges of the Payment.
func (Payment) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("transaction", Transaction.Type).
			Ref("payments").
			Field("transaction_id").
			Unique().
			Required(),
	}
}

// Indexes of the Payment.
func (Payment) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("transaction_id"),
		index.Fields("method"),
		index.Fields("status"),
		index.Fields("processor_reference"),
		index.Fields("idempotency_key").
			Unique(),
		index.Fields("is_synced"),
		index.Fields("created_at"),
	}
}
