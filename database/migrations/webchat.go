package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWebChat(ctx context.Context) error {
	if err := schema.Create(ctx, "chichi_webchat_sessions", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("token_hash").Length(64).Unique()
		t.String("visitor_hash").Length(64).Nullable()
		t.String("origin").Length(256)
		t.String("conversation_id").Length(64).Unique()
		t.String("status").Length(24).Default("active")
		t.String("subject").Length(128).Nullable()
		t.Timestamp("expires_at")
		t.Timestamp("last_seen_at")
		t.Timestamps()
		t.Index("workspace", "conversation_id")
		t.Index("workspace", "status")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "chichi_webchat_messages", func(t *schema.Blueprint) {
		t.ID()
		t.String("workspace").Length(64).Default("default")
		t.String("conversation_id").Length(64)
		t.String("role").Length(16)
		t.Text("ciphertext")
		t.Timestamp("created_at")
		t.Index("conversation_id", "id")
	})
}
