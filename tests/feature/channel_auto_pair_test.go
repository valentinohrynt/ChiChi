package feature_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/services"
	"app/tests"
)

func TestChannelAutoPairGowaSavesEncryptedConnection(t *testing.T) {
	patched := false
	patchedSecret := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "admin" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/devices":
			_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"data":[{"id":"001","phone_number":"6285183103920","state":"logged_in","jid":"6285183103920@s.whatsapp.net"}]}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/devices/001/status":
			_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"device_id":"001","is_connected":true,"is_logged_in":true,"jid":"6285183103920@s.whatsapp.net"}}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/devices/001/webhook":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["webhook_url"] != "http://host.docker.internal:8082/api/webhooks/gowa" || body["webhook_events"] != "message,message.ack" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			value, _ := body["webhook_secret"].(string)
			if len(value) != 64 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			patchedSecret = value
			patched = true
			_, _ = io.WriteString(w, `{"code":"SUCCESS","message":"Device webhook updated"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/devices/001/webhook":
			_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"device_id":"001","webhook_url":"http://host.docker.internal:8082/api/webhooks/gowa","webhook_events":"message,message.ack","webhook_secret_set":true}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := tests.New(t, adminEnv(map[string]string{"CHICHI_GO_LIVE": "false"}))
	_, revision, err := services.GatewaySnapshot(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	res := auth.PostJSON("/admin/channels/auto-pair", map[string]any{
		"type": "gowa", "gateway_id": "gowa", "revision": revision, "url": server.URL,
		"username": "admin", "password": "secret", "phone": "085183103920",
		"webhook_url": "http://host.docker.internal:8082/api/webhooks/gowa", "allowed": []string{}, "allow_all": true,
	})
	res.AssertStatus(200)
	var out services.AutoPairResult
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil || !out.OK || out.Account != "001" || out.Device != "001" {
		t.Fatalf("auto-pair response: %v %s", err, res.Body)
	}
	if !patched {
		t.Fatal("GOWA device webhook was not patched")
	}
	saved, _, err := services.GatewaySnapshot(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	connection := saved["gowa"]
	if connection.Type != "gowa" || !connection.Enabled || connection.Account != "001" || connection.Device != "001" || connection.Auth != "basic" || connection.Password != "secret" || len(connection.Secret) != 64 || connection.Secret != patchedSecret || len(connection.Allowed) != 0 || !connection.AllowAll || !connection.InboundSenderPolicyConfigured() {
		t.Fatalf("saved GOWA connection mismatch: %#v", connection)
	}
	if strings.Contains(res.Body, patchedSecret) || strings.Contains(res.Body, "secret") {
		t.Fatalf("auto-pair response leaked credentials: %s", res.Body)
	}
}

func TestChannelAutoPairGramRiftSavesEncryptedConnection(t *testing.T) {
	secret := strings.Repeat("b", 64)
	token := "gr_" + strings.Repeat("c", 64)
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
			_, _ = io.WriteString(w, `{"id":"13034746414","username":"manusiain"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/app/keys":
			_, _ = io.WriteString(w, `[]`)
		case r.Method == http.MethodPost && r.URL.Path == "/app/keys":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["profile"] != "default" || body["scope"] != "chatbot" || body["label"] != "ChiChi auto-pair ig-shop" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = io.WriteString(w, `{"key":{"id":"new-key"},"token":"`+token+`"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/app/chatbot/webhook":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["url"] != "http://127.0.0.1:8082/api/webhooks/ig-shop" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			body2, _ := json.Marshal(map[string]string{"secret": secret})
			_, _ = w.Write(body2)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := tests.New(t, adminEnv(map[string]string{"CHICHI_GO_LIVE": "false"}))
	_, revision, err := services.GatewaySnapshot(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	res := auth.PostJSON("/admin/channels/auto-pair", map[string]any{
		"type": "gramrift", "gateway_id": "ig-shop", "revision": revision, "url": server.URL,
		"username": "admin", "password": "secret", "instagram_username": "@manusiain", "profile": "default",
		"webhook_url": "http://127.0.0.1:8082/api/webhooks/ig-shop", "allowed": []string{}, "allow_all": true,
	})
	res.AssertStatus(200)
	var out services.AutoPairResult
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil || !out.OK || out.Account != "13034746414" || out.Profile != "default" {
		t.Fatalf("auto-pair response: %v %s", err, res.Body)
	}
	saved, _, err := services.GatewaySnapshot(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	connection := saved["ig-shop"]
	if connection.Type != "gramrift" || !connection.Enabled || connection.Account != "13034746414" || connection.Profile != "default" || connection.Auth != "bearer" || connection.Token != token || connection.Secret != secret || len(connection.Allowed) != 0 || !connection.AllowAll || !connection.InboundSenderPolicyConfigured() {
		t.Fatalf("saved GramRift connection mismatch: %#v", connection)
	}
	if strings.Contains(res.Body, token) || strings.Contains(res.Body, secret) || strings.Contains(res.Body, "password") {
		t.Fatalf("auto-pair response leaked credentials: %s", res.Body)
	}
}

func TestChannelAutoPairRejectsChangesWhileLive(t *testing.T) {
	client := tests.New(t, adminEnv(map[string]string{"CHICHI_GO_LIVE": "true"}))
	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	res := auth.PostJSON("/admin/channels/auto-pair", map[string]any{
		"type": "gowa", "gateway_id": "gowa", "revision": "env", "url": "http://127.0.0.1:1",
		"username": "admin", "password": "secret", "phone": "628123",
		"webhook_url": "http://host.docker.internal:8082/api/webhooks/gowa", "allowed": []string{}, "allow_all": true,
	})
	res.AssertStatus(200)
	var out services.AutoPairResult
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil || out.OK || !strings.Contains(out.Message, "live customer messaging") {
		t.Fatalf("live auto-pair response: %v %s", err, res.Body)
	}
}
