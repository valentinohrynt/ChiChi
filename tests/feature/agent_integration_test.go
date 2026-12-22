package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"app/services/agent"
	"app/services/agent/adk"
	"app/services/agent/providers"
	"app/services/observability"
	"app/tests"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	adksession "google.golang.org/adk/session"
)

func saveProviderFixture(t *testing.T, ctx context.Context, id, baseURL, key, model string) {
	t.Helper()
	cfg := providers.Config{
		ID: id, Workspace: "default", Type: providers.TypeOpenAICompatible, DisplayName: id,
		BaseURL: baseURL + "/v1", Model: model, APIKey: key, TimeoutMS: 5000, MaxRetries: 0, Enabled: true,
	}
	if err := providers.SaveStored(ctx, cfg, ""); err != nil {
		t.Fatalf("save provider %s: %v", id, err)
	}
}

func toolReplyServer(t *testing.T, reply string, hits *atomic.Int64, key string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if key != "" && r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
			return
		}
		var request struct {
			Model      string `json:"model"`
			ToolChoice any    `json:"tool_choice"`
			Tools      []any  `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Model != "test-model" || len(request.Tools) == 0 {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid request"}}`))
			return
		}
		args, _ := json.Marshal(map[string]string{"reply": reply})
		response := map[string]any{
			"model": "test-model",
			"choices": []any{map[string]any{
				"finish_reason": "tool_calls",
				"message": map[string]any{
					"role": "assistant", "content": nil,
					"tool_calls": []any{map[string]any{
						"id": "call_1", "type": "function",
						"function": map[string]any{"name": "respond", "arguments": string(args)},
					}},
				},
			}},
			"usage": map[string]any{"prompt_tokens": 11, "completion_tokens": 5},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
}

func TestAgentUnifiedProviderIntegration(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true"}))
	ctx := client.Context()
	var hits atomic.Int64
	server := toolReplyServer(t, "provider hello", &hits, "secret-primary")
	defer server.Close()
	saveProviderFixture(t, ctx, "primary", server.URL, "secret-primary", "test-model")
	studio := agent.StudioConfig{
		Default: "support",
		Agents:  []agent.Profile{{ID: "support", Name: "Support", ProviderID: "primary", Runtime: "native"}},
	}
	if err := agent.ValidateStudioIntegrations(ctx, studio, "default"); err != nil {
		t.Fatal(err)
	}
	if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
		t.Fatal(err)
	}
	var traces []agent.TraceStep
	outcome, err := agent.RunDetailed(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{
		Studio:    &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]},
		Trace:     func(step agent.TraceStep) { traces = append(traces, step) },
		Workspace: "default",
	})
	if err != nil || outcome.Output != "provider hello" || outcome.Runtime != "google_adk" || outcome.ProviderID != "primary" {
		t.Fatalf("unified provider run: %v %#v", err, outcome)
	}
	if hits.Load() != 1 {
		t.Fatalf("provider hits: %d", hits.Load())
	}
	if outcome.Usage.InputTokens != 11 || outcome.Usage.OutputTokens != 5 {
		t.Fatalf("usage not propagated: %#v", outcome.Usage)
	}
	foundModelCall, foundTool, foundRuntime := false, false, false
	for _, step := range traces {
		if step.Tool == "model_call" && step.ProviderID == "primary" && step.Runtime == "google_adk" {
			foundModelCall = true
		}
		if step.Tool == "respond" && step.Provider == "openai_compatible" && step.Model == "test-model" {
			foundTool = true
		}
		if step.Runtime == "google_adk" {
			foundRuntime = true
		}
	}
	if !foundModelCall || !foundTool || !foundRuntime {
		t.Fatalf("runtime/provider trace missing: %#v", traces)
	}
}

