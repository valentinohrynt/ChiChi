package feature_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"app/services"
	"app/services/agent/providers"
	"app/services/gateways"
	"app/services/inbox"
	"app/services/workflow"
	"app/tests"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

const (
	inboundOnlyJID    = "6280000000000@s.whatsapp.net"
	inboundOnlyDevice = "device-internal"
	inboundOnlySecret = "inbound-only-webhook-secret-0123456789abcdef"
)

type inboundOnlyFixture struct {
	client       *laraveltest.Client
	ctx          context.Context
	gatewayHits  *atomic.Int64
	providerHits *atomic.Int64
}

func newInboundOnlyFixture(t *testing.T, inbound, autoReply, live bool, queue string) inboundOnlyFixture {
	return newInboundOnlyFixtureWithPolicy(t, inbound, autoReply, live, queue, false)
}

func newInboundOnlyFixtureWithPolicy(t *testing.T, inbound, autoReply, live bool, queue string, allowAll bool) inboundOnlyFixture {
	t.Helper()
	var gatewayHits, providerHits atomic.Int64
	gatewayServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gatewayHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/send/message" {
			_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"message_id":"remote-synthetic-1"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"code":"SUCCESS"}`)
	}))
	t.Cleanup(gatewayServer.Close)
	gowa := map[string]any{
		"type": "gowa", "enabled": true, "url": gatewayServer.URL,
		"account": inboundOnlyDevice, "device": inboundOnlyDevice,
		"auth": "none", "secret": inboundOnlySecret, "observe_receipts": true,
	}
	if allowAll {
		gowa["allow_all"] = true
		gowa["allowed"] = []string{}
	} else {
		gowa["allowed"] = []string{inboundOnlyJID}
	}
	gatewayFile := p4WriteGatewayConfig(t, map[string]any{
		"gowa": gowa,
	})
	client := testsNewInboundOnly(t, map[string]string{
		"CHICHI_INBOUND_ENABLED":          boolString(inbound),
		"CHICHI_AUTO_REPLY_ENABLED":       boolString(autoReply),
		"CHICHI_GO_LIVE":                  boolString(live),
		"CHICHI_GATEWAYS_FILE":            gatewayFile,
		"QUEUE_CONNECTION":                queue,
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		"CHICHI_MODEL_FALLBACK_ENABLED":   "false",
	})
	ctx := client.Context()
	provider := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
		providerHits.Add(1)
		adkToolCallReply(w, "inbound-only-synthetic", "respond", map[string]any{"reply": "synthetic automated reply"}, 3, 1)
	})
	saveProviderFixture(t, ctx, "inbound-only-provider", provider.server.URL, "inbound-only-secret", "test-model")
	p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "inbound-only-provider", MaxAttempts: 1})
	return inboundOnlyFixture{client: client, ctx: ctx, gatewayHits: &gatewayHits, providerHits: &providerHits}
}

func testsNewInboundOnly(t *testing.T, env map[string]string) *laraveltest.Client {
	t.Helper()
	return tests.New(t, laraveltest.Env(env))
}

func boolString(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func inboundOnlyEnvelope(id string) []byte {
	return []byte(`{"event":"message","device_id":"` + inboundOnlyDevice + `","payload":{"id":"` + id + `","chat_id":"` + inboundOnlyJID + `","from":"` + inboundOnlyJID + `","body":"synthetic inbound-only event","is_from_me":false}}`)
}

func inboundOnlyEventKey(t *testing.T, id string) string {
	t.Helper()
	_, key := (gateways.Message{Account: inboundOnlyDevice, Chat: inboundOnlyJID, Sender: inboundOnlyJID, ID: id}).Keys("gowa")
	return key
}

func inboundOnlySignedPost(client *laraveltest.Client, body []byte) *webtest.Response {
	return client.WithHeader("X-Hub-Signature-256", p4Sign(inboundOnlySecret, body)).
		PostBody("/api/webhooks/gowa", "application/json", body)
}

func inboundOnlyCount(t *testing.T, ctx context.Context, sql string) int64 {
	t.Helper()
	n, err := db.SelectOne[int64](ctx, sql)
	if err != nil {
		t.Fatalf("count %q: %v", sql, err)
	}
	return n
}

func TestInboundOnlyConfigurationMatrix(t *testing.T) {
	tests := []struct {
		name          string
		inbound       bool
		autoReply     bool
		live          bool
		queue         string
		wantStatus    int
		wantState     string
		wantRows      int64
		wantStored    bool
		wantAutomated bool
	}{
		{name: "all disabled", inbound: false, autoReply: false, live: false, queue: "database", wantStatus: 503, wantState: "inbound_disabled", wantRows: 0},
		{name: "inbound only", inbound: true, autoReply: false, live: false, queue: "database", wantStatus: 202, wantState: "stored", wantRows: 1, wantStored: true},
		{name: "auto reply requested without live", inbound: true, autoReply: true, live: false, queue: "database", wantStatus: 202, wantState: "stored", wantRows: 1, wantStored: true},
		{name: "auto reply without inbound", inbound: false, autoReply: true, live: false, queue: "database", wantStatus: 503, wantState: "inbound_disabled", wantRows: 0},
		{name: "inbound persist with live disabled auto", inbound: true, autoReply: false, live: true, queue: "database", wantStatus: 202, wantState: "stored", wantRows: 1, wantStored: true},
		{name: "fully enabled automated mode", inbound: true, autoReply: true, live: true, queue: "sync", wantStatus: 202, wantState: "queued", wantRows: 1, wantStored: false, wantAutomated: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newInboundOnlyFixture(t, tc.inbound, tc.autoReply, tc.live, tc.queue)
			id := "matrix-" + strings.ReplaceAll(tc.name, " ", "-")
			body := inboundOnlyEnvelope(id)
			res := inboundOnlySignedPost(f.client, body)
			res.AssertStatus(tc.wantStatus)
			if !strings.Contains(res.Body, `"`+tc.wantState+`"`) {
				t.Fatalf("status body = %s, want state %q", res.Body, tc.wantState)
			}
			if rows := inboundOnlyCount(t, f.ctx, "select count(*) from chichi_messages"); rows != tc.wantRows {
				t.Fatalf("message rows = %d, want %d", rows, tc.wantRows)
			}
			if jobs := inboundOnlyCount(t, f.ctx, "select count(*) from jobs"); jobs != 0 {
				t.Fatalf("queued jobs = %d, want 0", jobs)
			}
			if got := f.providerHits.Load(); (got != 0) != tc.wantAutomated {
				t.Fatalf("provider calls = %d, automated=%v", got, tc.wantAutomated)
			}
			if got := f.gatewayHits.Load(); (got != 0) != tc.wantAutomated {
				t.Fatalf("gateway calls = %d, automated=%v", got, tc.wantAutomated)
			}
			if tc.wantStored {
				row, err := inbox.Load(f.ctx, inboundOnlyEventKey(t, id))
				if err != nil || row.Status != inbox.StatusStored {
					t.Fatalf("stored row: err=%v status=%q", err, row.Status)
				}
				if tc.wantAutomated {
					t.Fatal("stored case marked automated")
				}
			}
			if tc.wantAutomated {
				if rows := inboundOnlyCount(t, f.ctx, "select count(*) from jobs"); rows != 0 {
					t.Fatalf("automated path left jobs=%d", rows)
				}
				row, err := inbox.Load(f.ctx, inboundOnlyEventKey(t, id))
				if err != nil || row.Status != "sent" || row.OutgoingID == nil || *row.OutgoingID != "remote-synthetic-1" {
					t.Fatalf("automated row: err=%v %#v", err, row)
				}
				if f.gatewayHits.Load() != 1 || f.providerHits.Load() != 1 {
					t.Fatalf("automated calls gateway=%d provider=%d", f.gatewayHits.Load(), f.providerHits.Load())
				}
			}
		})
	}
}

func TestInboundOnlyPersistenceIdempotencyAndRuntimeDiagnostics(t *testing.T) {
	f := newInboundOnlyFixture(t, true, false, false, "database")
	body := inboundOnlyEnvelope("persist-1")
	eventKey := inboundOnlyEventKey(t, "persist-1")
	res := inboundOnlySignedPost(f.client, body)
	res.AssertStatus(202)
	if !strings.Contains(res.Body, `"stored"`) {
		t.Fatalf("persist response: %s", res.Body)
	}
	row, err := inbox.Load(f.ctx, eventKey)
	if err != nil || row.Status != inbox.StatusStored {
		t.Fatalf("persisted row: err=%v status=%q", err, row.Status)
	}
	if inboundOnlyCount(t, f.ctx, "select count(*) from chichi_messages") != 1 || inboundOnlyCount(t, f.ctx, "select count(*) from jobs") != 0 {
		t.Fatal("unexpected rows or jobs after inbound-only persist")
	}
	if f.providerHits.Load() != 0 || f.gatewayHits.Load() != 0 {
		t.Fatalf("external calls provider=%d gateway=%d", f.providerHits.Load(), f.gatewayHits.Load())
	}
	if inboundOnlyCount(t, f.ctx, "select count(*) from chichi_ai_usage") != 0 ||
		inboundOnlyCount(t, f.ctx, "select count(*) from chichi_adk_sessions") != 0 ||
		inboundOnlyCount(t, f.ctx, "select count(*) from chichi_requests") != 0 ||
		inboundOnlyCount(t, f.ctx, "select count(*) from chichi_automation_runs") != 0 {
		t.Fatal("AI, business request, or automation side effect occurred in inbound-only mode")
	}
	duplicate := inboundOnlySignedPost(f.client, body)
	duplicate.AssertStatus(200)
	if !strings.Contains(duplicate.Body, `"duplicate"`) {
		t.Fatalf("duplicate response: %s", duplicate.Body)
	}
	if inboundOnlyCount(t, f.ctx, "select count(*) from chichi_messages") != 1 || inboundOnlyCount(t, f.ctx, "select count(*) from jobs") != 0 {
		t.Fatal("duplicate delivery created another row or job")
	}
	// A stray/replayed executable job must not process a stored-only row.
	if err := (inbox.Process{EventKey: eventKey}).Handle(f.ctx); err != nil {
		t.Fatalf("stored row process guard: %v", err)
	}
	if row, _ := inbox.Load(f.ctx, eventKey); row.Status != inbox.StatusStored {
		t.Fatalf("stored row changed status to %q", row.Status)
	}
	if f.providerHits.Load() != 0 || f.gatewayHits.Load() != 0 {
		t.Fatalf("stored row triggered AI or outbound calls: provider=%d gateway=%d", f.providerHits.Load(), f.gatewayHits.Load())
	}
	if err := inbox.Recover(f.ctx); err != nil {
		t.Fatalf("recover: %v", err)
	}
	if inboundOnlyCount(t, f.ctx, "select count(*) from jobs") != 0 || f.providerHits.Load() != 0 || f.gatewayHits.Load() != 0 {
		t.Fatal("recovery replayed stored inbound message")
	}

	version := f.client.Get("/api/version")
	version.AssertOK()
	for _, fragment := range []string{
		`"live_messaging":false`, `"inbound_enabled":true`, `"auto_reply_enabled":false`,
		`"automatic_replies_active":false`, `"outbound_sending_enabled":false`, `"operating_mode":"inbound_only"`,
	} {
		if !strings.Contains(version.Body, fragment) {
			t.Fatalf("version missing %s: %s", fragment, version.Body)
		}
	}
}

func TestInboundAllowAllDirectSendersPolicy(t *testing.T) {
	f := newInboundOnlyFixtureWithPolicy(t, true, false, false, "database", true)
	conn := services.From(f.ctx).Gateways["gowa"]
	if !conn.AllowAll || len(conn.Allowed) != 0 || len(conn.Blocked) != 0 || !conn.InboundSenderPolicyConfigured() {
		t.Fatalf("allow_all gateway state: allow_all=%v allowed=%d blocked=%d", conn.AllowAll, len(conn.Allowed), len(conn.Blocked))
	}
	envelope := func(chat, from, id string, isGroup, isFromMe bool) []byte {
		raw, err := json.Marshal(map[string]any{
			"event": "message", "device_id": inboundOnlyDevice,
			"payload": map[string]any{
				"id": id, "chat_id": chat, "from": from, "body": "synthetic allow-all message",
				"is_from_me": isFromMe, "is_group": isGroup,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	senderA := "628111111111@s.whatsapp.net"
	senderB := "628222222222@s.whatsapp.net"
	res := inboundOnlySignedPost(f.client, envelope(senderA, senderA, "allow-all-1", false, false))
	res.AssertStatus(202)
	if !strings.Contains(res.Body, `"stored"`) {
		t.Fatalf("first direct sender response: %s", res.Body)
	}
	res = inboundOnlySignedPost(f.client, envelope(senderB, senderB, "allow-all-2", false, false))
	res.AssertStatus(202)
	if !strings.Contains(res.Body, `"stored"`) {
		t.Fatalf("second direct sender response: %s", res.Body)
	}
	res = inboundOnlySignedPost(f.client, envelope(senderA, senderA, "allow-all-1", false, false))
	res.AssertStatus(200)
	if !strings.Contains(res.Body, `"duplicate"`) {
		t.Fatalf("duplicate response: %s", res.Body)
	}
	if rows := inboundOnlyCount(t, f.ctx, "select count(*) from chichi_messages"); rows != 2 {
		t.Fatalf("messages after two senders and duplicate = %d, want 2", rows)
	}
	excluded := []struct {
		name, chat, from string
		group            bool
	}{
		{"group chat", "120363000000000001@g.us", senderA, false},
		{"group metadata", senderA, senderA, true},
		{"status broadcast", "status@broadcast", "status@broadcast", false},
		{"status broadcast sender", senderA, "status@broadcast", false},
	}
	for i, tc := range excluded {
		res = inboundOnlySignedPost(f.client, envelope(tc.chat, tc.from, "allow-all-excluded-"+string(rune('a'+i)), tc.group, false))
		res.AssertStatus(200)
		if !strings.Contains(res.Body, `"ignored"`) {
			t.Fatalf("%s response: %s", tc.name, res.Body)
		}
	}
	if rows := inboundOnlyCount(t, f.ctx, "select count(*) from chichi_messages"); rows != 2 {
		t.Fatalf("excluded events created rows: %d", rows)
	}
	bad := envelope(senderA, senderA, "allow-all-invalid-sig", false, false)
	f.client.WithHeader("X-Hub-Signature-256", p4Sign("wrong-secret", bad)).
		PostBody("/api/webhooks/gowa", "application/json", bad).AssertStatus(401)
	if rows := inboundOnlyCount(t, f.ctx, "select count(*) from chichi_messages"); rows != 2 {
		t.Fatalf("invalid signature changed rows: %d", rows)
	}
	if inboundOnlyCount(t, f.ctx, "select count(*) from jobs") != 0 ||
		inboundOnlyCount(t, f.ctx, "select count(*) from chichi_ai_usage") != 0 ||
		inboundOnlyCount(t, f.ctx, "select count(*) from chichi_adk_sessions") != 0 ||
		inboundOnlyCount(t, f.ctx, "select count(*) from chichi_requests") != 0 ||
		f.providerHits.Load() != 0 || f.gatewayHits.Load() != 0 {
		t.Fatal("allow-all inbound-only path caused AI, ADK, job, request, or outbound activity")
	}
}

func TestInboundOpenGowaAutoRepliesWithoutAllowlist(t *testing.T) {
	f := newInboundOnlyFixtureWithPolicy(t, true, true, true, "sync", true)
	body := inboundOnlyEnvelope("open-auto-reply-1")
	res := inboundOnlySignedPost(f.client, body)
	res.AssertStatus(202)
	row, err := inbox.Load(f.ctx, inboundOnlyEventKey(t, "open-auto-reply-1"))
	if err != nil || row.Status != "sent" || row.OutgoingID == nil || *row.OutgoingID != "remote-synthetic-1" {
		t.Fatalf("open auto-reply row: err=%v %#v", err, row)
	}
	if f.providerHits.Load() != 1 || f.gatewayHits.Load() != 1 {
		t.Fatalf("open auto-reply calls provider=%d gateway=%d", f.providerHits.Load(), f.gatewayHits.Load())
	}
}

func TestSaveGatewaySupportsGowaAllowAllPolicy(t *testing.T) {
	client := tests.New(t, adminEnv(nil))
	ctx := client.Context()
	_, revision, err := services.GatewaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	conn := gateways.Connection{
		Type: "gowa", Enabled: true, URL: "http://127.0.0.1:3000", Account: "device-1",
		Auth: "basic", Username: "admin", Password: "secret", Secret: strings.Repeat("a", 64),
		AllowAll: true, Allowed: []string{}, Blocked: []string{}, ObserveReceipts: true,
	}
	if err := services.SaveGateway(ctx, "gowa", conn, revision); err != nil {
		t.Fatalf("save gowa allow_all: %v", err)
	}
	saved, rev2, err := services.GatewaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := saved["gowa"]; !got.AllowAll || len(got.Allowed) != 0 || got.Secret != conn.Secret || !got.InboundSenderPolicyConfigured() {
		t.Fatalf("saved gateway mismatch: allow_all=%v allowed=%d secret_len=%d", got.AllowAll, len(got.Allowed), len(got.Secret))
	}
	updated := saved["gowa"]
	updated.Secret = ""
	if err := services.SaveGateway(ctx, "gowa", updated, rev2); err != nil {
		t.Fatalf("update gowa allow_all preserving secret: %v", err)
	}
	again, rev3, err := services.GatewaySnapshot(ctx)
	if err != nil || len(again["gowa"].Secret) != 64 || !again["gowa"].AllowAll || len(again["gowa"].Allowed) != 0 {
		t.Fatalf("updated gateway state: err=%v secret_len=%d allow_all=%v allowed=%d", err, len(again["gowa"].Secret), again["gowa"].AllowAll, len(again["gowa"].Allowed))
	}
	invalid := again["gowa"]
	invalid.AllowAll = false
	invalid.Allowed = nil
	if err := services.SaveGateway(ctx, "gowa", invalid, rev3); err == nil || !strings.Contains(err.Error(), "allowlist or allow-all") {
		t.Fatalf("gowa without sender policy error = %v", err)
	}
	unchanged, rev4, err := services.GatewaySnapshot(ctx)
	if err != nil || rev4 != rev3 || !unchanged["gowa"].AllowAll || len(unchanged["gowa"].Allowed) != 0 {
		t.Fatalf("rejected save changed state: err=%v rev_changed=%v allow_all=%v", err, rev4 != rev3, unchanged["gowa"].AllowAll)
	}
}

func TestInboundOnlyAcknowledgmentUpdatesReceiptWithoutAI(t *testing.T) {
	f := newInboundOnlyFixture(t, true, false, false, "database")
	conn := services.From(f.ctx).Gateways["gowa"]
	message := gateways.Message{
		Account: inboundOnlyDevice, Device: inboundOnlyDevice, Chat: inboundOnlyJID,
		Sender: inboundOnlyJID, Target: inboundOnlyJID, ID: "outgoing-1", Text: "synthetic outgoing",
	}
	scope, _ := message.Keys("gowa")
	raw, _ := json.Marshal(message)
	sealed, err := crypt.EncryptString(f.ctx, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := db.Exec(f.ctx, "insert into chichi_messages (event_key,scope,gateway_id,route_hash,payload,status,outgoing_id,chat_key,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?)",
		"synthetic-sent-row", scope, "gowa", conn.RouteHash(), sealed, "sent", "outgoing-1", gateways.ChatKey("gowa", inboundOnlyDevice, inboundOnlyJID), now, now); err != nil {
		t.Fatal(err)
	}
	ack := []byte(`{"event":"message.ack","device_id":"` + inboundOnlyDevice + `","payload":{"chat_id":"` + inboundOnlyJID + `","from":"` + inboundOnlyJID + `","ids":["outgoing-1"],"receipt_type":"delivered"}}`)
	res := inboundOnlySignedPost(f.client, ack)
	res.AssertStatus(200)
	if !strings.Contains(res.Body, `"observed"`) {
		t.Fatalf("ack response: %s", res.Body)
	}
	row, err := inbox.Load(f.ctx, "synthetic-sent-row")
	if err != nil || row.Receipt == nil || *row.Receipt != "delivered" {
		t.Fatalf("receipt row: err=%v receipt=%v", err, row.Receipt)
	}
	if inboundOnlyCount(t, f.ctx, "select count(*) from chichi_messages") != 1 ||
		inboundOnlyCount(t, f.ctx, "select count(*) from jobs") != 0 ||
		f.providerHits.Load() != 0 || f.gatewayHits.Load() != 0 {
		t.Fatal("acknowledgment caused message/job or AI/outbound activity")
	}
}

func TestInboundOnlyRejectsInvalidAndOversizedRequests(t *testing.T) {
	f := newInboundOnlyFixture(t, true, false, false, "database")
	valid := inboundOnlyEnvelope("invalid-1")
	f.client.WithHeader("X-Hub-Signature-256", p4Sign("wrong-secret", valid)).
		PostBody("/api/webhooks/gowa", "application/json", valid).AssertStatus(401)
	malformed := []byte(`{not-json`)
	f.client.WithHeader("X-Hub-Signature-256", p4Sign(inboundOnlySecret, malformed)).
		PostBody("/api/webhooks/gowa", "application/json", malformed).AssertStatus(400)
	oversized := []byte(strings.Repeat("a", 65537))
	oversizedRes := f.client.WithHeader("X-Hub-Signature-256", p4Sign(inboundOnlySecret, oversized)).
		PostBody("/api/webhooks/gowa", "application/json", oversized)
	oversizedRes.AssertStatus(413)
	if inboundOnlyCount(t, f.ctx, "select count(*) from chichi_messages") != 0 ||
		inboundOnlyCount(t, f.ctx, "select count(*) from jobs") != 0 ||
		f.providerHits.Load() != 0 || f.gatewayHits.Load() != 0 {
		t.Fatal("rejected inbound requests created rows, jobs, AI, or outbound calls")
	}

	t.Run("database failure is not acknowledged as stored", func(t *testing.T) {
		fail := newInboundOnlyFixture(t, true, false, false, "database")
		if _, err := db.Exec(fail.ctx, "alter table chichi_messages rename to chichi_messages_unavailable"); err != nil {
			t.Fatal(err)
		}
		res := inboundOnlySignedPost(fail.client, inboundOnlyEnvelope("db-fail"))
		res.AssertStatus(503)
		if !strings.Contains(res.Body, `"storage_unavailable"`) {
			t.Fatalf("database failure response: %s", res.Body)
		}
	})
}

func TestOutboundGuardBlocksInboxWorkerRetryAndDirectPaths(t *testing.T) {
	// Contradictory auto-reply request while live sending is disabled must
	// still fail closed before AI or gateway delivery.
	f := newInboundOnlyFixture(t, true, true, false, "database")
	body := inboundOnlyEnvelope("guard-1")
	inboundOnlySignedPost(f.client, body).AssertStatus(202)
	eventKey := inboundOnlyEventKey(t, "guard-1")
	if _, err := db.Exec(f.ctx, "update chichi_messages set status='pending', updated_at=? where event_key=?", time.Now().UTC().Add(-10*time.Minute), eventKey); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := (inbox.Process{EventKey: eventKey}).Handle(f.ctx); err != nil {
			t.Fatalf("worker/retry attempt %d: %v", i, err)
		}
	}
	if err := inbox.Recover(f.ctx); err != nil {
		t.Fatalf("recover with live disabled: %v", err)
	}
	if inboundOnlyCount(t, f.ctx, "select count(*) from jobs") != 0 || f.providerHits.Load() != 0 || f.gatewayHits.Load() != 0 {
		t.Fatalf("disabled worker/retry path executed: jobs=%d provider=%d gateway=%d",
			inboundOnlyCount(t, f.ctx, "select count(*) from jobs"), f.providerHits.Load(), f.gatewayHits.Load())
	}
	conn := services.From(f.ctx).Gateways["gowa"]
	message := gateways.Message{
		Account: inboundOnlyDevice, Device: inboundOnlyDevice, Chat: inboundOnlyJID,
		Sender: inboundOnlyJID, Target: inboundOnlyJID, ID: "direct-1",
	}
	if got := conn.SendText(f.ctx, message, "must not send"); got.State != "delivery_rejected" {
		t.Fatalf("direct outbound context state = %q", got.State)
	}
	if got := conn.SendText(services.From(f.ctx).OutboundAuthorizedContext(f.ctx), message, "must not send"); got.State != "delivery_rejected" {
		t.Fatalf("direct denied policy state = %q", got.State)
	}
	if f.providerHits.Load() != 0 || f.gatewayHits.Load() != 0 {
		t.Fatalf("direct outbound attempt reached provider/gateway: %d/%d", f.providerHits.Load(), f.gatewayHits.Load())
	}

	// Stored rows stay non-executable even if the process is later switched
	// to auto-reply + live mode.
	enabled := newInboundOnlyFixture(t, true, true, true, "database")
	enabledConn := services.From(enabled.ctx).Gateways["gowa"]
	storedMsg := gateways.Message{
		Account: inboundOnlyDevice, Device: inboundOnlyDevice, Chat: inboundOnlyJID,
		Sender: inboundOnlyJID, Target: inboundOnlyJID, ID: "stored-old-1", Text: "old stored inbound",
	}
	duplicate, err := inbox.StoreInbound(enabled.ctx, "gowa", enabledConn, storedMsg)
	if err != nil || duplicate {
		t.Fatalf("store stored row: duplicate=%v err=%v", duplicate, err)
	}
	_, storedKey := storedMsg.Keys("gowa")
	if err := (inbox.Process{EventKey: storedKey}).Handle(enabled.ctx); err != nil {
		t.Fatalf("process stored row in enabled mode: %v", err)
	}
	if row, _ := inbox.Load(enabled.ctx, storedKey); row.Status != inbox.StatusStored {
		t.Fatalf("stored row changed status in enabled mode: %q", row.Status)
	}
	if enabled.providerHits.Load() != 0 || enabled.gatewayHits.Load() != 0 {
		t.Fatalf("stored row replayed in enabled mode: provider=%d gateway=%d", enabled.providerHits.Load(), enabled.gatewayHits.Load())
	}

	// With live sending allowed but auto-reply disabled, queued/retried
	// pending rows must still not invoke AI generation or outbound delivery.
	autoOff := newInboundOnlyFixture(t, true, false, true, "database")
	autoOffConn := services.From(autoOff.ctx).Gateways["gowa"]
	pendingMsg := gateways.Message{
		Account: inboundOnlyDevice, Device: inboundOnlyDevice, Chat: inboundOnlyJID,
		Sender: inboundOnlyJID, Target: inboundOnlyJID, ID: "pending-old-1", Text: "old pending inbound",
	}
	if _, err := inbox.StoreInbound(autoOff.ctx, "gowa", autoOffConn, pendingMsg); err != nil {
		t.Fatal(err)
	}
	_, pendingKey := pendingMsg.Keys("gowa")
	if _, err := db.Exec(autoOff.ctx, "update chichi_messages set status='pending', updated_at=? where event_key=?", time.Now().UTC().Add(-10*time.Minute), pendingKey); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := (inbox.Process{EventKey: pendingKey}).Handle(autoOff.ctx); err != nil {
			t.Fatalf("auto-reply-disabled worker attempt %d: %v", i, err)
		}
	}
	if err := inbox.Recover(autoOff.ctx); err != nil {
		t.Fatalf("auto-reply-disabled recover: %v", err)
	}
	if autoOff.providerHits.Load() != 0 || autoOff.gatewayHits.Load() != 0 || inboundOnlyCount(t, autoOff.ctx, "select count(*) from jobs") != 0 {
		t.Fatalf("auto-reply-disabled path executed: provider=%d gateway=%d jobs=%d",
			autoOff.providerHits.Load(), autoOff.gatewayHits.Load(), inboundOnlyCount(t, autoOff.ctx, "select count(*) from jobs"))
	}
	if row, _ := inbox.Load(autoOff.ctx, pendingKey); row.Status != "pending" {
		t.Fatalf("old pending row changed under auto-reply-disabled mode: %q", row.Status)
	}
}

func TestWorkflowOutboundApprovalCannotSendWhileLiveDisabled(t *testing.T) {
	f := newInboundOnlyFixture(t, true, false, false, "database")
	engine := newWorkflowTestEngine()
	def := workflow.Definition{
		SchemaVersion: workflow.SchemaVersion, ID: "wf-inbound-only-send", Workspace: "default", Name: "Blocked Send",
		Trigger: workflow.Trigger{Type: "incoming_message"},
		Nodes: []workflow.Node{
			{ID: "start", Type: "incoming_message"},
			{ID: "approve", Type: "human_approval", Config: map[string]any{"prompt": "Send?"}},
			{ID: "send", Type: "send_whatsapp", Config: map[string]any{
				"gateway_id": "gowa", "target": inboundOnlyJID, "message": "blocked workflow reply",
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
	engine.DefinitionResolver = func(context.Context, string, int) (workflow.Definition, error) {
		return def, nil
	}
	if err := workflow.ValidateDefinition(def, workflow.BuiltinRegistry()); err != nil {
		t.Fatal(err)
	}
	result, err := engine.Run(f.ctx, def, map[string]any{}, workflow.RunOptions{IdempotencyKey: "inbound-only-workflow-run"})
	if err != nil || result.Status != workflow.StatusWaitingApproval {
		t.Fatalf("workflow approval gate: err=%v result=%#v", err, result)
	}
	result, err = engine.Resume(f.ctx, result.RunID, "approved", "operator")
	if err != nil {
		t.Fatalf("workflow resume: %v", err)
	}
	if result.Status != workflow.StatusFailed || f.gatewayHits.Load() != 0 || f.providerHits.Load() != 0 {
		t.Fatalf("workflow outbound was not blocked: result=%#v gateway=%d provider=%d",
			result, f.gatewayHits.Load(), f.providerHits.Load())
	}
}

func TestInboundOnlyConfigDiagnostics(t *testing.T) {
	valid := testsNewInboundOnlyConfig(t, map[string]bool{
		"CHICHI_INBOUND_ENABLED": true, "CHICHI_AUTO_REPLY_ENABLED": false, "CHICHI_GO_LIVE": false,
	})
	valid.Command("chichi:config-check --skip-database").AssertSuccessful()

	contradictory := testsNewInboundOnlyConfig(t, map[string]bool{
		"CHICHI_INBOUND_ENABLED": true, "CHICHI_AUTO_REPLY_ENABLED": true, "CHICHI_GO_LIVE": false,
	})
	failed := contradictory.Command("chichi:config-check --skip-database")
	failed.AssertFailed()
	if !strings.Contains(failed.Stderr+failed.Stdout, "config.auto_reply.live_disabled") {
		t.Fatalf("missing contradiction diagnostic: stdout=%q stderr=%q", failed.Stdout, failed.Stderr)
	}
	noInbound := testsNewInboundOnlyConfig(t, map[string]bool{
		"CHICHI_INBOUND_ENABLED": false, "CHICHI_AUTO_REPLY_ENABLED": true, "CHICHI_GO_LIVE": true,
	})
	noInbound.Command("chichi:config-check --skip-database").AssertSuccessful()
}

func testsNewInboundOnlyConfig(t *testing.T, values map[string]bool) *laraveltest.Client {
	t.Helper()
	env := map[string]string{}
	for k, v := range values {
		env[k] = boolString(v)
	}
	return tests.New(t, laraveltest.Env(env))
}
