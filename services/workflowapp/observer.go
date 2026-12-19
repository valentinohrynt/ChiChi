package workflowapp

import (
	"context"
	"strings"

	"app/services"
	"app/services/observability"
	"app/services/workflow"
)

// ObserveSpan persists workflow engine spans through the application's
// workspace-scoped observability store.
func ObserveSpan(ctx context.Context, span workflow.Span) {
	if !services.From(ctx).Features.OpenTelemetryEnabled {
		return
	}
	status := span.Status
	switch status {
	case "pending", "running", "completed", "failed", "cancelled", "waiting_approval", "paused", "skipped", "expired":
	default:
		status = "failed"
	}
	errorText := strings.TrimSpace(span.Error)
	if len(errorText) > 2000 {
		errorText = errorText[:2000]
	}
	attributes := map[string]any{}
	for key, value := range span.Attributes {
		attributes[key] = value
	}
	if span.NodeID != "" {
		attributes["node_id"] = span.NodeID
	}
	agentID := "workflow:" + span.WorkflowID
	if len(agentID) > 64 {
		agentID = agentID[:64]
	}
	_ = observability.RecordTrace(ctx, observability.Trace{
		TraceID: span.TraceID, SpanID: span.SpanID, ParentSpanID: span.ParentSpanID,
		RunID: span.RunID, Workspace: span.Workspace, WorkflowID: span.WorkflowID,
		WorkflowVersion: span.WorkflowVersion, AgentID: agentID,
		Kind: span.Kind, Name: span.Name, Status: status, StartedAt: span.StartedAt,
		EndedAt: span.EndedAt, DurationMS: span.DurationMS, Attributes: attributes,
		Error: errorText,
	})
}
