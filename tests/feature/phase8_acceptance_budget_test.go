package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app/database/migrations"
	"app/services/acceptancebudget"
	"app/services/agent"
	"app/services/agent/providers"
	"app/services/gateways"
	"app/services/inbox"
	"app/tests"

	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
)

const p8BudgetTestModel = "google/gemma-4-26b-a4b-it:free"

type p8RoundTripFunc func(*http.Request) (*http.Response, error)

func (f p8RoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func p8JSONResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

const p8ProviderSuccessBody = `{"model":"google/gemma-4-26b-a4b-it:free","choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"tool_calls":[{"id":"call-1","type":"function","function":{"name":"respond","arguments":"{\"reply\":\"ok\"}"}}]}}],"usage":{"prompt_tokens":3,"completion_tokens":2,"cost":0}}`

func p8CompletionRequest() providers.Request {
	return providers.Request{
		Model:     p8BudgetTestModel,
		Messages:  []providers.Message{{Role: "user", Content: "synthetic budget test"}},
		MaxTokens: 8,
	}
}

func TestPhase8AcceptanceBudgetSingleProcessAndDefaultLimit(t *testing.T) {
	t.Run("default five requests exhausted atomically", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_ACCEPTANCE_BUDGET_ID":  "run-default-five",
			"CHICHI_ACCEPTANCE_PROCESS_ID": "unit-process-a",
		}))
		ctx := client.Context()
		var hits atomic.Int64
		provider, err := providers.NewProvider(providers.Config{
			ID: "p8-budget-openrouter", Type: providers.TypeOpenRouter, DisplayName: "OpenRouter",
			Model: p8BudgetTestModel, APIKey: "unit-test-key", TimeoutMS: 5000, Enabled: true,
			Transport: p8RoundTripFunc(func(r *http.Request) (*http.Response, error) {
				hits.Add(1)
				return p8JSONResponse(200, p8ProviderSuccessBody), nil
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 5; i++ {
			if _, err := provider.Complete(ctx, p8CompletionRequest()); err != nil {
				t.Fatalf("request %d unexpectedly rejected: %v", i+1, err)
			}
		}
		_, err = provider.Complete(ctx, p8CompletionRequest())
		if err == nil || !providers.IsBudgetExhausted(err) || providers.ClassifyError(err).Kind != providers.ErrBudgetExhausted {
			t.Fatalf("sixth request not rejected with dedicated budget_exhausted: %v", err)
		}
		if hits.Load() != 5 {
			t.Fatalf("transport invoked beyond budget: hits=%d", hits.Load())
		}
		status, err := acceptancebudget.Current(ctx)
		if err != nil || !status.Active || status.MaxRequests != 5 || status.Reserved != 5 || status.Remaining != 0 {
			t.Fatalf("unexpected budget status: %#v err=%v", status, err)
		}
		var rows []struct {
			Sequence    int    `db:"sequence"`
			Provider    string `db:"provider"`
			Model       string `db:"requested_model"`
			Endpoint    string `db:"endpoint_class"`
			ProcessID   string `db:"process_id"`
			ResultClass string `db:"result_class"`
			HTTPStatus  *int   `db:"http_status"`
			IsRetry     bool   `db:"is_retry"`
			IsFallback  bool   `db:"is_fallback"`
			TimedOut    bool   `db:"timed_out"`
		}
		rows, err = db.Select[struct {
			Sequence    int    `db:"sequence"`
			Provider    string `db:"provider"`
			Model       string `db:"requested_model"`
			Endpoint    string `db:"endpoint_class"`
			ProcessID   string `db:"process_id"`
			ResultClass string `db:"result_class"`
			HTTPStatus  *int   `db:"http_status"`
			IsRetry     bool   `db:"is_retry"`
			IsFallback  bool   `db:"is_fallback"`
			TimedOut    bool   `db:"timed_out"`
		}](ctx, "select sequence,provider,requested_model,endpoint_class,process_id,result_class,http_status,is_retry,is_fallback,timed_out from chichi_acceptance_model_requests where budget_id=? order by sequence", "run-default-five")
		if err != nil || len(rows) != 5 {
			t.Fatalf("budget ledger rows: err=%v count=%d", err, len(rows))
		}
		for i, row := range rows {
			if row.Sequence != i+1 || row.Provider != "openrouter" || row.Model != p8BudgetTestModel || row.Endpoint != "chat_completions" ||
				row.ProcessID != "unit-process-a" || row.ResultClass != "completed" || row.HTTPStatus == nil || *row.HTTPStatus != 200 ||
				row.IsRetry || row.IsFallback || row.TimedOut {
				t.Fatalf("unexpected ledger row %d: %#v", i+1, row)
			}
		}
	})

	t.Run("misconfigured guard fails closed before transmission", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS": "3",
		}))
		ctx := client.Context()
		var hits atomic.Int64
		provider, err := providers.NewProvider(providers.Config{
			ID: "p8-budget-invalid", Type: providers.TypeOpenRouter, DisplayName: "OpenRouter",
			Model: p8BudgetTestModel, APIKey: "unit-test-key", TimeoutMS: 5000, Enabled: true,
			Transport: p8RoundTripFunc(func(r *http.Request) (*http.Response, error) {
				hits.Add(1)
				return p8JSONResponse(200, p8ProviderSuccessBody), nil
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = provider.Complete(ctx, p8CompletionRequest())
		if err == nil || providers.IsBudgetExhausted(err) || !strings.Contains(err.Error(), "budget") {
			t.Fatalf("misconfigured acceptance guard did not fail closed: %v", err)
		}
		if hits.Load() != 0 {
			t.Fatalf("request reached external transport despite invalid guard: hits=%d", hits.Load())
		}
	})
}

func TestPhase8AcceptanceBudgetTimeoutAnd429ConsumeUnits(t *testing.T) {
	t.Run("timeout consumes reservation and never refunds", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_ACCEPTANCE_BUDGET_ID":          "run-timeout",
			"CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS": "2",
			"CHICHI_ACCEPTANCE_PROCESS_ID":         "timeout-test",
		}))
		ctx := client.Context()
		var hits atomic.Int64
		var mode atomic.Int64 // 0 = timeout, 1 = success
		provider, err := providers.NewProvider(providers.Config{
			ID: "p8-timeout-provider", Type: providers.TypeOpenRouter, DisplayName: "OpenRouter",
			Model: p8BudgetTestModel, APIKey: "unit-test-key", TimeoutMS: 100, Enabled: true,
			Transport: p8RoundTripFunc(func(r *http.Request) (*http.Response, error) {
				hits.Add(1)
				if mode.Load() == 0 {
					<-r.Context().Done()
					return nil, r.Context().Err()
				}
				return p8JSONResponse(200, p8ProviderSuccessBody), nil
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = provider.Complete(ctx, p8CompletionRequest())
		if err == nil || providers.ClassifyError(err).Kind != providers.ErrTimeout {
			t.Fatalf("expected provider timeout, got %v", err)
		}
		status, err := acceptancebudget.Current(ctx)
		if err != nil || status.Reserved != 1 || status.Remaining != 1 {
			t.Fatalf("timeout did not consume budget: #%v err=%v", status, err)
		}
		var row struct {
			ResultClass string `db:"result_class"`
			HTTPStatus  *int   `db:"http_status"`
			TimedOut    bool   `db:"timed_out"`
		}
		row, err = db.SelectOne[struct {
			ResultClass string `db:"result_class"`
			HTTPStatus  *int   `db:"http_status"`
			TimedOut    bool   `db:"timed_out"`
		}](ctx, "select result_class,http_status,timed_out from chichi_acceptance_model_requests where budget_id=? and sequence=1", "run-timeout")
		if err != nil || row.ResultClass != "timeout" || row.TimedOut != true || row.HTTPStatus != nil {
			t.Fatalf("timeout ledger metadata wrong: %#v err=%v", row, err)
		}
		mode.Store(1)
		if _, err := provider.Complete(ctx, p8CompletionRequest()); err != nil {
			t.Fatalf("second reserved request failed: %v", err)
		}
		_, err = provider.Complete(ctx, p8CompletionRequest())
		if err == nil || !providers.IsBudgetExhausted(err) || hits.Load() != 2 {
			t.Fatalf("third request not blocked: err=%v hits=%d", err, hits.Load())
		}
	})

	t.Run("HTTP 429 consumes reservation", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_ACCEPTANCE_BUDGET_ID":          "run-429",
			"CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS": "2",
		}))
		ctx := client.Context()
		provider, err := providers.NewProvider(providers.Config{
			ID: "p8-429-provider", Type: providers.TypeOpenRouter, DisplayName: "OpenRouter",
			Model: p8BudgetTestModel, APIKey: "unit-test-key", TimeoutMS: 5000, Enabled: true,
			Transport: p8RoundTripFunc(func(r *http.Request) (*http.Response, error) {
				return p8JSONResponse(429, `{"error":{"message":"rate limited upstream"}}`), nil
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = provider.Complete(ctx, p8CompletionRequest())
		if err == nil || providers.ClassifyError(err).Kind != providers.ErrRateLimited || providers.ClassifyError(err).Status != 429 {
			t.Fatalf("expected 429 rate limit error, got %v", err)
		}
		status, err := acceptancebudget.Current(ctx)
		if err != nil || status.Reserved != 1 || status.Remaining != 1 {
			t.Fatalf("429 did not consume budget: %#v err=%v", status, err)
		}
		row, err := db.SelectOne[struct {
			ResultClass string `db:"result_class"`
			HTTPStatus  *int   `db:"http_status"`
			TimedOut    bool   `db:"timed_out"`
		}](ctx, "select result_class,http_status,timed_out from chichi_acceptance_model_requests where budget_id=? and sequence=1", "run-429")
		if err != nil || row.ResultClass != "http_error" || row.HTTPStatus == nil || *row.HTTPStatus != 429 || row.TimedOut {
			t.Fatalf("429 ledger metadata wrong: %#v err=%v", row, err)
		}
	})
}

func TestPhase8AcceptanceBudgetFallbackAndAutomaticRetryConsumeUnits(t *testing.T) {
	t.Run("fallback attempt consumes another unit and records fallback metadata", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_ACCEPTANCE_BUDGET_ID":          "run-fallback",
			"CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS": "3",
		}))
		ctx := client.Context()
		var primaryHits, fallbackHits atomic.Int64
		primary := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
			primaryHits.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"error":{"message":"primary unavailable"}}`)
		})
		fallback := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
			fallbackHits.Add(1)
			adkToolCallReply(w, "p8-fallback-call", "respond", map[string]any{"reply": "fallback ok"}, 3, 2)
		})
		saveProviderFixture(t, ctx, "p8-budget-primary", primary.server.URL, "primary-secret", "test-model")
		saveProviderFixture(t, ctx, "p8-budget-fallback", fallback.server.URL, "fallback-secret", "test-model")
		route := providers.Route{ID: "default", Workspace: "default", Primary: "p8-budget-primary", Fallbacks: []string{"p8-budget-fallback"}, MaxAttempts: 2}
		p4SaveRoute(t, ctx, route)
		registry, err := providers.LoadRegistryForWorkspace(ctx, "default")
		if err != nil {
			t.Fatal(err)
		}
		routes, err := providers.ListRoutesForWorkspace(ctx, "default")
		if err != nil || len(routes) != 1 {
			t.Fatalf("routes: %v %#v", err, routes)
		}
		result, err := providers.NewRouter(registry).Complete(ctx, routes[0], p8CompletionRequest())
		if err != nil || result.UsedProviderID != "p8-budget-fallback" || !result.FallbackUsed {
			t.Fatalf("fallback route failed: result=%#v err=%v", result, err)
		}
		if primaryHits.Load() != 1 || fallbackHits.Load() != 1 {
			t.Fatalf("provider hits primary=%d fallback=%d", primaryHits.Load(), fallbackHits.Load())
		}
		var rows []struct {
			Sequence    int    `db:"sequence"`
			ProviderID  string `db:"provider"` // ledger schema is shared; query result_class/is_fallback
			ResultClass string `db:"result_class"`
			HTTPStatus  *int   `db:"http_status"`
			IsFallback  bool   `db:"is_fallback"`
		}
		rows, err = db.Select[struct {
			Sequence    int    `db:"sequence"`
			ProviderID  string `db:"provider"`
			ResultClass string `db:"result_class"`
			HTTPStatus  *int   `db:"http_status"`
			IsFallback  bool   `db:"is_fallback"`
		}](ctx, "select sequence,provider,result_class,http_status,is_fallback from chichi_acceptance_model_requests where budget_id=? order by sequence", "run-fallback")
		if err != nil || len(rows) != 2 {
			t.Fatalf("fallback ledger rows: %v %#v", err, rows)
		}
		if rows[0].ResultClass != "http_error" || rows[0].HTTPStatus == nil || *rows[0].HTTPStatus != 503 || rows[0].IsFallback {
			t.Fatalf("primary attempt ledger wrong: %#v", rows[0])
		}
		if rows[1].ResultClass != "completed" || rows[1].HTTPStatus == nil || *rows[1].HTTPStatus != 200 || !rows[1].IsFallback {
			t.Fatalf("fallback attempt ledger wrong: %#v", rows[1])
		}
		status, err := acceptancebudget.Current(ctx)
		if err != nil || status.Reserved != 2 || status.Remaining != 1 {
			t.Fatalf("fallback did not consume two units: %#v err=%v", status, err)
		}
	})

	t.Run("provider automatic retry consumes another unit", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_ACCEPTANCE_BUDGET_ID":          "run-retry",
			"CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS": "3",
		}))
		ctx := client.Context()
		var hits atomic.Int64
		server := newScriptedProviderServer(t, func(index int, _ providerRequestSnapshot, w http.ResponseWriter) {
			hits.Add(1)
			if index == 0 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = io.WriteString(w, `{"error":{"message":"temporary outage"}}`)
				return
			}
			adkToolCallReply(w, "p8-retry-call", "respond", map[string]any{"reply": "retry ok"}, 3, 2)
		})
		cfg := providers.Config{
			ID: "p8-budget-retry", Workspace: "default", Type: providers.TypeOpenAICompatible, DisplayName: "Retry Provider",
			BaseURL: server.server.URL + "/v1", Model: "test-model", APIKey: "retry-secret", TimeoutMS: 5000, MaxRetries: 1, Enabled: true,
		}
		if err := providers.SaveStored(ctx, cfg, ""); err != nil {
			t.Fatal(err)
		}
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p8-budget-retry", MaxAttempts: 2})
		registry, err := providers.LoadRegistryForWorkspace(ctx, "default")
		if err != nil {
			t.Fatal(err)
		}
		routes, err := providers.ListRoutesForWorkspace(ctx, "default")
		if err != nil || len(routes) != 1 {
			t.Fatalf("routes: %v %#v", err, routes)
		}
		result, err := providers.NewRouter(registry).Complete(ctx, routes[0], p8CompletionRequest())
		if err != nil || result.Response.Model != "test-model" || hits.Load() != 2 {
			t.Fatalf("automatic retry failed: result=%#v err=%v hits=%d", result, err, hits.Load())
		}
		var rows []struct {
			Sequence    int    `db:"sequence"`
			ResultClass string `db:"result_class"`
			IsRetry     bool   `db:"is_retry"`
			IsFallback  bool   `db:"is_fallback"`
		}
		rows, err = db.Select[struct {
			Sequence    int    `db:"sequence"`
			ResultClass string `db:"result_class"`
			IsRetry     bool   `db:"is_retry"`
			IsFallback  bool   `db:"is_fallback"`
		}](ctx, "select sequence,result_class,is_retry,is_fallback from chichi_acceptance_model_requests where budget_id=? order by sequence", "run-retry")
		if err != nil || len(rows) != 2 || rows[0].IsRetry || !rows[1].IsRetry || rows[0].IsFallback || rows[1].IsFallback {
			t.Fatalf("automatic retry ledger metadata wrong: err=%v rows=%#v", err, rows)
		}
	})

	t.Run("fallback provider is not called when remaining budget is exhausted", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_ACCEPTANCE_BUDGET_ID":          "run-fallback-exhausted",
			"CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS": "1",
		}))
		ctx := client.Context()
		var primaryHits, fallbackHits atomic.Int64
		primary := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
			primaryHits.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"error":{"message":"primary unavailable"}}`)
		})
		fallback := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
			fallbackHits.Add(1)
			adkToolCallReply(w, "p8-must-not-run", "respond", map[string]any{"reply": "fallback should not run"}, 3, 2)
		})
		saveProviderFixture(t, ctx, "p8-exhaust-primary", primary.server.URL, "secret", "test-model")
		saveProviderFixture(t, ctx, "p8-exhaust-fallback", fallback.server.URL, "secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{
			ID: "default", Workspace: "default", Primary: "p8-exhaust-primary",
			Fallbacks: []string{"p8-exhaust-fallback"}, MaxAttempts: 2,
		})
		registry, err := providers.LoadRegistryForWorkspace(ctx, "default")
		if err != nil {
			t.Fatal(err)
		}
		routes, err := providers.ListRoutesForWorkspace(ctx, "default")
		if err != nil || len(routes) != 1 {
			t.Fatalf("routes: %v %#v", err, routes)
		}
		_, err = providers.NewRouter(registry).Complete(ctx, routes[0], p8CompletionRequest())
		if err == nil || !providers.IsBudgetExhausted(err) || primaryHits.Load() != 1 || fallbackHits.Load() != 0 {
			t.Fatalf("fallback escaped exhausted budget: err=%v primary=%d fallback=%d", err, primaryHits.Load(), fallbackHits.Load())
		}
		if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_acceptance_model_requests where budget_id=?", "run-fallback-exhausted"); err != nil || count != 1 {
			t.Fatalf("exhausted fallback ledger rows: err=%v count=%d", err, count)
		}
	})
}

