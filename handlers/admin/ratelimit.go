package admin

import (
	"net/http"

	"app/services/requestlimits"
	"go.laravel.com/rate"
	"go.laravel.com/web"
)

// AuthFailureLimit blocks repeated failed administrator Basic-auth attempts
// per client IP. Successful requests clear the failure counter; requests with
// no Authorization header (the browser's initial Basic-auth challenge) do not
// count as failures.
func AuthFailureLimit() web.Middleware {
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		key := "chichi:admin-auth-fail:" + r.IP()
		if _, err := rate.Check(r, key, requestlimits.AdminAuthFailures); err != nil {
			return web.Fail(err)
		}
		res := next(r)
		switch {
		case res != nil && res.Status == http.StatusUnauthorized && r.Header.Get("Authorization") != "":
			_ = rate.Hit(r, key, requestlimits.AdminAuthFailures)
		case res != nil && res.Status >= 200 && res.Status < 400:
			_ = rate.Clear(r, key)
		}
		return res
	})
}
