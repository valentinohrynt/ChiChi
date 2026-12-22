package feature_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"app/services/agent"
	"app/services/agent/adk"
	"app/services/agent/providers"
	"app/services/gateways"
	"app/services/inbox"
	"app/services/integrations"
	"app/tests"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	adksession "google.golang.org/adk/session"
)

func TestPhase8RemediationCatalogToolSurfaceAndRetryRollback(t *testing.T) {
	const jid = "6281111111111@s.whatsapp.net"
	const secret = "p8-remediation-webhook-secret-0123456789abcdef"
	const question = "Find P8-REMEDIATION-1 rain jacket"

	var outboundCalls atomic.Int64
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		outboundCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"message_id":"p8-remediation-out-1"}}`)
	}))
	defer gateway.Close()
	gatewayFile := p4WriteGatewayConfig(t, map[string]any{
		"whatsapp": map[string]any{
			"type": "gowa", "enabled": true, "url": gateway.URL, "account": "p8-remediation-device", "device": "p8-remediation-device",
			"auth": "basic", "username": "admin", "password": "secret", "secret": secret, "allowed": []string{jid},
		},
	})
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE":                  "true",
		"CHICHI_GATEWAYS_FILE":            gatewayFile,
		"QUEUE_CONNECTION":                "database",
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		"CHICHI_OPENTELEMETRY_ENABLED":    "true",
	}))
	ctx := client.Context()
	p4InsertOffering(t, ctx, "P8-REMEDIATION-1", "product", "P8 Remediation Jacket", "Verified remediation catalog description", true)

	var mu sync.Mutex
	var snapshots []providerRequestSnapshot
	provider := newScriptedProviderServer(t, func(index int, req providerRequestSnapshot, w http.ResponseWriter) {
		mu.Lock()
		snapshots = append(snapshots, req)
		mu.Unlock()
		switch index {
		case 0:
			adkToolCallReply(w, "p8-search-1", "search_offerings", map[string]any{"query": "P8-REMEDIATION-1"}, 7, 3)
		case 1:
			// Invalid finish selection fails after a verified result; the failed
			// attempt must roll back before the queue retry starts cleanly.
			adkToolCallReply(w, "p8-finish-invalid", "finish", map[string]any{"ids": []string{"result_999"}}, 7, 3)
		case 2:
			adkToolCallReply(w, "p8-search-2", "search_offerings", map[string]any{"query": "P8-REMEDIATION-1"}, 7, 3)
		case 3:
			adkToolCallReply(w, "p8-finish", "finish", map[string]any{"ids": []string{"result_1"}}, 9, 2)
		default:
			http.Error(w, "unexpected extra model call", http.StatusTooManyRequests)
		}
	})
	saveProviderFixture(t, ctx, "p8-remediation-provider", provider.server.URL, "p8-remediation-secret", "test-model")
	p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p8-remediation-provider", MaxAttempts: 1})

	envelope := []byte(`{"event":"message","device_id":"p8-remediation-device","session_id":"p8-remediation-device","payload":{"id":"p8-remediation-msg-1","chat_id":"` + jid + `","from":"` + jid + `","body":"` + question + `","is_from_me":false}}`)
	client.WithHeader("X-Hub-Signature-256", p4Sign(secret, envelope)).PostBody("/api/webhooks/whatsapp", "application/json", envelope).AssertStatus(202)
	_, eventKey := (gateways.Message{Account: "p8-remediation-device", Chat: jid, Sender: jid, ID: "p8-remediation-msg-1"}).Keys("whatsapp")

	firstErr := (inbox.Process{EventKey: eventKey}).Handle(ctx)
	if firstErr == nil || !strings.Contains(firstErr.Error(), "unverified result") {
		t.Fatalf("expected verified-result rejection, got %v", firstErr)
	}
	row, err := inbox.Load(ctx, eventKey)
	if err != nil || row.Status != "pending" || row.GenerationAttempts != 1 || row.OutgoingID != nil || outboundCalls.Load() != 0 {
		t.Fatalf("failed attempt changed delivery state: err=%v row=%#v outbound=%d", err, row, outboundCalls.Load())
	}
	if sessions, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default"); err != nil || sessions != 0 {
		t.Fatalf("failed ADK attempt left partial session state: %v count=%d", err, sessions)
	}

	if err := (inbox.Process{EventKey: eventKey}).Handle(ctx); err != nil {
		t.Fatalf("clean ADK retry failed: %v", err)
	}
	row, err = inbox.Load(ctx, eventKey)
	if err != nil || row.Status != "sent" || row.OutgoingID == nil || *row.OutgoingID != "p8-remediation-out-1" || outboundCalls.Load() != 1 {
		t.Fatalf("retry delivery state: err=%v row=%#v outbound=%d", err, row, outboundCalls.Load())
	}
	if row.Answer == nil {
		t.Fatal("missing persisted answer")
	}
	answer, err := crypt.DecryptString(ctx, *row.Answer)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(answer, "P8 Remediation Jacket") || !strings.Contains(answer, "P8-REMEDIATION-1") ||
		!strings.Contains(answer, "IDR 25.00") || !strings.Contains(answer, "Stock: 4") || strings.Contains(answer, "unverified answer") {
		t.Fatalf("unexpected final answer: %q", answer)
	}
	if sessions, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default"); err != nil || sessions != 1 {
		t.Fatalf("successful retry did not persist exactly one session: %v count=%d", err, sessions)
	}
	if messages, err := db.SelectOne[int64](ctx, "select count(*) from chichi_messages"); err != nil || messages != 1 {
		t.Fatalf("message row count changed: %v count=%d", err, messages)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(snapshots) != 4 {
		t.Fatalf("expected four model requests across failed attempt and clean retry, got %d", len(snapshots))
	}
	if !snapshots[0].toolNames()["respond"] || !snapshots[0].toolNames()["search_offerings"] || !snapshots[0].toolNames()["finish"] {
		t.Fatalf("initial tool surface unexpected: %#v", snapshots[0].toolNames())
	}
	if snapshots[1].toolNames()["respond"] || !snapshots[1].toolNames()["finish"] || !snapshots[1].toolNames()["search_offerings"] {
		t.Fatalf("respond must not be offered after verified results: %#v", snapshots[1].toolNames())
	}
	if len(snapshots[2].Messages) != 2 {
		t.Fatalf("retry after rollback saw stale failed-attempt history: %#v", snapshots[2].Messages)
	}
	userPrompts := 0
	for i, message := range snapshots[2].Messages {
		if message.Role == "user" && strings.Contains(snapshots[2].messageText(i), question) {
			userPrompts++
		}
	}
	if userPrompts != 1 {
		t.Fatalf("retry request duplicated the failed user turn: %#v", snapshots[2].Messages)
	}
	if snapshots[3].toolNames()["respond"] || !snapshots[3].toolNames()["finish"] {
		t.Fatalf("terminal tool surface after result unexpected: %#v", snapshots[3].toolNames())
	}
}

func TestPhase8RemediationInvalidModelResponsesFailClassified(t *testing.T) {
	const emptyResponse = `{"model":"test-model","choices":[{"finish_reason":"stop","message":{"role":"assistant","content":null}}],"usage":{"prompt_tokens":3,"completion_tokens":0}}`
	const truncatedResponse = `{"model":"test-model","choices":[{"finish_reason":"length","message":{"role":"assistant","content":"partial answer"}}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`
	const malformedToolResponse = `{"model":"test-model","choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"tool_calls":[{"id":"bad-call","type":"function","function":{"name":"respond","arguments":"{not-json"}}]}}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`
	const multipleToolResponse = `{"model":"test-model","choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"tool_calls":[{"id":"call-1","type":"function","function":{"name":"respond","arguments":"{\"reply\":\"one\"}"}},{"id":"call-2","type":"function","function":{"name":"respond","arguments":"{\"reply\":\"two\"}"}}]}}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`

	cases := []struct {
		name     string
		response string
		want     string
	}{
		{"empty provider response", emptyResponse, "empty response"},
		{"truncated provider response", truncatedResponse, "truncated"},
		{"malformed tool arguments", malformedToolResponse, "invalid_model_output"},
		{"multiple tool calls", multipleToolResponse, "multiple tool calls"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true"}))
			ctx := client.Context()
			provider := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.response)
			})
			saveProviderFixture(t, ctx, "p8-invalid-provider", provider.server.URL, "p8-invalid-secret", "test-model")
			p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p8-invalid-provider", MaxAttempts: 1})
			outcome, err := agent.RunDetailed(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{
				Workspace: "default", SessionID: "p8-invalid-" + strings.ReplaceAll(tc.name, " ", "-"),
			})
			if err == nil || outcome.Result.Error == nil || outcome.Result.Error.Class != "validation" || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("invalid model output not classified: err=%v outcome=%#v", err, outcome)
			}
			if sessions, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default"); err != nil || sessions != 0 {
				t.Fatalf("failed invalid-response run corrupted ADK session state: %v count=%d", err, sessions)
			}
		})
	}

	t.Run("empty respond reply", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true"}))
		ctx := client.Context()
		provider := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
			adkToolCallReply(w, "p8-empty-reply", "respond", map[string]any{"reply": "   "}, 3, 2)
		})
		saveProviderFixture(t, ctx, "p8-empty-reply-provider", provider.server.URL, "secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p8-empty-reply-provider", MaxAttempts: 1})
		outcome, err := agent.RunDetailed(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{Workspace: "default", SessionID: "p8-empty-reply"})
		if err == nil || outcome.Result.Error == nil || outcome.Result.Error.Class != "validation" || !strings.Contains(err.Error(), "respond reply is empty") {
			t.Fatalf("empty respond reply not classified: err=%v outcome=%#v", err, outcome)
		}
		if sessions, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default"); err != nil || sessions != 0 {
			t.Fatalf("empty respond reply left partial session: %v count=%d", err, sessions)
		}
	})
}

