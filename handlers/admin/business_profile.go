package admin

import (
	"strings"

	"app/services"
	"app/services/operators"
	"go.laravel.com/web"
)

func workspaceBusinessName(r *web.Request) string {
	if profile, _, err := services.LoadBusinessProfile(r); err == nil && strings.TrimSpace(profile.Name) != "" {
		return profile.Name
	}
	if ai, _, err := services.AIConfig(r); err == nil && strings.TrimSpace(ai.Business) != "" {
		return ai.Business
	}
	return ""
}

func BusinessProfileSave(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Name        string `json:"name"`
		Category    string `json:"category"`
		Description string `json:"description"`
		Language    string `json:"language"`
		Timezone    string `json:"timezone"`
		Revision    string `json:"revision"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	profile := services.BusinessProfile{Name: f.Name, Category: f.Category, Description: f.Description, Language: f.Language, Timezone: f.Timezone}
	if err := services.SaveBusinessProfile(r, profile, f.Revision); err != nil {
		if isInertiaRequest(r) {
			return redirectWithMessage("/admin?section=company&operation=failed", "error", err.Error())
		}
		return web.Text(err.Error()).WithStatus(422)
	}
	if err := recordAudit(r, "business_profile.update", "business_profile", "default", "success", map[string]any{"name": f.Name}); err != nil {
		return web.Text("Business profile saved but audit logging failed.").WithStatus(503)
	}
	return web.Redirect("/admin?section=company&operation=saved")
}
