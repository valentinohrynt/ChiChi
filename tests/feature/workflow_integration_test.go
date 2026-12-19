package feature_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"app/services/agent"
	"app/services/observability"
	"app/services/workflow"
	"app/services/workflowapp"
	"app/tests"

	"go.laravel.com/laraveltest"
)

func newWorkflowTestEngine() *workflow.Engine {
	engine := workflow.NewEngine(workflow.BuiltinRegistry(), workflow.NewDBStore())
	workflowapp.Register(engine)
	engine.Observer = workflowapp.ObserveSpan
	return engine
}

func TestWorkflowNodeExecutionStatusAndPublishValidation(t *testing.T) {
	tests.New(t)
	registry := workflow.BuiltinRegistry()
	engine := newWorkflowTestEngine()
	status := workflowapp.ExecutionStatus(engine, registry)
	if len(status) != 53 {
		t.Fatalf("node registry/status mismatch: %d", len(status))
	}
	for nodeType, state := range status {
		want := "executable"
		if nodeType == "send_audio" || nodeType == "booking_query" || nodeType == "booking_reservation" {
			want = "requires_integration"
		}
		if state != want {
			t.Fatalf("node %s status = %s, want %s", nodeType, state, want)
		}
	}
	def := workflow.Definition{
		SchemaVersion: workflow.SchemaVersion, ID: "agent-flow", Workspace: "default", Name: "Agent Flow",
		Trigger: workflow.Trigger{Type: "incoming_message"},
		Nodes: []workflow.Node{
			{ID: "start", Type: "incoming_message"},
			{ID: "lookup", Type: "agent", Config: map[string]any{"agent_id": "support"}},
			{ID: "end", Type: "end"},
		},
		Edges: []workflow.Edge{{From: "start", To: "lookup"}, {From: "lookup", To: "end"}},
	}
	if err := workflow.ValidateDefinition(def, registry); err != nil {
		t.Fatalf("valid workflow definition rejected: %v", err)
	}
	if err := workflowapp.ValidateExecutable(def, engine, registry); err != nil {
		t.Fatalf("executable workflow rejected: %v", err)
	}
	bundle, err := workflow.Export([]workflow.Definition{def})
	if err != nil {
		t.Fatalf("export workflow: %v", err)
	}
	if imported, err := workflow.Import(bundle, registry); err != nil || len(imported) != 1 || imported[0].ID != def.ID {
		t.Fatalf("import workflow: %v %#v", err, imported)
	}
	def.Nodes[1].Type = "send_audio"
	def.Nodes[1].Config = map[string]any{"message": "hello"}
	if err := workflowapp.ValidateExecutable(def, engine, registry); err == nil || !strings.Contains(err.Error(), "not executable") {
		t.Fatalf("non-executable workflow accepted: %v", err)
	}
	def.Nodes[1].Type = "booking_reservation"
	def.Nodes[1].Config = map[string]any{"action": "create"}
	if err := workflowapp.ValidateExecutable(def, engine, registry); err == nil || !strings.Contains(err.Error(), "not executable") {
		t.Fatalf("booking workflow accepted without provider integration: %v", err)
	}
}