func TestPhase8RemediationRetryDoesNotDuplicateCustomToolAction(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true"}))
	ctx := client.Context()
	tool := integrations.Tool{
		ID: "p8_action", Description: "Create review-only action", Kind: "post_approval",
		Endpoint: "https://example.com/p8-action", Parameters: []integrations.Parameter{{Name: "sku", Type: "string"}},
		Output: []string{"ok"}, Enabled: true,
	}
	if err := integrations.Save(ctx, tool, ""); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var snapshots []providerRequestSnapshot
	provider := newScriptedProviderServer(t, func(index int, req providerRequestSnapshot, w http.ResponseWriter) {
		mu.Lock()
		snapshots = append(snapshots, req)
		mu.Unlock()
		switch index {
		case 0, 2:
			adkToolCallReply(w, "p8-action-call-"+string(rune('0'+index)), "custom_p8_action", map[string]any{"sku": "P8-ACTION-1"}, 4, 2)
		case 1:
			adkToolCallReply(w, "p8-action-bad-finish", "finish", map[string]any{"ids": []string{"result_999"}}, 4, 2)
		case 3:
			adkToolCallReply(w, "p8-action-finish", "finish", map[string]any{"ids": []string{"result_1"}}, 4, 2)
		default:
			http.Error(w, "unexpected extra model call", http.StatusTooManyRequests)
		}
	})
	saveProviderFixture(t, ctx, "p8-action-provider", provider.server.URL, "secret", "test-model")
	p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p8-action-provider", MaxAttempts: 1})
	studio := agent.StudioConfig{Default: "support", Agents: []agent.Profile{{
		ID: "support", Name: "Support", ProviderID: "p8-action-provider", CustomTools: []string{"p8_action"},
	}}}
	options := agent.RunOptions{
		Studio:        &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]},
		Workspace:     "default",
		SessionID:     "p8-action-session",
		ExternalScope: integrations.Scope{EventKey: "p8-action-event", Scope: strings.Repeat("a", 64)},
	}
	first, err := agent.RunDetailed(ctx, agent.Config{}, "Prepare P8-ACTION-1", nil, "", options)
	if err == nil || !strings.Contains(err.Error(), "unverified result") {
		t.Fatalf("expected failed first attempt after custom tool action, got outcome=%#v err=%v", first, err)
	}
	if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_tool_actions"); err != nil || count != 1 {
		t.Fatalf("first attempt did not persist exactly one action: %v count=%d", err, count)
	}
	if sessions, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default"); err != nil || sessions != 0 {
		t.Fatalf("failed attempt left partial session state: %v count=%d", err, sessions)
	}
	second, err := agent.RunDetailed(ctx, agent.Config{}, "Prepare P8-ACTION-1", nil, "", options)
	if err != nil || !strings.Contains(second.Output, "Action submitted for human review") {
		t.Fatalf("retry with same custom tool action failed: outcome=%#v err=%v", second, err)
	}
	rows, err := db.Select[struct {
		ID    string `db:"id"`
		State string `db:"state"`
	}](ctx, "select id,state from chichi_tool_actions")
	if err != nil || len(rows) != 1 || rows[0].State != "pending" {
		t.Fatalf("retry duplicated or executed external action: %v rows=%#v", err, rows)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(snapshots) != 4 || len(snapshots[2].Messages) != 2 {
		t.Fatalf("failed attempt session was not rolled back before retry: snapshots=%d retry_messages=%d", len(snapshots), len(snapshots[2].Messages))
	}
}

