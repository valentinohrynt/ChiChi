package admin

import (
	"app/services/gateways"
	"app/services/inbox"
	"go.laravel.com/web"
	"io"
	"strconv"
)

func RetryMessage(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return web.JSON(map[string]string{"error": "Conversation not found."}).WithStatus(404)
	}
	var f struct {
		Confirm bool `json:"confirm"`
	}
	if r.BindInto(&f) != nil {
		return web.JSON(map[string]string{"error": "Invalid retry request."}).WithStatus(422)
	}
	if err := inbox.Retry(r, id, f.Confirm); err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(409)
	}
	_ = recordAudit(r, "message.retry", "conversation", strconv.FormatInt(id, 10), "success", map[string]any{"confirmed": f.Confirm})
	return web.JSON(map[string]any{"ok": true, "status": "queued"})
}

func SendMedia(r *web.Request) *web.Response {
	id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if e != nil {
		return web.Abort(404)
	}
	var f struct {
		Kind string      `json:"kind"`
		Key  string      `json:"key"`
		File *web.Upload `json:"file"`
	}
	if r.BindInto(&f) != nil || f.File == nil {
		return web.Abort(422)
	}
	if f.File.Size > 4*1024*1024 {
		return web.Abort(413)
	}
	file, e := f.File.Open()
	if e != nil {
		return web.Abort(422)
	}
	defer file.Close()
	b, e := io.ReadAll(io.LimitReader(file, 4*1024*1024+1))
	if e != nil || len(b) > 4*1024*1024 {
		return web.Abort(413)
	}
	a, e := gateways.ValidateAttachment(b, f.Kind)
	if e != nil || a.Kind == "document" {
		return web.Abort(422)
	}
	if inbox.SendMedia(r, id, f.Key, a) != nil {
		return web.Text("Media unavailable or uncertain. Check the conversation before repeating.").WithStatus(409)
	}
	return web.Redirect("/admin/messages/" + strconv.FormatInt(id, 10))
}
func Action(r *web.Request) *web.Response {
	id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if e != nil {
		return web.Abort(404)
	}
	var f struct {
		Action string `json:"action"`
		Value  string `json:"value"`
		Key    string `json:"key"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	if f.Action == "review_media" {
		e = inbox.ReviewMedia(r, id, f.Key, f.Value)
	} else {
		e = inbox.Action(r, id, f.Action, f.Value)
	}
	if e != nil {
		return web.Text("Action unavailable or unconfirmed.").WithStatus(409)
	}
	return web.Redirect("/admin/messages/" + strconv.FormatInt(id, 10))
}
