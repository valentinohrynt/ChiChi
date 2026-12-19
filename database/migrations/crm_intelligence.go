package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCRMIntelligence(ctx context.Context) error {
	if err := schema.Create(ctx, "chichi_crm_summaries", func(t *schema.Blueprint) {
		t.String("workspace").Length(64).Default("default")
		t.String("scope").Length(64)
		t.LongText("ciphertext")
		t.String("generated_by").Length(32).Default("rules")
		t.BigInteger("source_message_id").Default(0)
		t.Integer("message_count").Default(0)
		t.Timestamps()
		t.Unique("workspace", "scope")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "chichi_crm_preferences", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("scope").Length(64)
		t.LongText("ciphertext")
		t.Boolean("consent").Default(false)
		t.BigInteger("source_message_id").Nullable()
		t.Timestamps()
		t.Index("workspace", "scope")
	})
}
