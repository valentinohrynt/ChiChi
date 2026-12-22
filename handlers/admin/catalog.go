package admin

import (
	"app/services/catalog"
	"encoding/json"
	"go.laravel.com/web"
)

func Catalog(r *web.Request) *web.Response {
	var f struct {
		Snapshot string `json:"snapshot"`
	}
	section := r.URL.Query().Get("section")
	if r.BindInto(&f) != nil || len(f.Snapshot) > 16*1024*1024 || !json.Valid([]byte(f.Snapshot)) {
		if isInertiaRequest(r) {
			return redirectWithMessage("/admin?section="+section+"&operation=failed", "error", "Invalid snapshot. No records changed.")
		}
		return web.Abort(422)
	}
	if _, _, e := catalog.Import(r, []byte(f.Snapshot)); e != nil {
		if isInertiaRequest(r) {
			return redirectWithMessage("/admin?section="+section+"&operation=failed", "error", e.Error())
		}
		return web.Text("Invalid snapshot. No records changed.").WithStatus(422)
	}
	if section == "knowledge" {
		return web.Redirect("/admin?section=knowledge&operation=saved")
	}
	return web.Redirect("/admin?section=catalog&operation=saved")
}
