package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)
func API(route *routing.Router,cfg *config.Config){
	route.Get("/version",func(*web.Request)*web.Response{
		return web.JSON(map[string]any{"application":"ChiChi","engine":"laravel-go","framework":laravel.Version,"phase":"foundation","live_messaging":false})
	})
}
