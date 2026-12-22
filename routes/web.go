package routes

import (
	"net/http"

	"app/handlers/admin"
	"app/services"
	"app/services/requestlimits"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", func(r *web.Request) *web.Response {
		s := services.From(r)
		if s.AdminUsername != "" && len(s.AdminPassword) >= 16 {
			return web.Redirect("/admin")
		}
		return inertia.Render("Welcome", inertia.Props{})
	})
	secure := route.Prefix("/admin").Middleware(
		middleware.Throttle{Limit: requestlimits.AdminRequests, Bucket: "admin"},
		admin.AuthFailureLimit(),
		web.WrapMiddleware(admin.Auth),
	)
	secure.Get("/", admin.Dashboard)
	secure.Get("/messages/{id}", admin.Detail)
	secure.Handle("GET /messages/{id}/attachment", http.HandlerFunc(admin.Attachment))
	secure.Post("/messages/{id}/control", admin.Control)
	secure.Post("/messages/{id}/retry", admin.RetryMessage)
	secure.Post("/settings", admin.Settings)
	secure.Post("/settings/probe", admin.ProbeAI)
	secure.Post("/gateways", admin.GatewaySettings)
	secure.Get("/tools", admin.ToolIndex)
	secure.Post("/tools", admin.ToolSave)
	secure.Post("/tools/discover", admin.ToolDiscover)
	secure.Post("/tools/oauth", admin.ToolOAuthBegin)
	secure.Get("/tools/oauth/callback", admin.ToolOAuthCallback)
	secure.Post("/tools/review", admin.ToolReview)
	secure.Get("/crm", admin.CRMIndex)
	secure.Post("/crm", admin.CRMSave)
	secure.Post("/crm/feedback", admin.FeedbackIssue)
	secure.Get("/crm/advanced", admin.CRMAdvancedIndex)
	secure.Post("/crm/advanced", admin.CRMAdvancedAction)
	secure.Post("/crm/copilot", admin.CRMCopilot)
	secure.Get("/workspaces", admin.Workspaces)
	secure.Post("/crm/link", admin.CRMLink)
	secure.Post("/crm/teams", admin.TeamSave)
	secure.Post("/crm/team-assignment", admin.ContactTeam)
	secure.Get("/automation", admin.AutomationIndex)
	secure.Post("/automation", admin.AutomationSave)
	secure.Get("/analytics", admin.AnalyticsIndex)
	secure.Get("/plugins", admin.Plugins)
	secure.Post("/plugins/preview", admin.PluginPreview)
	secure.Post("/plugins/import", admin.PluginImport)
	secure.Post("/plugins/action", admin.PluginAction)
	secure.Get("/campaigns", admin.CampaignIndex)
	secure.Post("/campaigns", admin.CampaignSave)
	secure.Post("/campaigns/consent", admin.CampaignConsent)
	secure.Get("/finance", admin.FinanceIndex)
	secure.Post("/finance", admin.FinanceSave)
	secure.Get("/agents", admin.AgentStudio)
	secure.Post("/agents", admin.SaveAgentStudio)
	secure.Post("/agents/documents", admin.AgentDocument)
	secure.Post("/agents/playground", admin.AgentPlayground)
	secure.Post("/agents/rollback", admin.AgentRollback)
	secure.Get("/databases", admin.Databases)
	secure.Post("/databases", admin.DatabaseAction)
	secure.Post("/databases/internal/probe", admin.InternalDatabaseProbe)
	secure.Post("/catalog", admin.Catalog)
	secure.Post("/catalog/image", admin.CatalogImage)
	secure.Post("/indexing", admin.Index)
	secure.Get("/workflows", admin.WorkflowStudio)
	secure.Get("/workflows/detail", admin.WorkflowDetail)
	secure.Get("/workflows/run", admin.WorkflowDebug)
	secure.Get("/workflows/export", admin.WorkflowExport)
	secure.Post("/workflows", admin.WorkflowSave)
	secure.Post("/workflows/run", admin.WorkflowRun)
	secure.Post("/workflows/approvals", admin.WorkflowApproval)
	secure.Get("/providers", admin.Providers)
	secure.Post("/providers", admin.ProviderSave)
	secure.Get("/observability", admin.ObservabilityIndex)
	secure.Get("/evaluations", admin.EvaluationsIndex)
	secure.Post("/evaluations", admin.EvaluationSave)
	secure.Post("/evaluations/run", admin.EvaluationRun)
	secure.Post("/evaluations/reviews", admin.EvaluationReview)
	secure.Get("/mcp", admin.MCPIndex)
	secure.Post("/mcp", admin.MCPSave)
	secure.Get("/audio", admin.AudioIndex)
	secure.Post("/audio/tts", admin.AudioSynthesize)
	secure.Post("/audio/transcribe", admin.AudioTranscribe)
	secure.Get("/payments", admin.PaymentsIndex)
	secure.Post("/payments/action", admin.PaymentsAction)
	secure.Get("/booking", admin.BookingIndex)
	secure.Post("/booking", admin.BookingAction)
	secure.Get("/retrieval", admin.RetrievalIndex)
	secure.Post("/retrieval", admin.RetrievalAction)
	secure.Post("/operators", admin.Operator)
	secure.Post("/features", admin.SaveFeatures)
	secure.Get("/onboarding", admin.OnboardingPage)
	secure.Post("/onboarding", admin.OnboardingAction)
	secure.Post("/business-profile", admin.BusinessProfileSave)
	secure.Post("/channels/test", admin.ChannelTest)
	secure.Post("/channels/auto-pair", admin.ChannelAutoPair)
	secure.Post("/messages/{id}/media", admin.SendMedia)
	secure.Post("/messages/{id}/action", admin.Action)
	secure.Get("/social", admin.Social)
	secure.Post("/social", admin.SocialAction)
	route.Fallback(func(*web.Request) *web.Response { return web.Abort(http.StatusNotFound) })
}
