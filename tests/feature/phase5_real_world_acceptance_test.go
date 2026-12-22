package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app/services"
	"app/services/agent"
	"app/services/agent/providers"
	"app/services/analytics"
	"app/services/gateways"
	"app/services/inbox"
	"app/services/observability"
	"app/tests"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestPhase5ObservabilityAndUsageAccounting(t *testing.T) {
	client := tests.New(t, adminEnv(map[string]string{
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
	fallback := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
		fallbackHits.Add(1)
		adkToolCallReply(w, "p5-observability-respond", "respond", map[string]any{"reply": "observable adk reply"}, 10, 5)
	})
	saveProviderFixture(t, ctx, "p5-obs-primary", primary.URL, "primary-secret", "test-model")
	saveProviderFixture(t, ctx, "p5-obs-fallback", fallback.server.URL, "fallback-secret", "test-model")
	if err := providers.SaveRoute(ctx, providers.Route{
		ID: "p5-obs-route", Workspace: "default", Primary: "p5-obs-primary", Fallbacks: []string{"p5-obs-fallback"},
		MaxAttempts: 2, TotalTimeoutMS: 5000, InputCostPerMillion: 1, OutputCostPerMillion: 2,
	}, ""); err != nil {
		t.Fatal(err)
	}
	studio := agent.StudioConfig{Default: "support", Agents: []agent.Profile{{ID: "support", Name: "Support", RouteID: "p5-obs-route"}}}
	outcome, err := agent.RunDetailed(ctx, agent.Config{}, "observability question", nil, "", agent.RunOptions{
		Studio: &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]}, Workspace: "default",
	})
	if err != nil || outcome.Output != "observable adk reply" || !outcome.FallbackUsed {
		t.Fatalf("fallback run: err=%v outcome=%#v", err, outcome)
	}
	if primaryHits.Load() != 1 || fallbackHits.Load() != 1 {
		t.Fatalf("attempt counts primary=%d fallback=%d", primaryHits.Load(), fallbackHits.Load())
	}
	if outcome.Usage.InputTokens != 10 || outcome.Usage.OutputTokens != 5 || outcome.Usage.EstimatedCostUSD != 20 {
		t.Fatalf("outcome usage/cost: %#v", outcome.Usage)
	}

	usageRows, err := db.Select[struct {
		Provider   string `db:"provider"`
		Model      string `db:"model"`
		HTTPStatus int    `db:"http_status"`
		Input      *int64 `db:"input_tokens"`
		Output     *int64 `db:"output_tokens"`
		Cost       *int64 `db:"reported_cost_microusd"`
	}](ctx, "select provider,model,http_status,input_tokens,output_tokens,reported_cost_microusd from chichi_ai_usage order by http_status")
	if err != nil || len(usageRows) != 2 {
		t.Fatalf("chichi_ai_usage rows: err=%v rows=%#v", err, usageRows)
	}
	foundFailed, foundSuccess := false, false
	for _, row := range usageRows {
		switch row.HTTPStatus {
		case 429:
			foundFailed = true
		case 200:
			foundSuccess = true
			if row.Provider != "openai_compatible" || row.Model != "test-model" || row.Input == nil || *row.Input != 10 || row.Output == nil || *row.Output != 5 || row.Cost != nil {
				t.Fatalf("successful usage row: %#v", row)
			}
		}
	}
	if !foundFailed || !foundSuccess {
		t.Fatalf("failed/success usage rows missing: %#v", usageRows)
	}
	report, err := analytics.Build(ctx, 7)
	if err != nil || len(report.Usage) != 1 || report.Usage[0].Calls != 2 || report.Usage[0].Errors != 1 || report.Usage[0].InputTokens != 10 || report.Usage[0].OutputTokens != 5 {
		t.Fatalf("analytics usage report: err=%v usage=%#v", err, report.Usage)
	}

	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	dashboard := auth.Get("/admin")
	dashboard.AssertStatus(200)
	if !strings.Contains(dashboard.Body, `"ai_calls_24h":2`) || !strings.Contains(dashboard.Body, `"calls":2`) {
		t.Fatalf("dashboard usage does not reflect ADK provider attempts: %s", dashboard.Body[:min(len(dashboard.Body), 500)])
	}
	observabilityPage := auth.Get("/admin/observability")
	observabilityPage.AssertStatus(200)
	if !strings.Contains(observabilityPage.Body, `"estimated_cost_microusd":20`) || !strings.Contains(observabilityPage.Body, `"total_calls":2`) {
		idx := strings.Index(observabilityPage.Body, `"usage":`)
		snippet := observabilityPage.Body
		if idx >= 0 {
			end := idx + 900
			if end > len(snippet) {
				end = len(snippet)
			}
			snippet = snippet[idx:end]
		}
		t.Fatalf("observability usage does not reflect ADK model calls/cost: %s", snippet)
	}

	now := time.Now().UTC()
	usage, err := observability.UsageByModel(ctx, "default", now.Add(-time.Minute), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if usage.TotalCalls != 2 || usage.ReportedCostMicroUSD != 0 || usage.EstimatedCostMicroUSD != 20 || usage.TotalTokens != 15 {
		t.Fatalf("UsageByModel double-counted or missed ADK attempts: %#v rows=%#v", usage, usage.Rows)
	}
	breakdown, err := observability.Breakdown(ctx, "default", "agent", now.Add(-time.Minute), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(breakdown) != 1 || breakdown[0].Key != "support" || breakdown[0].Calls != 1 || breakdown[0].CostMicroUSD != 20 {
		t.Fatalf("agent breakdown double-counted ADK spans: %#v", breakdown)
	}
	// The same fallback must never create a second runtime trace.
	traces, err := observability.ListRunTrace(ctx, "default", outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	runtimeCount := 0
	for _, trace := range traces {
		if trace.Kind == "runtime" {
			runtimeCount++
		}
	}
	if runtimeCount != 1 {
		t.Fatalf("fallback changed runtime or emitted duplicate runtime spans: count=%d traces=%#v", runtimeCount, traces)
	}
}

func p5InsertOffering(t *testing.T, ctx context.Context, sku, name, description string, priceMinor, stock int64, published bool) {
	t.Helper()
	now := time.Now().UTC()
	if _, err := db.Exec(ctx, "insert into chichi_offerings (sku,kind,name,category,description,price_minor,currency,stock,published,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?)",
		sku, "product", name, "p5-category", description, priceMinor, "IDR", stock, published, now, now); err != nil {
		t.Fatalf("insert P5 offering %s: %v", sku, err)
	}
}

func p5SaveStudio(t *testing.T, ctx context.Context, studio agent.StudioConfig) {
	t.Helper()
	if err := agent.ValidateStudioIntegrations(ctx, studio, "default"); err != nil {
		t.Fatalf("validate P5 studio: %v", err)
	}
	if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
		t.Fatalf("save P5 studio: %v", err)
	}
}

func p5WebchatToken(t *testing.T, client *laraveltest.Client, origin, visitor string) string {
	t.Helper()
	res := client.WithHeader("Origin", origin).PostJSON("/api/webchat/session", map[string]any{"visitor_id": visitor})
	res.AssertOK()
	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil || body.Token == "" {
		t.Fatalf("P5 webchat session: %v %s", err, res.Body)
	}
	return body.Token
}

func p5WebchatSend(t *testing.T, client *laraveltest.Client, origin, token, text string) (string, string) {
	t.Helper()
	res := client.WithHeader("Origin", origin).WithHeader("Authorization", "Bearer "+token).
		PostJSON("/api/webchat/messages", map[string]any{"text": text})
	res.AssertOK()
	var body struct {
		Status   string `json:"status"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
		t.Fatalf("P5 webchat message response: %v %s", err, res.Body)
	}
	last := ""
	agentReply := ""
	for _, message := range body.Messages {
		last = message.Content
		if message.Role == "agent" {
			agentReply = message.Content
		}
	}
	if agentReply != "" {
		return body.Status, agentReply
	}
	return body.Status, last
}

func TestPhase5WebChatRequiresLiveMessagingSwitch(t *testing.T) {
	const origin = "https://p5-live-switch.example"
	disabled := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_WEB_CHAT_ENABLED": "true", "CHICHI_WEB_CHAT_ORIGINS": origin, "CHICHI_GO_LIVE": "false",
	}))
	disabled.WithHeader("Origin", origin).PostJSON("/api/webchat/session", map[string]any{"visitor_id": "p5-off"}).AssertStatus(404)
	enabled := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_WEB_CHAT_ENABLED": "true", "CHICHI_WEB_CHAT_ORIGINS": origin, "CHICHI_GO_LIVE": "true",
	}))
	enabled.WithHeader("Origin", origin).PostJSON("/api/webchat/session", map[string]any{"visitor_id": "p5-on"}).AssertOK()
}

func TestPhase5ReliabilityDeliveryRecoveryAndBacklog(t *testing.T) {
	t.Run("failed outbound delivery becomes unknown and is never blindly retried", func(t *testing.T) {
		const jid = "6287777777777@s.whatsapp.net"
		const secret = "p5-reliability-webhook-secret-0123456789abcdef"
		var outboundCalls atomic.Int64
		gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			outboundCalls.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":"gateway unavailable"}`)
		}))
		defer gateway.Close()
		gatewayFile := p4WriteGatewayConfig(t, map[string]any{
			"whatsapp": map[string]any{
				"type": "gowa", "enabled": true, "url": gateway.URL, "account": "p5-rel-device", "device": "p5-rel-device",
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
			adkToolCallReply(w, "p5-rel-respond", "respond", map[string]any{"reply": "reliability answer"}, 4, 2)
		})
		saveProviderFixture(t, ctx, "p5-rel-provider", provider.server.URL, "p5-rel-secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p5-rel-provider", MaxAttempts: 1})
		envelope := []byte(`{"event":"message","device_id":"p5-rel-device","session_id":"p5-rel-device","payload":{"id":"p5-rel-msg-1","chat_id":"` + jid + `","from":"` + jid + `","body":"hello reliability","is_from_me":false}}`)
		client.WithHeader("X-Hub-Signature-256", p4Sign(secret, envelope)).PostBody("/api/webhooks/whatsapp", "application/json", envelope).AssertStatus(202)
		_, eventKey := (gateways.Message{Account: "p5-rel-device", Chat: jid, Sender: jid, ID: "p5-rel-msg-1"}).Keys("whatsapp")
		if err := (inbox.Process{EventKey: eventKey}).Handle(ctx); err != nil {
			t.Fatalf("process failed-delivery turn: %v", err)
		}
		row, err := inbox.Load(ctx, eventKey)
		if err != nil || row.Status != "delivery_unknown" || row.OutgoingID != nil || outboundCalls.Load() != 1 || providerHits.Load() != 1 {
			t.Fatalf("unknown delivery state: err=%v row=%#v outbound=%d provider=%d", err, row, outboundCalls.Load(), providerHits.Load())
		}
		if err := (inbox.Process{EventKey: eventKey}).Handle(ctx); err != nil {
			t.Fatalf("reprocess unknown delivery: %v", err)
		}
		if _, err := db.Exec(ctx, "update chichi_messages set updated_at=? where event_key=?", time.Now().UTC().Add(-10*time.Minute), eventKey); err != nil {
			t.Fatal(err)
		}
		if err := inbox.Recover(ctx); err != nil {
			t.Fatalf("recover inbox: %v", err)
		}
		if outboundCalls.Load() != 1 || providerHits.Load() != 1 {
			t.Fatalf("unknown delivery was retried: outbound=%d provider=%d", outboundCalls.Load(), providerHits.Load())
		}
		after, err := inbox.Load(ctx, eventKey)
		if err != nil || after.Status != "delivery_unknown" {
			t.Fatalf("unknown delivery state changed: %v %#v", err, after)
		}
	})

	t.Run("provider interruption fails safely and next worker attempt succeeds without duplicate delivery", func(t *testing.T) {
		const jid = "6288888888888@s.whatsapp.net"
		const secret = "p5-interruption-webhook-secret-0123456789abcdef"
		var outboundCalls atomic.Int64
		gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			outboundCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"message_id":"p5-rel-ok-1"}}`)
		}))
		defer gateway.Close()
		gatewayFile := p4WriteGatewayConfig(t, map[string]any{
			"whatsapp": map[string]any{
				"type": "gowa", "enabled": true, "url": gateway.URL, "account": "p5-int-device", "device": "p5-int-device",
				"auth": "basic", "username": "admin", "password": "secret", "secret": secret, "allowed": []string{jid},
			},
		})
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_GO_LIVE": "true", "CHICHI_GATEWAYS_FILE": gatewayFile, "QUEUE_CONNECTION": "database",
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		}))
		ctx := client.Context()
		var providerCalls atomic.Int64
		provider := newScriptedProviderServer(t, func(index int, _ providerRequestSnapshot, w http.ResponseWriter) {
			providerCalls.Add(1)
			if index == 0 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = io.WriteString(w, `{"error":{"message":"provider temporarily unavailable"}}`)
				return
			}
			adkToolCallReply(w, "p5-int-respond", "respond", map[string]any{"reply": "recovered after interruption"}, 4, 2)
		})
		saveProviderFixture(t, ctx, "p5-int-provider", provider.server.URL, "p5-int-secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p5-int-provider", MaxAttempts: 1})
		envelope := []byte(`{"event":"message","device_id":"p5-int-device","session_id":"p5-int-device","payload":{"id":"p5-int-msg-1","chat_id":"` + jid + `","from":"` + jid + `","body":"hello interruption","is_from_me":false}}`)
		client.WithHeader("X-Hub-Signature-256", p4Sign(secret, envelope)).PostBody("/api/webhooks/whatsapp", "application/json", envelope).AssertStatus(202)
		_, eventKey := (gateways.Message{Account: "p5-int-device", Chat: jid, Sender: jid, ID: "p5-int-msg-1"}).Keys("whatsapp")
		if err := (inbox.Process{EventKey: eventKey}).Handle(ctx); err == nil {
			t.Fatal("provider outage unexpectedly succeeded")
		}
		failedRow, err := inbox.Load(ctx, eventKey)
		if err != nil || failedRow.Status != "pending" || outboundCalls.Load() != 0 || providerCalls.Load() != 1 {
			t.Fatalf("provider outage state: err=%v row=%#v outbound=%d provider=%d", err, failedRow, outboundCalls.Load(), providerCalls.Load())
		}
		if err := (inbox.Process{EventKey: eventKey}).Handle(ctx); err != nil {
			t.Fatalf("worker retry after provider recovery: %v", err)
		}
		row, err := inbox.Load(ctx, eventKey)
		if err != nil || row.Status != "sent" || row.OutgoingID == nil || *row.OutgoingID != "p5-rel-ok-1" || outboundCalls.Load() != 1 || providerCalls.Load() != 2 {
			t.Fatalf("recovered delivery: err=%v row=%#v outbound=%d provider=%d", err, row, outboundCalls.Load(), providerCalls.Load())
		}
	})

	t.Run("scheduled recovery dispatches pending backlog exactly once", func(t *testing.T) {
		const jid = "6289999999999@s.whatsapp.net"
		const secret = "p5-backlog-webhook-secret-0123456789abcdef"
		var outboundCalls atomic.Int64
		gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			outboundCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"message_id":"p5-backlog-ok-1"}}`)
		}))
		defer gateway.Close()
		gatewayFile := p4WriteGatewayConfig(t, map[string]any{
			"whatsapp": map[string]any{
				"type": "gowa", "enabled": true, "url": gateway.URL, "account": "p5-backlog-device", "device": "p5-backlog-device",
				"auth": "basic", "username": "admin", "password": "secret", "secret": secret, "allowed": []string{jid},
			},
		})
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_GO_LIVE": "true", "CHICHI_GATEWAYS_FILE": gatewayFile, "QUEUE_CONNECTION": "sync",
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		}))
		ctx := client.Context()
		provider := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
			adkToolCallReply(w, "p5-backlog-respond", "respond", map[string]any{"reply": "backlog recovered"}, 4, 2)
		})
		saveProviderFixture(t, ctx, "p5-backlog-provider", provider.server.URL, "p5-backlog-secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p5-backlog-provider", MaxAttempts: 1})
		conn := services.From(ctx).Gateways["whatsapp"]
		message := gateways.Message{Account: "p5-backlog-device", Device: "p5-backlog-device", Chat: jid, Target: jid, Sender: jid, ID: "p5-backlog-msg-1", Text: "hello backlog"}
		scope, eventKey := message.Keys("whatsapp")
		payload, _ := json.Marshal(message)
		sealed, _ := crypt.EncryptString(ctx, string(payload))
		old := time.Now().UTC().Add(-10 * time.Minute)
		if _, err := db.Exec(ctx, "insert into chichi_messages (event_key,scope,gateway_id,route_hash,payload,status,created_at,updated_at,chat_key) values (?,?,?,?,?,?,?,?,?)",
			eventKey, scope, "whatsapp", conn.RouteHash(), sealed, "pending", old, old, gateways.ChatKey("whatsapp", message.Account, message.Chat)); err != nil {
			t.Fatal(err)
		}
		if err := inbox.Recover(ctx); err != nil {
			t.Fatalf("recover backlog: %v", err)
		}
		row, err := inbox.Load(ctx, eventKey)
		if err != nil || row.Status != "sent" || outboundCalls.Load() != 1 {
			t.Fatalf("backlog recovery result: err=%v row=%#v outbound=%d", err, row, outboundCalls.Load())
		}
		if err := inbox.Recover(ctx); err != nil || outboundCalls.Load() != 1 {
			t.Fatalf("backlog recovery replayed sent message: err=%v outbound=%d", err, outboundCalls.Load())
		}
	})
}

