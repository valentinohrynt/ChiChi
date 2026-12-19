package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createProviderAndADK adds additive tables for the unified provider registry
// and database-backed ADK session persistence. Existing tables are untouched.
func createProviderAndADK(ctx context.Context) error {
	if err := schema.Create(ctx, "chichi_provider_configs", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.Text("ciphertext")
		t.String("revision").Length(64)
		t.Boolean("enabled").Default(false)
		t.Timestamps()
		t.Index("workspace")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_model_routes", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.Text("ciphertext")
		t.String("revision").Length(64)
		t.Timestamps()
		t.Index("workspace")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "chichi_adk_sessions", func(t *schema.Blueprint) {
		t.String("app_name").Length(128)
		t.String("user_id").Length(128)
		t.String("session_id").Length(128)
		t.Text("ciphertext")
		t.String("revision").Length(64)
		t.Timestamp("updated_at")
		t.Timestamp("created_at")
		t.Unique("app_name", "user_id", "session_id")
		t.Index("app_name", "user_id", "updated_at")
	})
}
