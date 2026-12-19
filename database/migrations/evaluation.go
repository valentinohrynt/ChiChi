package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createEvaluation(ctx context.Context) error {
	if err := schema.Create(ctx, "chichi_evaluation_datasets", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("name").Length(120)
		t.Text("ciphertext")
		t.String("revision").Length(64)
		t.Timestamps()
		t.Index("workspace")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_evaluation_runs", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("dataset_id").Length(64)
		t.String("subject_type").Length(32)
		t.String("subject_id").Length(128)
		t.String("status").Length(24)
		t.LongText("ciphertext")
		t.Timestamp("created_at")
		t.Index("workspace", "dataset_id")
		t.Index("workspace", "created_at")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "chichi_quality_reviews", func(t *schema.Blueprint) {
		t.ID()
		t.String("workspace").Length(64)
		t.String("scope").Length(64).Nullable()
		t.BigInteger("message_id").Nullable()
		t.String("operator").Length(64)
		t.Integer("rating")
		t.Text("ciphertext")
		t.Timestamp("created_at")
		t.Index("workspace", "created_at")
	})
}
