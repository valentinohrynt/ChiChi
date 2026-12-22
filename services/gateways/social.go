package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

type Comment struct {
	ID       string `json:"id"`
	PostID   string `json:"post_id"`
	From     string `json:"from"`
	Body     string `json:"body"`
	IsFromMe *bool  `json:"is_from_me"`
}

func (c Connection) NormalizeComment(e Envelope) (Comment, error) {
	var p Comment
	if !c.Enabled || c.Type != "generic" || c.Social == nil || !c.Social.Comments || e.Event != "comment" || e.DeviceID != c.Account || json.Unmarshal(e.Payload, &p) != nil || p.IsFromMe == nil || *p.IsFromMe || !ValidRemoteID(p.ID) || !ValidRemoteID(p.PostID) || !ValidRemoteID(p.From) || !c.allows(p.From) || strings.TrimSpace(p.Body) == "" || len([]rune(p.Body)) > 4000 {
		return Comment{}, errors.New("comment not accepted")
	}
	return p, nil
}
func (c Connection) SocialPath(kind string) string {
	if !c.Enabled || c.Type != "generic" || c.Social == nil {
		return ""
	}
	if kind == "publish" {
		return c.Social.PublishPath
	}
	if kind == "reply" {
		return c.Social.ReplyPath
	}
	return ""
}
func (c Connection) SendSocial(ctx context.Context, kind, id, text, comment, post string) Delivery {
	endpoint := c.SocialPath(kind)
	reject := Delivery{State: "rejected"}
	unknown := Delivery{State: "unknown"}
	if !OutboundAuthorized(ctx) {
		blockedOutbound(ctx, "SendSocial")
		return reject
	}
	if !pathPattern.MatchString(endpoint) || strings.TrimSpace(text) == "" || len([]rune(text)) > 4000 {
		return reject
	}
	payload := map[string]string{"account_id": c.Account, "text": text}
	if kind == "reply" {
		if !ValidRemoteID(comment) || !ValidRemoteID(post) {
			return reject
		}
		payload["comment_id"] = comment
		payload["post_id"] = post
	}
	raw, _ := json.Marshal(payload)
	req, e := http.NewRequestWithContext(ctx, "POST", c.RemoteURL()+endpoint, bytes.NewReader(raw))
	if e != nil {
		return reject
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", id)
	if c.Auth == "basic" {
		req.SetBasicAuth(c.Username, c.Password)
	} else if c.Auth == "bearer" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect denied") }}
	res, e := client.Do(req)
	if e != nil {
		return unknown
	}
	defer res.Body.Close()
	data, e := io.ReadAll(io.LimitReader(res.Body, 65537))
	if e != nil || len(data) > 65536 {
		return unknown
	}
	var out struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if json.Unmarshal(data, &out) != nil {
		return unknown
	}
	if (res.StatusCode == 200 || res.StatusCode == 201) && out.Status == "confirmed" && ValidRemoteID(out.ID) {
		return Delivery{State: "sent", RemoteID: out.ID}
	}
	if (res.StatusCode == 400 || res.StatusCode == 422) && out.Status == "rejected" && out.ID == "" {
		return reject
	}
	return unknown
}
