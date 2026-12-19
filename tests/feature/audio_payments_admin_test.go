package feature_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"app/services/observability"
	"app/services/payments"
	"app/tests"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

func adminEnv(extra map[string]string) laraveltest.Option {
	env := map[string]string{
		"CHICHI_ADMIN_USERNAME": "admin", "CHICHI_ADMIN_PASSWORD": "0123456789abcdef",
	}
	for k, v := range extra {
		env[k] = v
	}
	return laraveltest.Env(env)
}

func TestAudioAdminDisabledAndProviderRoundTrip(t *testing.T) {
	disabled := tests.New(t, adminEnv(nil))
	authDisabled := disabled.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	authDisabled.PostJSON("/admin/audio/tts", map[string]any{"text": "Hello"}).AssertStatus(404)
	authDisabled.Upload("/admin/audio/transcribe", nil, webtest.File{Field: "file", Name: "clip.wav", Content: []byte("RIFF....WAVE")}).AssertStatus(404)

	var speechCalls, transcriptCalls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/audio/speech":
			speechCalls.Add(1)
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["voice"] != "alloy" || body["input"] != "Hello customer" {
				t.Fatalf("unexpected TTS request: %v %#v", err, body)
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("fake-mp3-audio"))
		case "/audio/transcriptions":
			transcriptCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"text":"Hello voice message","language":"en","duration":1.5}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client := tests.New(t, adminEnv(map[string]string{
		"CHICHI_TTS_ENABLED": "true", "CHICHI_TTS_LOCAL": "true", "CHICHI_TTS_BASE_URL": server.URL,
		"CHICHI_TTS_MODEL": "gpt-4o-mini-tts", "CHICHI_STT_LOCAL": "true", "CHICHI_STT_BASE_URL": server.URL,
		"CHICHI_STT_MODEL": "gpt-4o-mini-transcribe",
	}))
	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	res := auth.PostJSON("/admin/audio/tts", map[string]any{"text": "Hello customer", "voice": "alloy", "format": "mp3", "speed": 1})
	res.AssertStatus(200)
	var tts map[string]any
	if err := json.Unmarshal([]byte(res.Body), &tts); err != nil || tts["mime"] != "audio/mpeg" || tts["audio_base64"] == "" || speechCalls.Load() != 1 {
		t.Fatalf("tts response: %v %s calls=%d", err, res.Body, speechCalls.Load())
	}
	// Oversized or empty synthesis inputs are rejected before calling the provider.
	auth.PostJSON("/admin/audio/tts", map[string]any{"text": "", "voice": "alloy"}).AssertStatus(422)
	auth.PostJSON("/admin/audio/tts", map[string]any{"text": "hi", "voice": "bad voice!"}).AssertStatus(422)
	if speechCalls.Load() != 1 {
		t.Fatalf("invalid TTS request reached provider: %d", speechCalls.Load())
	}
	wav := append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), make([]byte, 32)...)
	up := auth.Upload("/admin/audio/transcribe", nil, webtest.File{Field: "file", Name: "clip.wav", Content: wav})
	up.AssertStatus(200)
	if !strings.Contains(up.Body, "Hello voice message") || transcriptCalls.Load() != 1 {
		t.Fatalf("transcription response: %s calls=%d", up.Body, transcriptCalls.Load())
	}
	audit, err := observability.ListAudit(client.Context(), observability.AuditFilter{Workspace: "default", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, event := range audit {
		found[event.Action] = true
	}
	if !found["audio.tts"] || !found["audio.stt"] {
		t.Fatalf("audio audits missing: %#v", found)
	}
}

func TestPaymentsAdminActionsAndWorkspaceIsolation(t *testing.T) {
	disabled := tests.New(t, adminEnv(nil))
	disabled.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef")).PostJSON("/admin/payments/action", map[string]any{"action": "create"}).AssertStatus(404)

	var createCalls, syncCalls, refundCalls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/checkout/sessions") && r.Method == http.MethodPost:
			createCalls.Add(1)
			if r.Header.Get("Authorization") != "Bearer sk_test_admin" {
				t.Fatalf("missing Stripe auth: %q", r.Header.Get("Authorization"))
			}
			_, _ = io.WriteString(w, `{"id":"cs_admin_1","url":"https://checkout.stripe.com/c/pay/cs_admin_1","amount_total":5000,"currency":"idr","status":"open","payment_status":"unpaid","client_reference_id":"order-admin-1"}`)
		case strings.HasSuffix(r.URL.Path, "/checkout/sessions/cs_admin_1") && r.Method == http.MethodGet:
			syncCalls.Add(1)
			_, _ = io.WriteString(w, `{"id":"cs_admin_1","amount_total":5000,"currency":"idr","status":"complete","payment_status":"paid","payment_intent":"pi_admin_1"}`)
		case strings.HasSuffix(r.URL.Path, "/refunds") && r.Method == http.MethodPost:
			refundCalls.Add(1)
			_, _ = io.WriteString(w, `{"id":"re_admin_1","status":"succeeded","amount":2000,"currency":"idr"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"not found"}`)
		}
	}))
	defer server.Close()

	client := tests.New(t, adminEnv(map[string]string{
		"CHICHI_PAYMENT_ENABLED": "true", "CHICHI_STRIPE_API_KEY": "sk_test_admin",
		"CHICHI_STRIPE_BASE_URL": server.URL, "CHICHI_STRIPE_WEBHOOK_SECRET": "whsec_test_0123456789abcdef",
	}))
	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	res := auth.PostJSON("/admin/payments/action", map[string]any{
		"action": "create", "reference": "order-admin-1", "amount_minor": 5000, "currency": "IDR",
		"description": "Admin order", "success_url": "https://shop.example/ok", "cancel_url": "https://shop.example/cancel",
		"idempotency_key": "admin-idem-1",
	})
	res.AssertStatus(200)
	if !strings.Contains(res.Body, "cs_admin_1") || createCalls.Load() != 1 {
		t.Fatalf("create link response: %s calls=%d", res.Body, createCalls.Load())
	}
	// Replay is idempotent and makes no additional provider call.
	auth.PostJSON("/admin/payments/action", map[string]any{
		"action": "create", "reference": "order-admin-1", "amount_minor": 5000, "currency": "IDR",
		"description": "Admin order", "success_url": "https://shop.example/ok", "cancel_url": "https://shop.example/cancel",
		"idempotency_key": "admin-idem-1",
	}).AssertStatus(200)
	if createCalls.Load() != 1 {
		t.Fatalf("idempotent admin link create called provider %d times", createCalls.Load())
	}
	res = auth.PostJSON("/admin/payments/action", map[string]any{"action": "sync", "provider_ref": "cs_admin_1"})
	res.AssertStatus(200)
	if !strings.Contains(res.Body, `"status":"paid"`) || syncCalls.Load() != 1 {
		t.Fatalf("sync response: %s calls=%d", res.Body, syncCalls.Load())
	}
	// Refund requires explicit confirmation and a provider-verified paid payment.
	auth.PostJSON("/admin/payments/action", map[string]any{"action": "refund", "provider_ref": "cs_admin_1", "refund_amount_minor": 2000, "idempotency_key": "refund-admin-1", "confirmation": "yes"}).AssertStatus(422)
	res = auth.PostJSON("/admin/payments/action", map[string]any{
		"action": "refund", "provider_ref": "cs_admin_1", "refund_amount_minor": 2000,
		"reason": "Customer request", "idempotency_key": "refund-admin-1", "confirmation": "REFUND",
	})
	res.AssertStatus(200)
	if !strings.Contains(res.Body, "re_admin_1") || refundCalls.Load() != 1 {
		t.Fatalf("refund response: %s calls=%d", res.Body, refundCalls.Load())
	}
	ctx := client.Context()
	links, err := payments.ListPayments(ctx, "default", 10)
	if err != nil || len(links) != 1 || links[0].Status != "paid" {
		t.Fatalf("listed payments: %v %#v", err, links)
	}
	refunds, err := payments.ListRefunds(ctx, "default", 10)
	if err != nil || len(refunds) != 1 || refunds[0].ProviderRef != "re_admin_1" {
		t.Fatalf("listed refunds: %v %#v", err, refunds)
	}
	if other, err := payments.ListPayments(ctx, "other", 10); err != nil || len(other) != 0 {
		t.Fatalf("cross-workspace payment listing: %v %#v", err, other)
	}
	if other, err := payments.ListRefunds(ctx, "other", 10); err != nil || len(other) != 0 {
		t.Fatalf("cross-workspace refund listing: %v %#v", err, other)
	}
	audit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, event := range audit {
		found[event.Action] = true
	}
	for _, want := range []string{"payment.link.create", "payment.state.sync", "payment.refund"} {
		if !found[want] {
			t.Fatalf("payment audit missing %s: %#v", want, found)
		}
	}
}
