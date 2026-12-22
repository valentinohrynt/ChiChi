package feature_test

import (
	"strings"
	"testing"
	"time"

	"app/services/observability"
	"app/tests"

	"go.laravel.com/db"
)

func TestObservabilityTracesAuditCostsAndPerformance(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	now := time.Now().UTC()
	traces := []observability.Trace{
		{TraceID: "trace-1", SpanID: "span-1", RunID: "run-1", Workspace: "default", WorkflowID: "flow", WorkflowVersion: 1, AgentID: "agent-a", Kind: "model_call", Name: "primary", Status: "completed", Provider: "openai", Model: "gpt-5", StartedAt: now.Add(-3 * time.Second), EndedAt: now.Add(-2 * time.Second), DurationMS: 1000, InputTokens: 100, OutputTokens: 20, CostMicroUSD: 500, CostReported: true, Attributes: map[string]any{"api_key": "must-not-leak"}},
		{TraceID: "trace-1", SpanID: "span-2", ParentSpanID: "span-1", RunID: "run-1", Workspace: "default", WorkflowID: "flow", WorkflowVersion: 1, AgentID: "agent-a", Kind: "model_call", Name: "fallback", Status: "failed", Provider: "openai", Model: "gpt-5", StartedAt: now.Add(-2 * time.Second), EndedAt: now.Add(-1 * time.Second), DurationMS: 3000, InputTokens: 10, OutputTokens: 5, CostMicroUSD: 200, Attributes: map[string]any{"reference": "private"}, Error: "provider failed"},
		{TraceID: "trace-1", SpanID: "span-3", RunID: "run-1", Workspace: "default", WorkflowID: "flow", WorkflowVersion: 1, AgentID: "agent-a", Kind: "agent", Name: "agent_run", Status: "completed", StartedAt: now.Add(-2500 * time.Millisecond), EndedAt: now.Add(-500 * time.Millisecond), DurationMS: 2000, InputTokens: 110, OutputTokens: 25, CostMicroUSD: 700, Attributes: map[string]any{"runtime": "google_adk"}},
		{TraceID: "trace-2", SpanID: "span-4", RunID: "run-2", Workspace: "other", Kind: "agent", Status: "completed", StartedAt: now.Add(-time.Second), EndedAt: now, DurationMS: 2000, InputTokens: 999},
	}
	for _, trace := range traces {
		if err := observability.RecordTrace(ctx, trace); err != nil {
			t.Fatal(err)
		}
	}
	listed, err := observability.ListRunTrace(ctx, "default", "run-1")
	if err != nil || len(listed) != 3 || listed[0].SpanID != "span-1" || listed[2].SpanID != "span-2" || listed[2].ParentSpanID != "span-1" {
		t.Fatalf("trace list: %v %#v", err, listed)
	}
	if listed[0].Attributes["api_key"] != "[redacted]" {
		t.Fatalf("sensitive trace attribute was not redacted: %#v", listed[0].Attributes)
	}
	// Stored details must be encrypted, not plaintext.
	rawCipher, err := db.SelectOne[string](ctx, "select ciphertext from chichi_execution_traces where trace_id=? order by id asc limit 1", "trace-1")
	if err != nil || strings.Contains(rawCipher, "must-not-leak") {
		t.Fatalf("trace details stored in plaintext: %v", err)
	}
	if other, err := observability.ListRunTrace(ctx, "other", "run-1"); err != nil || len(other) != 0 {
		t.Fatalf("cross-workspace trace leak: %v %#v", err, other)
	}
	usage, err := observability.UsageByModel(ctx, "default", now.Add(-time.Minute), now.Add(time.Minute))
	if err != nil || usage.TotalCalls != 2 || usage.ReportedCostMicroUSD != 500 || usage.EstimatedCostMicroUSD != 200 || usage.TotalTokens != 135 {
		t.Fatalf("usage: %v %#v", err, usage)
	}
	perf, err := observability.Performance(ctx, "default", now.Add(-time.Minute), now.Add(time.Minute))
	if err != nil || perf.Calls != 3 || perf.Errors != 1 || perf.P99LatencyMS != 3000 || perf.ErrorRate < 0.33 || perf.ErrorRate > 0.34 {
		t.Fatalf("performance: %v %#v", err, perf)
	}
	breakdown, err := observability.Breakdown(ctx, "default", "agent", now.Add(-time.Minute), now.Add(time.Minute))
	if err != nil || len(breakdown) != 1 || breakdown[0].Key != "agent-a" || breakdown[0].Calls != 1 || breakdown[0].CostMicroUSD != 700 {
		t.Fatalf("breakdown: %v %#v", err, breakdown)
	}
	if _, err := observability.Breakdown(ctx, "default", "agent; drop table", now.Add(-time.Minute), now.Add(time.Minute)); err == nil {
		t.Fatal("unallowlisted breakdown dimension accepted")
	}

	if err := observability.RecordAudit(ctx, observability.AuditEvent{Workspace: "default", Actor: "admin", Action: "workflow.publish", ResourceType: "workflow", ResourceID: "flow", Outcome: "success", Details: map[string]any{"version": 1, "secret_token": "hidden"}}); err != nil {
		t.Fatal(err)
	}
	audit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Limit: 10})
	if err != nil || len(audit) != 1 || audit[0].Action != "workflow.publish" {
		t.Fatalf("audit: %v %#v", err, audit)
	}
	if _, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "other"}); err != nil {
		t.Fatal(err)
	}
	if err := observability.RecordAudit(ctx, observability.AuditEvent{Workspace: "default", Actor: "admin", Action: "x", ResourceType: "y", Outcome: "bogus"}); err == nil {
		t.Fatal("invalid audit outcome accepted")
	}
}
