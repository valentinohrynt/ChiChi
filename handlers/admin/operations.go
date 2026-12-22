package admin

import (
	"app/services"
	"app/services/indexworker"
	"app/services/operators"
	"app/services/vector"
	"go.laravel.com/web"
	"io"
)

func Index(r *web.Request) *web.Response {
	var f struct {
		Limit int  `json:"limit"`
		Force bool `json:"force"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	if indexworker.Start(r, f.Limit, f.Force) != nil {
		return web.Redirect("/admin?section=indexing&operation=failed")
	}
	return web.Redirect("/admin?section=indexing&operation=queued")
}
func CatalogImage(r *web.Request) *web.Response {
	var f struct {
		SKU  string      `json:"sku"`
		File *web.Upload `json:"file"`
	}
	if r.BindInto(&f) != nil || f.File == nil {
		return web.Abort(422)
	}
	if f.File.Size > 5*1024*1024 {
		return web.Abort(413)
	}
	file, e := f.File.Open()
	if e != nil {
		return web.Abort(422)
	}
	defer file.Close()
	raw, e := io.ReadAll(io.LimitReader(file, 5*1024*1024+1))
	if e != nil || len(raw) > 5*1024*1024 {
		return web.Abort(413)
	}
	if vector.AttachBytes(r, f.SKU, raw) != nil {
		return redirectWithMessage("/admin?section=catalog&operation=failed", "error", "We couldn't save that product image. Check the product code and image file, then try again.")
	}
	return web.Redirect("/admin?section=catalog&operation=saved")
}
func Operator(r *web.Request) *web.Response {
	var f struct {
		Username string `json:"username"`
		Role     string `json:"role"`
		Password string `json:"password"`
		Action   string `json:"action"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	if f.Username == services.From(r).AdminUsername || f.Action != "save" && f.Action != "disable" {
		return web.Abort(422)
	}
	if e := operators.Set(r, f.Username, f.Role, f.Password, f.Action == "disable"); e != nil {
		return redirectWithMessage("/admin?section=security&operation=failed", "error", e.Error())
	}
	action := "operator.create"
	if f.Action == "disable" {
		action = "operator.disable"
	}
	if err := recordAudit(r, action, "operator", f.Username, "success", map[string]any{"role": f.Role}); err != nil {
		return web.Text("Operator updated but audit logging failed.").WithStatus(503)
	}
	return web.Redirect("/admin?section=security&operation=saved")
}
