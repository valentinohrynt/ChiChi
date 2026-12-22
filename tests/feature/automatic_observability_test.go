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

	"app/services"
	"app/services/agent"
	"app/services/gateways"
	"app/services/inbox"
	"app/services/observability"
	"app/tests"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func workspaceTraces(t *testing.T, ctx context.Context) []observability.Trace {
	t.Helper()
	rows, err := db.Select[struct {
		TraceID string `db:"trace_id"`
	}](ctx, "select trace_id from chichi_execution_traces where workspace=? group by trace_id order by max(id) desc limit 20", "default")
	if err != nil {
		t.Fatal(err)
	}
	all := []observability.Trace{}
	for _, row := range rows {
		traces, err := observability.ListTrace(ctx, "default", row.TraceID)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, traces...)
	}
	return all
}

func TestWebChatAutomaticTracingAndUnifiedProvider(t *testing.T) {
	const origin = "https://chat.example.com"
	const identitySecret = "0123456789abcdef0123456789abcdef"
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE":                  "true",
		"CHICHI_WEB_CHAT_ENABLED":         "true",
		"CHICHI_WEB_CHAT_ORIGINS":         origin,
		"CHICHI_WEB_CHAT_IDENTITY_SECRET": identitySecret,
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		"CHICHI_OPENTELEMETRY_ENABLED":    "true",
	}))
	ctx := client.Context()
	var hits atomic.Int64
	provider := toolReplyServer(t, "webchat provider answer", &hits, "webchat-secret")
	defer provider.Close()
	saveProviderFixture(t, ctx, "webchat-provider", provider.URL, "webchat-secret", "test-model")
	if err := agent.SaveStudio(ctx, agent.StudioConfig{
		Default: "support",
		Agents:  []agent.Profile{{ID: "support", Name: "Support", ProviderID: "webchat-provider", Runtime: "native"}},
	}, "env"); err != nil {
		t.Fatal(err)
	}
	sessionRes := client.WithHeader("Origin", origin).PostJSON("/api/webchat/session", map[string]any{"visitor_id": "obs-visitor"})
	sessionRes.AssertOK()
	var sessionBody struct {
		Token   string `json:"token"`
		Session struct {
			ConversationID string `json:"conversation_id"`
		} `json:"session"`
	}
	if err := json.Unmarshal([]byte(sessionRes.Body), &sessionBody); err != nil || sessionBody.Token == "" || sessionBody.Session.ConversationID == "" {
		t.Fatalf("webchat session: %v %s", err, sessionRes.Body)
	}
	authClient := client.WithHeader("Origin", origin).WithHeader("Authorization", "Bearer "+sessionBody.Token)
	msgRes := authClient.PostJSON("/api/webchat/messages", map[string]any{"text": "Hello from website chat"})
	msgRes.AssertOK()
	if !strings.Contains(msgRes.Body, "webchat provider answer") || hits.Load() == 0 {
		t.Fatalf("webchat provider reply missing: %s hits=%d", msgRes.Body, hits.Load())
	}
	kinds := map[string]int{}
	names := map[string]bool{}
	for _, trace := range workspaceTraces(t, ctx) {
		kinds[trace.Kind]++
		names[trace.Name] = true
		if trace.Kind == "gateway" && trace.Attributes["channel"] != "webchat" {
			t.Fatalf("webchat gateway span missing channel: %#v", trace)
		}
	}
	for _, want := range []string{"gateway", "agent", "runtime", "model_call", "tool_call"} {
		if kinds[want] == 0 {
			t.Fatalf("webchat automatic trace missing %s: %#v", want, kinds)
		}
	}
	if !names["incoming_message"] || !names["webchat_reply"] {
		t.Fatalf("webchat gateway span names missing: %#v", names)
	}
}