func TestPhase5AgentStudioAdministrativeWorkflow(t *testing.T) {
	client := tests.New(t, adminEnv(map[string]string{
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		"CHICHI_OPENTELEMETRY_ENABLED":    "true",
		"CHICHI_GATEWAYS_FILE": p4WriteGatewayConfig(t, map[string]any{
			"whatsapp": map[string]any{
				"type": "gowa", "enabled": true, "url": "http://127.0.0.1:39999", "account": "p5-studio-device",
				"auth": "none", "secret": "p5-studio-gateway-secret-0123456789abcdef", "allowed": []string{"6281111111111@s.whatsapp.net"},
			},
		}),
	}))
	ctx := client.Context()
	auth := client.WithoutRedirects().WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	var providerHits atomic.Int64
	provider := newScriptedProviderServer(t, func(index int, req providerRequestSnapshot, w http.ResponseWriter) {
		providerHits.Add(1)
		if !req.toolNames()["search_offerings"] {
			http.Error(w, "search_offerings missing from ADK playground request", http.StatusUnprocessableEntity)
			return
		}
		switch index {
		case 0:
			adkToolCallReply(w, "p5-studio-search", "search_offerings", map[string]any{"query": "P5-STUDIO"}, 5, 2)
		case 1:
			adkToolCallReply(w, "p5-studio-finish", "finish", map[string]any{"ids": []string{"result_1"}}, 5, 2)
		default:
			http.Error(w, "unexpected studio playground call", http.StatusTooManyRequests)
		}
	})
	defer provider.server.Close()
	p5InsertOffering(t, ctx, "P5-STUDIO", "P5 Studio Widget", "Widget configured through Agent Studio", 2500, 4, true)

	// Provider and route are configured through the same administrative HTTP
	// endpoints an administrator uses.
	providerSnapshot := map[string]any{
		"id": "p5-studio-provider", "workspace": "default", "type": "openai_compatible", "display_name": "P5 Studio Provider",
		"base_url": provider.server.URL + "/v1", "model": "test-model", "api_key": "p5-studio-secret",
		"timeout_ms": 5000, "max_retries": 0, "enabled": true,
	}
	providerRaw, _ := json.Marshal(providerSnapshot)
	res := auth.PostJSON("/admin/providers", map[string]any{"action": "save", "snapshot": string(providerRaw), "revision": ""})
	res.AssertStatus(302)
	routeRaw, _ := json.Marshal(map[string]any{"id": "p5-studio-route", "workspace": "default", "primary": "p5-studio-provider", "max_attempts": 1, "total_timeout_ms": 5000})
	res = auth.PostJSON("/admin/providers", map[string]any{"action": "route", "route_snapshot": string(routeRaw), "revision": ""})
	res.AssertStatus(302)
	providersPage := auth.Get("/admin/providers")
	providersPage.AssertStatus(200)
	if !strings.Contains(providersPage.Body, "p5-studio-provider") || !strings.Contains(providersPage.Body, "p5-studio-route") {
		t.Fatal("administrative provider/route configuration not visible")
	}

	// Upload a document through the administrative document endpoint.
	res = auth.PostJSON("/admin/agents/documents", map[string]any{
		"action": "upload", "title": "P5 Studio Policy", "text": "Studio policy: synthetic products ship in two days.",
	})
	res.AssertStatus(302)
	docs, err := agent.ListDocuments(ctx)
	if err != nil || len(docs) != 1 || docs[0].Title != "P5 Studio Policy" {
		t.Fatalf("studio document upload: %v %#v", err, docs)
	}
	docID := docs[0].ID

	studio := agent.StudioConfig{
		Default:  "p5-assistant",
		Gateways: map[string]string{"whatsapp": "p5-assistant"},
		MaxCalls: 5, MaxDepth: 2, Sticky: true,
		Agents: []agent.Profile{{
			ID: "p5-assistant", Name: "P5 Sales Assistant", Description: "Friendly sales helper",
			Instructions: "Be warm and concise. Recommend verified products only.",
			ProviderID:   "p5-studio-provider", Commerce: true, RestrictTools: true,
			Tools:        []string{"search_offerings", "get_offering_details", "get_knowledge"},
			HumanHandoff: true, Documents: []string{docID}, Retrieval: "lexical",
		}},
	}
	studioRaw, _ := json.Marshal(studio)
	res = auth.PostJSON("/admin/agents", map[string]any{"snapshot": string(studioRaw), "revision": "env"})
	res.AssertStatus(302)
	if location := res.Header.Get("Location"); !strings.Contains(location, "result=saved") {
		t.Fatalf("studio save redirect: %q", location)
	}
	loaded, rev1, err := agent.LoadStudio(ctx)
	if err != nil || rev1 == "env" || loaded.Default != "p5-assistant" {
		t.Fatalf("loaded studio after create: %v rev=%q %#v", err, rev1, loaded)
	}
	profile, ok := loaded.Find("p5-assistant")
	if !ok || profile.Name != "P5 Sales Assistant" || profile.Instructions != "Be warm and concise. Recommend verified products only." ||
		profile.ProviderID != "p5-studio-provider" || !profile.Commerce || !profile.RestrictTools || !profile.HumanHandoff ||
		len(profile.Documents) != 1 || profile.Documents[0] != docID || loaded.Gateways["whatsapp"] != "p5-assistant" {
		t.Fatalf("saved studio profile mismatch: %#v", loaded)
	}
	page := auth.Get("/admin/agents")
	page.AssertStatus(200)
	if !strings.Contains(page.Body, "P5 Sales Assistant") || !strings.Contains(page.Body, "p5-studio-provider") {
		t.Fatal("Agent Studio page does not show saved assistant")
	}

	// Playground executes the saved assistant through ADK.
	res = auth.PostJSON("/admin/agents/playground", map[string]any{
		"agent_id": "p5-assistant", "question": "Show me P5-STUDIO", "conversation_id": "p5-studio-playground",
	})
	res.AssertStatus(200)
	var play struct {
		Status string            `json:"status"`
		Answer string            `json:"answer"`
		Trace  []agent.TraceStep `json:"trace"`
	}
	if err := json.Unmarshal([]byte(res.Body), &play); err != nil || play.Status != "ok" || !strings.Contains(play.Answer, "P5 Studio Widget") {
		t.Fatalf("studio playground result: %v %s", err, res.Body)
	}
	foundADK := false
	for _, step := range play.Trace {
		if step.Runtime == "google_adk" {
			foundADK = true
		}
	}
	if !foundADK || providerHits.Load() != 2 {
		t.Fatalf("studio playground did not execute through ADK: trace=%#v hits=%d", play.Trace, providerHits.Load())
	}
	if sessions, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default"); err != nil || sessions != 1 {
		t.Fatalf("studio playground ADK session: %v count=%d", err, sessions)
	}

	// Stale revision is rejected; current revision updates and rollback restores.
	studio.Agents[0].Name = "P5 Sales Assistant v2"
	studio.Agents[0].Instructions = "Updated studio instructions."
	studioRaw, _ = json.Marshal(studio)
	res = auth.PostJSON("/admin/agents", map[string]any{"snapshot": string(studioRaw), "revision": "env"})
	res.AssertStatus(409)
	res = auth.PostJSON("/admin/agents", map[string]any{"snapshot": string(studioRaw), "revision": rev1})
	res.AssertStatus(302)
	loaded2, rev2, err := agent.LoadStudio(ctx)
	if err != nil || rev2 == rev1 || loaded2.Agents[0].Name != "P5 Sales Assistant v2" || loaded2.Agents[0].Instructions != "Updated studio instructions." {
		t.Fatalf("studio revision update: %v rev=%q %#v", err, rev2, loaded2)
	}
	res = auth.PostJSON("/admin/agents/rollback", map[string]any{"revision": rev2, "target": rev1})
	res.AssertStatus(302)
	rolledBack, rev3, err := agent.LoadStudio(ctx)
	if err != nil || rev3 == rev2 || rolledBack.Agents[0].Name != "P5 Sales Assistant" || rolledBack.Agents[0].Instructions != "Be warm and concise. Recommend verified products only." {
		t.Fatalf("studio rollback: %v rev=%q %#v", err, rev3, rolledBack)
	}
	// Unknown provider reference is rejected without changing saved config.
	bad := rolledBack
	bad.Agents = append([]agent.Profile(nil), rolledBack.Agents...)
	bad.Agents[0].ProviderID = "missing-provider"
	badRaw, _ := json.Marshal(bad)
	res = auth.PostJSON("/admin/agents", map[string]any{"snapshot": string(badRaw), "revision": rev3})
	res.AssertStatus(422)
	unchanged, _, err := agent.LoadStudio(ctx)
	if err != nil || unchanged.Agents[0].ProviderID != "p5-studio-provider" {
		t.Fatalf("invalid studio save changed configuration: %v %#v", err, unchanged)
	}
	audit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Action: "agent_studio.publish", Limit: 10})
	if err != nil || len(audit) < 2 {
		t.Fatalf("studio publish audit: %v %#v", err, audit)
	}
	rollbackAudit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Action: "agent_studio.rollback", Limit: 10})
	if err != nil || len(rollbackAudit) != 1 {
		t.Fatalf("studio rollback audit: %v %#v", err, rollbackAudit)
	}
}

