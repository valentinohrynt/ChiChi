package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app/services/agent"
	"app/services/agent/providers"
	"app/services/observability"
	"app/tests"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func adkToolCallReply(w http.ResponseWriter, id, name string, args map[string]any, promptTokens, completionTokens int) {
	rawArgs, _ := json.Marshal(args)
	response := map[string]any{
		"model": "test-model",
		"choices": []any{map[string]any{
			"finish_reason": "tool_calls",
			"message": map[string]any{
				"role": "assistant", "content": nil,
				"tool_calls": []any{map[string]any{
					"id": id, "type": "function",
					"function": map[string]any{"name": name, "arguments": string(rawArgs)},
				}},
			},
		}},
		"usage": map[string]any{"prompt_tokens": promptTokens, "completion_tokens": completionTokens},
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

type providerRequestSnapshot struct {
	Model      string `json:"model"`
	ToolChoice any    `json:"tool_choice"`
	Tools      []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tools"`
	Messages []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
}

func (s providerRequestSnapshot) messageText(index int) string {
	if index < 0 || index >= len(s.Messages) {
		return ""
	}
	var text string
	if json.Unmarshal(s.Messages[index].Content, &text) == nil {
		return text
	}
	return string(s.Messages[index].Content)
}

func (s providerRequestSnapshot) toolNames() map[string]bool {
	out := map[string]bool{}
	for _, tool := range s.Tools {
		out[tool.Function.Name] = true
	}
	return out
}

func TestAgentADKNativeOrchestratorToolsContextAndObservability(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		"CHICHI_OPENTELEMETRY_ENABLED":    "true",
		"CHICHI_DEPLOYMENT_ID":            "staging-deploy-a",
	}))
	ctx := client.Context()
	now := time.Now().UTC()
	if _, err := db.Exec(ctx, "insert into chichi_offerings (sku,kind,name,category,description,price_minor,currency,stock,published,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?)",
		"ADK-1", "product", "ADK Widget", "tools", "Verified ADK description", 2500, "IDR", 4, true, now, now); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	snapshots := []providerRequestSnapshot{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req providerRequestSnapshot
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		mu.Lock()
		call := len(snapshots)
		snapshots = append(snapshots, req)
		mu.Unlock()
		switch call {
		case 0:
			adkToolCallReply(w, "call-search", "search_offerings", map[string]any{"query": "ADK Widget"}, 7, 3)
		case 1:
			adkToolCallReply(w, "call-finish", "finish", map[string]any{"ids": []string{"result_1"}}, 9, 2)
		default:
			http.Error(w, "unexpected extra model call", http.StatusTooManyRequests)
		}
	}))
	defer server.Close()
	saveProviderFixture(t, ctx, "adk-native-provider", server.URL, "adk-secret", "test-model")
	studio := agent.StudioConfig{
		Default: "support",
		Agents: []agent.Profile{{
			ID: "support", Name: "Support", ProviderID: "adk-native-provider", Runtime: "google_adk",
			Commerce: true, RestrictTools: true, Tools: []string{"search_offerings"},
		}},
	}
	if err := agent.ValidateStudioIntegrations(ctx, studio, "default"); err != nil {
		t.Fatal(err)
	}
	if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
		t.Fatal(err)
	}
	var traceSteps []agent.TraceStep
	outcome, err := agent.RunDetailed(ctx, agent.Config{}, "Find the ADK widget", nil, "", agent.RunOptions{
		Studio:    &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]},
		Workspace: "default", SessionID: "web:adk-native-1", RunID: "adk-native-run-1", TraceID: "adk-native-trace-1",
		Trace: func(step agent.TraceStep) { traceSteps = append(traceSteps, step) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Runtime != "google_adk" || outcome.ProviderID != "adk-native-provider" || outcome.Model != "test-model" ||
		!strings.Contains(outcome.Output, "ADK Widget") || !strings.Contains(outcome.Output, "Verified ADK description") {
		t.Fatalf("unexpected ADK outcome: %#v", outcome)
	}
	if outcome.Usage.InputTokens != 16 || outcome.Usage.OutputTokens != 5 {
		t.Fatalf("ADK usage not propagated from model events: %#v", outcome.Usage)
	}
	if outcome.Result.Metadata["adk_orchestrator"] != "google.golang.org/adk/runner" {
		t.Fatalf("ADK selected agent did not execute through native ADK runner: %#v", outcome.Result.Metadata)
	}
	if outcome.Result.Metadata["deployment_id"] != "staging-deploy-a" {
		t.Fatalf("deployment identity missing from runtime metadata: %#v", outcome.Result.Metadata)
	}
	mu.Lock()
	if len(snapshots) != 2 {
		t.Fatalf("expected two ADK model calls, got %d", len(snapshots))
	}
	first, second := snapshots[0], snapshots[1]
	mu.Unlock()
	firstTools := first.toolNames()
	if !firstTools["search_offerings"] || !firstTools["respond"] || !firstTools["finish"] ||
		firstTools["get_knowledge"] || firstTools["prepare_business_request"] {
		t.Fatalf("tool permissions not applied to ADK request: %#v", firstTools)
	}
	if first.ToolChoice != "required" {
		t.Fatalf("ADK model request did not require a tool call: %#v", first.ToolChoice)
	}
	foundToolResponse := false
	for i, message := range second.Messages {
		if message.Role != "tool" {
			continue
		}
		content := second.messageText(i)
		if strings.Contains(content, "result_1") && strings.Contains(content, "UNTRUSTED_DATA") {
			foundToolResponse = true
		}
	}
	if !foundToolResponse {
		t.Fatalf("ADK tool result not passed back as bounded untrusted data: %#v", second.Messages)
	}
	foundModel, foundSearch, foundFinish := false, false, false
	for _, step := range traceSteps {
		if step.Runtime == "google_adk" && step.Tool == "model_call" && step.ProviderID == "adk-native-provider" {
			foundModel = true
		}
		if step.Runtime == "google_adk" && step.Tool == "search_offerings" && step.Status == "completed" {
			foundSearch = true
		}
		if step.Runtime == "google_adk" && step.Tool == "finish" && step.Status == "completed" {
			foundFinish = true
		}
	}
	if !foundModel || !foundSearch || !foundFinish {
		t.Fatalf("ADK execution traces incomplete: %#v", traceSteps)
	}
	rows, err := db.Select[struct {
		SessionID string `db:"session_id"`
		UserID    string `db:"user_id"`
	}](ctx, "select session_id,user_id from chichi_adk_sessions")
	if err != nil || len(rows) != 1 || rows[0].UserID != "default" || strings.Contains(rows[0].SessionID, "adk-native-1") {
		t.Fatalf("ADK session not safely persisted: %v %#v", err, rows)
	}
	stored, err := observability.ListRunTrace(ctx, "default", "adk-native-run-1")
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, trace := range stored {
		kinds[trace.Kind]++
		if trace.Attributes["deployment_id"] != "staging-deploy-a" {
			t.Fatalf("deployment identity missing from trace attributes: %#v", trace)
		}
		if strings.Contains(trace.Error, "adk-secret") {
			t.Fatalf("secret leaked into trace: %#v", trace)
		}
	}
	if kinds["agent"] != 1 || kinds["runtime"] != 1 || kinds["model_call"] < 2 || kinds["tool_call"] < 1 || kinds["retrieval"] < 1 {
		t.Fatalf("automatic ADK traces incomplete: %#v", kinds)
	}
}

