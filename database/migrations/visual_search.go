package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createVisualSearch(ctx context.Context) error {
	if err := schema.Alter(ctx, "chichi_offerings", func(t *schema.Blueprint) {
		t.String("image_sha256").Length(64).Nullable()
		t.String("normalized_sha256").Length(64).Nullable()
		t.String("phash").Length(16).Nullable()
		t.String("dhash").Length(16).Nullable()
		t.Index("image_sha256")
		t.Index("normalized_sha256")
		t.Index("phash")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_embedding_cache", func(t *schema.Blueprint) {
		t.String("cache_key").Length(64).Unique()
		t.String("source_hash").Length(64)
		t.String("provider").Length(32)
		t.String("model").Length(191)
		t.String("revision").Length(64).Default("")
		t.Integer("dimensions")
		t.String("preprocess_version").Length(64)
		t.String("task_type").Length(32)
		t.LongText("ciphertext")
		t.Timestamp("expires_at")
		t.Timestamp("created_at")
		t.Index("source_hash")
		t.Index("provider", "model")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "chichi_local_vectors", func(t *schema.Blueprint) {
		t.String("id").Length(128)
		t.String("workspace").Length(64)
		t.String("collection").Length(64)
		t.BigInteger("offering_id")
		t.String("provider").Length(32)
		t.String("model").Length(191)
		t.String("revision").Length(64).Default("")
		t.Integer("dimensions")
		t.String("preprocess_version").Length(64)
		t.String("task_type").Length(32)
		t.String("payload_hash").Length(64).Default("")
		t.LongText("ciphertext")
		t.Timestamp("updated_at")
		t.Unique("workspace", "collection", "id")
		t.Index("workspace", "collection", "provider", "model", "dimensions").Name("chichi_local_vectors_scope_index")
	})
}
