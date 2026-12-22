package routes

import (
	"net/http"

	"app/handlers/mcp"
	paymentwebhook "app/handlers/payments"
	webchat "app/handlers/webchat"
	"app/handlers/webhooks"
	"app/services/requestlimits"
	"app/services/requestlog"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
)

func Webhooks(route *routing.Router, cfg *config.Config) {
	route.Handle("POST /api/webhooks/{gateway}", requestlog.Wrap("/api/webhooks/{gateway}", http.HandlerFunc(webhooks.Receive)))
	route.Handle("GET /feedback/{token}", requestlog.Wrap("/feedback/{token}", http.HandlerFunc(webhooks.Feedback)))
	route.Handle("POST /feedback/{token}", requestlog.Wrap("/feedback/{token}", http.HandlerFunc(webhooks.Feedback)))
	route.Handle("GET /widget/chichi-webchat.js", http.HandlerFunc(webchat.Widget))
	webchatSession := route.Middleware(middleware.Throttle{Limit: requestlimits.WebChatSession, Bucket: "webchat-session"})
	webchatSession.Handle("POST /api/webchat/session", requestlog.Wrap("/api/webchat/session", http.HandlerFunc(webchat.Session)))
	webchatSession.Handle("OPTIONS /api/webchat/session", requestlog.Wrap("/api/webchat/session", http.HandlerFunc(webchat.Session)))
	webchatMessages := route.Middleware(middleware.Throttle{Limit: requestlimits.WebChatMessages, Bucket: "webchat-messages"})
	webchatMessages.Handle("GET /api/webchat/messages", requestlog.Wrap("/api/webchat/messages", http.HandlerFunc(webchat.Messages)))
	webchatMessages.Handle("POST /api/webchat/messages", requestlog.Wrap("/api/webchat/messages", http.HandlerFunc(webchat.Messages)))
	webchatMessages.Handle("OPTIONS /api/webchat/messages", requestlog.Wrap("/api/webchat/messages", http.HandlerFunc(webchat.Messages)))
	webchatStream := route.Middleware(middleware.Throttle{Limit: requestlimits.WebChatStream, Bucket: "webchat-stream"})
	webchatStream.Handle("GET /api/webchat/stream", requestlog.Wrap("/api/webchat/stream", http.HandlerFunc(webchat.Stream)))
	webchatStream.Handle("OPTIONS /api/webchat/stream", requestlog.Wrap("/api/webchat/stream", http.HandlerFunc(webchat.Stream)))
	route.Middleware(middleware.Throttle{Limit: requestlimits.MCPRequests, Bucket: "mcp-http"}).
		Handle("POST /api/mcp", requestlog.Wrap("/api/mcp", http.HandlerFunc(mcp.Endpoint)))
	route.Handle("POST /api/payments/stripe/webhook", requestlog.Wrap("/api/payments/stripe/webhook", http.HandlerFunc(paymentwebhook.StripeWebhook)))
}