func TestInboxWorkerADKRuntimeSessionAndAutomaticTracing(t *testing.T) {
	var providerHits atomic.Int64
	provider := toolReplyServer(t, "inbox adk answer", &providerHits, "inbox-secret")
	defer provider.Close()
	var gatewayCalls atomic.Int64
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/send" {
			http.NotFound(w, r)
			return
		}
		gatewayCalls.Add(1)
		body, _ := io.ReadAll(io.LimitReader(r.Body, 8192))
		if !strings.Contains(string(body), "inbox adk answer") {
			t.Errorf("outbound payload missing answer: %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"remote-ok-1"}`)
	}))
	defer gateway.Close()
	dir := t.TempDir()
	gatewayFile := filepath.Join(dir, "gateways.json")
	config := map[string]any{
		"generic-main": map[string]any{
			"type": "generic", "enabled": true, "url": gateway.URL, "account": "acct",
			"secret": strings.Repeat("g", 40), "auth": "none", "send_path": "/send", "id_path": "id",
			"allowed": []string{"cust-1"},
		},
	}
	rawConfig, _ := json.Marshal(config)
	if err := os.WriteFile(gatewayFile, rawConfig, 0600); err != nil {
		t.Fatal(err)
	}
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE": "true", "CHICHI_GATEWAYS_FILE": gatewayFile, "QUEUE_CONNECTION": "database",
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		"CHICHI_OPENTELEMETRY_ENABLED":    "true",
	}))
	ctx := client.Context()
	saveProviderFixture(t, ctx, "inbox-provider", provider.URL, "inbox-secret", "test-model")
	if err := agent.SaveStudio(ctx, agent.StudioConfig{
		Default: "support",
		Agents:  []agent.Profile{{ID: "support", Name: "Support", ProviderID: "inbox-provider", Runtime: "google_adk"}},
	}, "env"); err != nil {
		t.Fatal(err)
	}
	conn, ok := services.From(ctx).Gateways["generic-main"]
	if !ok {
		t.Fatal("gateway connection missing")
	}
	message := gateways.Message{Account: "acct", Chat: "cust-1", Target: "cust-1", Sender: "cust-1", ID: "msg-inbox-1", Text: "Hello from inbox"}
	_, eventKey := message.Keys("generic-main")
	duplicate, err := inbox.Enqueue(ctx, "generic-main", conn, message)
	if err != nil || duplicate {
		t.Fatalf("enqueue inbox message: duplicate=%v err=%v", duplicate, err)
	}
	if err := (inbox.Process{EventKey: eventKey}).Handle(ctx); err != nil {
		t.Fatalf("process inbox message: %v", err)
	}
	row, err := inbox.Load(ctx, eventKey)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != "sent" || row.Answer == nil || row.OutgoingID == nil || *row.OutgoingID != "remote-ok-1" {
		t.Fatalf("processed inbox row: %#v", row)
	}
	answer, err := crypt.DecryptString(ctx, *row.Answer)
	if err != nil || answer != "inbox adk answer" {
		t.Fatalf("stored answer: %q %v", answer, err)
	}
	if gatewayCalls.Load() != 1 || providerHits.Load() == 0 {
		t.Fatalf("calls gateway=%d provider=%d", gatewayCalls.Load(), providerHits.Load())
	}
	sessions, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default")
	if err != nil || sessions != 1 {
		t.Fatalf("ADK session not persisted in inbox path: %v count=%d", err, sessions)
	}
	kinds := map[string]int{}
	selectedADK := false
	for _, trace := range workspaceTraces(t, ctx) {
		kinds[trace.Kind]++
		if trace.Kind == "runtime" && trace.Name == "google_adk" {
			selectedADK = true
		}
	}
	for _, want := range []string{"gateway", "agent", "runtime", "model_call", "tool_call"} {
		if kinds[want] == 0 {
			t.Fatalf("inbox automatic trace missing %s: %#v", want, kinds)
		}
	}
	if !selectedADK {
		t.Fatalf("ADK runtime selection not traced: %#v", kinds)
	}
}