func TestWorkflowAgentAndRetrievalNodesWithAutomaticTraces(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_WORKFLOW_STUDIO_ENABLED":  "true",
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		"CHICHI_OPENTELEMETRY_ENABLED":    "true",
		"CHICHI_ADVANCED_RAG_ENABLED":     "true",
	}))
	ctx := client.Context()
	registry := workflow.BuiltinRegistry()
	engine := newWorkflowTestEngine()
	var hits atomic.Int64
	provider := toolReplyServer(t, "workflow provider answer", &hits, "wf-secret")
	defer provider.Close()
	saveProviderFixture(t, ctx, "wf-provider", provider.URL, "wf-secret", "test-model")
	studio := agent.StudioConfig{
		Default: "support",
		Agents:  []agent.Profile{{ID: "support", Name: "Support", ProviderID: "wf-provider", Runtime: "native"}},
	}
	if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
		t.Fatal(err)
	}
	agentDef := workflow.Definition{
		SchemaVersion: workflow.SchemaVersion, ID: "wf-agent-integration", Workspace: "default", Name: "Agent Flow",
		Trigger: workflow.Trigger{Type: "incoming_message"},
		Nodes: []workflow.Node{
			{ID: "start", Type: "incoming_message"},
			{ID: "echo", Type: "text_transform", Config: map[string]any{"template": "Question: {{message}}"}},
			{ID: "assistant", Type: "agent", Config: map[string]any{"agent_id": "support", "prompt": "{{message}}"}},
			{ID: "end", Type: "end"},
		},
		Edges: []workflow.Edge{
			{From: "start", To: "echo"}, {From: "echo", To: "assistant"}, {From: "assistant", To: "end"},
		},
		Limits: workflow.Limits{MaxSteps: 20, MaxParallel: 2, MaxDurationMS: 30000},
	}
	if err := workflow.ValidateDefinition(agentDef, registry); err != nil {
		t.Fatal(err)
	}
	if err := workflowapp.ValidateExecutable(agentDef, engine, registry); err != nil {
		t.Fatal(err)
	}
	result, err := engine.Run(ctx, agentDef, map[string]any{"message": "Do you ship today?"}, workflow.RunOptions{IdempotencyKey: "wf-agent-run-1"})
	if err != nil || result.Status != workflow.StatusCompleted || hits.Load() == 0 {
		t.Fatalf("agent workflow: %v %#v hits=%d", err, result, hits.Load())
	}
	events, err := workflow.NewDBStore().ListEvents(ctx, result.RunID)
	if err != nil {
		t.Fatal(err)
	}
	agentOutput := ""
	for _, event := range events {
		if event.NodeID == "assistant" && event.Kind == "node_completed" {
			if output, ok := event.Data["output"].(map[string]any); ok {
				agentOutput, _ = output["answer"].(string)
				if output["runtime"] != "native" || output["provider_id"] != "wf-provider" {
					t.Fatalf("agent node metadata: %#v", output)
				}
			}
		}
	}
	if agentOutput != "workflow provider answer" {
		t.Fatalf("agent node output: %q events=%#v", agentOutput, events)
	}
	traces, err := observability.ListRunTrace(ctx, "default", result.RunID)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, trace := range traces {
		kinds[trace.Kind]++
		if trace.Attributes["node_type"] == "agent" && trace.Attributes["node_id"] != "assistant" {
			t.Fatalf("unexpected agent node trace: %#v", trace)
		}
	}
	for _, want := range []string{"workflow", "node", "checkpoint", "agent", "runtime", "model_call", "tool_call"} {
		if kinds[want] == 0 {
			t.Fatalf("automatic workflow trace missing kind %s: %#v", want, kinds)
		}
	}

	// Advanced retrieval node reads the mirrored workspace-scoped index and
	// emits a retrieval span under the same workflow run.
	if _, err := agent.SaveDocument(ctx, "Shipping Policy", "Shipping orders placed before noon arrive in two days."); err != nil {
		t.Fatal(err)
	}
	retrievalDef := workflow.Definition{
		SchemaVersion: workflow.SchemaVersion, ID: "wf-retrieval-integration", Workspace: "default", Name: "Retrieval Flow",
		Trigger: workflow.Trigger{Type: "incoming_message"},
		Nodes: []workflow.Node{
			{ID: "start", Type: "incoming_message"},
			{ID: "search", Type: "knowledge_search", Config: map[string]any{"query": "shipping", "mode": "lexical", "top_k": 3}},
			{ID: "end", Type: "end"},
		},
		Edges:  []workflow.Edge{{From: "start", To: "search"}, {From: "search", To: "end"}},
		Limits: workflow.Limits{MaxSteps: 10, MaxParallel: 1, MaxDurationMS: 15000},
	}
	if err := workflow.ValidateDefinition(retrievalDef, registry); err != nil {
		t.Fatal(err)
	}
	result, err = engine.Run(ctx, retrievalDef, map[string]any{"message": "shipping time"}, workflow.RunOptions{IdempotencyKey: "wf-retrieval-run-1"})
	if err != nil || result.Status != workflow.StatusCompleted {
		t.Fatalf("retrieval workflow: %v %#v", err, result)
	}
	events, err = workflow.NewDBStore().ListEvents(ctx, result.RunID)
	if err != nil {
		t.Fatal(err)
	}
	retrievalOutput := ""
	for _, event := range events {
		if event.NodeID == "search" && event.Kind == "node_completed" {
			if output, ok := event.Data["output"].(map[string]any); ok {
				retrievalOutput, _ = output["text"].(string)
				if output["pipeline"] != "advanced" {
					t.Fatalf("retrieval pipeline: %#v", output)
				}
			}
		}
	}
	if !strings.Contains(retrievalOutput, "two days") {
		t.Fatalf("retrieval node output: %q", retrievalOutput)
	}
	traces, err = observability.ListRunTrace(ctx, "default", result.RunID)
	if err != nil {
		t.Fatal(err)
	}
	foundRetrieval := false
	for _, trace := range traces {
		if trace.Kind == "retrieval" && trace.Attributes["node_id"] == "search" {
			foundRetrieval = true
		}
	}
	if !foundRetrieval {
		t.Fatalf("missing retrieval node span: %#v", traces)
	}
	_ = context.Background()
}

