package feature_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"app/services/agent/providers"
	"app/services/inbox"
	"app/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

const (
	retryJID    = "6281111111111@s.whatsapp.net"
	retryDevice = "retry-device"
	retrySecret = "retry-webhook-secret-0123456789abcdef"
)

type retryFixture struct {
	client  *laraveltest.Client
	ctx     context.Context
	fail    *atomic.Int64 // 0 = success, otherwise HTTP status returned by the gateway
	gateway *atomic.Int64
	replies *atomic.Int64
}

func newRetryFixture(t *testing.T) retryFixture {
	t.Helper()
	fail := &atomic.Int64{}
	fail.Store(403)
	gatewayHits := &atomic.Int64{}
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/send/message" {
			http.NotFound(w, r)
			return
		}
		gatewayHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if status := fail.Load(); status != 0 {
			w.WriteHeader(int(status))
			_, _ = io.WriteString(w, `{"error":"synthetic gateway failure"}`)
			return
		}
		_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"message_id":"remote-retry-1"}}`)
	}))
	t.Cleanup(gateway.Close)
	gatewayFile := p4WriteGatewayConfig(t, map[string]any{
		"gowa": map[string]any{
			"type": "gowa", "enabled": true, "url": gateway.URL,
			"account": retryDevice, "device": retryDevice, "auth": "none",
			"secret": retrySecret, "allowed": []string{retryJID}, "blocked": []string{}, "observe_receipts": true,
		},
	})
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE":                  "true",
		"CHICHI_INBOUND_ENABLED":          "true",
		"CHICHI_AUTO_REPLY_ENABLED":       "true",
		"CHICHI_GATEWAYS_FILE":            gatewayFile,
		"QUEUE_CONNECTION":                "sync",
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		"CHICHI_MODEL_FALLBACK_ENABLED":   "false",
		"CHICHI_ADMIN_USERNAME":           "admin",
		"CHICHI_ADMIN_PASSWORD":           "0123456789abcdef",
	}))
	ctx := client.Context()
	replies := &atomic.Int64{}
	provider := newScriptedProviderServer(t, func(_ int, _ providerRequestSnapshot, w http.ResponseWriter) {
		replies.Add(1)
		adkToolCallReply(w, "retry-synthetic", "respond", map[string]any{"reply": "synthetic retry reply"}, 3, 1)
	})
	saveProviderFixture(t, ctx, "retry-provider", provider.server.URL, "retry-provider-secret", "test-model")
	p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "retry-provider", MaxAttempts: 1})
	return retryFixture{client: client, ctx: ctx, fail: fail, gateway: gatewayHits, replies: replies}
}

func retryEnvelope(id string) []byte {
	return []byte(`{"event":"message","device_id":"` + retryDevice + `","payload":{"id":"` + id + `","chat_id":"` + retryJID + `","from":"` + retryJID + `","body":"synthetic retry request","is_from_me":false}}`)
}

func postRetryEnvelope(f retryFixture, id string) {
	body := retryEnvelope(id)
	f.client.WithHeader("X-Hub-Signature-256", p4Sign(retrySecret, body)).
		PostBody("/api/webhooks/gowa", "application/json", body).AssertStatus(202)
}

func retryRow(t *testing.T, ctx context.Context) inbox.Row {
	t.Helper()
	rows, err := db.Select[inbox.Row](ctx, "select * from chichi_messages order by id desc limit 1")
	if err != nil || len(rows) != 1 {
		t.Fatalf("load retry row: %v %#v", err, rows)
	}
	return rows[0]
}

func TestAutomaticRetrySendsRejectedReplyAfterChannelRecovers(t *testing.T) {
	f := newRetryFixture(t)
	postRetryEnvelope(f, "auto-1")
	row := retryRow(t, f.ctx)
	if row.Status != "delivery_rejected" || row.DeliveryRetryCount != 1 || row.NextRetryAt == nil || f.gateway.Load() != 1 {
		t.Fatalf("initial rejected row: %#v gateway=%d", row, f.gateway.Load())
	}
	f.fail.Store(0)
	if _, err := db.Exec(f.ctx, "update chichi_messages set next_retry_at=? where id=?", time.Now().UTC().Add(-time.Second), row.ID); err != nil {
		t.Fatal(err)
	}
	if err := inbox.Recover(f.ctx); err != nil {
		t.Fatal(err)
	}
	after := retryRow(t, f.ctx)
	if after.Status != "sent" || after.OutgoingID == nil || *after.OutgoingID != "remote-retry-1" || after.NextRetryAt != nil {
		t.Fatalf("automatic retry result: %#v gateway=%d", after, f.gateway.Load())
	}
	if f.gateway.Load() != 2 || f.replies.Load() != 1 {
		t.Fatalf("automatic retry calls gateway=%d provider=%d", f.gateway.Load(), f.replies.Load())
	}
}

func TestAutomaticRetryStopsAfterThreeAttempts(t *testing.T) {
	f := newRetryFixture(t)
	postRetryEnvelope(f, "auto-stop-1")
	for i := 0; i < 5; i++ {
		row := retryRow(t, f.ctx)
		if row.NextRetryAt == nil {
			break
		}
		if _, err := db.Exec(f.ctx, "update chichi_messages set next_retry_at=? where id=?", time.Now().UTC().Add(-time.Second), row.ID); err != nil {
			t.Fatal(err)
		}
		if err := inbox.Recover(f.ctx); err != nil {
			t.Fatal(err)
		}
	}
	row := retryRow(t, f.ctx)
	if row.Status != "delivery_rejected" || row.DeliveryRetryCount != 3 || row.NextRetryAt != nil || f.gateway.Load() != 4 {
		t.Fatalf("bounded automatic retry: %#v gateway=%d", row, f.gateway.Load())
	}
}

func TestManualRetryByClickReusesPreparedReply(t *testing.T) {
	f := newRetryFixture(t)
	postRetryEnvelope(f, "manual-1")
	row := retryRow(t, f.ctx)
	if row.Status != "delivery_rejected" {
		t.Fatalf("initial rejected row: %#v", row)
	}
	f.fail.Store(0)
	auth := f.client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	res := auth.PostJSON("/admin/messages/"+strconv.FormatInt(row.ID, 10)+"/retry", map[string]any{})
	res.AssertStatus(200)
	if !strings.Contains(res.Body, `"ok":true`) {
		t.Fatalf("retry response: %s", res.Body)
	}
	after := retryRow(t, f.ctx)
	if after.Status != "sent" || after.OutgoingID == nil || *after.OutgoingID != "remote-retry-1" || after.DeliveryRetryCount != 0 {
		t.Fatalf("manual retry result: %#v gateway=%d", after, f.gateway.Load())
	}
	if f.gateway.Load() != 2 || f.replies.Load() != 1 {
		t.Fatalf("manual retry calls gateway=%d provider=%d", f.gateway.Load(), f.replies.Load())
	}
}

func TestUnknownDeliveryRetryRequiresConfirmation(t *testing.T) {
	f := newRetryFixture(t)
	f.fail.Store(500)
	postRetryEnvelope(f, "manual-unknown-1")
	row := retryRow(t, f.ctx)
	if row.Status != "delivery_unknown" || row.NextRetryAt != nil {
		t.Fatalf("unexpected unknown row: %#v", row)
	}
	f.fail.Store(0)
	auth := f.client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	path := "/admin/messages/" + strconv.FormatInt(row.ID, 10) + "/retry"
	auth.PostJSON(path, map[string]any{}).AssertStatus(409)
	if after := retryRow(t, f.ctx); after.Status != "delivery_unknown" || f.gateway.Load() != 1 {
		t.Fatalf("unconfirmed retry changed state: %#v gateway=%d", after, f.gateway.Load())
	}
	auth.PostJSON(path, map[string]any{"confirm": true}).AssertStatus(200)
	after := retryRow(t, f.ctx)
	if after.Status != "sent" || after.OutgoingID == nil || *after.OutgoingID != "remote-retry-1" || f.gateway.Load() != 2 {
		t.Fatalf("confirmed retry result: %#v gateway=%d", after, f.gateway.Load())
	}
}