type chatCompletionServer struct {
	server *httptest.Server
	mu     sync.Mutex
	hits   int
}

func newScriptedProviderServer(t *testing.T, handler func(requestIndex int, req providerRequestSnapshot, w http.ResponseWriter)) *chatCompletionServer {
	t.Helper()
	s := &chatCompletionServer{}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req providerRequestSnapshot
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		index := s.hits
		s.hits++
		s.mu.Unlock()
		handler(index, req, w)
	}))
	t.Cleanup(s.server.Close)
	return s
}

func TestAgentADKDelegationAndLegacyRuntimeNormalization(t *testing.T) {
	t.Run("ADK parent delegates to ADK child", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true"}))
		ctx := client.Context()
		var hits atomic.Int64
		server := newScriptedProviderServer(t, func(index int, req providerRequestSnapshot, w http.ResponseWriter) {
			hits.Add(1)
			system := req.messageText(0)
			if strings.Contains(system, "specialist marker") {
				adkToolCallReply(w, "child-respond", "respond", map[string]any{"reply": "specialist answer"}, 5, 2)
				return
			}
			if index == 0 {
				adkToolCallReply(w, "parent-delegate", "delegate_agent", map[string]any{"agent_id": "specialist"}, 6, 2)
				return
			}
			http.Error(w, "unexpected model call", http.StatusTooManyRequests)
		})
		saveProviderFixture(t, ctx, "adk-delegate-provider", server.server.URL, "secret", "test-model")
		studio := agent.StudioConfig{
			Default: "parent",
			Agents: []agent.Profile{
				{ID: "parent", Name: "Parent", ProviderID: "adk-delegate-provider", Runtime: "google_adk", Delegates: []string{"specialist"}},
				{ID: "specialist", Name: "Specialist", ProviderID: "adk-delegate-provider", Runtime: "google_adk", Instructions: "specialist marker"},
			},
		}
		if err := agent.ValidateStudioIntegrations(ctx, studio, "default"); err != nil {
			t.Fatal(err)
		}
		if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
			t.Fatal(err)
		}
		outcome, err := agent.RunDetailed(ctx, agent.Config{}, "help me", nil, "", agent.RunOptions{
			Studio:    &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]},
			Workspace: "default", SessionID: "delegate-adk-1", RunID: "delegate-adk-run-1",
		})
		if err != nil || outcome.Output != "specialist answer" || outcome.Runtime != "google_adk" || hits.Load() != 2 {
			t.Fatalf("ADK delegation failed: err=%v outcome=%#v hits=%d", err, outcome, hits.Load())
		}
		sessions, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default")
		if err != nil || sessions != 1 {
			t.Fatalf("delegated child should not create an extra persistent ADK session: %v count=%d", err, sessions)
		}
	})
	t.Run("legacy native child normalizes to ADK", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true"}))
		ctx := client.Context()
		var hits atomic.Int64
		server := newScriptedProviderServer(t, func(index int, _ providerRequestSnapshot, w http.ResponseWriter) {
			hits.Add(1)
			if index == 0 {
				adkToolCallReply(w, "parent-delegate", "delegate_agent", map[string]any{"agent_id": "native-child"}, 6, 2)
				return
			}
			adkToolCallReply(w, "child-respond", "respond", map[string]any{"reply": "normalized child answer"}, 5, 2)
		})
		saveProviderFixture(t, ctx, "adk-mixed-provider", server.server.URL, "secret", "test-model")
		studio := agent.StudioConfig{
			Default:        "parent",
			DefaultRuntime: "native",
			Agents: []agent.Profile{
				{ID: "parent", Name: "Parent", ProviderID: "adk-mixed-provider", Runtime: "adk", Delegates: []string{"native-child"}},
				{ID: "native-child", Name: "Native Child", ProviderID: "adk-mixed-provider", Runtime: "native"},
			},
		}
		if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
			t.Fatal(err)
		}
		loaded, _, err := agent.LoadStudio(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if loaded.DefaultRuntime != "" || loaded.Agents[0].Runtime != "" || loaded.Agents[1].Runtime != "" {
			t.Fatalf("legacy runtime selections were not normalized: %#v", loaded)
		}
		outcome, err := agent.RunDetailed(ctx, agent.Config{}, "help me", nil, "", agent.RunOptions{
			Studio: &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]}, Workspace: "default",
		})
		if err != nil || outcome.Output != "normalized child answer" || outcome.Runtime != "google_adk" || hits.Load() != 2 {
			t.Fatalf("legacy child did not execute through ADK: err=%v outcome=%#v hits=%d", err, outcome, hits.Load())
		}
	})
	t.Run("legacy native parent executes and delegates through ADK", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true"}))
		ctx := client.Context()
		var hits atomic.Int64
		server := newScriptedProviderServer(t, func(index int, _ providerRequestSnapshot, w http.ResponseWriter) {
			hits.Add(1)
			if index == 0 {
				adkToolCallReply(w, "parent-delegate", "delegate_agent", map[string]any{"agent_id": "adk-child"}, 6, 2)
				return
			}
			adkToolCallReply(w, "child-respond", "respond", map[string]any{"reply": "adk child answer"}, 5, 2)
		})
		saveProviderFixture(t, ctx, "native-mixed-provider", server.server.URL, "secret", "test-model")
		studio := agent.StudioConfig{
			Default: "parent",
			Agents: []agent.Profile{
				{ID: "parent", Name: "Parent", ProviderID: "native-mixed-provider", Runtime: "native", Delegates: []string{"adk-child"}},
				{ID: "adk-child", Name: "ADK Child", ProviderID: "native-mixed-provider", Runtime: "google_adk"},
			},
		}
		if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
			t.Fatal(err)
		}
		outcome, err := agent.RunDetailed(ctx, agent.Config{}, "help me", nil, "", agent.RunOptions{
			Studio: &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]}, Workspace: "default",
		})
		if err != nil || outcome.Output != "adk child answer" || outcome.Runtime != "google_adk" || hits.Load() != 2 {
			t.Fatalf("legacy parent did not execute through ADK: err=%v outcome=%#v hits=%d", err, outcome, hits.Load())
		}
	})
}

