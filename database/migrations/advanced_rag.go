package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAdvancedRAG(ctx context.Context) error {
	if err := schema.Create(ctx, "chichi_rag_documents", func(t *schema.Blueprint) {
		t.String("id").Length(128).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("knowledge_base").Length(64).Default("")
		t.String("source").Length(2048)
		t.String("title").Length(256)
		t.String("language").Length(16).Default("")
		t.String("status").Length(24).Default("published")
		t.LongText("tags_ciphertext")
		t.LongText("acl_ciphertext")
		t.LongText("metadata_ciphertext")
		t.LongText("content_ciphertext")
		t.String("content_hash").Length(64)
		t.Timestamps()
		t.Index("workspace", "knowledge_base")
		t.Index("content_hash")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_rag_chunks", func(t *schema.Blueprint) {
		t.String("id").Length(128).Unique()
		t.String("document_id").Length(128)
		t.String("workspace").Length(64).Default("default")
		t.String("knowledge_base").Length(64).Default("")
		t.String("source").Length(2048)
		t.String("title").Length(256)
		t.Integer("ordinal")
		t.String("content_hash").Length(64)
		t.LongText("content_ciphertext")
		t.String("block_type").Length(32).Default("")
		t.Integer("page").Nullable()
		t.Text("heading_path").Nullable()
		t.Integer("token_estimate").Default(0)
		t.String("language").Length(16).Default("")
		t.String("status").Length(24).Default("published")
		t.LongText("tags_ciphertext")
		t.LongText("acl_ciphertext")
		t.LongText("metadata_ciphertext")
		t.String("embedding_provider").Length(64).Default("")
		t.String("embedding_model").Length(191).Default("")
		t.String("embedding_revision").Length(64).Default("")
		t.Integer("embedding_dimensions").Default(0)
		t.String("embedding_task_type").Length(32).Default("")
		t.String("embedding_preprocess").Length(64).Default("")
		t.LongText("embedding_ciphertext").Nullable()
		t.Timestamp("created_at")
		t.Timestamp("updated_at")
		t.Index("workspace", "document_id")
		t.Index("workspace", "knowledge_base")
		t.Index("document_id", "ordinal")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_website_sources", func(t *schema.Blueprint) {
		t.String("id").Length(128).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("knowledge_base").Length(64).Default("")
		t.String("seed_url").Length(2048)
		t.Text("allowed_hosts")
		t.Text("allowed_path_prefixes")
		t.Integer("max_pages").Default(20)
		t.Integer("max_depth").Default(2)
		t.BigInteger("max_bytes_per_page").Default(2097152)
		t.Integer("timeout_ms").Default(8000)
		t.Integer("interval_minutes").Default(0)
		t.String("status").Length(32).Default("idle")
		t.String("revision").Length(64)
		t.Timestamp("last_crawl_at").Nullable()
		t.Text("last_error").Nullable()
		t.Timestamps()
		t.Index("workspace")
		t.Index("status", "last_crawl_at")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "chichi_website_pages", func(t *schema.Blueprint) {
		t.String("id").Length(128).Unique()
		t.String("source_id").Length(128)
		t.String("workspace").Length(64).Default("default")
		t.String("url").Length(2048)
		t.String("document_id").Length(128).Default("")
		t.String("title").Length(256)
		t.String("content_hash").Length(64)
		t.String("status").Length(24).Default("active")
		t.Timestamp("fetched_at")
		t.Timestamps()
		t.Index("source_id")
		t.Index("workspace", "document_id")
	})
}
