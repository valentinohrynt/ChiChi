package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAdvancedCRM(ctx context.Context) error {
	if err := schema.Create(ctx, "chichi_crm_field_definitions", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("name").Length(120)
		t.String("field_type").Length(24)
		t.Text("options")
		t.Boolean("required").Default(false)
		t.String("revision").Length(64)
		t.Timestamps()
		t.Index("workspace")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_crm_field_values", func(t *schema.Blueprint) {
		t.ID()
		t.String("workspace").Length(64)
		t.String("scope").Length(64)
		t.String("field_id").Length(64)
		t.Text("ciphertext")
		t.String("revision").Length(64)
		t.Timestamp("updated_at")
		t.Unique("workspace", "scope", "field_id")
		t.Index("scope")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_crm_scoring_rules", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.Text("ciphertext")
		t.Boolean("enabled").Default(false)
		t.String("revision").Length(64)
		t.Timestamps()
		t.Index("workspace")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_lead_scores", func(t *schema.Blueprint) {
		t.ID()
		t.String("workspace").Length(64)
		t.String("scope").Length(64)
		t.Integer("score")
		t.String("source").Length(24)
		t.Text("ciphertext")
		t.String("actor").Length(64).Nullable()
		t.Timestamp("created_at")
		t.Index("workspace", "scope", "created_at")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "chichi_crm_segments", func(t *schema.Blueprint) {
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
	return schema.Create(ctx, "chichi_crm_pipelines", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("name").Length(120)
		t.Text("ciphertext")
		t.String("revision").Length(64)
		t.Timestamps()
		t.Index("workspace")
	})
}
