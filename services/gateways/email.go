package gateways

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var emailAddressPattern = regexp.MustCompile(`^[A-Za-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]{1,64}@[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$`)

func validEmailAddress(value string) bool {
	value = strings.TrimSpace(value)
	return len(value) <= 254 && emailAddressPattern.MatchString(value)
}

func normalizeEmailAddress(raw string) string {
	raw = strings.TrimSpace(raw)
	if start := strings.LastIndex(raw, "<"); start >= 0 {
		if end := strings.LastIndex(raw, ">"); end > start {
			raw = raw[start+1 : end]
		}
	}
	return strings.ToLower(strings.TrimSpace(raw))
}

type emailEnvelope struct {
	Event       string          `json:"event"`
	ID          string          `json:"id"`
	From        string          `json:"from"`
	To          string          `json:"to"`
	Subject     string          `json:"subject"`
	Text        string          `json:"text"`
	ThreadID    string          `json:"thread_id"`
	InReplyTo   string          `json:"in_reply_to"`
	References  []string        `json:"references"`
	Attachments json.RawMessage `json:"attachments"`
}

func hexEmailDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// NormalizeEmail validates a signed, normalized provider email webhook and
// maps it into the existing unified inbox message contract.
func NormalizeEmail(c Connection, body []byte) (Message, error) {
	var m Message
	if c.Type != "email" || !c.Enabled || len(body) == 0 || len(body) > 65536 || !utf8.Valid(body) {
		return m, errors.New("invalid email gateway or payload")
	}
	var envelope emailEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Event != "email" {
		return m, errors.New("invalid email event")
	}
	if len(envelope.Attachments) > 0 && string(envelope.Attachments) != "null" && string(envelope.Attachments) != "[]" {
		return m, errors.New("email attachments are not supported by this provider contract")
	}
	if !idPattern.MatchString(envelope.ID) {
		return m, errors.New("invalid email message ID")
	}
	from := normalizeEmailAddress(envelope.From)
	to := normalizeEmailAddress(envelope.To)
	if !validEmailAddress(from) || !validEmailAddress(to) || !strings.EqualFold(to, c.Account) || !c.allows(from) {
		return m, errors.New("email sender or recipient not allowed")
	}
	subject := strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(envelope.Subject))
	if len([]rune(subject)) > 500 {
		return m, errors.New("email subject too long")
	}
	text := strings.TrimSpace(envelope.Text)
	if text == "" && subject == "" {
		return m, errors.New("empty email")
	}
	if len([]rune(text)) > 8000 {
		return m, errors.New("email body too long")
	}
	thread := strings.TrimSpace(envelope.ThreadID)
	if thread == "" && strings.TrimSpace(envelope.InReplyTo) != "" {
		thread = "th-" + hexEmailDigest(strings.ToLower(strings.TrimSpace(envelope.InReplyTo)))[:32]
	}
	if thread == "" && len(envelope.References) > 0 {
		thread = "th-" + hexEmailDigest(strings.ToLower(strings.TrimSpace(envelope.References[0])))[:32]
	}
	if thread == "" {
		thread = "th-" + hexEmailDigest(from+"|"+strings.ToLower(subject)+"|"+strings.ToLower(c.Account))[:32]
	}
	if !idPattern.MatchString(thread) {
		thread = "th-" + hexEmailDigest(thread)[:32]
	}
	quoteID := ""
	if idPattern.MatchString(strings.TrimSpace(envelope.InReplyTo)) {
		quoteID = strings.TrimSpace(envelope.InReplyTo)
	}
	display := text
	if subject != "" {
		display = "Subject: " + subject + "\n\n" + text
	}
	if len([]rune(display)) > 8500 {
		display = string([]rune(display)[:8500])
	}
	m = Message{
		Account: c.Account, Device: "email", Chat: thread, Target: from, Sender: from,
		ID: envelope.ID, Text: display, QuoteID: quoteID,
	}
	if !c.AllowsMessage(m) {
		return Message{}, errors.New("email message rejected by gateway policy")
	}
	return m, nil
}

func (c Connection) sendEmail(ctx context.Context, m Message, answer string) Delivery {
	rejected := Delivery{State: "delivery_rejected"}
	unknown := Delivery{State: "delivery_unknown"}
	if !c.AllowsMessage(m) || strings.TrimSpace(answer) == "" || !utf8.ValidString(answer) {
		return rejected
	}
	endpoint := strings.TrimRight(c.URL, "/")
	if c.SendPath != "" {
		endpoint += c.SendPath
	} else {
		endpoint += "/send"
	}
	subject := "Re: ChiChi conversation"
	if strings.HasPrefix(m.Text, "Subject: ") {
		line := strings.SplitN(strings.TrimPrefix(m.Text, "Subject: "), "\n", 2)[0]
		if strings.TrimSpace(line) != "" {
			subject = "Re: " + strings.TrimSpace(line)
		}
	}
	if len([]rune(subject)) > 500 {
		subject = string([]rune(subject)[:500])
	}
	payload, err := json.Marshal(map[string]any{
		"from": c.Account, "to": m.Target, "subject": subject, "text": answer,
		"thread_id": m.Chat, "reply_to_message_id": m.ID, "account": m.Account,
	})
	if err != nil {
		return rejected
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return rejected
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Idempotency-Key", "email-"+hexEmailDigest(m.ID)[:40])
	if c.Auth == "bearer" && c.Token != "" {
		request.Header.Set("Authorization", "Bearer "+c.Token)
	}
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("redirect denied")
	}}
	response, err := client.Do(request)
	if err != nil {
		return unknown
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 65537))
	if err != nil || len(raw) > 65536 {
		return unknown
	}
	var parsed struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if json.Unmarshal(raw, &parsed) != nil {
		if response.StatusCode == 429 {
			return Delivery{State: "delivery_deferred"}
		}
		switch response.StatusCode {
		case 400, 401, 403, 404, 405, 409, 413, 415, 422:
			return rejected
		default:
			return unknown
		}
	}
	status := strings.ToLower(strings.TrimSpace(parsed.Status))
	if response.StatusCode >= 200 && response.StatusCode < 300 && idPattern.MatchString(parsed.ID) {
		switch status {
		case "failed", "rejected", "bounced":
			return rejected
		case "delivered", "sent", "accepted", "queued", "":
			if status == "delivered" || status == "sent" || status == "accepted" || status == "queued" {
				return Delivery{State: "sent", RemoteID: parsed.ID}
			}
			return unknown
		default:
			return unknown
		}
	}
	if parsed.ID != "" {
		return unknown
	}
	if response.StatusCode == 429 {
		return Delivery{State: "delivery_deferred"}
	}
	switch response.StatusCode {
	case 400, 401, 403, 404, 405, 409, 413, 415, 422:
		return rejected
	default:
		return unknown
	}
}
