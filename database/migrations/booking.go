package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createBooking(ctx context.Context) error {
	if err := schema.Create(ctx, "chichi_booking_providers", func(t *schema.Blueprint) {
		t.String("id").Length(64)
		t.String("workspace").Length(64).Default("default")
		t.LongText("ciphertext")
		t.String("revision").Length(64)
		t.Boolean("enabled").Default(false)
		t.Timestamps()
		t.Index("workspace")
		t.Unique("workspace", "id")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "chichi_bookings", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("provider_id").Length(64)
		t.String("provider_ref").Length(191).Default("")
		t.String("scope").Length(64).Default("")
		t.String("service_id").Length(128)
		t.String("status").Length(24)
		t.String("idempotency_key").Length(128)
		t.LongText("ciphertext")
		t.Timestamp("slot_start")
		t.Timestamp("slot_end")
		t.Timestamps()
		t.Unique("workspace", "provider_id", "idempotency_key")
		t.Index("workspace", "scope")
		t.Index("workspace", "status")
	})
}
