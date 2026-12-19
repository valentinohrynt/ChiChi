package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPayments(ctx context.Context) error {
	if err := schema.Create(ctx, "chichi_payment_links", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("provider").Length(32)
		t.String("provider_ref").Length(191).Unique()
		t.String("reference").Length(128).Default("")
		t.BigInteger("amount_minor")
		t.String("currency").Length(3)
		t.String("status").Length(24)
		t.String("idempotency_key").Length(128)
		t.Text("ciphertext")
		t.Timestamps()
		t.Unique("workspace", "provider", "idempotency_key")
		t.Index("workspace", "status")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_payment_events", func(t *schema.Blueprint) {
		t.ID()
		t.String("workspace").Length(64).Default("default")
		t.String("provider").Length(32)
		t.String("event_id").Length(191).Unique()
		t.String("event_type").Length(100)
		t.String("provider_ref").Length(191).Default("")
		t.BigInteger("amount_minor").Default(0)
		t.String("currency").Length(3).Default("")
		t.String("result").Length(32)
		t.Text("ciphertext")
		t.Timestamp("created_at")
		t.Index("workspace", "provider_ref")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "chichi_refund_records", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("provider").Length(32)
		t.String("provider_refund_ref").Length(191)
		t.String("payment_ref").Length(191)
		t.BigInteger("amount_minor")
		t.String("currency").Length(3)
		t.String("status").Length(24)
		t.String("idempotency_key").Length(128)
		t.Timestamps()
		t.Unique("workspace", "provider", "idempotency_key")
	})
}