func TestPhase8RemediationRollbackPreservesPriorSuccessfulSession(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true"}))
	ctx := client.Context()
	p4InsertOffering(t, ctx, "P8-PRIOR-1", "product", "P8 Prior Session Jacket", "Verified prior-session product", true)
	provider := newScriptedProviderServer(t, func(index int, _ providerRequestSnapshot, w http.ResponseWriter) {
		switch index {
		case 0:
			adkToolCallReply(w, "p8-prior-respond", "respond", map[string]any{"reply": "first turn answer"}, 3, 2)
		case 1, 3:
			adkToolCallReply(w, "p8-prior-search", "search_offerings", map[string]any{"query": "P8-PRIOR-1"}, 3, 2)
		case 2:
			adkToolCallReply(w, "p8-prior-bad-finish", "finish", map[string]any{"ids": []string{"result_999"}}, 3, 2)
		case 4:
			adkToolCallReply(w, "p8-prior-finish", "finish", map[string]any{"ids": []string{"result_1"}}, 3, 2)
		default:
			http.Error(w, "unexpected extra model call", http.StatusTooManyRequests)
		}
	})
	saveProviderFixture(t, ctx, "p8-prior-provider", provider.server.URL, "secret", "test-model")
	p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p8-prior-provider", MaxAttempts: 1})
	options := agent.RunOptions{Workspace: "default", SessionID: "p8-prior-session"}
	if outcome, err := agent.RunDetailed(ctx, agent.Config{}, "hello first turn", nil, "", options); err != nil || outcome.Output != "first turn answer" {
		t.Fatalf("first successful turn failed: outcome=%#v err=%v", outcome, err)
	}
	var sessionRef struct {
		SessionID string `db:"session_id"`
		UserID    string `db:"user_id"`
	}
	var err error
	sessionRef, err = db.SelectOne[struct {
		SessionID string `db:"session_id"`
		UserID    string `db:"user_id"`
	}](ctx, "select session_id,user_id from chichi_adk_sessions limit 1")
	if err != nil {
		t.Fatal(err)
	}
	service := adk.NewDBSessionService()
	before, err := service.Get(ctx, &adksession.GetRequest{AppName: "chichi", UserID: sessionRef.UserID, SessionID: sessionRef.SessionID})
	if err != nil {
		t.Fatal(err)
	}
	beforeEvents := before.Session.Events().Len()
	if beforeEvents < 2 {
		t.Fatalf("first successful turn did not persist session events: %d", beforeEvents)
	}
	if _, err := agent.RunDetailed(ctx, agent.Config{}, "find P8-PRIOR-1", nil, "", options); err == nil || !strings.Contains(err.Error(), "unverified result") {
		t.Fatalf("failed second turn was not rejected: %v", err)
	}
	afterFailure, err := service.Get(ctx, &adksession.GetRequest{AppName: "chichi", UserID: sessionRef.UserID, SessionID: sessionRef.SessionID})
	if err != nil {
		t.Fatal(err)
	}
	if afterFailure.Session.Events().Len() != beforeEvents {
		t.Fatalf("failed turn leaked partial events into prior session: before=%d after=%d", beforeEvents, afterFailure.Session.Events().Len())
	}
	second, err := agent.RunDetailed(ctx, agent.Config{}, "find P8-PRIOR-1", nil, "", options)
	if err != nil || !strings.Contains(second.Output, "P8 Prior Session Jacket") {
		t.Fatalf("clean retry after failed turn failed: outcome=%#v err=%v", second, err)
	}
	afterSuccess, err := service.Get(ctx, &adksession.GetRequest{AppName: "chichi", UserID: sessionRef.UserID, SessionID: sessionRef.SessionID})
	if err != nil || afterSuccess.Session.Events().Len() <= beforeEvents {
		t.Fatalf("successful retry did not append session events: err=%v before=%d after=%d", err, beforeEvents, afterSuccess.Session.Events().Len())
	}
}

