package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (c Connection) CanAutoRead() bool   { return c.Enabled && c.Type == "gowa" && c.AutoRead }
func (c Connection) CanAutoTyping() bool { return c.Enabled && c.Type == "gowa" && c.AutoTyping }
func (c Connection) CanActivePresence() bool {
	return c.Enabled && c.Type == "gowa" && c.ActivePresence && c.Device != ""
}
func (c Connection) Activity(ctx context.Context, m Message, action string) bool {
	if !OutboundAuthorized(ctx) {
		blockedOutbound(ctx, "Activity")
		return false
	}
	if !c.AllowsMessage(m) {
		return false
	}
	endpoint := ""
	payload := map[string]string{"phone": m.Chat}
	switch action {
	case "read":
		if !c.CanAutoRead() || !ValidRemoteID(m.ID) {
			return false
		}
		endpoint = "/message/" + url.PathEscape(m.ID) + "/read"
	case "typing_start", "typing_stop":
		if !c.CanAutoTyping() {
			return false
		}
		endpoint = "/send/chat-presence"
		payload["action"] = strings.TrimPrefix(action, "typing_")
	case "available", "unavailable":
		if !c.CanActivePresence() {
			return false
		}
		endpoint = "/send/presence"
		payload = map[string]string{"type": action}
	default:
		return false
	}
	raw, _ := json.Marshal(payload)
	req, e := http.NewRequestWithContext(ctx, "POST", c.RemoteURL()+endpoint, bytes.NewReader(raw))
	if e != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Device-Id", m.Device)
	if c.Auth == "basic" {
		req.SetBasicAuth(c.Username, c.Password)
	} else if c.Auth == "bearer" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect denied") }}
	res, e := client.Do(req)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	data, e := io.ReadAll(io.LimitReader(res.Body, 65537))
	if e != nil || len(data) > 65536 || res.StatusCode != 200 {
		return false
	}
	var out struct{ Code string }
	return json.Unmarshal(data, &out) == nil && out.Code == "SUCCESS"
}
