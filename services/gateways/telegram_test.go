package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

const testTelegramToken = "123456:ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghij"
const testTelegramSecret = "telegram-webhook-secret-0123456789abcdef"

func telegramConnection() Connection {
	return Connection{
		Type: "telegram", Enabled: true, Account: "chichi_bot", Token: testTelegramToken, Secret: testTelegramSecret,
		Allowed: []string{"1001"}, InboundMedia: true, InboundAudio: true,
	}
}

func TestTelegramValidationAndNormalization(t *testing.T) {
	c := telegramConnection()
	if err := c.Validate("tg"); err != nil {
		t.Fatal(err)
	}
	invalid := []Connection{
		func() Connection { x := c; x.Token = "bad"; return x }(),
		func() Connection { x := c; x.URL = "https://evil.example"; return x }(),
		func() Connection { x := c; x.AllowAll = true; return x }(),
		func() Connection { x := c; x.Allowed = []string{"alice"}; return x }(),
		func() Connection { x := c; x.Auth = "bearer"; return x }(),
		func() Connection { x := c; x.Social = &SocialConfig{}; return x }(),
	}
	for i, item := range invalid {
		if item.Validate("tg") == nil {
			t.Fatalf("invalid Telegram config %d accepted", i)
		}
	}
	update := []byte(`{"update_id":1,"message":{"message_id":55,"from":{"id":1001,"is_bot":false},"chat":{"id":1001,"type":"private"},"date":1700000000,"text":"Hello","reply_to_message":{"message_id":44}}}`)
	m, err := NormalizeTelegramUpdate(c, update)
	if err != nil || m.Account != "chichi_bot" || m.Device != "telegram" || m.Chat != "1001" || m.Target != "1001" || m.Sender != "1001" || m.ID != "55" || m.Text != "Hello" || m.QuoteID != "44" {
		t.Fatalf("normalize: %#v %v", m, err)
	}
	// Allowlist, group, bot and unsupported media are ignored.
	badUpdates := []string{
		`{"message":{"message_id":2,"from":{"id":9999},"chat":{"id":9999,"type":"private"},"text":"hi"}}`,
		`{"message":{"message_id":2,"from":{"id":1001},"chat":{"id":-1001,"type":"group"},"text":"hi"}}`,
		`{"message":{"message_id":2,"from":{"id":1001,"is_bot":true},"chat":{"id":1001,"type":"private"},"text":"hi"}}`,
		`{"message":{"message_id":2,"from":{"id":1001},"chat":{"id":1001,"type":"private"},"sticker":{"file_id":"x"}}}`,
		`{"message":{"message_id":2,"from":{"id":1001},"chat":{"id":1001,"type":"private"},"text":"` + strings.Repeat("x", 2001) + `"}}`,
	}
	for i, raw := range badUpdates {
		if _, err := NormalizeTelegramUpdate(c, []byte(raw)); err == nil {
			t.Fatalf("bad update %d accepted", i)
		}
	}
	photo := []byte(`{"message":{"message_id":7,"from":{"id":1001},"chat":{"id":1001,"type":"private"},"caption":"see this","photo":[{"file_id":"small"},{"file_id":"large"}]}}`)
	m, err = NormalizeTelegramUpdate(c, photo)
	if err != nil || m.MediaKind != "image" || m.AttachmentID != "large" || m.Text != "see this" {
		t.Fatalf("photo normalize: %#v %v", m, err)
	}
	if !VerifyTelegramSecret(c, testTelegramSecret) || VerifyTelegramSecret(c, "wrong") {
		t.Fatal("Telegram webhook secret verification failed")
	}
}

type telegramMockTransport func(*http.Request) (*http.Response, error)

func (f telegramMockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTelegramSendAndDownloadContract(t *testing.T) {
	c := telegramConnection()
	m := Message{Account: c.Account, Device: "telegram", Chat: "1001", Target: "1001", Sender: "1001", ID: "55"}
	sentBody := map[string]any{}
	old := telegramTransport
	t.Cleanup(func() { telegramTransport = old })
	telegramTransport = telegramMockTransport(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/bot"+testTelegramToken+"/sendMessage") {
			t.Fatalf("unexpected Telegram URL %s", r.URL)
		}
		_ = json.NewDecoder(r.Body).Decode(&sentBody)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{"message_id":99}}`))}, nil
	})
	result := c.SendText(outboundTestContext(), m, "Hello from ChiChi")
	if result.State != "sent" || result.RemoteID != "99" || sentBody["text"] != "Hello from ChiChi" {
		t.Fatalf("send result: %#v body=%#v", result, sentBody)
	}
	// Oversized messages are rejected without sending.
	if c.SendText(outboundTestContext(), m, strings.Repeat("x", 4097)).State != "delivery_rejected" {
		t.Fatal("oversized Telegram message was not rejected")
	}
	// Rate limit and validation errors are classified.
	for status, want := range map[int]string{429: "delivery_deferred", 400: "delivery_rejected", 500: "delivery_unknown"} {
		telegramTransport = telegramMockTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"ok":false,"description":"error"}`))}, nil
		})
		if got := c.SendText(outboundTestContext(), m, "hello").State; got != want {
			t.Fatalf("status %d: got %s want %s", status, got, want)
		}
	}
	pdf := []byte("%PDF-1.4\nminimal\n%%EOF")
	telegramTransport = telegramMockTransport(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(r.URL.Path, "/getFile"):
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{"file_path":"documents/file_1.pdf"}}`)), Header: make(http.Header)}, nil
		case strings.Contains(r.URL.Path, "/file/bot"+testTelegramToken+"/documents/file_1.pdf"):
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(pdf)), Header: make(http.Header)}, nil
		default:
			t.Fatalf("unexpected file URL %s", r.URL)
			return nil, io.EOF
		}
	})
	docMsg := m
	docMsg.MediaKind, docMsg.AttachmentID = "document", "file-id-1"
	att, err := c.Download(context.Background(), docMsg)
	if err != nil || att.Kind != "document" || !bytes.Equal(att.Bytes, pdf) {
		t.Fatalf("download: %#v %v", att, err)
	}
	// Path traversal in Telegram file_path is rejected.
	telegramTransport = telegramMockTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{"file_path":"../secret.pdf"}}`)), Header: make(http.Header)}, nil
	})
	if _, err := c.Download(context.Background(), docMsg); err == nil {
		t.Fatal("path traversal accepted")
	}
}
