package feature_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"app/services/agent"
	"app/services/evaluation"
	"app/services/workflow"
	"app/services/workflowapp"
	"app/tests"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func persistedADKSessions(t *testing.T, ctx context.Context) int64 {
	t.Helper()
	count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default")
	if err != nil {
		t.Fatalf("query ADK sessions: %v", err)
	}
	return count
}

func saveADKSupportStudio(t *testing.T, ctx context.Context, providerID string) {
	t.Helper()
	studio := agent.StudioConfig{
		Default: "support",
		Agents:  []agent.Profile{{ID: "support", Name: "Support", ProviderID: providerID, Runtime: "adk"}},
	}
	if err := agent.ValidateStudioIntegrations(ctx, studio, "default"); err != nil {
		t.Fatalf("validate ADK studio: %v", err)
	}
	if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
		t.Fatalf("save ADK studio: %v", err)
	}
}

// This test proves per-agent ADK runtime selection is honored through the
// application entry points, not only through direct agent.RunDetailed calls.
func TestADKRuntimeSelectionAcrossApplicationPaths(t *testing.T) {
	t.Run("webchat", func(t *testing.T) {
		const origin = "https://adk-chat.example"
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_WEB_CHAT_ENABLED":         "true",
			"CHICHI_WEB_CHAT_ORIGINS":         origin,
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
			"CHICHI_ADK_ENABLED":              "true",
			"CHICHI_OPENTELEMETRY_ENABLED":    "true",
		}))
		ctx := client.Context()
		var hits atomic.Int64
		provider := toolReplyServer(t, "webchat adk answer", &hits, "webchat-adk-secret")
		defer provider.Close()
		saveProviderFixture(t, ctx, "webchat-adk", provider.URL, "webchat-adk-secret", "test-model")
		saveADKSupportStudio(t, ctx, "webchat-adk")

		sessionRes := client.WithHeader("Origin", origin).PostJSON("/api/webchat/session", map[string]any{"visitor_id": "adk-visitor"})
		sessionRes.AssertOK()
		var session struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal([]byte(sessionRes.Body), &session); err != nil || session.Token == "" {
			t.Fatalf("webchat session: %v %s", err, sessionRes.Body)
		}
		msgRes := client.WithHeader("Origin", origin).WithHeader("Authorization", "Bearer "+session.Token).
			PostJSON("/api/webchat/messages", map[string]any{"text": "hello from adk webchat"})
		msgRes.AssertOK()
		if !strings.Contains(msgRes.Body, "webchat adk answer") || hits.Load() == 0 {
			t.Fatalf("webchat ADK reply missing: %s hits=%d", msgRes.Body, hits.Load())
		}
		if sessions := persistedADKSessions(t, ctx); sessions != 1 {
			t.Fatalf("webchat did not persist one ADK session: %d", sessions)
		}
		selected := false
		for _, trace := range workspaceTraces(t, ctx) {
			if trace.Kind == "runtime" && trace.Name == "adk" {
				selected = true
			}
		}
		if !selected {
			t.Fatal("webchat automatic trace did not record ADK runtime selection")
		}
	})

	t.Run("playground", func(t *testing.T) {
		client := tests.New(t, adminEnv(map[string]string{
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
			"CHICHI_ADK_ENABLED":              "true",
		}))
		ctx := client.Context()
		var hits atomic.Int64
		provider := toolReplyServer(t, "playground adk answer", &hits, "playground-adk-secret")
		defer provider.Close()
		saveProviderFixture(t, ctx, "playground-adk", provider.URL, "playground-adk-secret", "test-model")
		saveADKSupportStudio(t, ctx, "playground-adk")

		auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
		res := auth.PostJSON("/admin/agents/playground", map[string]any{
			"agent_id": "support", "question": "hello from playground", "conversation_id": "playground-adk-conversation",
		})
		res.AssertOK()
		var body struct {
			Status string            `json:"status"`
			Answer string            `json:"answer"`
			Trace  []agent.TraceStep `json:"trace"`
		}
		if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
			t.Fatalf("playground response: %v %s", err, res.Body)
		}
		if body.Status != "ok" || body.Answer != "playground adk answer" || hits.Load() == 0 {
			t.Fatalf("playground ADK result: %#v hits=%d", body, hits.Load())
		}
		foundADK := false
		for _, step := range body.Trace {
			if step.Runtime == "adk" && step.Tool == "model_call" {
				foundADK = true
			}
		}
		if !foundADK {
			t.Fatalf("playground trace did not record ADK model call: %#v", body.Trace)
		}
		if sessions := persistedADKSessions(t, ctx); sessions != 1 {
			t.Fatalf("playground did not persist one ADK session: %d", sessions)
		}
	})

	t.Run("workflow agent node", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_WORKFLOW_STUDIO_ENABLED":  "true",
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
			"CHICHI_ADK_ENABLED":              "true",
		}))
		ctx := client.Context()
		var hits atomic.Int64
		provider := toolReplyServer(t, "workflow adk answer", &hits, "workflow-adk-secret")
		defer provider.Close()
		saveProviderFixture(t, ctx, "workflow-adk", provider.URL, "workflow-adk-secret", "test-model")
		saveADKSupportStudio(t, ctx, "workflow-adk")

		engine := newWorkflowTestEngine()
		registry := workflow.BuiltinRegistry()
		def := workflow.Definition{
			SchemaVersion: workflow.SchemaVersion, ID: "wf-adk-runtime", Workspace: "default", Name: "ADK Runtime Flow",
			Trigger: workflow.Trigger{Type: "incoming_message"},
			Nodes: []workflow.Node{
				{ID: "start", Type: "incoming_message"},
				{ID: "assistant", Type: "agent", Config: map[string]any{"agent_id": "support", "prompt": "{{message}}"}},
				{ID: "end", Type: "end"},
			},
			Edges:  []workflow.Edge{{From: "start", To: "assistant"}, {From: "assistant", To: "end"}},
			Limits: workflow.Limits{MaxSteps: 20, MaxParallel: 2, MaxDurationMS: 30000},
		}
		if err := workflow.ValidateDefinition(def, registry); err != nil {
			t.Fatalf("validate ADK workflow: %v", err)
		}
		if err := workflowapp.ValidateExecutable(def, engine, registry); err != nil {
			t.Fatalf("ADK workflow not executable: %v", err)
		}
		result, err := engine.Run(ctx, def, map[string]any{"message": "hello from workflow"}, workflow.RunOptions{IdempotencyKey: "wf-adk-runtime-1"})
		if err != nil || result.Status != workflow.StatusCompleted {
			t.Fatalf("run ADK workflow: %v %#v hits=%d", err, result, hits.Load())
		}
		events, err := workflow.NewDBStore().ListEvents(ctx, result.RunID)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, event := range events {
			if event.NodeID != "assistant" || event.Kind != "node_completed" {
				continue
			}
			output, _ := event.Data["output"].(map[string]any)
			if output["runtime"] != "adk" || output["answer"] != "workflow adk answer" || output["provider_id"] != "workflow-adk" {
				t.Fatalf("workflow agent node did not execute through ADK: %#v", output)
			}
			found = true
		}
		if !found {
			t.Fatalf("missing workflow agent completion event: %#v", events)
		}
		if sessions := persistedADKSessions(t, ctx); sessions != 1 {
			t.Fatalf("workflow did not persist one ADK session: %d", sessions)
		}
	})

	t.Run("evaluation subject", func(t *testing.T) {
		client := tests.New(t, adminEnv(map[string]string{
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
			"CHICHI_ADK_ENABLED":              "true",
			"CHICHI_EVALUATION_ENABLED":       "true",
		}))
		ctx := client.Context()
		var hits atomic.Int64
		provider := toolReplyServer(t, "evaluation adk answer", &hits, "evaluation-adk-secret")
		defer provider.Close()
		saveProviderFixture(t, ctx, "evaluation-adk", provider.URL, "evaluation-adk-secret", "test-model")
		saveADKSupportStudio(t, ctx, "evaluation-adk")

		dataset := evaluation.Dataset{
			ID: "adk-evaluation", Workspace: "default", Name: "ADK Evaluation",
			Cases: []evaluation.Case{{ID: "case-1", Input: "hello from evaluation", MustContain: []string{"evaluation adk answer"}}},
		}
		if _, err := evaluation.SaveDataset(ctx, dataset, ""); err != nil {
			t.Fatalf("save evaluation dataset: %v", err)
		}
		auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
		res := auth.PostJSON("/admin/evaluations/run", map[string]any{
			"dataset_id": dataset.ID, "agent_id": "support", "confirmation": "RUN",
		})
		res.AssertOK()
		var body struct {
			Report evaluation.RunReport `json:"report"`
		}
		if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
			t.Fatalf("evaluation response: %v %s", err, res.Body)
		}
		if !body.Report.Passed || body.Report.PassRate != 1 || body.Report.CaseCount != 1 || hits.Load() == 0 {
			t.Fatalf("evaluation ADK result: %#v hits=%d", body.Report, hits.Load())
		}
		if sessions := persistedADKSessions(t, ctx); sessions != 1 {
			t.Fatalf("evaluation did not persist one ADK session: %d", sessions)
		}
	})
}
