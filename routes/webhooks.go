package routes
import (
	"net/http"
	"app/handlers/mcp"
	paymentwebhook "app/handlers/payments"
	webchat "app/handlers/webchat"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"app/handlers/webhooks"
)
func Webhooks(route *routing.Router,cfg *config.Config){
	route.Handle("POST /api/webhooks/{gateway}",http.HandlerFunc(webhooks.Receive))
 route.Handle("GET /feedback/{token}",http.HandlerFunc(webhooks.Feedback))
 route.Handle("POST /feedback/{token}",http.HandlerFunc(webhooks.Feedback))
 route.Handle("GET /widget/chichi-webchat.js",http.HandlerFunc(webchat.Widget))
 route.Handle("POST /api/webchat/session",http.HandlerFunc(webchat.Session))
 route.Handle("OPTIONS /api/webchat/session",http.HandlerFunc(webchat.Session))
 route.Handle("GET /api/webchat/messages",http.HandlerFunc(webchat.Messages))
 route.Handle("POST /api/webchat/messages",http.HandlerFunc(webchat.Messages))
 route.Handle("OPTIONS /api/webchat/messages",http.HandlerFunc(webchat.Messages))
 route.Handle("GET /api/webchat/stream",http.HandlerFunc(webchat.Stream))
 route.Handle("OPTIONS /api/webchat/stream",http.HandlerFunc(webchat.Stream))
 route.Handle("POST /api/mcp",http.HandlerFunc(mcp.Endpoint))
 route.Handle("POST /api/payments/stripe/webhook",http.HandlerFunc(paymentwebhook.StripeWebhook))
}
