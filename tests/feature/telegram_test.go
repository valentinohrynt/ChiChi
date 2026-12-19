package feature_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/tests"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestTelegramWebhookVerifiesSecretAllowlistAndDeduplicates(t *testing.T) {
	dir := t.TempDir()
	gatewayFile := filepath.Join(dir, "gateways.json")
	config := map[string]any{
		"tg": map[string]any{
			"type": "telegram", "enabled": true, "account": "chichi_bot",
			"token":   "123456:ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghij",
			"secret":  "telegram-webhook-secret-0123456789abcdef",
			"allowed": []string{"1001"}, "inbound_media": true, "inbound_audio": true,
		},
	}
	raw, _ := json.Marshal(config)
	if err := os.WriteFile(gatewayFile, raw, 0600); err != nil {
		t.Fatal(err)
	}
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE": "true", "CHICHI_GATEWAYS_FILE": gatewayFile, "QUEUE_CONNECTION": "database", "CHICHI_TELEGRAM_ENABLED": "true",
	}))
	update := []byte(`{"update_id":1,"message":{"message_id":55,"from":{"id":1001,"is_bot":false},"chat":{"id":1001,"type":"private"},"date":1700000000,"text":"Hello Telegram"}}`)
	// Wrong secret is rejected before parsing.
	client.WithHeader("X-Telegram-Bot-Api-Secret-Token", "wrong").PostBody("/api/webhooks/tg", "application/json", update).AssertStatus(401)
	// Correct secret queues the message into the existing inbox.
	res := client.WithHeader("X-Telegram-Bot-Api-Secret-Token", "telegram-webhook-secret-0123456789abcdef").PostBody("/api/webhooks/tg", "application/json", update)
	res.AssertStatus(202)
	// Duplicate update is deduplicated.
	client.WithHeader("X-Telegram-Bot-Api-Secret-Token", "telegram-webhook-secret-0123456789abcdef").PostBody("/api/webhooks/tg", "application/json", update).AssertStatus(200)
	rows, err := db.Select[struct {
		Payload string `db:"payload"`
		Status  string `db:"status"`
	}](client.Context(), "select payload,status from chichi_messages limit 5")
	if err != nil || len(rows) != 1 || rows[0].Status != "pending" {
		t.Fatalf("inbox row: %v %#v", err, rows)
	}
	if strings.Contains(rows[0].Payload, "Hello Telegram") {
		t.Fatal("Telegram message stored in plaintext")
	}
	// Non-allowlisted sender is acknowledged without enqueuing.
	other := bytes.Replace(update, []byte(`"id":1001,"is_bot"`), []byte(`"id":9999,"is_bot"`), 1)
	other = bytes.Replace(other, []byte(`"chat":{"id":1001`), []byte(`"chat":{"id":9999`), 1)
	client.WithHeader("X-Telegram-Bot-Api-Secret-Token", "telegram-webhook-secret-0123456789abcdef").PostBody("/api/webhooks/tg", "application/json", other).AssertStatus(200)
}
