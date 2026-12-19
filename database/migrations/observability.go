package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createObservability(ctx context.Context) error {
	if err := schema.Create(ctx, "chichi_execution_traces", func(t *schema.Blueprint) {
		t.ID()
		t.String("trace_id").Length(64)
		t.String("span_id").Length(64)
		t.String("parent_span_id").Length(64).Nullable()
		t.String("run_id").Length(128)
		t.String("workspace").Length(64)
		t.String("workflow_id").Length(64).Default("")
		t.Integer("workflow_version").Default(0)
		t.String("agent_id").Length(64).Default("")
		t.String("agent_revision").Length(64).Default("")
		t.String("kind").Length(32)
		t.String("name").Length(128).Default("")
		t.String("status").Length(24)
		t.String("provider").Length(32).Default("")
		t.String("model").Length(191).Default("")
		t.Timestamp("started_at")
		t.Timestamp("ended_at").Nullable()
		t.BigInteger("duration_ms")
		t.BigInteger("input_tokens").Default(0)
		t.BigInteger("output_tokens").Default(0)
		t.BigInteger("cached_tokens").Default(0)
		t.BigInteger("embedding_tokens").Default(0)
		t.BigInteger("cost_microusd").Default(0)
		t.Boolean("cost_reported").Default(false)
		t.Text("ciphertext")
		t.Index("trace_id")
		t.Index("run_id")
		t.Index("workspace", "started_at")
		t.Index("workspace", "kind", "agent_id")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "chichi_audit_events", func(t *schema.Blueprint) {
		t.ID()
		t.String("workspace").Length(64)
		t.String("actor").Length(64)
		t.String("action").Length(64)
		t.String("resource_type").Length(64)
		t.String("resource_id").Length(128).Default("")
		t.String("outcome").Length(16)
		t.Text("ciphertext")
		t.Timestamp("created_at")
		t.Index("workspace", "created_at")
		t.Index("workspace", "resource_type", "resource_id")
		t.Index("workspace", "action")
	})
}
