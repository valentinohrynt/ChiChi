package feature_test

import (
	"strings"
	"testing"

	"app/services/agent"
	"app/services/integrations"
	"app/services/observability"
	"app/tests"

	"go.laravel.com/db"
)

func TestPluginInstallationLifecycleAuditAndGuards(t *testing.T) {
	client := tests.New(t, adminEnv(nil))
	ctx := client.Context()
	auth := client.WithoutRedirects().WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	importBody := map[string]any{
		"plugin_id": "stock_example", "tool_id": "example_stock", "new_id": "stock_lookup", "confirmation": "IMPORT",
	}
	auth.PostJSON("/admin/plugins/import", importBody).AssertStatus(302)
	installations, err := integrations.ListPluginInstallations(ctx, "default")
	if err != nil || len(installations) != 1 || installations[0].PluginID != "stock_example" || installations[0].ToolID != "stock_lookup" || installations[0].Enabled || installations[0].ManifestHash == "" || installations[0].InstalledBy != "admin" {
		t.Fatalf("plugin installation: %v %#v", err, installations)
	}
	installID := installations[0].ID
	if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_custom_tools where id=? and enabled=?", "stock_lookup", false); err != nil || count != 1 {
		t.Fatalf("installed tool not persisted disabled: %v %d", err, count)
	}
	// Invalid confirmation, duplicate tool IDs and unknown plugins are rejected.
	auth.PostJSON("/admin/plugins/import", map[string]any{"plugin_id": "stock_example", "tool_id": "example_stock", "new_id": "other_tool", "confirmation": "yes"}).AssertStatus(422)
	auth.PostJSON("/admin/plugins/import", importBody).AssertStatus(422)
	auth.PostJSON("/admin/plugins/import", map[string]any{"plugin_id": "missing_plugin", "tool_id": "x", "new_id": "other_tool", "confirmation": "IMPORT"}).AssertStatus(422)

	// Enable, verify tool state, and require disabling before uninstall.
	res := auth.PostJSON("/admin/plugins/action", map[string]any{"action": "enable", "id": installID})
	res.AssertStatus(200)
	if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_custom_tools where id=? and enabled=?", "stock_lookup", true); err != nil || count != 1 {
		t.Fatalf("enabled plugin tool state: %v %d", err, count)
	}
	auth.PostJSON("/admin/plugins/action", map[string]any{"action": "uninstall", "id": installID, "confirmation": "UNINSTALL"}).AssertStatus(422)
	auth.PostJSON("/admin/plugins/action", map[string]any{"action": "disable", "id": installID}).AssertStatus(200)
	// Uninstall requires explicit confirmation.
	auth.PostJSON("/admin/plugins/action", map[string]any{"action": "uninstall", "id": installID, "confirmation": "yes"}).AssertStatus(422)

	// A tool assigned to an agent cannot be uninstalled.
	if err := agent.SaveStudio(ctx, agent.StudioConfig{
		Default: "support",
		Agents:  []agent.Profile{{ID: "support", Name: "Support", CustomTools: []string{"stock_lookup"}}},
	}, "env"); err != nil {
		t.Fatal(err)
	}
	res = auth.PostJSON("/admin/plugins/action", map[string]any{"action": "uninstall", "id": installID, "confirmation": "UNINSTALL"})
	res.AssertStatus(409)
	studio, rev, err := agent.LoadStudio(ctx)
	if err != nil {
		t.Fatal(err)
	}
	studio.Agents[0].CustomTools = nil
	if err := agent.SaveStudio(ctx, studio, rev); err != nil {
		t.Fatal(err)
	}
	res = auth.PostJSON("/admin/plugins/action", map[string]any{"action": "uninstall", "id": installID, "confirmation": "UNINSTALL"})
	res.AssertStatus(200)
	if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_custom_tools where id=?", "stock_lookup"); err != nil || count != 0 {
		t.Fatalf("installed tool not removed: %v %d", err, count)
	}
	if items, err := integrations.ListPluginInstallations(ctx, "default"); err != nil || len(items) != 0 {
		t.Fatalf("installation not removed: %v %#v", err, items)
	}
	if other, err := integrations.ListPluginInstallations(ctx, "other"); err != nil || len(other) != 0 {
		t.Fatalf("cross-workspace plugin listing: %v %#v", err, other)
	}
	if _, err := integrations.SetPluginInstallationEnabled(ctx, "other", installID, true); err == nil {
		t.Fatal("cross-workspace plugin enable succeeded")
	}
	// Every lifecycle mutation is audit logged.
	audit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Limit: 30})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, event := range audit {
		found[event.Action] = true
	}
	for _, want := range []string{"plugin.install", "plugin.enable", "plugin.disable", "plugin.uninstall"} {
		if !found[want] {
			t.Fatalf("missing plugin audit action %s in %#v", want, found)
		}
	}
	if !strings.Contains(res.Body, `"deleted":true`) {
		t.Fatalf("uninstall response: %s", res.Body)
	}
}
