package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createMCPServer(ctx context.Context) error {
	return schema.Create(ctx, "chichi_mcp_server_tokens", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("label").Length(100)
		t.String("token_hash").Length(64).Unique()
		t.Text("tools")
		t.Boolean("enabled").Default(true)
		t.Timestamp("expires_at").Nullable()
		t.Timestamp("last_used_at").Nullable()
		t.Timestamps()
		t.Index("workspace")
	})
}
