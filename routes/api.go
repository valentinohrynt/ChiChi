package routes

import (
	"context"
	"net/http"
	"time"

	"app/services"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", func(r *web.Request) *web.Response {
		svc := services.From(r)
		return web.JSON(map[string]any{
			"application":              "ChiChi",
			"engine":                   "laravel-go",
			"framework":                laravel.Version,
			"live_messaging":           svc.LiveEnabled,
			"inbound_enabled":          svc.InboundEnabled,
			"auto_reply_enabled":       svc.AutoReplyEnabled,
			"automatic_replies_active": svc.AutomaticRepliesEnabled(),
			"outbound_sending_enabled": svc.LiveEnabled && !svc.GatewayConfigInvalid,
			"operating_mode":           svc.OperatingMode(),
		})
	})
	route.Get("/health/live", func(r *web.Request) *web.Response {
		return web.JSON(map[string]any{"status": "alive"}).WithHeader("Cache-Control", "no-store")
	})
	route.Get("/health/ready", func(r *web.Request) *web.Response {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if _, err := db.SelectOne[int64](ctx, "select 1"); err != nil {
			return web.JSON(map[string]any{
				"status": "not_ready",
				"checks": map[string]string{"database": "unavailable"},
			}).WithStatus(http.StatusServiceUnavailable).WithHeader("Cache-Control", "no-store")
		}
		return web.JSON(map[string]any{
			"status": "ready",
			"checks": map[string]string{"database": "ok"},
		}).WithHeader("Cache-Control", "no-store")
	})
}
