package agent

import (
	"context"
	"regexp"
	"strings"
	"time"

	agentruntime "app/services/agent/runtime"
	"app/services/observability"
)

var (
	bearerSecretPattern = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]+`)
	tokenSecretPattern  = regexp.MustCompile(`(?i)\b(?:sk|pk|api|key|token)[-_]?[A-Za-z0-9_-]{12,}\b`)
)

func sanitizeTraceError(message string) string {
	message = strings.TrimSpace(message)
	if message == "" {
		return ""
	}
	message = observability.RedactString(message)
	message = bearerSecretPattern.ReplaceAllString(message, "${1}[redacted]")
	message = tokenSecretPattern.ReplaceAllString(message, "[redacted]")
	runes := []rune(message)
	if len(runes) > 1000 {
		message = string(runes[:1000])
	}
	return message
}

func traceStatus(status agentruntime.Status) string {
	switch string(status) {
	case "pending", "running", "waiting_approval", "paused", "completed", "failed", "cancelled", "expired":
		return string(status)
	default:
		return "failed"
	}
}

func recordExecutionTrace(ctx context.Context, workspace string, profile Profile, input agentruntime.RunInput, parentSpanID string, outcome Outcome, attempts []attemptRecord, traceSteps []TraceStep, runErr error) {
	if !featureEnabled("CHICHI_OPENTELEMETRY_ENABLED") {
		return
	}
	started := outcome.Result.StartedAt
	ended := outcome.Result.EndedAt
	now := time.Now().UTC()
	if started.IsZero() {
		started = now
	}
	if ended.IsZero() {
		ended = now
	}
	if ended.Before(started) {
		ended = started
	}
	duration := ended.Sub(started).Milliseconds()
	agentID := profile.ID
	if agentID == "" {
		agentID = "legacy"
	}
	status := traceStatus(outcome.Status)
	errorMessage := ""
	if runErr != nil {
		errorMessage = sanitizeTraceError(runErr.Error())
	} else if outcome.Result.Error != nil {
		errorMessage = sanitizeTraceError(outcome.Result.Error.Message)
	}
	agentSpanID, idErr := observability.NewID()
	if idErr != nil {
		return
	}
	base := observability.Trace{
		TraceID: input.TraceID, RunID: input.RunID, Workspace: workspace,
		AgentID: agentID, AgentRevision: input.AgentRevision, Status: status,
		Provider: outcome.Provider, Model: outcome.Model, StartedAt: started, EndedAt: ended,
		DurationMS: duration, InputTokens: outcome.Usage.InputTokens, OutputTokens: outcome.Usage.OutputTokens,
		CachedTokens: outcome.Usage.CachedTokens, EmbeddingTokens: outcome.Usage.EmbeddingTokens,
		CostMicroUSD: outcome.Usage.EstimatedCostUSD, CostReported: outcome.Usage.HasReportedCost, Error: errorMessage,
	}
	if outcome.Usage.HasReportedCost {
		base.CostMicroUSD = outcome.Usage.ReportedCostUSD
	}
	_ = observability.RecordTrace(ctx, observability.Trace{
		TraceID: base.TraceID, SpanID: agentSpanID, ParentSpanID: parentSpanID, RunID: base.RunID,
		Workspace: base.Workspace, AgentID: base.AgentID, AgentRevision: base.AgentRevision,
		Kind: "agent", Name: "agent_run", Status: base.Status, Provider: base.Provider, Model: base.Model,
		StartedAt: base.StartedAt, EndedAt: base.EndedAt, DurationMS: base.DurationMS,
		InputTokens: base.InputTokens, OutputTokens: base.OutputTokens, CachedTokens: base.CachedTokens,
		EmbeddingTokens: base.EmbeddingTokens, CostMicroUSD: base.CostMicroUSD, CostReported: base.CostReported,
		Attributes: map[string]any{
			"runtime": outcome.Runtime, "provider_id": outcome.ProviderID,
			"fallback_used": outcome.FallbackUsed, "workspace": workspace,
		},
		Error: base.Error,
	})
	runtimeSpanID, err := observability.NewID()
	if err == nil {
		_ = observability.RecordTrace(ctx, observability.Trace{
			TraceID: base.TraceID, SpanID: runtimeSpanID, ParentSpanID: agentSpanID, RunID: base.RunID,
			Workspace: workspace, AgentID: agentID, AgentRevision: input.AgentRevision, Kind: "runtime",
			Name: outcome.Runtime, Status: base.Status, Provider: base.Provider, Model: base.Model,
			StartedAt: started, EndedAt: ended, DurationMS: duration,
			Attributes: map[string]any{"selected": outcome.Runtime, "fallback_used": outcome.FallbackUsed},
			Error:      base.Error,
		})
	}
	for i, attempt := range attempts {
		spanID, err := observability.NewID()
		if err != nil {
			continue
		}
		attemptStatus := "failed"
		if attempt.Success {
			attemptStatus = "completed"
		}
		attemptEnded := started.Add(time.Duration(attempt.DurationMS) * time.Millisecond)
		if attemptEnded.After(ended) {
			attemptEnded = ended
		}
		costReported := attempt.Success && !attempt.Estimated
		cost := attempt.CostMicro
		if !costReported {
			costReported = false
		}
		_ = observability.RecordTrace(ctx, observability.Trace{
			TraceID: base.TraceID, SpanID: spanID, ParentSpanID: agentSpanID, RunID: base.RunID,
			Workspace: workspace, AgentID: agentID, AgentRevision: input.AgentRevision,
			Kind: "model_call", Name: "provider_call", Status: attemptStatus,
			Provider: attempt.Provider, Model: attempt.Model, StartedAt: started, EndedAt: attemptEnded,
			DurationMS: attempt.DurationMS, InputTokens: attempt.Usage.InputTokens,
			OutputTokens: attempt.Usage.OutputTokens, CachedTokens: attempt.Usage.CachedTokens,
			CostMicroUSD: cost, CostReported: costReported,
			Attributes: map[string]any{
				"provider_id": attempt.ProviderID, "attempt": i + 1, "fallback": i > 0,
				"runtime": outcome.Runtime, "error_kind": attempt.ErrorKind,
			},
			Error: attempt.ErrorKind,
		})
	}
	for _, step := range traceSteps {
		if step.Tool == "model_call" || step.Tool == "" {
			continue
		}
		spanID, err := observability.NewID()
		if err != nil {
			continue
		}
		kind := "tool_call"
		switch step.Tool {
		case "delegate_agent", "consult_agents":
			kind = "delegation"
		case "search_documents", "get_knowledge", "search_offerings", "find_similar_offerings":
			kind = "retrieval"
		}
		stepStatus := step.Status
		if stepStatus == "" {
			stepStatus = "completed"
		}
		if step.Tool == "provider_error" {
			stepStatus = "failed"
		}
		stepAgentID := step.Agent
		if stepAgentID == "" {
			stepAgentID = agentID
		}
		endedAt := started.Add(time.Duration(step.DurationMS) * time.Millisecond)
		if endedAt.After(ended) {
			endedAt = ended
		}
		_ = observability.RecordTrace(ctx, observability.Trace{
			TraceID: base.TraceID, SpanID: spanID, ParentSpanID: agentSpanID, RunID: base.RunID,
			Workspace: workspace, AgentID: stepAgentID, AgentRevision: input.AgentRevision,
			Kind: kind, Name: step.Tool, Status: stepStatus, Provider: step.Provider, Model: step.Model,
			StartedAt: started, EndedAt: endedAt, DurationMS: step.DurationMS,
			InputTokens: step.InputTokens, OutputTokens: step.OutputTokens,
			CostMicroUSD: step.CostMicroUSD, CostReported: step.CostReported,
			Attributes: map[string]any{
				"runtime": outcome.Runtime, "provider_id": step.ProviderID,
				"fallback": step.Fallback, "attempt": step.Attempt,
			},
			Error: sanitizeTraceError(step.Error),
		})
	}
}
