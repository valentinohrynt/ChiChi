package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addDeliveryRetries adds bounded automatic-retry bookkeeping for outbound
// replies. Rows with an unknown outcome are never auto-retried.
func addDeliveryRetries(ctx context.Context) error {
	return schema.Alter(ctx, "chichi_messages", func(t *schema.Blueprint) {
		t.Integer("delivery_retry_count").Default(0)
		t.Timestamp("next_retry_at").Nullable()
	})
}
