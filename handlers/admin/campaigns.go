package admin

import (
	"app/services/campaigns"
	"app/services/crm"
	"app/services/operators"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"time"
)

func CampaignIndex(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	rows, targets, e := campaigns.List(r)
	if e != nil {
		return web.Abort(503)
	}
	consents, e := crm.ConsentedContacts(r)
	if e != nil {
		return web.Abort(503)
	}
	return inertia.Render("Campaigns", inertia.Props{"role": "admin", "campaigns": rows, "targets": targets, "consents": consents, "enabled": campaigns.Enabled(), "result": r.URL.Query().Get("result")})
}
func CampaignSave(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Action, ID, Name, Text, Due, Confirmation string
		Scopes                                    []string
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	var e error
	switch f.Action {
	case "create":
		due, err := time.Parse(time.RFC3339, f.Due)
		if err != nil {
			return web.Abort(422)
		}
		_, e = campaigns.Create(r, f.Name, f.Text, due, f.Scopes)
	case "approve", "cancel":
		e = campaigns.Review(r, f.ID, f.Action, f.Confirmation)
	case "reconcile":
		e = campaigns.Reconcile(r, f.ID, f.Confirmation)
	default:
		return web.Abort(422)
	}
	if e != nil {
		return web.Text(e.Error()).WithStatus(422)
	}
	return web.Redirect("/admin/campaigns?result=saved")
}
func CampaignConsent(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Scope, Evidence, Confirmation string
		Allowed                       bool
	}
	if r.BindInto(&f) != nil || f.Allowed && f.Confirmation != "CONSENTED" {
		return web.Abort(422)
	}
	if e := crm.SetCampaignConsent(r, f.Scope, f.Evidence, f.Allowed); e != nil {
		return web.Text(e.Error()).WithStatus(422)
	}
	return web.Redirect("/admin/campaigns?result=consent_updated")
}