func TestWorkflowApprovalGatedEmailNodeIdempotency(t *testing.T) {
	var gatewayCalls atomic.Int64
	var payload map[string]any
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/send" {
			http.NotFound(w, r)
			return
		}
		gatewayCalls.Add(1)
		if r.Header.Get("Authorization") != "Bearer mail-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"email-remote-1","status":"delivered"}`)
	}))
	defer gateway.Close()
	dir := t.TempDir()
	gatewayFile := filepath.Join(dir, "gateways.json")
	config := map[string]any{
		"email-main": map[string]any{
			"type": "email", "enabled": true, "url": gateway.URL, "account": "support@example.com",
			"auth": "bearer", "token": "mail-token", "secret": strings.Repeat("e", 40),
			"allowed": []string{"customer@example.com"}, "send_path": "/send",
		},
	}
	rawConfig, _ := json.Marshal(config)
	if err := os.WriteFile(gatewayFile, rawConfig, 0600); err != nil {
		t.Fatal(err)
	}
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_WORKFLOW_STUDIO_ENABLED": "true", "CHICHI_EMAIL_ENABLED": "true",
		"CHICHI_GO_LIVE": "true", "CHICHI_GATEWAYS_FILE": gatewayFile, "QUEUE_CONNECTION": "database",
	}))
	ctx := client.Context()
	registry := workflow.BuiltinRegistry()
	engine := newWorkflowTestEngine()
	def := workflow.Definition{
		SchemaVersion: workflow.SchemaVersion, ID: "wf-email-approval", Workspace: "default", Name: "Email Follow-up",
		Trigger: workflow.Trigger{Type: "incoming_message"},
		Nodes: []workflow.Node{
			{ID: "start", Type: "incoming_message"},
			{ID: "approve", Type: "human_approval", Config: map[string]any{"prompt": "Send the customer update email?"}},
			{ID: "send", Type: "send_email", Config: map[string]any{
				"gateway_id": "email-main", "target": "Customer@Example.com",
				"subject": "Order update", "message": "Your order has shipped.",
			}},
			{ID: "end", Type: "end"},
		},
		Edges: []workflow.Edge{
			{From: "start", To: "approve"},
			{From: "approve", FromPort: "approved", To: "send"},
			{From: "send", To: "end"},
		},
		Permissions: workflow.Permissions{AllowExternalMutations: true, RequireApproval: true},
		Limits:      workflow.Limits{MaxSteps: 20, MaxParallel: 2, MaxDurationMS: 30000},
	}
	engine.DefinitionResolver = func(_ context.Context, id string, _ int) (workflow.Definition, error) {
		if id != def.ID {
			return workflow.Definition{}, os.ErrNotExist
		}
		return def, nil
	}
	if err := workflow.ValidateDefinition(def, registry); err != nil {
		t.Fatal(err)
	}
	if err := workflowapp.ValidateExecutable(def, engine, registry); err != nil {
		t.Fatal(err)
	}
	result, err := engine.Run(ctx, def, map[string]any{"message": "Where is my order?"}, workflow.RunOptions{IdempotencyKey: "email-wf-1"})
	if err != nil || result.Status != workflow.StatusWaitingApproval || result.ApprovalID == "" || gatewayCalls.Load() != 0 {
		t.Fatalf("approval gate: %v %#v calls=%d", err, result, gatewayCalls.Load())
	}
	result, err = engine.Resume(ctx, result.RunID, "approved", "operator")
	if err != nil || result.Status != workflow.StatusCompleted || gatewayCalls.Load() != 1 {
		t.Fatalf("approved email resume: %v %#v calls=%d", err, result, gatewayCalls.Load())
	}
	if payload["to"] != "customer@example.com" || payload["subject"] != "Re: Order update" || payload["text"] != "Your order has shipped." {
		t.Fatalf("email gateway payload: %#v", payload)
	}
	events, err := workflow.NewDBStore().ListEvents(ctx, result.RunID)
	if err != nil {
		t.Fatal(err)
	}
	sent := false
	for _, event := range events {
		if event.NodeID == "send" && event.Kind == "node_completed" {
			if output, ok := event.Data["output"].(map[string]any); ok && output["sent"] == true && output["remote_id"] == "email-remote-1" {
				sent = true
			}
		}
	}
	if !sent {
		t.Fatalf("email delivery event missing: %#v", events)
	}
	// Replaying the same idempotency key returns the completed run without resending.
	again, err := engine.Run(ctx, def, map[string]any{"message": "Where is my order?"}, workflow.RunOptions{IdempotencyKey: "email-wf-1"})
	if err != nil || again.RunID != result.RunID || gatewayCalls.Load() != 1 {
		t.Fatalf("email replay: %v %#v calls=%d", err, again, gatewayCalls.Load())
	}
}

