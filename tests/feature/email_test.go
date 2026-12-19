package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/tests"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func emailSignature(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestEmailWebhookSignatureAllowlistNormalizationDedupe(t *testing.T) {
	dir := t.TempDir()
	gatewayFile := filepath.Join(dir, "gateways.json")
	const secret = "email-webhook-secret-0123456789abcdef"
	config := map[string]any{
		"email-main": map[string]any{
			"type": "email", "enabled": true, "url": "https://mail.example.com",
			"account": "support@example.com", "auth": "bearer", "token": "provider-api-token",
			"secret": secret, "allowed": []string{"customer@example.com"}, "send_path": "/send",
		},
	}
	rawConfig, _ := json.Marshal(config)
	if err := os.WriteFile(gatewayFile, rawConfig, 0600); err != nil {
		t.Fatal(err)
	}
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE": "true", "CHICHI_GATEWAYS_FILE": gatewayFile, "QUEUE_CONNECTION": "database",
		"CHICHI_EMAIL_ENABLED": "true",
	}))
	body := []byte(`{"event":"email","id":"msg-1","from":"Customer <CUSTOMER@example.com>","to":"support@example.com","subject":"Order status","text":"Where is my order?","thread_id":"thread-1"}`)
	// Invalid signature is rejected before normalization.
	client.WithHeader("X-Hub-Signature-256", emailSignature("wrong-secret", body)).PostBody("/api/webhooks/email-main", "application/json", body).AssertStatus(401)
	res := client.WithHeader("X-Hub-Signature-256", emailSignature(secret, body)).PostBody("/api/webhooks/email-main", "application/json", body)
	res.AssertStatus(202)
	// Duplicate signed delivery is acknowledged without enqueuing twice.
	client.WithHeader("X-Hub-Signature-256", emailSignature(secret, body)).PostBody("/api/webhooks/email-main", "application/json", body).AssertStatus(200)
	rows, err := db.Select[struct {
		Payload string `db:"payload"`
		Status  string `db:"status"`
	}](client.Context(), "select payload,status from chichi_messages limit 5")
	if err != nil || len(rows) != 1 || rows[0].Status != "pending" || strings.Contains(rows[0].Payload, "Where is my order?") {
		t.Fatalf("email inbox row: %v %#v", err, rows)
	}
	// Non-allowlisted sender is acknowledged as ignored and rejected by normalization.
	other := []byte(`{"event":"email","id":"msg-2","from":"stranger@example.com","to":"support@example.com","subject":"Spam","text":"Hello"}`)
	client.WithHeader("X-Hub-Signature-256", emailSignature(secret, other)).PostBody("/api/webhooks/email-main", "application/json", other).AssertStatus(200)
	if count, err := db.SelectOne[int64](client.Context(), "select count(*) from chichi_messages"); err != nil || count != 1 {
		t.Fatalf("disallowed email enqueued: %v count=%d", err, count)
	}
	// Disabled feature flag prevents webhook processing even with a valid signature.
	disabled := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE": "true", "CHICHI_GATEWAYS_FILE": gatewayFile, "QUEUE_CONNECTION": "database",
	}))
	disabled.WithHeader("X-Hub-Signature-256", emailSignature(secret, body)).PostBody("/api/webhooks/email-main", "application/json", body).AssertStatus(404)
}