func TestAgentProviderFallbackAndObservabilityIntegration(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		"CHICHI_MODEL_FALLBACK_ENABLED":   "true",
		"CHICHI_OPENTELEMETRY_ENABLED":    "true",
	}))
	ctx := client.Context()
	var primaryHits, fallbackHits atomic.Int64
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryHits.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"rate limited"}}`))
	}))
	defer primary.Close()
	fallback := toolReplyServer(t, "fallback hello", &fallbackHits, "secret-fallback")
	defer fallback.Close()
	saveProviderFixture(t, ctx, "primary", primary.URL, "secret-primary", "test-model")
	saveProviderFixture(t, ctx, "fallback", fallback.URL, "secret-fallback", "test-model")
	route := providers.Route{ID: "support-route", Workspace: "default", Primary: "primary", Fallbacks: []string{"fallback"}, MaxAttempts: 2, TotalTimeoutMS: 5000}
	if err := providers.SaveRoute(ctx, route, ""); err != nil {
		t.Fatal(err)
	}
	studio := agent.StudioConfig{
		Default: "support",
		Agents:  []agent.Profile{{ID: "support", Name: "Support", RouteID: "support-route"}},
	}
	if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
		t.Fatal(err)
	}
	outcome, err := agent.RunDetailed(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{
		Studio: &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]}, Workspace: "default",
	})
	if err != nil || outcome.Output != "fallback hello" || !outcome.FallbackUsed || outcome.ProviderID != "fallback" {
		t.Fatalf("fallback run: %v %#v", err, outcome)
	}
	if primaryHits.Load() != 1 || fallbackHits.Load() != 1 {
		t.Fatalf("attempt counts primary=%d fallback=%d", primaryHits.Load(), fallbackHits.Load())
	}
	traces, err := observability.ListRunTrace(ctx, "default", outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	fallbackSpan := false
	for _, trace := range traces {
		kinds[trace.Kind]++
		if trace.Kind == "model_call" && trace.Provider == "openai_compatible" {
			if fallback, ok := trace.Attributes["fallback"].(bool); ok && fallback {
				fallbackSpan = true
			}
		}
	}
	if kinds["agent"] != 1 || kinds["runtime"] != 1 || kinds["model_call"] < 2 || kinds["tool_call"] < 1 || !fallbackSpan {
		t.Fatalf("automatic traces incomplete: %#v %#v", kinds, traces)
	}
}

func TestAgentProviderFallbackDisabledAndNonRetryable(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true"}))
	ctx := client.Context()
	var primaryHits, fallbackHits atomic.Int64
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryHits.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad credentials"}}`))
	}))
	defer primary.Close()
	fallback := toolReplyServer(t, "should not run", &fallbackHits, "")
	defer fallback.Close()
	saveProviderFixture(t, ctx, "primary", primary.URL, "secret-primary", "test-model")
	saveProviderFixture(t, ctx, "fallback", fallback.URL, "", "test-model")
	if err := providers.SaveRoute(ctx, providers.Route{ID: "support-route", Workspace: "default", Primary: "primary", Fallbacks: []string{"fallback"}, MaxAttempts: 2}, ""); err != nil {
		t.Fatal(err)
	}
	studio := agent.StudioConfig{Default: "support", Agents: []agent.Profile{{ID: "support", Name: "Support", RouteID: "support-route"}}}
	if _, err := agent.Run(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{Studio: &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]}}); err == nil {
		t.Fatal("invalid credentials unexpectedly succeeded")
	}
	if fallbackHits.Load() != 0 {
		t.Fatalf("non-retryable failure triggered fallback: %d", fallbackHits.Load())
	}
}