func TestPhase8AcceptanceBudgetToolContinuationExhaustion(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_UNIFIED_PROVIDER_ENABLED":      "true",
		"CHICHI_ACCEPTANCE_BUDGET_ID":          "run-tool-continuation",
		"CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS": "1",
	}))
	ctx := client.Context()
	var hits atomic.Int64
	provider := newScriptedProviderServer(t, func(index int, _ providerRequestSnapshot, w http.ResponseWriter) {
		hits.Add(1)
		if index == 0 {
			adkToolCallReply(w, "p8-tool-first", "search_offerings", map[string]any{"query": "anything"}, 4, 2)
			return
		}
		http.Error(w, "tool continuation must not reach provider after budget exhaustion", http.StatusTooManyRequests)
	})
	saveProviderFixture(t, ctx, "p8-budget-tool-provider", provider.server.URL, "secret", "test-model")
	p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p8-budget-tool-provider", MaxAttempts: 1})
	outcome, err := agent.RunDetailed(ctx, agent.Config{}, "Look up anything", nil, "", agent.RunOptions{
		Workspace: "default", SessionID: "p8-budget-tool-session",
	})
	if err == nil || !providers.IsBudgetExhausted(err) || outcome.Result.Error == nil || outcome.Result.Error.Class != "budget_exhausted" {
		t.Fatalf("tool continuation exhaustion not classified: err=%v outcome=%#v", err, outcome)
	}
	if hits.Load() != 1 {
		t.Fatalf("tool continuation escaped budget: provider_hits=%d", hits.Load())
	}
	if sessions, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default"); err != nil || sessions != 0 {
		t.Fatalf("budget-exhausted attempt left partial session: %v count=%d", err, sessions)
	}
	if rows, err := db.SelectOne[int64](ctx, "select count(*) from chichi_acceptance_model_requests where budget_id=?", "run-tool-continuation"); err != nil || rows != 1 {
		t.Fatalf("tool continuation ledger rows: err=%v count=%d", err, rows)
	}
}

