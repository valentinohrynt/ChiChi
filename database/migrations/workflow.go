package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWorkflows(ctx context.Context) error {
	if err := schema.Create(ctx, "chichi_workflows", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("name").Length(120)
		t.Integer("latest_version").Default(0)
		t.Integer("active_version").Default(0)
		t.Timestamps()
		t.Index("workspace")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_workflow_versions", func(t *schema.Blueprint) {
		t.ID()
		t.String("workflow_id").Length(64)
		t.Integer("version")
		t.String("schema_version").Length(64)
		t.LongText("ciphertext")
		t.String("checksum").Length(64)
		t.String("author").Length(64).Nullable()
		t.String("changelog").Length(500).Nullable()
		t.Timestamp("created_at")
		t.Unique("workflow_id", "version")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_workflow_runs", func(t *schema.Blueprint) {
		t.String("id").Length(128).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("workflow_id").Length(64)
		t.Integer("workflow_version").Default(0)
		t.String("status").Length(24)
		t.LongText("ciphertext")
		t.String("idempotency_key").Length(128).Nullable()
		t.Timestamp("created_at")
		t.Timestamp("updated_at")
		t.Index("workspace", "idempotency_key")
		t.Index("workspace", "status")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_workflow_checkpoints", func(t *schema.Blueprint) {
		t.ID()
		t.String("run_id").Length(128)
		t.Integer("sequence")
		t.String("node_id").Length(64).Nullable()
		t.LongText("ciphertext")
		t.Timestamp("created_at")
		t.Unique("run_id", "sequence")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_workflow_events", func(t *schema.Blueprint) {
		t.ID()
		t.String("run_id").Length(128)
		t.String("node_id").Length(64).Nullable()
		t.String("kind").Length(64)
		t.Text("ciphertext")
		t.Timestamp("created_at")
		t.Index("run_id")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "chichi_workflow_approvals", func(t *schema.Blueprint) {
		t.String("id").Length(128).Unique()
		t.String("run_id").Length(128)
		t.String("node_id").Length(64)
		t.String("status").Length(24)
		t.Text("ciphertext")
		t.String("decision").Length(24).Nullable()
		t.String("decided_by").Length(64).Nullable()
		t.Timestamp("expires_at")
		t.Timestamps()
		t.Index("run_id")
		t.Index("status", "expires_at")
	})
}
