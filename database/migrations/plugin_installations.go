package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPluginInstallations(ctx context.Context) error {
	return schema.Create(ctx, "chichi_plugin_installations", func(t *schema.Blueprint) {
		t.String("id").Length(64).Unique()
		t.String("workspace").Length(64).Default("default")
		t.String("plugin_id").Length(64)
		t.String("version").Length(50)
		t.String("tool_id").Length(64)
		t.String("tool_kind").Length(32).Default("")
		t.String("manifest_hash").Length(64)
		t.Boolean("enabled").Default(false)
		t.String("installed_by").Length(64).Default("")
		t.Timestamps()
		t.Unique("workspace", "plugin_id", "tool_id")
		t.Index("workspace", "enabled")
	})
}
