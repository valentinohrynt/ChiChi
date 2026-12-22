package gateways

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// ProbeResult reports the outcome of a non-destructive connectivity check.
// Supported is false when the gateway does not expose a reliable automated
// check; callers must not treat that as verified.
type ProbeResult struct {
	Supported bool
	OK        bool
	Kind      string
	Message   string
}

func probeClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirect denied")
		},
	}
}

// Probe checks gateway reachability and authentication without sending any
// customer or test message. It is used by the guided channel connection flow.
func (c Connection) Probe(ctx context.Context) ProbeResult {
	if err := c.Validate("probe"); err != nil {
		return ProbeResult{Supported: true, Kind: "invalid", Message: "Some connection details are missing or invalid."}
	}
	switch c.Type {
	case "telegram":
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, telegramBase(c)+"/bot"+c.Token+"/getMe", nil)
		if err != nil {
			return ProbeResult{Supported: true, Kind: "invalid", Message: "The Telegram bot token is invalid."}
		}
		req.Header.Set("Accept", "application/json")
		res, err := telegramClient(10 * time.Second).Do(req)
		if err != nil {
			return ProbeResult{Supported: true, Kind: "timeout", Message: "Telegram did not respond. Check your internet connection and try again."}
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 65536))
		if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusNotFound {
			return ProbeResult{Supported: true, Kind: "auth", Message: "Telegram rejected the bot token."}
		}
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return ProbeResult{Supported: true, Kind: "failed", Message: "Telegram returned an unexpected response."}
		}
		var body struct {
			OK     bool `json:"ok"`
			Result struct {
				Username string `json:"username"`
			} `json:"result"`
		}
		if json.Unmarshal(raw, &body) != nil || !body.OK {
			return ProbeResult{Supported: true, Kind: "auth", Message: "Telegram did not accept the bot token."}
		}
		return ProbeResult{Supported: true, OK: true, Kind: "connected", Message: "Telegram bot token verified."}
	case "gowa":
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.URL, "/")+"/devices", nil)
		if err != nil {
			return ProbeResult{Supported: true, Kind: "invalid", Message: "The GOWA address is invalid."}
		}
		if c.Auth == "basic" {
			req.SetBasicAuth(c.Username, c.Password)
		} else if c.Auth == "bearer" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		req.Header.Set("Accept", "application/json")
		if c.Device != "" {
			req.Header.Set("X-Device-Id", c.Device)
		}
		res, err := probeClient().Do(req)
		if err != nil {
			return ProbeResult{Supported: true, Kind: "timeout", Message: "GOWA did not respond. Check that the GOWA service is running and reachable."}
		}
		defer res.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 65536))
		if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
			return ProbeResult{Supported: true, Kind: "auth", Message: "GOWA rejected the username or password."}
		}
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return ProbeResult{Supported: true, Kind: "failed", Message: "GOWA returned an unexpected response. Check the gateway URL and version."}
		}
		return ProbeResult{Supported: true, OK: true, Kind: "connected", Message: "GOWA service reached and credentials accepted."}
	case "gramrift":
		return ProbeResult{Supported: false, Kind: "verification_required", Message: "GramRift does not provide a reliable connection test endpoint. Verify the profile in GramRift and send a test message from an allowlisted account."}
	case "email":
		return ProbeResult{Supported: false, Kind: "verification_required", Message: "Email delivery depends on your provider. Send a signed test webhook from your email provider and verify a sandbox message."}
	default:
		return ProbeResult{Supported: false, Kind: "verification_required", Message: "This channel type does not support automatic connection testing."}
	}
}
