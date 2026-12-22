package webhookgate

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func validConfig(upstream string) Config {
	return Config{
		Listen:   "127.0.0.1:8082",
		Upstream: upstream,
		Host:     "host.docker.internal",
	}
}

func TestConfigValidation(t *testing.T) {
	valid := validConfig("http://127.0.0.2:8081")
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	container := validConfig("http://127.0.0.2:8081")
	container.AllowWildcard = true
	container.Listen = "0.0.0.0:8082"
	if err := container.Validate(); err != nil {
		t.Fatalf("container wildcard listen rejected: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"wildcard listen", func(c *Config) { c.Listen = "0.0.0.0:8082" }},
		{"lan listen", func(c *Config) { c.Listen = "192.168.1.9:8082" }},
		{"lan listen in container mode", func(c *Config) { c.AllowWildcard = true; c.Listen = "192.168.1.9:8082" }},
		{"hostname listen", func(c *Config) { c.Listen = "localhost:8082" }},
		{"zero listen port", func(c *Config) { c.Listen = "127.0.0.1:0" }},
		{"lan upstream", func(c *Config) { c.Upstream = "http://192.168.1.9:8081" }},
		{"https upstream", func(c *Config) { c.Upstream = "https://127.0.0.2:8081" }},
		{"upstream credentials", func(c *Config) { c.Upstream = "http://user:pass@127.0.0.1:8081" }},
		{"upstream path", func(c *Config) { c.Upstream = "http://127.0.0.2:8081/admin" }},
		{"upstream query", func(c *Config) { c.Upstream = "http://127.0.0.2:8081?x=1" }},
		{"upstream missing port", func(c *Config) { c.Upstream = "http://127.0.0.2" }},
		{"host with scheme", func(c *Config) { c.Host = "http://host.docker.internal" }},
		{"host with port", func(c *Config) { c.Host = "host.docker.internal:8082" }},
		{"empty host", func(c *Config) { c.Host = "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := validConfig("http://127.0.0.2:8081")
			tc.mutate(&c)
			if err := c.Validate(); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
}

type capturedRequest struct {
	method string
	path   string
	host   string
	body   []byte
	header http.Header
}

func captureUpstream(t *testing.T, status int, responseBody string) (*httptest.Server, func() []capturedRequest) {
	t.Helper()
	var mu sync.Mutex
	var captured []capturedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		captured = append(captured, capturedRequest{
			method: r.Method,
			path:   r.URL.RequestURI(),
			host:   r.Host,
			body:   body,
			header: r.Header.Clone(),
		})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, responseBody)
	}))
	t.Cleanup(server.Close)
	return server, func() []capturedRequest {
		mu.Lock()
		defer mu.Unlock()
		out := make([]capturedRequest, len(captured))
		copy(out, captured)
		return out
	}
}

func TestHandlerForwardsOnlyWebhookPostAndPreservesRawBody(t *testing.T) {
	body := "{\n  \"event\": \"webhook.test\",  \"device_id\": \"synthetic-device\", \"payload\": {} \n}\t"
	signature := "sha256=" + strings.Repeat("a", 64)
	upstream, requests := captureUpstream(t, http.StatusOK, `{"status":"verified"}`)
	h, err := NewHandler(validConfig(upstream.URL))
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "http://host.docker.internal:8082"+Route, strings.NewReader(body))
	req.Host = "HOST.DOCKER.INTERNAL:8082"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", signature)
	req.Header.Set("X-Webhook-Request-Id", "request-synthetic-1")
	req.Header.Set("X-Webhook-Timestamp", "1766380000")
	req.Header.Set("X-Webhook-Signature-256", "sha256="+strings.Repeat("b", 64))
	req.Header.Set("X-Webhook-Attempt", "1")
	req.Header.Set("Authorization", "Bearer must-not-be-forwarded")
	req.Header.Set("Cookie", "must-not-be-forwarded=1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != `{"status":"verified"}` {
		t.Fatalf("response body = %q", rec.Body.String())
	}
	for _, header := range []string{"Cache-Control", "Pragma", "X-Content-Type-Options"} {
		if rec.Header().Get(header) == "" {
			t.Fatalf("response missing %s", header)
		}
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	list := requests()
	if len(list) != 1 {
		t.Fatalf("upstream calls = %d, want 1", len(list))
	}
	got := list[0]
	if got.method != http.MethodPost || got.path != Route {
		t.Fatalf("upstream method/path = %s %s", got.method, got.path)
	}
	if !bytes.Equal(got.body, []byte(body)) {
		t.Fatalf("raw body changed: %q", got.body)
	}
	if got.header.Get("Content-Type") != "application/json" ||
		got.header.Get("X-Hub-Signature-256") != signature ||
		got.header.Get("X-Webhook-Request-Id") != "request-synthetic-1" ||
		got.header.Get("X-Webhook-Timestamp") != "1766380000" ||
		got.header.Get("X-Webhook-Signature-256") != "sha256="+strings.Repeat("b", 64) ||
		got.header.Get("X-Webhook-Attempt") != "1" {
		t.Fatalf("required headers not preserved: %#v", got.header)
	}
	if got.header.Get("Authorization") != "" || got.header.Get("Cookie") != "" {
		t.Fatalf("unrelated sensitive headers forwarded: %#v", got.header)
	}
	if got.host == "host.docker.internal:8082" {
		t.Fatalf("gate forwarded public Host instead of loopback upstream Host: %q", got.host)
	}
}

