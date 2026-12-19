package gateways

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func emailTestConnection(url string) Connection {
	return Connection{
		Type: "email", Enabled: true, URL: url, Account: "Support@Example.com",
		Secret: strings.Repeat("s", 40), Auth: "bearer", Token: "mail-token",
		Allowed: []string{"Customer@Example.com"}, SendPath: "/send",
	}
}

func TestEmailValidationAndNormalization(t *testing.T) {
	c := emailTestConnection("https://mail.example.com")
	if err := c.Validate("email-main"); err != nil {
		t.Fatalf("valid email connection rejected: %v", err)
	}
	invalid := []Connection{
		func() Connection { x := c; x.Account = "not-an-email"; return x }(),
		func() Connection { x := c; x.Allowed = []string{"not-an-email"}; return x }(),
		func() Connection { x := c; x.Allowed = nil; return x }(),
		func() Connection { x := c; x.AllowAll = true; return x }(),
		func() Connection { x := c; x.Auth = "basic"; return x }(),
		func() Connection { x := c; x.InboundMedia = true; return x }(),
	}
	for i, item := range invalid {
		if item.Validate("email-main") == nil {
			t.Fatalf("invalid email config %d accepted", i)
		}
	}
	body := []byte(`{"event":"email","id":"msg-1","from":"Customer Name <Customer@Example.com>","to":"support@example.com","subject":"Order\r\nStatus","text":"Where is my order?","in_reply_to":"prev-55"}`)
	m, err := NormalizeEmail(c, body)
	if err != nil || m.Account != c.Account || m.Device != "email" || m.Sender != "customer@example.com" || m.Target != "customer@example.com" || m.ID != "msg-1" || m.QuoteID != "prev-55" {
		t.Fatalf("normalize email: %#v %v", m, err)
	}
	if !strings.HasPrefix(m.Chat, "th-") || !strings.Contains(m.Text, "Subject: Order  Status") {
		t.Fatalf("email mapping: %#v", m)
	}
	badBodies := []string{
		`{"event":"email","id":"msg-1","from":"evil@example.com","to":"support@example.com","text":"hi"}`,
		`{"event":"other","id":"msg-1","from":"customer@example.com","to":"support@example.com","text":"hi"}`,
		`{"event":"email","id":"bad id","from":"customer@example.com","to":"support@example.com","text":"hi"}`,
		`{"event":"email","id":"msg-1","from":"customer@example.com","to":"support@example.com","text":"hi","attachments":[{"name":"x.pdf"}]}`,
		`{"event":"email","id":"msg-1","from":"customer@example.com","to":"support@example.com","text":"` + strings.Repeat("x", 8001) + `"}`,
	}
	for i, raw := range badBodies {
		if _, err := NormalizeEmail(c, []byte(raw)); err == nil {
			t.Fatalf("invalid email body %d accepted", i)
		}
	}
}

func TestEmailOutboundDeliveryStates(t *testing.T) {
	var calls atomic.Int64
	var receivedAuth, receivedKey string
	var payload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		receivedAuth = r.Header.Get("Authorization")
		receivedKey = r.Header.Get("Idempotency-Key")
		_ = json.NewDecoder(r.Body).Decode(&payload)
		w.Header().Set("Content-Type", "application/json")
		switch payload["to"] {
		case "fail@example.com":
			_, _ = io.WriteString(w, `{"id":"remote-2","status":"failed"}`)
		case "limit@example.com":
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"rate limited"}`)
		case "rejected@example.com":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = io.WriteString(w, `{"error":"invalid"}`)
		default:
			_, _ = io.WriteString(w, `{"id":"remote-1","status":"delivered"}`)
		}
	}))
	defer server.Close()

	c := emailTestConnection(server.URL)
	c.Allowed = []string{"customer@example.com", "fail@example.com", "limit@example.com", "rejected@example.com"}
	m := Message{Account: c.Account, Device: "email", Chat: "th-123", Target: "customer@example.com", Sender: "customer@example.com", ID: "msg-1", Text: "Subject: Order status\n\nWhere is my order?"}
	result := c.SendText(context.Background(), m, "It ships today.")
	if result.State != "sent" || result.RemoteID != "remote-1" || calls.Load() != 1 {
		t.Fatalf("email sent: %#v calls=%d", result, calls.Load())
	}
	if receivedAuth != "Bearer mail-token" || !strings.HasPrefix(receivedKey, "email-") || payload["subject"] != "Re: Order status" || payload["thread_id"] != "th-123" || payload["reply_to_message_id"] != "msg-1" {
		t.Fatalf("email request contract: auth=%q key=%q payload=%#v", receivedAuth, receivedKey, payload)
	}
	for _, tc := range []struct{ target, want string }{
		{"fail@example.com", "delivery_rejected"},
		{"limit@example.com", "delivery_deferred"},
		{"rejected@example.com", "delivery_rejected"},
		{"outside@example.com", "delivery_rejected"},
	} {
		msg := m
		msg.Target = tc.target
		msg.Sender = tc.target
		if got := c.SendText(context.Background(), msg, "hello").State; got != tc.want {
			t.Fatalf("target %s: got %s want %s", tc.target, got, tc.want)
		}
	}
}