func TestWorkflowAdminExecutionRequiresDurableFlag(t *testing.T) {
	def := workflow.Definition{
		SchemaVersion: workflow.SchemaVersion, ID: "wf-durable-gate", Workspace: "default", Name: "Durable Gate",
		Trigger: workflow.Trigger{Type: "incoming_message"},
		Nodes: []workflow.Node{
			{ID: "start", Type: "incoming_message"},
			{ID: "end", Type: "end"},
		},
		Edges:  []workflow.Edge{{From: "start", To: "end"}},
		Limits: workflow.Limits{MaxSteps: 10, MaxParallel: 1, MaxDurationMS: 5000},
	}
	baseEnv := map[string]string{
		"CHICHI_ADMIN_USERNAME": "admin", "CHICHI_ADMIN_PASSWORD": "0123456789abcdef",
		"CHICHI_WORKFLOW_STUDIO_ENABLED": "true",
	}
	t.Run("disabled", func(t *testing.T) {
		disabled := tests.New(t, laraveltest.Env(baseEnv))
		if _, err := workflow.NewDBDefinitionStore().Publish(disabled.Context(), def, "author", "initial"); err != nil {
			t.Fatal(err)
		}
		auth := disabled.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
		res := auth.PostJSON("/admin/workflows/run", map[string]any{"id": def.ID, "version": 1, "input": "{}"})
		res.AssertStatus(404)
		if !strings.Contains(res.Body, "durable") {
			t.Fatalf("durable-disabled response missing reason: %s", res.Body)
		}
		runs := workflow.NewDBStore()
		if recent, err := runs.RecentRuns(disabled.Context(), "default", 10); err != nil || len(recent) != 0 {
			t.Fatalf("disabled durable execution still created a run: %v %#v", err, recent)
		}
	})
	t.Run("enabled", func(t *testing.T) {
		enabledEnv := map[string]string{"CHICHI_WORKFLOW_DURABLE_ENABLED": "true"}
		for key, value := range baseEnv {
			enabledEnv[key] = value
		}
		enabled := tests.New(t, laraveltest.Env(enabledEnv))
		if _, err := workflow.NewDBDefinitionStore().Publish(enabled.Context(), def, "author", "initial"); err != nil {
			t.Fatal(err)
		}
		authEnabled := enabled.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
		res := authEnabled.PostJSON("/admin/workflows/run", map[string]any{"id": def.ID, "version": 1, "input": "{}"})
		res.AssertStatus(200)
		if !strings.Contains(res.Body, `"status":"completed"`) {
			t.Fatalf("durable-enabled run failed: %s", res.Body)
		}
	})
}
