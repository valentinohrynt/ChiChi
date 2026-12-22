package admin

import (
	"app/services"
	"app/services/gateways"
	"app/services/operators"
	"app/services/social"
	"encoding/json"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func Social(r *web.Request) *web.Response {
	rows, e := db.Select[social.CommentRow](r, "select * from chichi_social_comments order by id desc limit 50")
	if e != nil {
		return web.Abort(503)
	}
	comments := []map[string]any{}
	for _, row := range rows {
		raw, e := crypt.DecryptString(r, row.Ciphertext)
		if e != nil {
			return web.Abort(503)
		}
		var p gateways.Comment
		if json.Unmarshal([]byte(raw), &p) != nil {
			return web.Abort(503)
		}
		comments = append(comments, map[string]any{"id": row.ID, "gateway": row.GatewayID, "body": p.Body, "post": p.PostID})
	}
	actions, e := db.Select[social.Action](r, "select * from chichi_social_actions order by created_at desc limit 50")
	if e != nil {
		return web.Abort(503)
	}
	drafts := []map[string]any{}
	for _, a := range actions {
		body, e := crypt.DecryptString(r, a.Ciphertext)
		if e != nil {
			return web.Abort(503)
		}
		drafts = append(drafts, map[string]any{"id": a.ID, "gateway": a.GatewayID, "kind": a.Kind, "body": body, "status": a.Status, "comment_id": a.CommentID})
	}
	available := []map[string]any{}
	for id, c := range services.From(r).Gateways {
		if c.SocialPath("publish") != "" || c.SocialPath("reply") != "" {
			available = append(available, map[string]any{"id": id, "publish": c.SocialPath("publish") != "", "reply": c.SocialPath("reply") != ""})
		}
	}
	return inertia.Render("Social", inertia.Props{"role": operators.Role(r), "comments": comments, "actions": drafts, "gateways": available})
}
func SocialAction(r *web.Request) *web.Response {
	var f struct {
		Action, ID, Gateway, Kind, Body string
		CommentID                       *int64 `json:"comment_id"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	var e error
	switch f.Action {
	case "draft":
		user, _, _ := r.BasicAuth()
		e = social.Draft(r, f.Gateway, f.Kind, f.Body, user, f.CommentID)
	case "approve":
		e = social.Approve(r, f.ID)
	default:
		return web.Abort(422)
	}
	if e != nil {
		return web.Text("Social action rejected or unconfirmed.").WithStatus(409)
	}
	return web.Redirect("/admin/social")
}
