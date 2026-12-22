package gateways

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProbeGOWAReachabilityAndAuthentication(t *testing.T) {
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
	connection := Connection{
		Type: "gowa", Enabled: true, URL: server.URL, Account: "device-1",
		Auth: "basic", Username: "admin", Password: "secret",
		Secret: strings.Repeat("a", 64), Allowed: []string{"628123"},
	}
	if result := connection.Probe(context.Background()); !result.Supported || !result.OK || result.Kind != "connected" {
		t.Fatalf("expected connected GOWA probe: %#v", result)
	}
	connection.Password = "wrong"
	if result := connection.Probe(context.Background()); result.OK || result.Kind != "auth" {
		t.Fatalf("expected auth failure: %#v", result)
	}
	connection.URL = "http://127.0.0.1:1"
	connection.Password = "secret"
	if result := connection.Probe(context.Background()); result.OK || result.Kind != "timeout" {
		t.Fatalf("expected timeout/unreachable: %#v", result)
	}
}

func TestProbeTelegramUsesGetMeAndUnsupportedGateways(t *testing.T) {
	previous := telegramTransport
	telegramTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if !strings.Contains(r.URL.Path, "/getMe") {
			t.Fatalf("unexpected Telegram probe path: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{"username":"test_bot"}}`)), Header: make(http.Header)}, nil
	})
	t.Cleanup(func() { telegramTransport = previous })
	telegram := Connection{
		Type: "telegram", Enabled: true, Account: "test_bot", Auth: "none",
		Token: "123456:ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghij", Secret: strings.Repeat("b", 64), Allowed: []string{"1001"},
	}
	if result := telegram.Probe(context.Background()); !result.Supported || !result.OK {
		t.Fatalf("expected verified Telegram bot: %#v", result)
	}
	gramrift := Connection{
		Type: "gramrift", Enabled: true, URL: "http://127.0.0.1:18743", Account: "123", Profile: "default",
		Auth: "bearer", Token: "token", Secret: strings.Repeat("c", 64), Allowed: []string{"456"},
	}
	if result := gramrift.Probe(context.Background()); result.Supported || result.OK || result.Kind != "verification_required" {
		t.Fatalf("GramRift must not pretend to verify: %#v", result)
	}
	email := Connection{
		Type: "email", Enabled: true, URL: "https://mail.example.com", Account: "support@example.com",
		Auth: "bearer", Token: "token", Secret: strings.Repeat("d", 64), Allowed: []string{"customer@example.com"},
	}
	if result := email.Probe(context.Background()); result.Supported || result.OK || result.Kind != "verification_required" {
		t.Fatalf("email must require provider verification: %#v", result)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
