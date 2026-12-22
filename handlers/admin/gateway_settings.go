package admin

import (
	"net/url"

	"app/services"
	"app/services/gateways"
	"go.laravel.com/web"
	"strings"
)

func GatewaySettings(r *web.Request) *web.Response {
	var f struct {
		ID         string              `json:"id"`
		Revision   string              `json:"revision"`
		Connection gateways.Connection `json:"connection"`
		Return     string              `json:"return"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	clean := func(items []string) []string {
		out := []string{}
		for _, v := range items {
			if v = strings.TrimSpace(v); v != "" {
				out = append(out, v)
			}
		}
		return out
	}
	f.Connection.Allowed = clean(f.Connection.Allowed)
	f.Connection.Blocked = clean(f.Connection.Blocked)
	target := func(result string, errText string) *web.Response {
		base := "/admin?section=gateways"
		if f.Return == "onboarding" {
			base = "/admin/onboarding?step=3"
		}
		query := base + "&gateway_save=" + result
		if errText != "" {
			query += "&gateway_error=" + url.QueryEscape(errText)
		}
		return web.Redirect(query)
	}
	if err := services.SaveGateway(r, f.ID, f.Connection, f.Revision); err != nil {
		return target("failed", err.Error())
	}
	if err := recordAudit(r, "gateway.save", "gateway", f.ID, "success", map[string]any{"type": f.Connection.Type, "enabled": f.Connection.Enabled, "url": f.Connection.URL}); err != nil {
		return web.Text("Gateway saved but audit logging failed.").WithStatus(503)
	}
	return target("ok", "")
}
