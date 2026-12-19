package admin

import (
	"encoding/json"
	"errors"
	"strings"

	"app/services"
	"app/services/agent/providers"
	"app/services/operators"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func providerEnabled(r *web.Request) bool {
	return services.From(r).Features.UnifiedProviderEnabled
}

func Providers(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !providerEnabled(r) {
		return inertia.Render("Providers", inertia.Props{"role": "admin", "enabled": false, "providers": []any{}, "routes": []any{}, "types": []string{}})
	}
	configs, err := providers.ListStoredForWorkspace(r, "default")
	if err != nil {
		return web.Abort(503)
	}
	routes, err := providers.ListRoutesForWorkspace(r, "default")
	if err != nil {
		return web.Abort(503)
	}
	type providerView struct {
		providers.Config
		Capabilities providers.Capabilities `json:"capabilities"`
	}
	views := make([]providerView, 0, len(configs))
	for _, cfg := range configs {
		views = append(views, providerView{Config: cfg, Capabilities: providers.CapabilitiesFor(cfg)})
	}
	return inertia.Render("Providers", inertia.Props{
		"role": "admin", "enabled": true, "providers": views, "routes": routes,
		"types":  []string{"openai", "gemini", "openrouter", "ollama", "openai_compatible"},
		"result": r.URL.Query().Get("result"),
	})
}

func ProviderSave(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !providerEnabled(r) {
		return web.Abort(404)
	}
	var f struct {
		Action        string `json:"action"`
		Snapshot      string `json:"snapshot"`
		RouteSnapshot string `json:"route_snapshot"`
		Revision      string `json:"revision"`
		ID            string `json:"id"`
		Confirmation  string `json:"confirmation"`
	}
	if r.BindInto(&f) != nil || len(f.Snapshot) > 32000 || len(f.RouteSnapshot) > 16000 {
		return web.Abort(422)
	}
	switch f.Action {
	case "save":
		var cfg providers.Config
		dec := json.NewDecoder(strings.NewReader(f.Snapshot))
		dec.DisallowUnknownFields()
		if dec.Decode(&cfg) != nil {
			return web.Text("Invalid provider JSON.").WithStatus(422)
		}
		cfg.HasKey = false
		// The administrative console manages the installation's default
		// workspace; client-provided workspace IDs are never trusted.
		cfg.Workspace = "default"
		if err := providers.SaveStored(r, cfg, f.Revision); err != nil {
			return web.Text(err.Error()).WithStatus(422)
		}
		if err := recordAudit(r, "provider.save", "provider", cfg.ID, "success", map[string]any{"type": cfg.Type, "model": cfg.Model, "enabled": cfg.Enabled}); err != nil {
			return web.Text("Provider saved but audit logging failed.").WithStatus(503)
		}
		return web.Redirect("/admin/providers?result=saved")
	case "delete":
		if f.Confirmation != "DELETE" {
			return web.Abort(422)
		}
		if err := providers.DeleteStoredForWorkspace(r, "default", f.ID, f.Revision); err != nil {
			return web.Text(err.Error()).WithStatus(422)
		}
		if err := recordAudit(r, "provider.delete", "provider", f.ID, "success", nil); err != nil {
			return web.Text("Provider deleted but audit logging failed.").WithStatus(503)
		}
		return web.Redirect("/admin/providers?result=deleted")
	case "route":
		var route providers.Route
		if err := json.Unmarshal([]byte(f.RouteSnapshot), &route); err != nil {
			return web.Text("Invalid model route JSON.").WithStatus(422)
		}
		route.Workspace = "default"
		revision := f.Revision
		if revision == "" {
			revision = route.Revision
		}
		route.Revision = ""
		if err := providers.SaveRoute(r, route, revision); err != nil {
			return web.Text(err.Error()).WithStatus(422)
		}
		if err := recordAudit(r, "model_route.save", "model_route", route.ID, "success", map[string]any{"primary": route.Primary, "fallbacks": route.Fallbacks}); err != nil {
			return web.Text("Route saved but audit logging failed.").WithStatus(503)
		}
		return web.Redirect("/admin/providers?result=route_saved")
	case "route_delete":
		if f.Confirmation != "DELETE" {
			return web.Abort(422)
		}
		if err := providers.DeleteRouteForWorkspace(r, "default", f.ID, f.Revision); err != nil {
			return web.Text(err.Error()).WithStatus(422)
		}
		if err := recordAudit(r, "model_route.delete", "model_route", f.ID, "success", nil); err != nil {
			return web.Text("Route deleted but audit logging failed.").WithStatus(503)
		}
		return web.Redirect("/admin/providers?result=route_deleted")
	case "import_legacy":
		if _, err := providers.ListStoredForWorkspace(r, "default"); err != nil {
			return web.Abort(503)
		}
		ai, _, err := services.AIConfig(r)
		if err != nil {
			return web.Text("Legacy AI configuration unavailable.").WithStatus(503)
		}
		typ := providers.TypeOpenAI
		switch ai.Provider {
		case "gemini":
			typ = providers.TypeGemini
		case "openrouter":
			typ = providers.TypeOpenRouter
		case "openai":
			typ = providers.TypeOpenAI
		default:
			return web.Text("Legacy provider is not supported by the unified registry.").WithStatus(422)
		}
		cfg := providers.Config{ID: "legacy-ai", Workspace: "default", Type: typ, DisplayName: "Imported legacy provider", Model: ai.Model, APIKey: ai.Key, TimeoutMS: 30000, Enabled: true}
		err = providers.SaveStored(r, cfg, "")
		if err == nil {
			err = providers.SaveRoute(r, providers.Route{ID: "default", Workspace: "default", Primary: "legacy-ai", MaxAttempts: 2, TotalTimeoutMS: 45000}, "")
			if err != nil {
				_ = providers.DeleteStoredForWorkspace(r, "default", cfg.ID, "")
			}
		}
		if err != nil {
			if strings.Contains(err.Error(), "stale") {
				err = errors.New("legacy-ai provider or default route already exists")
			}
			return web.Text(err.Error()).WithStatus(422)
		}
		if err := recordAudit(r, "provider.import_legacy", "provider", cfg.ID, "success", map[string]any{"type": cfg.Type, "model": cfg.Model}); err != nil {
			return web.Text("Legacy provider imported but audit logging failed.").WithStatus(503)
		}
		return web.Redirect("/admin/providers?result=legacy_imported")
	default:
		return web.Abort(422)
	}
}
