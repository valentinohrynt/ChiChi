package gateways

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func outboundTestContext() context.Context {
	return WithOutboundAuthorization(context.Background(), true)
}

func TestOutboundDeliveryFailsClosedWithoutAuthorization(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"message_id":"remote-1"}}`)
	}))
	defer server.Close()

	c := Connection{
		Type: "gowa", Enabled: true, URL: server.URL, Account: "device", Device: "device",
		Auth: "none", Secret: strings.Repeat("s", 40), Allowed: []string{"628123"},
		OperatorMedia: true, OperatorActions: true, OutboundAudio: true,
		AutoRead: true, AutoTyping: true, ActivePresence: true,
		Social: &SocialConfig{ReplyPath: "/social/reply"},
	}
	m := Message{
		Account: "device", Device: "device", Chat: "628123@s.whatsapp.net",
		Sender: "628123@s.whatsapp.net", Target: "628123@s.whatsapp.net", ID: "in-1",
	}
	attachment := Attachment{Bytes: []byte("test"), Kind: "audio"}

	deniedContexts := []struct {
		name string
		ctx  context.Context
	}{
		{"missing policy", context.Background()},
		{"explicitly denied", WithOutboundAuthorization(context.Background(), false)},
	}
	for _, tc := range deniedContexts {
		t.Run(tc.name, func(t *testing.T) {
			if got := c.SendText(tc.ctx, m, "hello"); got.State != "delivery_rejected" {
				t.Fatalf("SendText state = %q", got.State)
			}
			if got := c.SendMedia(tc.ctx, m, attachment); got.State != "delivery_rejected" {
				t.Fatalf("SendMedia state = %q", got.State)
			}
			if got := c.SendAudio(tc.ctx, m, attachment); got.State != "delivery_rejected" {
				t.Fatalf("SendAudio state = %q", got.State)
			}
			if c.Activity(tc.ctx, m, "read") {
				t.Fatal("Activity succeeded without authorization")
			}
			if c.OperatorAction(tc.ctx, m, "read", "") {
				t.Fatal("OperatorAction succeeded without authorization")
			}
			if got := c.SendSocial(tc.ctx, "reply", "action-1", "hello", "comment-1", "post-1"); got.State != "rejected" {
				t.Fatalf("SendSocial state = %q", got.State)
			}
		})
	}
	if calls.Load() != 0 {
		t.Fatalf("unauthorized outbound calls reached HTTP server: %d", calls.Load())
	}

	got := c.SendText(WithOutboundAuthorization(context.Background(), true), m, "hello")
	if got.State != "sent" || got.RemoteID != "remote-1" || calls.Load() != 1 {
		t.Fatalf("authorized send failed: %#v calls=%d", got, calls.Load())
	}
}
