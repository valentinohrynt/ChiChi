// Package webhookgate provides a local-only HTTP ingress for GOWA and
// GramRift webhooks. It binds to loopback and forwards only their explicit
// POST routes to a loopback ChiChi app, preserving the raw body and signature
// headers needed for HMAC verification.
package webhookgate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	Route         = "/api/webhooks/gowa"
	GramRiftRoute = "/api/webhooks/ig-shop"
	MaxBodyBytes  = 65536
)

var allowedRoutes = map[string]struct{}{
	Route:         {},
	GramRiftRoute: {},
}

var hostnamePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$`)

type Config struct {
	Listen        string
	Upstream      string
	Host          string
	AllowWildcard bool
}

func (c Config) Validate() error {
	host, port, err := net.SplitHostPort(strings.TrimSpace(c.Listen))
	if err != nil {
		return errors.New("listen address must be host:port")
	}
	ip := net.ParseIP(host)
	security := func(ip net.IP) bool {
		if ip == nil {
			return false
		}
		if ip.IsLoopback() {
			return true
		}
		return c.AllowWildcard && ip.IsUnspecified()
	}
	if !security(ip) {
		if c.AllowWildcard {
			return errors.New("listen address must be loopback or a wildcard in container mode")
		}
		return errors.New("listen address must be a loopback IP")
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return errors.New("listen port must be between 1 and 65535")
	}

	u, err := url.Parse(strings.TrimSpace(c.Upstream))
	if err != nil || u.Scheme != "http" || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("upstream must be a loopback http URL without credentials, path, query, or fragment")
	}
	upstreamHost := u.Hostname()
	upstreamIP := net.ParseIP(upstreamHost)
	if upstreamHost != "localhost" && (upstreamIP == nil || !upstreamIP.IsLoopback()) {
		return errors.New("upstream host must be loopback")
	}
	if n, err := strconv.Atoi(u.Port()); err != nil || n < 1 || n > 65535 {
		return errors.New("upstream port must be between 1 and 65535")
	}

	expected := strings.ToLower(strings.TrimSpace(c.Host))
	if !hostnamePattern.MatchString(expected) {
		return errors.New("accepted host must be a hostname without scheme, port, or path")
	}
	return nil
}

type handler struct {
	client       *http.Client
	target       *url.URL
	expectedHost string
}

func NewHandler(c Config) (http.Handler, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	target, err := url.Parse(strings.TrimSpace(c.Upstream))
	if err != nil {
		return nil, errors.New("invalid upstream")
	}
	target.Path = ""
	target.RawPath = ""
	target.RawQuery = ""
	target.Fragment = ""

	transport := &http.Transport{
		Proxy:                 nil,
		DisableCompression:    true,
		ForceAttemptHTTP2:     false,
		MaxIdleConns:          8,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		ExpectContinueTimeout: time.Second,
		DialContext:           (&net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	}
	client := &http.Client{
		Timeout:   15 * time.Second,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &handler{
		client:       client,
		target:       target,
		expectedHost: strings.ToLower(strings.TrimSpace(c.Host)),
	}, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.hostAllowed(r.Host) {
		reply(w, http.StatusMisdirectedRequest, "misdirected_request")
		return
	}
	if _, ok := allowedRoutes[r.URL.Path]; !ok || r.URL.EscapedPath() != r.URL.Path || r.URL.RawQuery != "" {
		reply(w, http.StatusNotFound, "not_found")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		reply(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if r.ContentLength > MaxBodyBytes {
		_ = r.Body.Close()
		reply(w, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			reply(w, http.StatusRequestEntityTooLarge, "payload_too_large")
			return
		}
		reply(w, http.StatusBadRequest, "bad_request")
		return
	}

	target := *h.target
	target.Path = r.URL.Path
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		reply(w, http.StatusBadGateway, "upstream_unavailable")
		return
	}
	for _, name := range []string{
		"Content-Type",
		"X-Hub-Signature-256",
		"X-Webhook-Request-Id",
		"X-Webhook-Timestamp",
		"X-Webhook-Signature-256",
		"X-Webhook-Attempt",
		"X-GramRift-Event-ID",
		"X-GramRift-Timestamp",
		"User-Agent",
	} {
		for _, value := range r.Header.Values(name) {
			req.Header.Add(name, value)
		}
	}

	resp, err := h.client.Do(req)
	if err != nil {
		var netErr net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
			reply(w, http.StatusGatewayTimeout, "upstream_timeout")
			return
		}
		reply(w, http.StatusBadGateway, "upstream_unavailable")
		return
	}
	defer resp.Body.Close()

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 1<<20))
}

func (h *handler) hostAllowed(value string) bool {
	host := requestHostname(value)
	if host == h.expectedHost {
		return true
	}
	switch host {
	case "127.0.0.1", "localhost", "::1", "[::1]":
		return true
	default:
		return false
	}
}

func requestHostname(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if strings.HasPrefix(value, "[") {
		if end := strings.Index(value, "]"); end > 0 {
			return strings.ToLower(value[:end+1])
		}
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		return strings.ToLower(host)
	}
	return strings.ToLower(value)
}

func reply(w http.ResponseWriter, status int, value string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": value})
}

func Run(ctx context.Context, c Config, ready func(net.Addr, string)) error {
	if err := c.Validate(); err != nil {
		return err
	}
	handler, err := NewHandler(c)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", strings.TrimSpace(c.Listen))
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       30 * time.Second,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	if ready != nil {
		ready(listener.Addr(), strings.ToLower(strings.TrimSpace(c.Host)))
	}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()

	select {
	case err := <-served:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-served; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
