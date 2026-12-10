package routes
import (
	"net/http"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"app/handlers/webhooks"
)
func Webhooks(route *routing.Router,cfg *config.Config){
	route.Handle("POST /api/webhooks/{gateway}",http.HandlerFunc(webhooks.Receive))
 route.Handle("GET /feedback/{token}",http.HandlerFunc(webhooks.Feedback))
 route.Handle("POST /feedback/{token}",http.HandlerFunc(webhooks.Feedback))
}
