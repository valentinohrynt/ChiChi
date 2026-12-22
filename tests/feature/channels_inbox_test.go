package feature_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"app/services"
	"app/services/gateways"
	"app/services/observability"
	"app/tests"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

func TestChannelConnectionVerificationFlow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/devices" {
			http.NotFound(w, r)
			return
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "admin" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"results":[]}`)
	}))
	defer server.Close()
	client := tests.New(t, adminEnv(nil))
	ctx := client.Context()
	auth := client.WithoutRedirects().WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	connection := map[string]any{
		"type": "gowa", "enabled": true, "url": server.URL, "account": "device-1",
		"auth": "basic", "username": "admin", "password": "secret",
		"secret": strings.Repeat("a", 64), "allowed": []string{"628123"}, "blocked": []string{},
	}
	auth.PostJSON("/admin/gateways", map[string]any{"id": "whatsapp", "revision": "env", "connection": connection}).AssertStatus(302)
	res := auth.PostJSON("/admin/channels/test", map[string]any{"id": "whatsapp"})
	res.AssertStatus(200)
	var result services.ChannelTestResult
	if err := json.Unmarshal([]byte(res.Body), &result); err != nil || !result.OK || result.Status != "connected" || !result.Supported {
		t.Fatalf("channel test result: %v %s", err, res.Body)
	}
	_, revision, err := services.GatewaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	verifications, err := services.LoadChannelVerifications(ctx)
	if err != nil || !verifications["whatsapp"].OK || verifications["whatsapp"].Revision != revision {
		t.Fatalf("stored verification: %v %#v", err, verifications)
	}
	audit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Action: "channel.test", Limit: 5})
	if err != nil || len(audit) != 1 || audit[0].Outcome != "success" {
		t.Fatalf("channel test audit: %v %#v", err, audit)
	}

	// Wrong credentials fail honestly and update verification metadata.
	connection["password"] = "wrong"
	auth.PostJSON("/admin/gateways", map[string]any{"id": "whatsapp", "revision": revision, "connection": connection}).AssertStatus(302)
	res = auth.PostJSON("/admin/channels/test", map[string]any{"id": "whatsapp"})
	res.AssertStatus(200)
	if err := json.Unmarshal([]byte(res.Body), &result); err != nil || result.OK || result.Status != "connection_failed" {
		t.Fatalf("failed channel test result: %v %s", err, res.Body)
	}
	verifications, err = services.LoadChannelVerifications(ctx)
	if err != nil || verifications["whatsapp"].OK {
		t.Fatalf("failed verification not stored: %v %#v", err, verifications)
	}

	// Unsupported automatic verification is reported as verification required.
	gramrift := map[string]any{
		"type": "gramrift", "enabled": true, "url": "http://127.0.0.1:18743", "account": "123", "profile": "default",
		"auth": "bearer", "token": "token", "secret": strings.Repeat("b", 64), "allowed": []string{"456"},
	}
	auth.PostJSON("/admin/gateways", map[string]any{"id": "instagram", "revision": verifications["whatsapp"].Revision, "connection": gramrift}).AssertStatus(302)
	res = auth.PostJSON("/admin/channels/test", map[string]any{"id": "instagram"})
	res.AssertStatus(200)
	if err := json.Unmarshal([]byte(res.Body), &result); err != nil || result.Supported || result.Status != "verification_required" {
		t.Fatalf("gramrift verification result: %v %s", err, res.Body)
	}
	verifications, _ = services.LoadChannelVerifications(ctx)
	if _, stored := verifications["instagram"]; stored {
		t.Fatal("unsupported probe must not be stored as verified")
	}
}

func TestInboxCustomerEnrichmentAndFallbacks(t *testing.T) {
	client := tests.New(t, adminEnv(nil))
	ctx := client.Context()
	now := time.Now().UTC()
	scope := strings.Repeat("a", 64)
	fallbackScope := strings.Repeat("b", 64)
	profileRaw, _ := json.Marshal(map[string]any{"name": "Budi Santoso", "notes": "VIP customer", "labels": []string{"vip"}, "agent": ""})
	cipher, err := crypt.EncryptString(ctx, string(profileRaw))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "insert into chichi_contacts (scope,gateway_id,ciphertext,revision,stage,assignee,created_at,updated_at) values (?,?,?,?,?,?,?,?)", scope, "whatsapp", cipher, "rev-1", "lead", "support1", now, now); err != nil {
		t.Fatal(err)
	}
	insertMessage := func(scope, gateway, text string) int64 {
		payload, _ := json.Marshal(gateways.Message{Account: "device", Chat: "6281234567890@s.whatsapp.net", Sender: "6281234567890@s.whatsapp.net", Target: "6281234567890@s.whatsapp.net", Text: text})
		sealed, err := crypt.EncryptString(ctx, string(payload))
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.Exec(ctx, "insert into chichi_messages (event_key,scope,gateway_id,route_hash,payload,status,created_at,updated_at) values (?,?,?,?,?,?,?,?)", "event-"+scope[:8], scope, gateway, "route", sealed, "sent", now, now)
		if err != nil {
			t.Fatal(err)
		}
		id, err := db.SelectOne[int64](ctx, "select id from chichi_messages where event_key=?", "event-"+scope[:8])
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	namedID := insertMessage(scope, "whatsapp", "Do you have coffee beans?")
	fallbackID := insertMessage(fallbackScope, "whatsapp", "Hello, is anyone there?")
	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	res := auth.Get("/admin")
	res.AssertStatus(200)
	if !strings.Contains(res.Body, "Budi Santoso") || !strings.Contains(res.Body, "Do you have coffee beans?") || !strings.Contains(res.Body, `"vip"`) {
		t.Fatalf("inbox customer enrichment missing: %s", res.Body[:min(len(res.Body), 400)])
	}
	if !strings.Contains(res.Body, `"customer_ref":"6281234567890"`) || !strings.Contains(res.Body, "WhatsApp") {
		t.Fatal("customer reference or channel fallback missing")
	}
	detail := auth.Get("/admin/messages/" + strconv.FormatInt(namedID, 10))
	detail.AssertStatus(200)
	if !strings.Contains(detail.Body, "Budi Santoso") || !strings.Contains(detail.Body, "VIP customer") || !strings.Contains(detail.Body, "support1") {
		t.Fatal("conversation customer details missing")
	}
	fallback := auth.Get("/admin/messages/" + strconv.FormatInt(fallbackID, 10))
	fallback.AssertStatus(200)
	if !strings.Contains(fallback.Body, `"channel_name":"WhatsApp"`) || !strings.Contains(fallback.Body, `"customer_ref":"6281234567890"`) {
		t.Fatal("conversation fallback identity props missing")
	}
	if strings.Contains(fallback.Body, "Budi Santoso") || strings.Contains(fallback.Body, "VIP customer") {
		t.Fatal("conversation leaked another customer record")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
