package routes

import (
	"net/http"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)
func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/",func(r *web.Request)*web.Response{
		return inertia.Render("Welcome",inertia.Props{})
	})
	route.Fallback(func(*web.Request)*web.Response{return web.Abort(http.StatusNotFound)})
}