func TestHandlerForwardsGramRiftWebhookRouteAndHeaders(t *testing.T) {
	body := `{"event":"webhook.test","device_id":"synthetic-account"}`
	signature := "sha256=" + strings.Repeat("c", 64)
	upstream, requests := captureUpstream(t, http.StatusOK, `{"status":"verified"}`)
	h, err := NewHandler(validConfig(upstream.URL))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://host.docker.internal:8082"+GramRiftRoute, strings.NewReader(body))
	req.Host = "host.docker.internal:8082"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", signature)
	req.Header.Set("X-GramRift-Event-ID", "gramrift-event-1")
	req.Header.Set("X-GramRift-Timestamp", "1766380000")
	req.Header.Set("Authorization", "Bearer must-not-be-forwarded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"status":"verified"}` {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	list := requests()
	if len(list) != 1 {
		t.Fatalf("upstream calls = %d, want 1", len(list))
	}
	got := list[0]
	if got.method != http.MethodPost || got.path != GramRiftRoute {
		t.Fatalf("upstream method/path = %s %s", got.method, got.path)
	}
	if got.header.Get("X-Hub-Signature-256") != signature ||
		got.header.Get("X-GramRift-Event-ID") != "gramrift-event-1" ||
		got.header.Get("X-GramRift-Timestamp") != "1766380000" {
		t.Fatalf("GramRift headers not preserved: %#v", got.header)
	}
	if got.header.Get("Authorization") != "" {
		t.Fatalf("Authorization forwarded: %#v", got.header)
	}
}

func TestHandlerAcceptsLoopbackHostForNativeClients(t *testing.T) {
	upstream, requests := captureUpstream(t, http.StatusOK, `{"status":"verified"}`)
	h, err := NewHandler(validConfig(upstream.URL))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target string
		host   string
	}{
		{"http://127.0.0.1:8082" + Route, "127.0.0.1:8082"},
		{"http://localhost:8082" + GramRiftRoute, "localhost:8082"},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.target, strings.NewReader(`{"event":"webhook.test"}`))
		req.Host = tc.host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("host %s status = %d body=%s", tc.host, rec.Code, rec.Body.String())
		}
	}
	if got := len(requests()); got != 2 {
		t.Fatalf("upstream calls = %d, want 2", got)
	}
}

func TestHandlerRejectsMisdirectedAndUnrelatedRoutes(t *testing.T) {
	upstream, requests := captureUpstream(t, http.StatusOK, `{"status":"verified"}`)
	h, err := NewHandler(validConfig(upstream.URL))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name       string
		method     string
		target     string
		host       string
		body       string
		wantStatus int
	}{
		{"unrelated health route", http.MethodGet, "http://host.docker.internal:8082/up", "host.docker.internal:8082", "", http.StatusNotFound},
		{"unrelated readiness route", http.MethodGet, "http://host.docker.internal:8082/api/health/ready", "host.docker.internal:8082", "", http.StatusNotFound},
		{"unrelated admin route", http.MethodGet, "http://host.docker.internal:8082/admin", "host.docker.internal:8082", "", http.StatusNotFound},
		{"unrelated gowa device route", http.MethodPost, "http://host.docker.internal:8082/devices", "host.docker.internal:8082", "{}", http.StatusNotFound},
		{"unrelated webhook gateway", http.MethodPost, "http://host.docker.internal:8082/api/webhooks/other", "host.docker.internal:8082", "{}", http.StatusNotFound},
		{"trailing slash", http.MethodPost, "http://host.docker.internal:8082/api/webhooks/gowa/", "host.docker.internal:8082", "{}", http.StatusNotFound},
		{"query string", http.MethodPost, "http://host.docker.internal:8082/api/webhooks/gowa?x=1", "host.docker.internal:8082", "{}", http.StatusNotFound},
		{"encoded route", http.MethodPost, "http://host.docker.internal:8082/api/webhooks/%67owa", "host.docker.internal:8082", "{}", http.StatusNotFound},
		{"gramrift trailing slash", http.MethodPost, "http://host.docker.internal:8082/api/webhooks/ig-shop/", "host.docker.internal:8082", "{}", http.StatusNotFound},
		{"gramrift query string", http.MethodPost, "http://host.docker.internal:8082/api/webhooks/ig-shop?x=1", "host.docker.internal:8082", "{}", http.StatusNotFound},
		{"get webhook route", http.MethodGet, "http://host.docker.internal:8082/api/webhooks/gowa", "host.docker.internal:8082", "", http.StatusMethodNotAllowed},
		{"get gramrift webhook route", http.MethodGet, "http://host.docker.internal:8082/api/webhooks/ig-shop", "host.docker.internal:8082", "", http.StatusMethodNotAllowed},
		{"put webhook route", http.MethodPut, "http://host.docker.internal:8082/api/webhooks/gowa", "host.docker.internal:8082", "{}", http.StatusMethodNotAllowed},
		{"forged host", http.MethodPost, "http://host.docker.internal:8082/api/webhooks/gowa", "evil.invalid", "{}", http.StatusMisdirectedRequest},
		{"suffix host", http.MethodPost, "http://host.docker.internal:8082/api/webhooks/gowa", "host.docker.internal.evil:8082", "{}", http.StatusMisdirectedRequest},
		{"loopback suffix host", http.MethodPost, "http://host.docker.internal:8082/api/webhooks/gowa", "127.0.0.1.evil:8082", "{}", http.StatusMisdirectedRequest},
		{"missing host", http.MethodPost, "http://host.docker.internal:8082/api/webhooks/gowa", "", "{}", http.StatusMisdirectedRequest},
	}
	signature := "sha256=" + strings.Repeat("a", 64)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
			if tc.host != "" {
				req.Host = tc.host
			} else {
				req.Host = ""
			}
			req.Header.Set("X-Hub-Signature-256", signature)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			var value map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil || value["status"] == "" {
				t.Fatalf("unexpected error response: %s", rec.Body.String())
			}
			if tc.wantStatus == http.StatusMethodNotAllowed && rec.Header().Get("Allow") != http.MethodPost {
				t.Fatalf("Allow = %q", rec.Header().Get("Allow"))
			}
		})
	}
	if got := len(requests()); got != 0 {
		t.Fatalf("rejected requests reached upstream: %d", got)
	}
}

