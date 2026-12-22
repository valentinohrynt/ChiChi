package admin

import (
	"net/url"
	"strings"

	"go.laravel.com/web"
)

func isInertiaRequest(r *web.Request) bool {
	return r.Header.Get("X-Inertia") != ""
}

func redirectWithMessage(path, key, value string) *web.Response {
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return web.Redirect(path + separator + key + "=" + url.QueryEscape(value))
}