func TestPhase8RemediationOutboundUnknownNotRetried(t *testing.T) {
	const jid = "6282222222222@s.whatsapp.net"
	const secret = "p8-unknown-webhook-secret-0123456789abcdef"
	var outboundCalls atomic.Int64
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		outboundCalls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"error":"gateway outcome unknown"}`)
	}))
	defer gateway.Close()
	gatewayFile := p4WriteGatewayConfig(t, map[string]any{
		"whatsapp": map[string]any{
			"type": "gowa", "enabled": true, "url": gateway.URL, "account": "p8-unknown-device", "device": "p8-unknown-device",
			"auth": "basic", "username": "admin", "password": "secret", "secret": secret, "allowed": []string{jid},
		},
	})
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE": "true", "CHICHI_GATEWAYS_FILE": gatewayFile, "QUEUE_CONNECTION": "database",
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
	}))
	ctx := client.Context()
	var providerHits atomic.Int64
	provider := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
		providerHits.Add(1)
		adkToolCallReply(w, "p8-unknown-respond", "respond", map[string]any{"reply": "outbound unknown reply"}, 4, 2)
	})
	saveProviderFixture(t, ctx, "p8-unknown-provider", provider.server.URL, "secret", "test-model")
	p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p8-unknown-provider", MaxAttempts: 1})
	envelope := []byte(`{"event":"message","device_id":"p8-unknown-device","session_id":"p8-unknown-device","payload":{"id":"p8-unknown-msg-1","chat_id":"` + jid + `","from":"` + jid + `","body":"hello unknown","is_from_me":false}}`)
	client.WithHeader("X-Hub-Signature-256", p4Sign(secret, envelope)).PostBody("/api/webhooks/whatsapp", "application/json", envelope).AssertStatus(202)
	_, eventKey := (gateways.Message{Account: "p8-unknown-device", Chat: jid, Sender: jid, ID: "p8-unknown-msg-1"}).Keys("whatsapp")
	if err := (inbox.Process{EventKey: eventKey}).Handle(ctx); err != nil {
		t.Fatalf("process unknown delivery: %v", err)
	}
	row, err := inbox.Load(ctx, eventKey)
	if err != nil || row.Status != "delivery_unknown" || row.OutgoingID != nil || outboundCalls.Load() != 1 || providerHits.Load() != 1 {
		t.Fatalf("unknown delivery state: err=%v row=%#v outbound=%d provider=%d", err, row, outboundCalls.Load(), providerHits.Load())
	}
	if err := (inbox.Process{EventKey: eventKey}).Handle(ctx); err != nil {
		t.Fatalf("replay unknown delivery: %v", err)
	}
	if err := inbox.Recover(ctx); err != nil {
		t.Fatalf("recover unknown delivery: %v", err)
	}
	after, err := inbox.Load(ctx, eventKey)
	if err != nil || after.Status != "delivery_unknown" || outboundCalls.Load() != 1 || providerHits.Load() != 1 {
		t.Fatalf("unknown delivery was retried: err=%v row=%#v outbound=%d provider=%d", err, after, outboundCalls.Load(), providerHits.Load())
	}
}