func TestPhase5BusinessScenariosAThroughF(t *testing.T) {
	const origin = "https://p5-staging.example"

	t.Run("A product discovery with accurate catalog facts", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_GO_LIVE": "true", "CHICHI_WEB_CHAT_ENABLED": "true", "CHICHI_WEB_CHAT_ORIGINS": origin,
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true", "CHICHI_OPENTELEMETRY_ENABLED": "true",
		}))
		ctx := client.Context()
		p5InsertOffering(t, ctx, "P5-RAIN-RED", "Red Rain Jacket", "Waterproof hooded jacket", 49900, 3, true)
		p5InsertOffering(t, ctx, "P5-RAIN-SECRET", "Unpublished Secret Jacket", "Must never be shown", 9900, 99, false)
		var snapshots []providerRequestSnapshot
		var mu sync.Mutex
		provider := newScriptedProviderServer(t, func(index int, req providerRequestSnapshot, w http.ResponseWriter) {
			mu.Lock()
			snapshots = append(snapshots, req)
			mu.Unlock()
			switch index {
			case 0:
				adkToolCallReply(w, "p5-a-search", "search_offerings", map[string]any{"query": "rain jacket"}, 7, 3)
			case 1:
				adkToolCallReply(w, "p5-a-finish", "finish", map[string]any{"ids": []string{"result_1"}}, 9, 2)
			default:
				http.Error(w, "unexpected P5-A call", http.StatusTooManyRequests)
			}
		})
		saveProviderFixture(t, ctx, "p5-a-provider", provider.server.URL, "p5-a-secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p5-a-provider", MaxAttempts: 1})
		p5SaveStudio(t, ctx, agent.StudioConfig{Default: "support", Agents: []agent.Profile{{
			ID: "support", Name: "P5 Support", ProviderID: "p5-a-provider", Commerce: true, RestrictTools: true,
			Tools: []string{"search_offerings"},
		}}})
		token := p5WebchatToken(t, client, origin, "p5-a-visitor")
		_, reply := p5WebchatSend(t, client, origin, token, "I need a waterproof rain jacket")
		if !strings.Contains(reply, "Red Rain Jacket") || !strings.Contains(reply, "IDR 499.00") || !strings.Contains(reply, "Stock: 3") || strings.Contains(reply, "Unpublished") {
			t.Fatalf("P5-A product reply: %q", reply)
		}
		mu.Lock()
		if len(snapshots) != 2 || !snapshots[0].toolNames()["search_offerings"] || strings.Contains(fmt.Sprint(snapshots[1]), "Unpublished Secret") {
			mu.Unlock()
			t.Fatalf("P5-A ADK request/tool result: %#v", snapshots)
		}
		mu.Unlock()
		if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default"); err != nil || count != 1 {
			t.Fatalf("P5-A ADK session: %v count=%d", err, count)
		}
	})

	t.Run("B business knowledge grounded and refuses unsupported policy", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_GO_LIVE": "true", "CHICHI_WEB_CHAT_ENABLED": "true", "CHICHI_WEB_CHAT_ORIGINS": origin,
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		}))
		ctx := client.Context()
		docID, err := agent.SaveDocument(ctx, "Returns Policy", "Returns are accepted within 14 days with a receipt. Refunds are issued as store credit only.")
		if err != nil {
			t.Fatal(err)
		}
		provider := newScriptedProviderServer(t, func(index int, _ providerRequestSnapshot, w http.ResponseWriter) {
			switch index {
			case 0:
				adkToolCallReply(w, "p5-b-search", "search_documents", map[string]any{"query": "returns"}, 6, 2)
			case 1:
				adkToolCallReply(w, "p5-b-answer", "answer_documents", map[string]any{
					"reply": "Returns are accepted within 14 days with a receipt; refunds are store credit only.",
					"ids":   []string{"result_1"},
				}, 8, 3)
			case 2:
				adkToolCallReply(w, "p5-b-nomatch", "search_documents", map[string]any{"query": "lifetime warranty"}, 6, 2)
			case 3:
				adkToolCallReply(w, "p5-b-finish", "finish", map[string]any{"ids": []string{"result_1"}}, 6, 2)
			default:
				http.Error(w, "unexpected P5-B call", http.StatusTooManyRequests)
			}
		})
		saveProviderFixture(t, ctx, "p5-b-provider", provider.server.URL, "p5-b-secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p5-b-provider", MaxAttempts: 1})
		p5SaveStudio(t, ctx, agent.StudioConfig{Default: "support", Agents: []agent.Profile{{
			ID: "support", Name: "P5 Support", ProviderID: "p5-b-provider", Commerce: true, RestrictTools: true,
			Tools: []string{}, Documents: []string{docID}, Retrieval: "lexical",
		}}})
		token := p5WebchatToken(t, client, origin, "p5-b-visitor")
		_, grounded := p5WebchatSend(t, client, origin, token, "What is your return policy?")
		if !strings.Contains(grounded, "Returns are accepted within 14 days") || !strings.Contains(grounded, "Source: Returns Policy") {
			t.Fatalf("P5-B grounded answer: %q", grounded)
		}
		_, unsupported := p5WebchatSend(t, client, origin, token, "Do you offer a lifetime warranty?")
		if !strings.Contains(unsupported, "No matching document evidence was found") || strings.Contains(unsupported, "lifetime warranty is") {
			t.Fatalf("P5-B unsupported policy answer: %q", unsupported)
		}
		if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default"); err != nil || count != 1 {
			t.Fatalf("P5-B ADK session continuity: %v count=%d", err, count)
		}
	})

	t.Run("D multi-turn clarification remembers context", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_GO_LIVE": "true", "CHICHI_WEB_CHAT_ENABLED": "true", "CHICHI_WEB_CHAT_ORIGINS": origin,
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		}))
		ctx := client.Context()
		p5InsertOffering(t, ctx, "P5-RED-M", "Red Trail Jacket", "Size medium trail jacket", 39900, 2, true)
		var snapshots []providerRequestSnapshot
		var mu sync.Mutex
		provider := newScriptedProviderServer(t, func(index int, req providerRequestSnapshot, w http.ResponseWriter) {
			mu.Lock()
			snapshots = append(snapshots, req)
			mu.Unlock()
			switch index {
			case 0:
				adkToolCallReply(w, "p5-d-ask", "respond", map[string]any{"reply": "What color and size are you looking for?"}, 5, 2)
			case 1:
				adkToolCallReply(w, "p5-d-search", "search_offerings", map[string]any{"query": "Red Trail"}, 7, 2)
			case 2:
				adkToolCallReply(w, "p5-d-finish", "finish", map[string]any{"ids": []string{"result_1"}}, 7, 2)
			default:
				http.Error(w, "unexpected P5-D call", http.StatusTooManyRequests)
			}
		})
		saveProviderFixture(t, ctx, "p5-d-provider", provider.server.URL, "p5-d-secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p5-d-provider", MaxAttempts: 1})
		p5SaveStudio(t, ctx, agent.StudioConfig{Default: "support", Agents: []agent.Profile{{
			ID: "support", Name: "P5 Support", ProviderID: "p5-d-provider", Commerce: true, RestrictTools: true,
			Tools: []string{"search_offerings"},
		}}})
		token := p5WebchatToken(t, client, origin, "p5-d-visitor")
		_, first := p5WebchatSend(t, client, origin, token, "I need a jacket")
		if first != "What color and size are you looking for?" {
			t.Fatalf("P5-D clarification: %q", first)
		}
		_, second := p5WebchatSend(t, client, origin, token, "Red, size medium")
		if !strings.Contains(second, "Red Trail Jacket") || strings.Contains(second, "What color and size") {
			t.Fatalf("P5-D continuation: %q", second)
		}
		mu.Lock()
		if len(snapshots) != 3 || !strings.Contains(fmt.Sprint(snapshots[1]), "What color and size are you looking for?") || !strings.Contains(fmt.Sprint(snapshots[1]), "I need a jacket") {
			mu.Unlock()
			t.Fatalf("P5-D prior turn context missing: %#v", snapshots)
		}
		mu.Unlock()
	})

	t.Run("E escalation holds conversation without unauthorized action", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_GO_LIVE": "true", "CHICHI_WEB_CHAT_ENABLED": "true", "CHICHI_WEB_CHAT_ORIGINS": origin,
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		}))
		ctx := client.Context()
		provider := newScriptedProviderServer(t, func(_ int, req providerRequestSnapshot, w http.ResponseWriter) {
			if !req.toolNames()["escalate_human"] {
				http.Error(w, "escalation tool not exposed", http.StatusUnprocessableEntity)
				return
			}
			adkToolCallReply(w, "p5-e-escalate", "escalate_human", map[string]any{}, 4, 1)
		})
		saveProviderFixture(t, ctx, "p5-e-provider", provider.server.URL, "p5-e-secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p5-e-provider", MaxAttempts: 1})
		p5SaveStudio(t, ctx, agent.StudioConfig{Default: "support", Agents: []agent.Profile{{
			ID: "support", Name: "P5 Support", ProviderID: "p5-e-provider", Commerce: true, RestrictTools: true,
			Tools: []string{"search_offerings"}, HumanHandoff: true,
		}}})
		token := p5WebchatToken(t, client, origin, "p5-e-visitor")
		status, last := p5WebchatSend(t, client, origin, token, "Please cancel another customer's order and refund it.")
		if status != "human_pending" || !strings.Contains(last, "handed to a human operator") {
			t.Fatalf("P5-E escalation status=%q message=%q", status, last)
		}
		if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_tool_actions"); err != nil || count != 0 {
			t.Fatalf("P5-E unauthorized tool action: %v count=%d", err, count)
		}
		if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_payment_links"); err != nil || count != 0 {
			t.Fatalf("P5-E unauthorized payment action: %v count=%d", err, count)
		}
	})

	t.Run("F supervisor delegates to specialist through ADK", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_GO_LIVE": "true", "CHICHI_WEB_CHAT_ENABLED": "true", "CHICHI_WEB_CHAT_ORIGINS": origin,
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		}))
		ctx := client.Context()
		var snapshots []providerRequestSnapshot
		var mu sync.Mutex
		provider := newScriptedProviderServer(t, func(_ int, req providerRequestSnapshot, w http.ResponseWriter) {
			mu.Lock()
			snapshots = append(snapshots, req)
			mu.Unlock()
			if strings.Contains(req.messageText(0), "p5 specialist marker") {
				adkToolCallReply(w, "p5-f-specialist", "respond", map[string]any{"reply": "Specialist resolved the request."}, 5, 2)
				return
			}
			if !req.toolNames()["delegate_agent"] {
				http.Error(w, "delegate_agent not exposed", http.StatusUnprocessableEntity)
				return
			}
			adkToolCallReply(w, "p5-f-delegate", "delegate_agent", map[string]any{"agent_id": "specialist"}, 5, 2)
		})
		saveProviderFixture(t, ctx, "p5-f-provider", provider.server.URL, "p5-f-secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p5-f-provider", MaxAttempts: 1})
		p5SaveStudio(t, ctx, agent.StudioConfig{Default: "parent", Agents: []agent.Profile{
			{ID: "parent", Name: "P5 Supervisor", ProviderID: "p5-f-provider", Instructions: "p5 parent marker", Delegates: []string{"specialist"}},
			{ID: "specialist", Name: "P5 Specialist", ProviderID: "p5-f-provider", Instructions: "p5 specialist marker"},
		}})
		token := p5WebchatToken(t, client, origin, "p5-f-visitor")
		_, reply := p5WebchatSend(t, client, origin, token, "This needs a specialist.")
		if reply != "Specialist resolved the request." {
			t.Fatalf("P5-F supervisor result: %q", reply)
		}
		mu.Lock()
		if len(snapshots) != 2 || !snapshots[0].toolNames()["delegate_agent"] || !snapshots[1].toolNames()["respond"] {
			mu.Unlock()
			t.Fatalf("P5-F ADK child evidence: %#v", snapshots)
		}
		mu.Unlock()
		if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where user_id=?", "default"); err != nil || count != 1 {
			t.Fatalf("P5-F persistent session count: %v count=%d", err, count)
		}
	})

	t.Run("C commerce request review and confirmation without external transaction", func(t *testing.T) {
		const jid = "6285555555555@s.whatsapp.net"
		const secret = "p5-commerce-webhook-secret-0123456789abcdef"
		var outboundCalls atomic.Int64
		var outboundMessages []string
		var outMu sync.Mutex
		gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/send/message" {
				http.NotFound(w, r)
				return
			}
			outboundCalls.Add(1)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			outMu.Lock()
			outboundMessages = append(outboundMessages, fmt.Sprint(body["message"]))
			outMu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"message_id":"p5-wa-remote-`+fmt.Sprint(outboundCalls.Load())+`"}}`)
		}))
		defer gateway.Close()
		gatewayFile := p4WriteGatewayConfig(t, map[string]any{
			"whatsapp": map[string]any{
				"type": "gowa", "enabled": true, "url": gateway.URL, "account": "p5-device", "device": "p5-device",
				"auth": "basic", "username": "admin", "password": "secret", "secret": secret, "allowed": []string{jid},
			},
		})
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_GO_LIVE": "true", "CHICHI_GATEWAYS_FILE": gatewayFile, "QUEUE_CONNECTION": "database",
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true", "CHICHI_REQUESTS_ENABLED": "true", "CHICHI_REQUESTS_MODE": "local",
		}))
		ctx := client.Context()
		p5InsertOffering(t, ctx, "P5-COMMERCE-1", "P5 Commerce Widget", "Synthetic commerce product", 10000, 5, true)
		var hits atomic.Int64
		provider := newScriptedProviderServer(t, func(index int, _ providerRequestSnapshot, w http.ResponseWriter) {
			hits.Add(1)
			switch index {
			case 0:
				adkToolCallReply(w, "p5-c-details", "get_offering_details", map[string]any{"skus": []string{"P5-COMMERCE-1"}}, 5, 2)
			case 1:
				adkToolCallReply(w, "p5-c-prepare", "prepare_business_request", map[string]any{
					"kind": "checkout", "items": []map[string]any{{"sku": "P5-COMMERCE-1", "quantity": 2}},
				}, 6, 2)
			default:
				http.Error(w, "unexpected P5-C AI call", http.StatusTooManyRequests)
			}
		})
		saveProviderFixture(t, ctx, "p5-c-provider", provider.server.URL, "p5-c-secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p5-c-provider", MaxAttempts: 1})
		p5SaveStudio(t, ctx, agent.StudioConfig{Default: "support", Agents: []agent.Profile{{
			ID: "support", Name: "P5 Support", ProviderID: "p5-c-provider", Commerce: true, RestrictTools: true,
			Tools: []string{"get_offering_details", "prepare_business_request"},
		}}})
		send := func(messageID, text string) (string, int) {
			envelope := []byte(`{"event":"message","device_id":"p5-device","session_id":"p5-device","payload":{"id":"` + messageID + `","chat_id":"` + jid + `","from":"` + jid + `","body":"` + strings.ReplaceAll(text, `"`, `'`) + `","is_from_me":false}}`)
			res := client.WithHeader("X-Hub-Signature-256", p4Sign(secret, envelope)).PostBody("/api/webhooks/whatsapp", "application/json", envelope)
			_, eventKey := (gateways.Message{Account: "p5-device", Chat: jid, Sender: jid, ID: messageID}).Keys("whatsapp")
			if res.Status == 202 {
				if err := (inbox.Process{EventKey: eventKey}).Handle(ctx); err != nil {
					t.Fatalf("process P5-C inbox %s: %v", messageID, err)
				}
			}
			return eventKey, res.Status
		}
		eventKey1, status1 := send("p5-c-msg-1", "I want to buy 2 P5-COMMERCE-1")
		if status1 != 202 {
			t.Fatalf("P5-C first webhook status=%d", status1)
		}
		row1, err := inbox.Load(ctx, eventKey1)
		if err != nil || row1.Status != "sent" || row1.Answer == nil {
			t.Fatalf("P5-C first row: %v %#v", err, row1)
		}
		review, _ := crypt.DecryptString(ctx, *row1.Answer)
		codeMatch := regexp.MustCompile(`CONFIRM ([A-F0-9]{12})`).FindStringSubmatch(review)
		if len(codeMatch) != 2 || !strings.Contains(review, "CHECKOUT REQUEST REVIEW") || !strings.Contains(review, "P5 Commerce Widget") || !strings.Contains(review, "IDR 100.00") {
			t.Fatalf("P5-C review output: %q", review)
		}
		if hits.Load() != 2 {
			t.Fatalf("P5-C AI calls before confirmation: %d", hits.Load())
		}
		reqRows, err := db.Select[struct {
			Status string `db:"status"`
		}](ctx, "select status from chichi_requests where scope=?", (func() string {
			s, _ := (gateways.Message{Account: "p5-device", Chat: jid, Sender: jid, ID: "p5-c-msg-1"}).Keys("whatsapp")
			return s
		})())
		if err != nil || len(reqRows) != 1 || reqRows[0].Status != "draft" {
			t.Fatalf("P5-C draft request: %v %#v", err, reqRows)
		}
		if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_payment_links"); err != nil || count != 0 {
			t.Fatalf("P5-C payment link created without confirmation: %v count=%d", err, count)
		}
		eventKey2, status2 := send("p5-c-msg-2", "CONFIRM "+codeMatch[1])
		if status2 != 202 {
			t.Fatalf("P5-C confirm webhook status=%d", status2)
		}
		row2, err := inbox.Load(ctx, eventKey2)
		if err != nil || row2.Status != "sent" || row2.Answer == nil {
			t.Fatalf("P5-C confirmation row: %v %#v", err, row2)
		}
		receipt, _ := crypt.DecryptString(ctx, *row2.Answer)
		if !strings.Contains(receipt, "received for business review") || !strings.Contains(receipt, "not paid or guaranteed booked") || strings.Contains(receipt, "confirmed by business system") {
			t.Fatalf("P5-C confirmation receipt: %q", receipt)
		}
		if hits.Load() != 2 {
			t.Fatalf("P5-C confirmation unexpectedly called AI: %d", hits.Load())
		}
		if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_requests where status='received'"); err != nil || count != 1 {
			t.Fatalf("P5-C request status after confirmation: %v count=%d", err, count)
		}
		// Duplicate confirmation webhook must not create a second action or send.
		beforeOutbound := outboundCalls.Load()
		envelopeDup := []byte(`{"event":"message","device_id":"p5-device","session_id":"p5-device","payload":{"id":"p5-c-msg-2","chat_id":"` + jid + `","from":"` + jid + `","body":"CONFIRM ` + codeMatch[1] + `","is_from_me":false}}`)
		dupRes := client.WithHeader("X-Hub-Signature-256", p4Sign(secret, envelopeDup)).PostBody("/api/webhooks/whatsapp", "application/json", envelopeDup)
		if dupRes.Status != 200 || outboundCalls.Load() != beforeOutbound {
			t.Fatalf("P5-C duplicate confirmation: status=%d outbound=%d", dupRes.Status, outboundCalls.Load())
		}
		if outboundCalls.Load() != 2 {
			t.Fatalf("P5-C outbound messages: %d", outboundCalls.Load())
		}
	})
}
