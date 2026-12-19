package admin

import (
	"app/services/agent"
	"app/services/integrations"
	"app/services/operators"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func Plugins(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	items, err := integrations.PluginCatalog()
	if err != nil {
		return web.Text("Invalid host plugin catalog.").WithStatus(422)
	}
	installations, err := integrations.ListPluginInstallations(r, "default")
	if err != nil {
		return web.Abort(503)
	}
	return inertia.Render("Plugins", inertia.Props{
		"role": "admin", "plugins": items, "installations": installations,
		"result": r.URL.Query().Get("result"),
	})
}

func PluginPreview(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Manifest string `json:"manifest"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	manifest, err := integrations.ParsePlugin(f.Manifest)
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
	}
	return web.JSON(manifest)
}

func PluginImport(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Manifest     string `json:"manifest"`
		PluginID     string `json:"plugin_id"`
		ToolID       string `json:"tool_id"`
		NewID        string `json:"new_id"`
		Confirmation string `json:"confirmation"`
	}
	if r.BindInto(&f) != nil || f.Confirmation != "IMPORT" {
		return web.Abort(422)
	}
	var manifest integrations.PluginManifest
	var err error
	if f.Manifest != "" {
		manifest, err = integrations.ParsePlugin(f.Manifest)
	} else {
		items, catalogErr := integrations.PluginCatalog()
		if catalogErr != nil {
			return web.Abort(422)
		}
		for _, item := range items {
			if item.ID == f.PluginID {
				manifest = item
				break
			}
		}
	}
	if err == nil {
		_, err = integrations.InstallPluginTool(r, "default", manifest, f.ToolID, f.NewID, operators.Username(r))
	}
	if err != nil {
		return web.Text(err.Error()).WithStatus(422)
	}
	if err := recordAudit(r, "plugin.install", "plugin_installation", manifest.ID, "success", map[string]any{
		"version": manifest.Version, "tool_id": f.NewID, "tool_kind": "declarative_disabled_draft",
	}); err != nil {
		return web.Text("Plugin tool imported but audit logging failed.").WithStatus(503)
	}
	return web.Redirect("/admin/plugins?result=disabled_draft_imported")
}

func PluginAction(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Action       string `json:"action"`
		ID           string `json:"id"`
		Confirmation string `json:"confirmation"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	switch f.Action {
	case "enable", "disable":
		enabled := f.Action == "enable"
		installation, err := integrations.SetPluginInstallationEnabled(r, "default", f.ID, enabled)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if err := recordAudit(r, "plugin."+f.Action, "plugin_installation", installation.ID, "success", map[string]any{
			"plugin_id": installation.PluginID, "tool_id": installation.ToolID, "enabled": enabled,
		}); err != nil {
			return web.JSON(map[string]any{"error": "Plugin state changed but audit logging failed.", "installation": installation}).WithStatus(503)
		}
		return web.JSON(map[string]any{"installation": installation})
	case "uninstall":
		if f.Confirmation != "UNINSTALL" {
			return web.JSON(map[string]string{"error": "Type UNINSTALL confirmation to remove the installed plugin tool."}).WithStatus(422)
		}
		installation, err := integrations.GetPluginInstallation(r, "default", f.ID)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(404)
		}
		studio, _, err := agent.LoadStudio(r)
		if err != nil {
			return web.JSON(map[string]string{"error": "Agent Studio unavailable."}).WithStatus(503)
		}
		for _, profile := range studio.Agents {
			for _, toolID := range profile.CustomTools {
				if toolID == installation.ToolID {
					return web.JSON(map[string]string{"error": "Plugin tool is assigned to agent " + profile.ID + "; remove the assignment first."}).WithStatus(409)
				}
			}
		}
		if err := integrations.DeletePluginInstallation(r, "default", f.ID); err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if err := recordAudit(r, "plugin.uninstall", "plugin_installation", installation.ID, "success", map[string]any{
			"plugin_id": installation.PluginID, "tool_id": installation.ToolID,
		}); err != nil {
			return web.JSON(map[string]string{"error": "Plugin uninstalled but audit logging failed."}).WithStatus(503)
		}
		return web.JSON(map[string]any{"deleted": true})
	default:
		return web.JSON(map[string]string{"error": "Unsupported plugin action."}).WithStatus(422)
	}
}
