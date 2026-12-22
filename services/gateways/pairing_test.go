package gateways

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPairGOWAConfiguresSignedDeviceWebhook(t *testing.T) {
	var patched map[string]any
	secret := strings.Repeat("a", 64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "admin" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/devices":
			_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"data":[{"id":"001","phone_number":"6285183103920","display_name":"Shop","state":"logged_in","jid":"6285183103920@s.whatsapp.net"}]}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/devices/001/status":
			_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"device_id":"001","is_connected":true,"is_logged_in":true,"jid":"6285183103920@s.whatsapp.net"}}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/devices/001/webhook":
			if err := json.NewDecoder(r.Body).Decode(&patched); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = io.WriteString(w, `{"code":"SUCCESS","message":"Device webhook updated"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/devices/001/webhook":
			_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"device_id":"001","webhook_url":"http://host.docker.internal:8082/api/webhooks/gowa","webhook_events":"message,message.ack","webhook_secret_set":true}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	result, err := PairGOWA(context.Background(), GOWAPairingRequest{
		URL: server.URL, Username: "admin", Password: "secret",
		Phone: "085183103920", WebhookURL: "http://host.docker.internal:8082/api/webhooks/gowa", Secret: secret,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.DeviceID != "001" || result.PhoneNumber != "6285183103920" {
		t.Fatalf("unexpected pairing result: %#v", result)
	}
	if patched["webhook_url"] != "http://host.docker.internal:8082/api/webhooks/gowa" || patched["webhook_secret"] != secret || patched["webhook_events"] != "message,message.ack" {
		t.Fatalf("unexpected webhook patch: %#v", patched)
	}
}

func TestPairGOWARequiresAuthenticatedMatchingDevice(t *testing.T) {
	secret := strings.Repeat("b", 64)
	devices := `{"code":"SUCCESS","results":{"data":[{"id":"001","phone_number":"6285183103920","state":"logged_out","jid":"6285183103920@s.whatsapp.net"}]}}`
	statusLoggedIn := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/devices":
			_, _ = io.WriteString(w, devices)
		case "/devices/001/status":
			body, _ := json.Marshal(map[string]any{"code": "SUCCESS", "results": map[string]any{"is_logged_in": statusLoggedIn, "is_connected": true}})
			_, _ = w.Write(body)
		case "/devices/001/webhook":
			_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"webhook_url":"http://127.0.0.1:8082/api/webhooks/gowa","webhook_events":"message","webhook_secret_set":true}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	request := GOWAPairingRequest{
		URL: server.URL, Username: "admin", Password: "secret",
		Phone: "6285183103920", WebhookURL: "http://127.0.0.1:8082/api/webhooks/gowa", Secret: secret,
	}
	if _, err := PairGOWA(context.Background(), request); err == nil || !strings.Contains(err.Error(), "not signed in") {
		t.Fatalf("logged-out device accepted: %v", err)
	}
	devices = `{"code":"SUCCESS","results":{"data":[{"id":"001","phone_number":"6281111111111","state":"logged_in","jid":"6281111111111@s.whatsapp.net"}]}}`
	if _, err := PairGOWA(context.Background(), request); err == nil || !strings.Contains(err.Error(), "No GOWA device matches") {
		t.Fatalf("missing phone accepted: %v", err)
	}
	devices = `{"code":"SUCCESS","results":{"data":[{"id":"001","phone_number":"6285183103920","state":"logged_in","jid":"6285183103920@s.whatsapp.net"}]}}`
	statusLoggedIn = false
	if _, err := PairGOWA(context.Background(), request); err == nil || !strings.Contains(err.Error(), "not signed in") {
		t.Fatalf("status endpoint signed-out device accepted: %v", err)
	}
}

func TestPairGramRiftResolvesUsernameCreatesKeyAndWebhook(t *testing.T) {
	secret := strings.Repeat("c", 64)
	deleted := []string{}
	var keyRequest map[string]any
	var webhookRequest map[string]any
	headerSeen := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "admin" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/app/profiles":
			_, _ = io.WriteString(w, `[{"id":"default","account_id":"13034746414","active":true,"saved":true,"state":"CONNECTED"}]`)
		case r.Method == http.MethodGet && r.URL.Path == "/user/manusiain":
			headerSeen = r.Header.Get("X-GramRift-Profile")
			_, _ = io.WriteString(w, `{"id":"13034746414","username":"manusiain"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/app/keys":
			_, _ = io.WriteString(w, `[{"id":"old-key","label":"ChiChi auto-pair ig-shop","profile":"default","scope":"chatbot"},{"id":"manual-key","label":"Other","profile":"default","scope":"send"}]`)
		case r.Method == http.MethodPost && r.URL.Path == "/app/keys":
			_ = json.NewDecoder(r.Body).Decode(&keyRequest)
			_, _ = io.WriteString(w, `{"key":{"id":"new-key"},"token":"gr_`+strings.Repeat("d", 64)+`"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/app/chatbot/webhook":
			_ = json.NewDecoder(r.Body).Decode(&webhookRequest)
			body, _ := json.Marshal(map[string]string{"secret": secret})
			_, _ = w.Write(body)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/app/keys/"):
			deleted = append(deleted, strings.TrimPrefix(r.URL.Path, "/app/keys/"))
			_, _ = io.WriteString(w, `{"status":"revoked"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	result, err := PairGramRift(context.Background(), GramRiftPairingRequest{
		URL: server.URL, AdminUsername: "admin", AdminPassword: "secret",
		Username: "@manusiain", Profile: "default",
		WebhookURL: "http://127.0.0.1:8082/api/webhooks/ig-shop", KeyLabel: "ChiChi auto-pair ig-shop",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.AccountID != "13034746414" || result.Profile != "default" || result.KeyID != "new-key" || result.Token != "gr_"+strings.Repeat("d", 64) || result.Secret != secret {
		t.Fatalf("unexpected pairing result: %#v", result)
	}
	if len(result.OldKeyIDs) != 1 || result.OldKeyIDs[0] != "old-key" {
		t.Fatalf("old keys = %#v", result.OldKeyIDs)
	}
	if headerSeen != "" {
		t.Fatalf("default profile should not send profile header: %q", headerSeen)
	}
	if keyRequest["scope"] != "chatbot" || keyRequest["profile"] != "default" || keyRequest["label"] != "ChiChi auto-pair ig-shop" {
		t.Fatalf("unexpected key request: %#v", keyRequest)
	}
	if webhookRequest["url"] != "http://127.0.0.1:8082/api/webhooks/ig-shop" {
		t.Fatalf("unexpected webhook request: %#v", webhookRequest)
	}
	if len(deleted) != 0 {
		t.Fatalf("unexpected delete before caller cleanup: %v", deleted)
	}
}

func TestPairGramRiftCleansUpKeyAndRejectsMismatch(t *testing.T) {
	secret := strings.Repeat("e", 64)
	deleted := []string{}
	lookupID := "999"
	webhookStatus := http.StatusBadRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/app/profiles":
			_, _ = io.WriteString(w, `[{"id":"default","account_id":"13034746414","active":true,"saved":true,"state":"CONNECTED"}]`)
		case r.Method == http.MethodGet && r.URL.Path == "/user/manusiain":
			_, _ = io.WriteString(w, `{"id":"`+lookupID+`","username":"manusiain"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/app/keys":
			_, _ = io.WriteString(w, `[]`)
		case r.Method == http.MethodPost && r.URL.Path == "/app/keys":
			_, _ = io.WriteString(w, `{"key":{"id":"new-key"},"token":"gr_`+strings.Repeat("f", 64)+`"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/app/chatbot/webhook":
			if webhookStatus != http.StatusOK {
				w.WriteHeader(webhookStatus)
				_, _ = io.WriteString(w, `{"error":"webhook rejected"}`)
				return
			}
			_, _ = io.WriteString(w, `{"secret":"`+secret+`"}`)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/app/keys/"):
			deleted = append(deleted, strings.TrimPrefix(r.URL.Path, "/app/keys/"))
			_, _ = io.WriteString(w, `{"status":"revoked"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	request := GramRiftPairingRequest{
		URL: server.URL, AdminUsername: "admin", AdminPassword: "secret",
		Username: "manusiain", Profile: "default",
		WebhookURL: "http://127.0.0.1:8082/api/webhooks/ig-shop", KeyLabel: "ChiChi auto-pair ig-shop",
	}
	if _, err := PairGramRift(context.Background(), request); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("username mismatch accepted: %v", err)
	}
	lookupID = "13034746414"
	if _, err := PairGramRift(context.Background(), request); err == nil || !strings.Contains(err.Error(), "webhook") {
		t.Fatalf("webhook failure not reported: %v", err)
	}
	if len(deleted) != 1 || deleted[0] != "new-key" {
		t.Fatalf("failed pairing did not clean up key: %v", deleted)
	}
}
