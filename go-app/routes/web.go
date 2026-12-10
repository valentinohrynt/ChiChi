package routes

import (
	"net/http"
    "app/handlers/admin"
 "app/services"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)
func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/",func(r *web.Request)*web.Response{
		s:=services.From(r);if s.AdminUsername!=""&&len(s.AdminPassword)>=16{return web.Redirect("/admin")};return inertia.Render("Welcome",inertia.Props{})
	})
    secure:=route.Prefix("/admin").Middleware(web.WrapMiddleware(admin.Auth))
    secure.Get("/",admin.Dashboard)
    secure.Get("/messages/{id}",admin.Detail)
    secure.Handle("GET /messages/{id}/attachment",http.HandlerFunc(admin.Attachment))
    secure.Post("/messages/{id}/control",admin.Control)
    secure.Post("/settings",admin.Settings)
 secure.Post("/settings/probe",admin.ProbeAI)
 secure.Post("/gateways",admin.GatewaySettings)
 secure.Get("/tools",admin.ToolIndex)
 secure.Post("/tools",admin.ToolSave)
 secure.Post("/tools/discover",admin.ToolDiscover)
 secure.Post("/tools/oauth",admin.ToolOAuthBegin)
 secure.Get("/tools/oauth/callback",admin.ToolOAuthCallback)
 secure.Post("/tools/review",admin.ToolReview)
 secure.Get("/crm",admin.CRMIndex)
 secure.Post("/crm",admin.CRMSave)
 secure.Post("/crm/feedback",admin.FeedbackIssue)
 secure.Get("/workspaces",admin.Workspaces)
 secure.Post("/crm/link",admin.CRMLink)
 secure.Post("/crm/teams",admin.TeamSave)
 secure.Post("/crm/team-assignment",admin.ContactTeam)
 secure.Get("/automation",admin.AutomationIndex)
 secure.Post("/automation",admin.AutomationSave)
 secure.Get("/analytics",admin.AnalyticsIndex)
 secure.Get("/plugins",admin.Plugins)
 secure.Post("/plugins/preview",admin.PluginPreview)
 secure.Post("/plugins/import",admin.PluginImport)
 secure.Get("/campaigns",admin.CampaignIndex)
 secure.Post("/campaigns",admin.CampaignSave)
 secure.Post("/campaigns/consent",admin.CampaignConsent)
 secure.Get("/finance",admin.FinanceIndex)
 secure.Post("/finance",admin.FinanceSave)
 secure.Get("/agents",admin.AgentStudio)
 secure.Post("/agents",admin.SaveAgentStudio)
 secure.Post("/agents/documents",admin.AgentDocument)
 secure.Post("/agents/playground",admin.AgentPlayground)
 secure.Post("/agents/rollback",admin.AgentRollback)
 secure.Get("/databases",admin.Databases)
 secure.Post("/databases",admin.DatabaseAction)
 secure.Post("/databases/internal/probe",admin.InternalDatabaseProbe)
    secure.Post("/catalog",admin.Catalog)
 secure.Post("/catalog/image",admin.CatalogImage)
 secure.Post("/indexing",admin.Index)
 secure.Post("/operators",admin.Operator)
    secure.Post("/messages/{id}/media",admin.SendMedia)
    secure.Post("/messages/{id}/action",admin.Action)
 secure.Get("/social",admin.Social)
 secure.Post("/social",admin.SocialAction)
	route.Fallback(func(*web.Request)*web.Response{return web.Abort(http.StatusNotFound)})
}
