package admin

import (
	"errors"
	"net/url"

	"app/services"
	"app/services/operators"
	"go.laravel.com/web"
)

// SaveFeatures toggles dashboard-managed feature flags. Only values that
// differ from .env defaults are stored in the encrypted settings table.
func SaveFeatures(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Flags    map[string]bool `json:"flags"`
		Revision string          `json:"revision"`
	}
	if r.BindInto(&f) != nil || len(f.Flags) == 0 || len(f.Flags) > 64 || len(f.Revision) > 64 {
		return web.Abort(422)
	}
	before, err := services.LoadFeatureState(r)
	if err != nil {
		return web.Abort(503)
	}
	if err := services.SaveFeatures(r, f.Flags, f.Revision); err != nil {
		reason := "failed"
		switch {
		case errors.Is(err, services.ErrFeatureFlagsLocked):
			reason = "locked"
		case errors.Is(err, services.ErrFeatureFlagsRevision):
			reason = "stale"
		case errors.Is(err, services.ErrFeatureFlagsBusy):
			reason = "busy"
		}
		var dependency *services.FeatureDependencyError
		if errors.As(err, &dependency) {
			reason = "dependency"
		}
		return web.Redirect("/admin?section=configuration&features=" + reason + "&features_error=" + url.QueryEscape(err.Error()))
	}
	after, err := services.LoadFeatureState(r)
	if err != nil {
		return web.Text("Feature flags saved but could not be reloaded.").WithStatus(503)
	}
	for _, def := range services.FeatureFlagDefs {
		previous := services.FeatureFlagEnabled(before.Flags, def.Key)
		next := services.FeatureFlagEnabled(after.Flags, def.Key)
		if previous == next {
			continue
		}
		if err := recordAudit(r, "feature_flag.update", "feature_flag", def.Key, "success", map[string]any{
			"enabled": next, "previous": previous, "source": "dashboard",
		}); err != nil {
			return web.Text("Feature flags saved but audit logging failed.").WithStatus(503)
		}
	}
	return web.Redirect("/admin?section=configuration&features=ok")
}
