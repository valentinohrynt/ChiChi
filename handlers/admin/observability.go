package admin

import (
	"strings"
	"time"

	"app/services"
	"app/services/observability"
	"app/services/operators"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func ObservabilityIndex(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !services.From(r).Features.OpenTelemetryEnabled {
		return inertia.Render("Observability", inertia.Props{"role": "admin", "enabled": false})
	}
	now := time.Now().UTC()
	from := now.Add(-7 * 24 * time.Hour)
	usage, err := observability.UsageByModel(r, "default", from, now)
	if err != nil {
		return web.Abort(503)
	}
	performance, err := observability.Performance(r, "default", from, now)
	if err != nil {
		return web.Abort(503)
	}
	agents, err := observability.Breakdown(r, "default", "agent", from, now)
	if err != nil {
		return web.Abort(503)
	}
	workflows, err := observability.Breakdown(r, "default", "workflow", from, now)
	if err != nil {
		return web.Abort(503)
	}
	audit, err := observability.ListAudit(r, observability.AuditFilter{Workspace: "default", Limit: 100})
	if err != nil {
		return web.Abort(503)
	}
	traceID := strings.TrimSpace(r.URL.Query().Get("trace"))
	runID := strings.TrimSpace(r.URL.Query().Get("run"))
	var traces []observability.Trace
	if traceID != "" {
		traces, err = observability.ListTrace(r, "default", traceID)
	} else if runID != "" {
		traces, err = observability.ListRunTrace(r, "default", runID)
	}
	if err != nil {
		return web.Abort(422)
	}
	if traces == nil {
		traces = []observability.Trace{}
	}
	return inertia.Render("Observability", inertia.Props{
		"role": "admin", "enabled": true, "usage": usage, "performance": performance,
		"agents": agents, "workflows": workflows, "audit": audit, "traces": traces,
		"resources": observability.CaptureResources(), "trace_query": traceID, "run_query": runID,
	})
}

// recordAudit writes a workspace-scoped audit event. Sensitive mutations call
// this before reporting success.
func recordAudit(r *web.Request, action, resourceType, resourceID, outcome string, details map[string]any) error {
	actor := operators.Username(r)
	if actor == "" {
		actor = "admin"
	}
	workspace := "default"
	return observability.RecordAudit(r, observability.AuditEvent{
		Workspace: workspace, Actor: actor, Action: action, ResourceType: resourceType,
		ResourceID: resourceID, Outcome: outcome, Details: details,
	})
}