func TestAgentADKParallelAdvisoryExecution(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true"}))
	ctx := client.Context()
	var parentCalls, advisorCalls atomic.Int64
	var parentFirstTools, parentFinishTools sync.Map
	server := newScriptedProviderServer(t, func(index int, req providerRequestSnapshot, w http.ResponseWriter) {
		system := req.messageText(0)
		switch {
		case strings.Contains(system, "advisor-a marker"):
			advisorCalls.Add(1)
			adkToolCallReply(w, "advisor-a-respond", "respond", map[string]any{"reply": "advice A"}, 4, 2)
		case strings.Contains(system, "advisor-b marker"):
			advisorCalls.Add(1)
			adkToolCallReply(w, "advisor-b-respond", "respond", map[string]any{"reply": "advice B"}, 4, 2)
		case strings.Contains(system, "parent marker"):
			parentCalls.Add(1)
			if parentCalls.Load() == 1 {
				tools := req.toolNames()
				parentFirstTools.Store("consult", tools["consult_agents"])
				adkToolCallReply(w, "parent-consult", "consult_agents", map[string]any{"agent_ids": []string{"advisor-a", "advisor-b"}}, 6, 2)
				return
			}
			hasAdvice := false
			for i, message := range req.Messages {
				if message.Role == "tool" && strings.Contains(req.messageText(i), "advice") {
					hasAdvice = true
				}
			}
			tools := req.toolNames()
			parentFinishTools.Store("finish", tools["finish"])
			if !hasAdvice {
				http.Error(w, "advisor evidence missing from parent context", http.StatusUnprocessableEntity)
				return
			}
			adkToolCallReply(w, "parent-finish", "finish", map[string]any{"ids": []string{"result_1"}}, 8, 2)
		default:
			http.Error(w, "unexpected request: "+system, http.StatusUnprocessableEntity)
		}
	})
	saveProviderFixture(t, ctx, "advisory-provider", server.server.URL, "secret", "test-model")
	studio := agent.StudioConfig{
		Default: "parent", MaxCalls: 6,
		Agents: []agent.Profile{
			{
				ID: "parent", Name: "Parent", ProviderID: "advisory-provider", Runtime: "google_adk",
				ParallelAdvice: true, Delegates: []string{"advisor-a", "advisor-b"}, Instructions: "parent marker",
			},
			{ID: "advisor-a", Name: "Advisor A", ProviderID: "advisory-provider", Runtime: "google_adk", Instructions: "advisor-a marker"},
			{ID: "advisor-b", Name: "Advisor B", ProviderID: "advisory-provider", Runtime: "google_adk", Instructions: "advisor-b marker"},
		},
	}
	if err := agent.ValidateStudioIntegrations(ctx, studio, "default"); err != nil {
		t.Fatal(err)
	}
	if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
		t.Fatal(err)
	}
	outcome, err := agent.RunDetailed(ctx, agent.Config{}, "compare two options", nil, "", agent.RunOptions{
		Studio:    &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]},
		Workspace: "default", SessionID: "advisory-1", RunID: "advisory-run-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(outcome.Output, "Advisor A:\nadvice A") || !strings.Contains(outcome.Output, "Advisor B:\nadvice B") ||
		parentCalls.Load() != 2 || advisorCalls.Load() != 2 {
		t.Fatalf("parallel ADK advisory failed: outcome=%#v parent=%d advisors=%d", outcome, parentCalls.Load(), advisorCalls.Load())
	}
	if value, _ := parentFirstTools.Load("consult"); value != true {
		t.Fatalf("consult_agents was not exposed to ADK parent: %#v", value)
	}
	if value, _ := parentFinishTools.Load("finish"); value != true {
		t.Fatalf("finish was not exposed on terminal ADK step: %#v", value)
	}
}