func TestAgentADKRuntimeSessionAndRestart(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
	}))
	ctx := client.Context()
	var hits atomic.Int64
	server := toolReplyServer(t, "adk hello", &hits, "secret-adk")
	defer server.Close()
	saveProviderFixture(t, ctx, "adk-provider", server.URL, "secret-adk", "test-model")
	studio := agent.StudioConfig{
		Default: "support",
		Agents:  []agent.Profile{{ID: "support", Name: "Support", ProviderID: "adk-provider", Runtime: "google_adk"}},
	}
	if err := agent.ValidateStudioIntegrations(ctx, studio, "default"); err != nil {
		t.Fatal(err)
	}
	if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
		t.Fatal(err)
	}
	run := func() agent.Outcome {
		outcome, err := agent.RunDetailed(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{
			Studio:    &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]},
			SessionID: "phone:+628123456789", Workspace: "default",
		})
		if err != nil || outcome.Output != "adk hello" || outcome.Runtime != "google_adk" {
			t.Fatalf("adk run: %v %#v", err, outcome)
		}
		return outcome
	}
	first := run()
	second := run()
	if hits.Load() != 2 || first.RunID == second.RunID {
		t.Fatalf("adk runs: hits=%d ids=%s/%s", hits.Load(), first.RunID, second.RunID)
	}
	rows, err := db.Select[struct {
		SessionID string `db:"session_id"`
		UserID    string `db:"user_id"`
	}](ctx, "select session_id,user_id from chichi_adk_sessions")
	if err != nil || len(rows) != 1 || rows[0].UserID != "default" {
		t.Fatalf("adk session rows: %v %#v", err, rows)
	}
	if strings.Contains(rows[0].SessionID, "628123456789") {
		t.Fatal("ADK session ID leaked conversation identifier")
	}
	service := adk.NewDBSessionService()
	got, err := service.Get(ctx, &adksession.GetRequest{AppName: "chichi", UserID: "default", SessionID: rows[0].SessionID})
	if err != nil || got.Session.Events().Len() < 4 {
		t.Fatalf("persisted events after two turns: %v %d", err, got.Session.Events().Len())
	}
	resumed, err := agent.RunDetailed(ctx, agent.Config{}, "again", nil, "", agent.RunOptions{
		Studio:    &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]},
		SessionID: "phone:+628123456789", Workspace: "default",
	})
	if err != nil || resumed.Output != "adk hello" {
		t.Fatalf("adk resume: %v %#v", err, resumed)
	}
	got, err = service.Get(ctx, &adksession.GetRequest{AppName: "chichi", UserID: "default", SessionID: rows[0].SessionID})
	if err != nil || got.Session.Events().Len() < 6 {
		t.Fatalf("persisted events after restart: %v %d", err, got.Session.Events().Len())
	}
}

func TestAgentADKIgnoresObsoleteFlagsAndNormalizesLegacyRuntime(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_ADK_ENABLED":              "false",
		"CHICHI_ADK_DEFAULT_RUNTIME":      "false",
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
	}))
	ctx := client.Context()
	var hits atomic.Int64
	server := toolReplyServer(t, "adk always on", &hits, "secret-adk")
	defer server.Close()
	saveProviderFixture(t, ctx, "adk-always-provider", server.URL, "secret-adk", "test-model")
	studio := agent.StudioConfig{
		Default:        "support",
		DefaultRuntime: "native",
		Agents: []agent.Profile{{
			ID: "support", Name: "Support", ProviderID: "adk-always-provider", Runtime: "native",
		}},
	}
	if err := agent.ValidateStudioIntegrations(ctx, studio, "default"); err != nil {
		t.Fatalf("obsolete ADK flags or legacy runtime blocked validation: %v", err)
	}
	if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := agent.LoadStudio(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.DefaultRuntime != "" || loaded.Agents[0].Runtime != "" {
		t.Fatalf("legacy runtime selection was not normalized on load: %#v", loaded)
	}
	outcome, err := agent.Run(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{
		Studio: &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]},
	})
	if err != nil || outcome != "adk always on" || hits.Load() == 0 {
		t.Fatalf("ADK did not run with obsolete flags false: err=%v outcome=%q hits=%d", err, outcome, hits.Load())
	}
	if sessions, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default"); err != nil || sessions != 1 {
		t.Fatalf("ADK session missing after legacy normalization: %v count=%d", err, sessions)
	}
	unknown := agent.StudioConfig{Agents: []agent.Profile{{ID: "support", Name: "Support", Runtime: "unknown-engine"}}}
	if err := unknown.Validate(); err == nil {
		t.Fatal("unknown runtime value was accepted")
	}
}