func TestHandlerBodyLimit(t *testing.T) {
	upstream, requests := captureUpstream(t, http.StatusOK, `{"status":"verified"}`)
	h, err := NewHandler(validConfig(upstream.URL))
	if err != nil {
		t.Fatal(err)
	}
	signature := "sha256=" + strings.Repeat("a", 64)

	t.Run("oversized content length rejected", func(t *testing.T) {
		body := bytes.Repeat([]byte("a"), MaxBodyBytes+1)
		req := httptest.NewRequest(http.MethodPost, "http://host.docker.internal:8082"+Route, bytes.NewReader(body))
		req.Host = "host.docker.internal:8082"
		req.Header.Set("X-Hub-Signature-256", signature)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413", rec.Code)
		}
	})
	t.Run("oversized chunked body rejected", func(t *testing.T) {
		body := bytes.Repeat([]byte("b"), MaxBodyBytes+1)
		req := httptest.NewRequest(http.MethodPost, "http://host.docker.internal:8082"+Route, io.NopCloser(bytes.NewReader(body)))
		req.Host = "host.docker.internal:8082"
		req.ContentLength = -1
		req.Header.Set("X-Hub-Signature-256", signature)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413", rec.Code)
		}
	})
	t.Run("exact limit accepted", func(t *testing.T) {
		body := bytes.Repeat([]byte("c"), MaxBodyBytes)
		req := httptest.NewRequest(http.MethodPost, "http://host.docker.internal:8082"+Route, bytes.NewReader(body))
		req.Host = "host.docker.internal:8082"
		req.Header.Set("X-Hub-Signature-256", signature)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})
	if got := len(requests()); got != 1 {
		t.Fatalf("upstream calls = %d, want only exact-limit request", got)
	}
}

func TestHandlerUpstreamFailure(t *testing.T) {
	h, err := NewHandler(validConfig("http://127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://host.docker.internal:8082"+Route, strings.NewReader(`{"event":"webhook.test"}`))
	req.Host = "host.docker.internal:8082"
	req.Header.Set("X-Hub-Signature-256", "sha256="+strings.Repeat("a", 64))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway && rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 502/504", rec.Code)
	}
}

func TestRunServesUntilContextCancelled(t *testing.T) {
	upstream, requests := captureUpstream(t, http.StatusOK, `{"status":"verified"}`)
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.Addr().String()
	probe.Close()
	cfg := Config{Listen: "127.0.0.1:0", Upstream: upstream.URL, Host: "host.docker.internal"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("port 0 should not be accepted by Validate")
	}
	cfg.Listen = addr
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, cfg, func(addr net.Addr, host string) {
			ready <- "http://" + addr.String()
		})
	}()
	var base string
	select {
	case base = <-ready:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("gate did not start")
	}
	req, _ := http.NewRequest(http.MethodPost, base+Route, strings.NewReader(`{"event":"webhook.test"}`))
	req.Host = "host.docker.internal:8082"
	req.Header.Set("X-Hub-Signature-256", "sha256="+strings.Repeat("a", 64))
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != `{"status":"verified"}` {
		cancel()
		t.Fatalf("status=%d body=%s", resp.StatusCode, body)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("gate did not stop")
	}
	if len(requests()) != 1 {
		t.Fatalf("upstream calls = %d", len(requests()))
	}
	if _, err := client.Post(base+Route, "application/json", nil); err == nil {
		t.Fatal("gate still accepting after shutdown")
	}
}