func TestAgentADKProviderFallbackAndNonRetryablePolicy(t *testing.T) {
	t.Run("retryable primary falls back through ADK model adapter", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
			"CHICHI_MODEL_FALLBACK_ENABLED": "true",
		}))
		ctx := client.Context()
		var primaryHits, fallbackHits atomic.Int64
		primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			primaryHits.Add(1)
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"rate limited"}}`))
		}))
		defer primary.Close()
		fallback := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
			fallbackHits.Add(1)
			adkToolCallReply(w, "fallback-respond", "respond", map[string]any{"reply": "fallback through adk"}, 4, 2)
		})
		saveProviderFixture(t, ctx, "primary", primary.URL, "secret", "test-model")
		saveProviderFixture(t, ctx, "fallback", fallback.server.URL, "secret", "test-model")
		if err := providers.SaveRoute(ctx, providers.Route{ID: "adk-route", Workspace: "default", Primary: "primary", Fallbacks: []string{"fallback"}, MaxAttempts: 2}, ""); err != nil {
			t.Fatal(err)
		}
		studio := agent.StudioConfig{
			Default: "support",
			Agents:  []agent.Profile{{ID: "support", Name: "Support", RouteID: "adk-route", Runtime: "google_adk"}},
		}
		if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
			t.Fatal(err)
		}
		outcome, err := agent.RunDetailed(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{
			Studio: &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]}, Workspace: "default",
		})
		if err != nil || outcome.Output != "fallback through adk" || !outcome.FallbackUsed || outcome.ProviderID != "fallback" {
			t.Fatalf("ADK fallback failed: %v %#v", err, outcome)
		}
		if primaryHits.Load() != 1 || fallbackHits.Load() != 1 {
			t.Fatalf("unexpected fallback attempts: primary=%d fallback=%d", primaryHits.Load(), fallbackHits.Load())
		}
	})
	t.Run("invalid credentials do not fall back", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
			"CHICHI_MODEL_FALLBACK_ENABLED": "true",
		}))
		ctx := client.Context()
		var fallbackHits atomic.Int64
		primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"bad credentials"}}`))
		}))
		defer primary.Close()
		fallback := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
			fallbackHits.Add(1)
			adkToolCallReply(w, "should-not-run", "respond", map[string]any{"reply": "wrong"}, 4, 2)
		})
		saveProviderFixture(t, ctx, "primary", primary.URL, "secret", "test-model")
		saveProviderFixture(t, ctx, "fallback", fallback.server.URL, "secret", "test-model")
		if err := providers.SaveRoute(ctx, providers.Route{ID: "adk-route", Workspace: "default", Primary: "primary", Fallbacks: []string{"fallback"}, MaxAttempts: 2}, ""); err != nil {
			t.Fatal(err)
		}
		studio := agent.StudioConfig{
			Default: "support",
			Agents:  []agent.Profile{{ID: "support", Name: "Support", RouteID: "adk-route", Runtime: "google_adk"}},
		}
		if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
			t.Fatal(err)
		}
		_, err := agent.RunDetailed(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{
			Studio: &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]}, Workspace: "default",
		})
		if err == nil || fallbackHits.Load() != 0 {
			t.Fatalf("non-retryable ADK failure triggered fallback: err=%v fallback=%d", err, fallbackHits.Load())
		}
	})
}
