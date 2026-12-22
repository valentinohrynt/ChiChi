package admin

import (
	"app/services"
	"app/services/datasource"
	"app/services/internaldb"
	"app/services/operators"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"strings"
	"time"
)

func Databases(r *web.Request) *web.Response {
	entries, e := datasource.Entries(r)
	if e != nil {
		return web.Abort(503)
	}
	// Only display the scheme, never the DSN, host, or credentials of the internal store.
	driver := strings.SplitN(services.From(r).InternalDriver, ":", 2)[0]
	if driver == "" {
		driver = "configured at startup"
	}
	started := time.Now()
	n, e := db.SelectOne[int64](r, "select 1")
	healthy := e == nil && n == 1
	latency := time.Since(started).Milliseconds()
	views := []datasource.View{}
	inspect := r.URL.Query().Get("inspect")
	inspection := ""
	if inspect != "" {
		_, c, e := datasource.Get(r, inspect)
		if e == nil {
			views, e = c.Discover(r)
		}
		if e != nil {
			inspection = "failed"
		} else {
			inspection = "ok"
		}
	}
	return inertia.Render("Databases", inertia.Props{"role": operators.Role(r), "entries": entries, "internal_driver": driver, "internal_healthy": healthy, "internal_ms": latency, "views": views, "inspect": inspect, "inspection": inspection, "result": r.URL.Query().Get("result"), "internal_probe": r.URL.Query().Get("internal_probe")})
}
func DatabaseAction(r *web.Request) *web.Response {
	var f struct {
		ID       string            `json:"id"`
		Revision string            `json:"revision"`
		Action   string            `json:"action"`
		Config   datasource.Config `json:"config"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	var e error
	result := "saved"
	switch f.Action {
	case "save":
		e = datasource.Save(r, f.ID, f.Revision, f.Config)
	case "test":
		_, c, x := datasource.Get(r, f.ID)
		e = x
		if e == nil {
			e = c.Test(r)
		}
		result = "tested"
	case "sync":
		e = datasource.Enqueue(r, f.ID)
		result = "queued"
	case "images":
		e = datasource.EnqueueImages(r, f.ID)
		result = "images_queued"
	case "disable":
		e = datasource.Disable(r, f.ID, f.Revision)
		result = "disabled"
	case "test_candidate":
		e = f.Config.Test(r)
		result = "tested"
	default:
		return web.Abort(422)
	}
	if e != nil {
		result = "failed"
	}
	outcome := "success"
	if e != nil {
		outcome = "failure"
	}
	if ae := recordAudit(r, "database."+f.Action, "database_connection", f.ID, outcome, map[string]any{"result": result}); ae != nil && e == nil {
		return web.Text("Database action completed but audit logging failed.").WithStatus(503)
	}
	return web.Redirect("/admin/databases?result=" + result)
}

func InternalDatabaseProbe(r *web.Request) *web.Response {
	var c internaldb.Candidate
	if r.BindInto(&c) != nil {
		return web.Abort(422)
	}
	result := "ok"
	if c.Test(r) != nil {
		result = "failed"
	} else if c.Driver == "sqlite" {
		result = "filename_valid"
	}
	return web.Redirect("/admin/databases?internal_probe=" + result)
}