func TestPhase8AcceptanceBudgetSecondInboundCannotExceedLimit(t *testing.T) {
	const jid = "6283333333333@s.whatsapp.net"
	const secret = "p8-budget-webhook-secret-0123456789abcdef"
	var outboundCalls atomic.Int64
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		outboundCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"message_id":"p8-budget-out-1"}}`)
	}))
	defer gateway.Close()
	gatewayFile := p4WriteGatewayConfig(t, map[string]any{
		"whatsapp": map[string]any{
			"type": "gowa", "enabled": true, "url": gateway.URL, "account": "p8-budget-device", "device": "p8-budget-device",
			"auth": "basic", "username": "admin", "password": "secret", "secret": secret, "allowed": []string{jid},
		},
	})
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE":                       "true",
		"CHICHI_GATEWAYS_FILE":                 gatewayFile,
		"QUEUE_CONNECTION":                     "database",
		"CHICHI_UNIFIED_PROVIDER_ENABLED":      "true",
		"CHICHI_ACCEPTANCE_BUDGET_ID":          "run-inbox",
		"CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS": "1",
		"CHICHI_ACCEPTANCE_PROCESS_ID":         "inbox-process",
	}))
	ctx := client.Context()
	provider := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
		adkToolCallReply(w, "p8-budget-respond", "respond", map[string]any{"reply": "budgeted reply"}, 3, 2)
	})
	saveProviderFixture(t, ctx, "p8-budget-inbox-provider", provider.server.URL, "secret", "test-model")
	p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p8-budget-inbox-provider", MaxAttempts: 1})
	post := func(messageID, body string) string {
		envelope := []byte(`{"event":"message","device_id":"p8-budget-device","session_id":"p8-budget-device","payload":{"id":"` + messageID + `","chat_id":"` + jid + `","from":"` + jid + `","body":"` + body + `","is_from_me":false}}`)
		client.WithHeader("X-Hub-Signature-256", p4Sign(secret, envelope)).PostBody("/api/webhooks/whatsapp", "application/json", envelope).AssertStatus(202)
		_, eventKey := (gateways.Message{Account: "p8-budget-device", Chat: jid, Sender: jid, ID: messageID}).Keys("whatsapp")
		return eventKey
	}
	firstKey := post("p8-budget-msg-1", "first budgeted message")
	if err := (inbox.Process{EventKey: firstKey}).Handle(ctx); err != nil {
		t.Fatalf("first budgeted turn failed: %v", err)
	}
	firstRow, err := inbox.Load(ctx, firstKey)
	if err != nil || firstRow.Status != "sent" || provider.hits != 1 || outboundCalls.Load() != 1 {
		t.Fatalf("first turn state: err=%v row=%#v provider=%d outbound=%d", err, firstRow, provider.hits, outboundCalls.Load())
	}
	secondKey := post("p8-budget-msg-2", "unexpected second message")
	if err := (inbox.Process{EventKey: secondKey}).Handle(ctx); err != nil {
		t.Fatalf("budget-exhausted second turn returned retryable error: %v", err)
	}
	secondRow, err := inbox.Load(ctx, secondKey)
	if err != nil || secondRow.Status != "budget_exhausted" || secondRow.Answer != nil || secondRow.OutgoingID != nil {
		t.Fatalf("second turn was not preserved as budget_exhausted: err=%v row=%#v", err, secondRow)
	}
	if provider.hits != 1 || outboundCalls.Load() != 1 {
		t.Fatalf("budget-exhausted turn reached provider or gateway: provider=%d outbound=%d", provider.hits, outboundCalls.Load())
	}
	if rows, err := db.SelectOne[int64](ctx, "select count(*) from chichi_acceptance_model_requests where budget_id=?", "run-inbox"); err != nil || rows != 1 {
		t.Fatalf("ledger rows for inbox run: err=%v count=%d", err, rows)
	}
	if err := (inbox.Process{EventKey: secondKey}).Handle(ctx); err != nil {
		t.Fatalf("budget_exhausted replay returned error: %v", err)
	}
	if provider.hits != 1 || outboundCalls.Load() != 1 {
		t.Fatalf("budget_exhausted replay transmitted request: provider=%d outbound=%d", provider.hits, outboundCalls.Load())
	}
}

func TestPhase8AcceptanceBudgetProcessRetryConsumesAdditionalUnit(t *testing.T) {
	const jid = "6284444444444@s.whatsapp.net"
	const secret = "p8-budget-retry-secret-0123456789abcdef"
	var outboundCalls atomic.Int64
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		outboundCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"message_id":"p8-budget-retry-out"}}`)
	}))
	defer gateway.Close()
	gatewayFile := p4WriteGatewayConfig(t, map[string]any{
		"whatsapp": map[string]any{
			"type": "gowa", "enabled": true, "url": gateway.URL, "account": "p8-retry-device", "device": "p8-retry-device",
			"auth": "basic", "username": "admin", "password": "secret", "secret": secret, "allowed": []string{jid},
		},
	})
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE":                       "true",
		"CHICHI_GATEWAYS_FILE":                 gatewayFile,
		"QUEUE_CONNECTION":                     "database",
		"CHICHI_UNIFIED_PROVIDER_ENABLED":      "true",
		"CHICHI_ACCEPTANCE_BUDGET_ID":          "run-process-retry",
		"CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS": "2",
		"CHICHI_ACCEPTANCE_PROCESS_ID":         "inbox-retry",
	}))
	ctx := client.Context()
	provider := newScriptedProviderServer(t, func(index int, _ providerRequestSnapshot, w http.ResponseWriter) {
		if index == 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"error":{"message":"temporary model outage"}}`)
			return
		}
		adkToolCallReply(w, "p8-process-retry-respond", "respond", map[string]any{"reply": "recovered on queue retry"}, 3, 2)
	})
	saveProviderFixture(t, ctx, "p8-process-retry-provider", provider.server.URL, "secret", "test-model")
	p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p8-process-retry-provider", MaxAttempts: 1})
	envelope := []byte(`{"event":"message","device_id":"p8-retry-device","session_id":"p8-retry-device","payload":{"id":"p8-retry-msg-1","chat_id":"` + jid + `","from":"` + jid + `","body":"retry this turn","is_from_me":false}}`)
	client.WithHeader("X-Hub-Signature-256", p4Sign(secret, envelope)).PostBody("/api/webhooks/whatsapp", "application/json", envelope).AssertStatus(202)
	_, eventKey := (gateways.Message{Account: "p8-retry-device", Chat: jid, Sender: jid, ID: "p8-retry-msg-1"}).Keys("whatsapp")
	if err := (inbox.Process{EventKey: eventKey}).Handle(ctx); err == nil {
		t.Fatal("first queue attempt unexpectedly succeeded")
	}
	if err := (inbox.Process{EventKey: eventKey}).Handle(ctx); err != nil {
		t.Fatalf("second queue attempt failed: %v", err)
	}
	row, err := inbox.Load(ctx, eventKey)
	if err != nil || row.Status != "sent" || outboundCalls.Load() != 1 || provider.hits != 2 {
		t.Fatalf("queue retry state: err=%v row=%#v outbound=%d provider=%d", err, row, outboundCalls.Load(), provider.hits)
	}
	rows, err := db.Select[struct {
		Sequence    int    `db:"sequence"`
		ResultClass string `db:"result_class"`
		IsRetry     bool   `db:"is_retry"`
	}](ctx, "select sequence,result_class,is_retry from chichi_acceptance_model_requests where budget_id=? order by sequence", "run-process-retry")
	if err != nil || len(rows) != 2 {
		t.Fatalf("process retry ledger: err=%v rows=%#v", err, rows)
	}
	if rows[0].ResultClass != "http_error" || rows[0].IsRetry || rows[1].ResultClass != "completed" || !rows[1].IsRetry {
		t.Fatalf("process retry ledger metadata wrong: %#v", rows)
	}
}

func TestPhase8OpenRouterRoutingUsesConfiguredFixedModel(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{}))
	ctx := client.Context()
	if err := (agent.Config{Provider: "openrouter", Model: p8BudgetTestModel, Key: "unit-test-key"}).Validate(); err != nil {
		t.Fatalf("fixed Gemma model rejected by legacy OpenRouter validation: %v", err)
	}
	var captured *http.Request
	var capturedBody map[string]any
	provider, err := providers.NewProvider(providers.Config{
		ID: "p8-routing-openrouter", Type: providers.TypeOpenRouter, DisplayName: "OpenRouter",
		Model: p8BudgetTestModel, APIKey: "unit-test-key", TimeoutMS: 5000, Enabled: true,
		Transport: p8RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			captured = r.Clone(context.Background())
			_ = json.NewDecoder(r.Body).Decode(&capturedBody)
			body := strings.Replace(p8ProviderSuccessBody, p8BudgetTestModel, "returned-upstream-model:free", 1)
			return p8JSONResponse(200, body), nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := provider.Complete(ctx, p8CompletionRequest())
	if err != nil {
		t.Fatal(err)
	}
	if captured == nil {
		t.Fatal("provider transport was not invoked")
	}
	if captured.Method != http.MethodPost || captured.URL.Scheme != "https" || captured.URL.Host != "openrouter.ai" || captured.URL.Path != "/api/v1/chat/completions" {
		t.Fatalf("OpenRouter adapter routed to unexpected endpoint: %s %s", captured.Method, captured.URL.String())
	}
	if strings.Contains(captured.URL.Host, "googleapis.com") {
		t.Fatalf("OpenRouter adapter bypassed OpenRouter to Google API: %s", captured.URL.String())
	}
	if capturedBody["model"] != p8BudgetTestModel {
		t.Fatalf("requested model not propagated exactly: %#v", capturedBody["model"])
	}
	if resp.Provider != "openrouter" || resp.Model != "returned-upstream-model:free" {
		t.Fatalf("actual returned provider/model identity not preserved: %#v", resp)
	}
}

func p8CleanHelperEnv(extra ...string) []string {
	prefixes := []string{
		"CHICHI_BUDGET_HELPER=", "CHICHI_BUDGET_HELPER_DSN=", "CHICHI_BUDGET_HELPER_URL=",
		"CHICHI_BUDGET_HELPER_MODEL=", "CHICHI_BUDGET_HELPER_MODE=",
		"CHICHI_ACCEPTANCE_BUDGET_ID=", "CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS=", "CHICHI_ACCEPTANCE_PROCESS_ID=",
	}
	out := make([]string, 0, len(os.Environ())+len(extra))
	for _, item := range os.Environ() {
		skip := false
		for _, prefix := range prefixes {
			if strings.HasPrefix(strings.ToUpper(item), prefix) {
				skip = true
				break
			}
		}
		if !skip {
			out = append(out, item)
		}
	}
	return append(out, extra...)
}

func TestPhase8AcceptanceBudgetHelperProcess(t *testing.T) {
	if os.Getenv("CHICHI_BUDGET_HELPER") != "1" {
		t.Skip("helper process only")
	}
	dsn := os.Getenv("CHICHI_BUDGET_HELPER_DSN")
	if dsn == "" {
		fmt.Println("HELPER_ERROR=missing_dsn")
		os.Exit(2)
	}
	conn, err := db.Open(db.Config{URL: dsn}, postgres.Driver)
	if err != nil {
		fmt.Println("HELPER_ERROR=" + err.Error())
		os.Exit(2)
	}
	defer conn.Close()
	ctx := conn.Context(context.Background())
	model := os.Getenv("CHICHI_BUDGET_HELPER_MODEL")
	if model == "" {
		model = p8BudgetTestModel
	}
	if os.Getenv("CHICHI_BUDGET_HELPER_MODE") == "reserve_exit" {
		reservation, err := acceptancebudget.Reserve(ctx, "openrouter", model, "chat_completions")
		if err != nil {
			fmt.Println("HELPER_ERROR=" + err.Error())
			os.Exit(2)
		}
		fmt.Printf("HELPER=RESERVED:%d\n", reservation.Sequence)
		os.Exit(0)
	}
	target, err := url.Parse(os.Getenv("CHICHI_BUDGET_HELPER_URL"))
	if err != nil || target.Host == "" {
		fmt.Println("HELPER_ERROR=missing_mock_url")
		os.Exit(2)
	}
	provider, err := providers.NewProvider(providers.Config{
		ID: "p8-budget-helper", Type: providers.TypeOpenRouter, DisplayName: "OpenRouter",
		Model: model, APIKey: "helper-test-key", TimeoutMS: 5000, Enabled: true,
		Transport: p8RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			clone := r.Clone(r.Context())
			clone.URL.Scheme = target.Scheme
			clone.URL.Host = target.Host
			clone.Host = target.Host
			return http.DefaultTransport.RoundTrip(clone)
		}),
	})
	if err != nil {
		fmt.Println("HELPER_ERROR=" + err.Error())
		os.Exit(2)
	}
	resp, err := provider.Complete(ctx, providers.Request{
		Model: model, Messages: []providers.Message{{Role: "user", Content: "helper request"}}, MaxTokens: 8,
	})
	if err != nil {
		if providers.IsBudgetExhausted(err) || providers.ClassifyError(err).Kind == providers.ErrBudgetExhausted {
			fmt.Println("HELPER=BUDGET_EXHAUSTED")
			os.Exit(0)
		}
		fmt.Println("HELPER_ERROR=" + string(providers.ClassifyError(err).Kind))
		os.Exit(2)
	}
	fmt.Printf("HELPER=OK:%s\n", resp.Model)
}

func p8RunBudgetHelper(t *testing.T, dsn, mockURL, runID, limit, processID, mode string) (string, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestPhase8AcceptanceBudgetHelperProcess$", "-test.v=false")
	cmd.Env = p8CleanHelperEnv(
		"CHICHI_BUDGET_HELPER=1",
		"CHICHI_BUDGET_HELPER_DSN="+dsn,
		"CHICHI_BUDGET_HELPER_URL="+mockURL,
		"CHICHI_BUDGET_HELPER_MODEL="+p8BudgetTestModel,
		"CHICHI_BUDGET_HELPER_MODE="+mode,
		"CHICHI_ACCEPTANCE_BUDGET_ID="+runID,
		"CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS="+limit,
		"CHICHI_ACCEPTANCE_PROCESS_ID="+processID,
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func p8CreateDisposablePostgres(t *testing.T) (string, func()) {
	t.Helper()
	base := strings.TrimSpace(os.Getenv("CHICHI_ACCEPTANCE_TEST_DATABASE_URL"))
	if base == "" {
		t.Skip("CHICHI_ACCEPTANCE_TEST_DATABASE_URL not set; PostgreSQL cross-process budget test skipped")
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("chichi_budget_%d", time.Now().UnixNano())
	temp := *u
	temp.Path = "/" + name
	dsn := temp.String()
	drivers := []db.Driver{postgres.Driver}
	if err := db.CreateDatabase(context.Background(), db.Config{URL: dsn}, drivers...); err != nil {
		t.Fatalf("create disposable budget database: %v", err)
	}
	cleanup := func() {
		admin := *u
		if admin.Path == "" || admin.Path == "/" || u.Path == "" {
			admin.Path = "/postgres"
		}
		conn, err := db.Open(db.Config{URL: admin.String()}, drivers...)
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = db.Exec(conn.Context(context.Background()), "drop database if exists "+name)
	}
	t.Cleanup(cleanup)
	conn, err := db.Open(db.Config{URL: dsn}, drivers...)
	if err != nil {
		t.Fatalf("open disposable budget database: %v", err)
	}
	defer conn.Close()
	ctx := conn.Context(context.Background())
	if _, err := (db.Migrator{DB: conn, Migrations: migrations.All}).Migrate(ctx); err != nil {
		t.Fatalf("migrate disposable budget database: %v", err)
	}
	return dsn, cleanup
}

func TestPhase8AcceptanceBudgetCrossProcessPostgres(t *testing.T) {
	dsn, _ := p8CreateDisposablePostgres(t)
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, p8ProviderSuccessBody)
	}))
	defer server.Close()
	parent, err := db.Open(db.Config{URL: dsn}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	ctx := parent.Context(context.Background())

	t.Run("twelve concurrent processes enforce limit five", func(t *testing.T) {
		const runID = "run-concurrent-five"
		const limit = "5"
		const helpers = 12
		var wg sync.WaitGroup
		outputs := make([]string, helpers)
		errs := make([]error, helpers)
		for i := 0; i < helpers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				outputs[i], errs[i] = p8RunBudgetHelper(t, dsn, server.URL, runID, limit, fmt.Sprintf("helper-%02d", i), "")
			}(i)
		}
		wg.Wait()
		okCount, exhaustedCount := 0, 0
		for i := 0; i < helpers; i++ {
			if errs[i] != nil {
				t.Fatalf("helper %d failed: %v output=%s", i, errs[i], outputs[i])
			}
			if strings.Contains(outputs[i], "HELPER=OK:") {
				okCount++
			}
			if strings.Contains(outputs[i], "HELPER=BUDGET_EXHAUSTED") {
				exhaustedCount++
			}
		}
		if okCount != 5 || exhaustedCount != 7 || hits.Load() != 5 {
			t.Fatalf("cross-process concurrency escaped budget: ok=%d exhausted=%d network_hits=%d", okCount, exhaustedCount, hits.Load())
		}
		var budget struct {
			MaxRequests      int `db:"max_requests"`
			ReservedRequests int `db:"reserved_requests"`
		}
		budget, err := db.SelectOne[struct {
			MaxRequests      int `db:"max_requests"`
			ReservedRequests int `db:"reserved_requests"`
		}](ctx, "select max_requests,reserved_requests from chichi_acceptance_model_budgets where budget_id=?", runID)
		if err != nil || budget.MaxRequests != 5 || budget.ReservedRequests != 5 {
			t.Fatalf("shared budget row after concurrency: %#v err=%v", budget, err)
		}
		var ledger []struct {
			Sequence    int    `db:"sequence"`
			ProcessID   string `db:"process_id"`
			Provider    string `db:"provider"`
			Model       string `db:"requested_model"`
			ResultClass string `db:"result_class"`
		}
		ledger, err = db.Select[struct {
			Sequence    int    `db:"sequence"`
			ProcessID   string `db:"process_id"`
			Provider    string `db:"provider"`
			Model       string `db:"requested_model"`
			ResultClass string `db:"result_class"`
		}](ctx, "select sequence,process_id,provider,requested_model,result_class from chichi_acceptance_model_requests where budget_id=? order by sequence", runID)
		if err != nil || len(ledger) != 5 {
			t.Fatalf("ledger rows after concurrency: err=%v count=%d", err, len(ledger))
		}
		processes := map[string]bool{}
		for i, row := range ledger {
			if row.Sequence != i+1 || row.ProcessID == "" || row.Provider != "openrouter" ||
				row.Model != p8BudgetTestModel || row.ResultClass != "completed" {
				t.Fatalf("ledger row %d wrong: %#v", i+1, row)
			}
			processes[row.ProcessID] = true
		}
		if len(processes) != 5 {
			t.Fatalf("expected five distinct helper processes in ledger: %#v", processes)
		}
	})

	t.Run("crashed reservation is never released", func(t *testing.T) {
		const runID = "run-crash-reservation"
		before := hits.Load()
		out, err := p8RunBudgetHelper(t, dsn, server.URL, runID, "2", "crash-helper", "reserve_exit")
		if err != nil || !strings.Contains(out, "HELPER=RESERVED:1") {
			t.Fatalf("reserve-exit helper failed: err=%v output=%s", err, out)
		}
		if hits.Load() != before {
			t.Fatalf("reserve_exit unexpectedly transmitted a request")
		}
		row, err := db.SelectOne[struct {
			ReservedRequests int `db:"reserved_requests"`
		}](ctx, "select reserved_requests from chichi_acceptance_model_budgets where budget_id=?", runID)
		if err != nil || row.ReservedRequests != 1 {
			t.Fatalf("crash reservation not held: %#v err=%v", row, err)
		}
		ledger, err := db.SelectOne[struct {
			ResultClass string `db:"result_class"`
			ProcessID   string `db:"process_id"`
		}](ctx, "select result_class,process_id from chichi_acceptance_model_requests where budget_id=? and sequence=1", runID)
		if err != nil || ledger.ResultClass != "reserved" || ledger.ProcessID != "crash-helper" {
			t.Fatalf("crash ledger row wrong: %#v err=%v", ledger, err)
		}
		out, err = p8RunBudgetHelper(t, dsn, server.URL, runID, "2", "after-crash-1", "")
		if err != nil || !strings.Contains(out, "HELPER=OK:") {
			t.Fatalf("helper after crashed reservation failed: err=%v output=%s", err, out)
		}
		if hits.Load() != before+1 {
			t.Fatalf("unexpected hits after second helper: got=%d want=%d", hits.Load(), before+1)
		}
		out, err = p8RunBudgetHelper(t, dsn, server.URL, runID, "2", "after-crash-2", "")
		if err != nil || !strings.Contains(out, "HELPER=BUDGET_EXHAUSTED") {
			t.Fatalf("third helper not budget exhausted: err=%v output=%s", err, out)
		}
		if hits.Load() != before+1 {
			t.Fatalf("exhausted helper reached network: hits=%d", hits.Load())
		}
	})

	t.Run("independent budget IDs are isolated", func(t *testing.T) {
		before := hits.Load()
		var wg sync.WaitGroup
		outputs := make([]string, 2)
		errs := make([]error, 2)
		ids := []string{"run-independent-a", "run-independent-b"}
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				outputs[i], errs[i] = p8RunBudgetHelper(t, dsn, server.URL, ids[i], "1", fmt.Sprintf("independent-%d", i), "")
			}(i)
		}
		wg.Wait()
		for i := 0; i < 2; i++ {
			if errs[i] != nil || !strings.Contains(outputs[i], "HELPER=OK:") {
				t.Fatalf("independent run %s failed: err=%v output=%s", ids[i], errs[i], outputs[i])
			}
		}
		if hits.Load() != before+2 {
			t.Fatalf("independent budget IDs unexpectedly shared a limit: hits=%d", hits.Load())
		}
		for _, id := range ids {
			var count int
			count, err := db.SelectOne[int](ctx, "select reserved_requests from chichi_acceptance_model_budgets where budget_id=?", id)
			if err != nil || count != 1 {
				t.Fatalf("independent budget %s row: count=%d err=%v", id, count, err)
			}
		}
	})
}
