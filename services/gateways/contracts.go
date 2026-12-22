package gateways

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

type SocialConfig struct {
	Comments    bool   `json:"comments"`
	PublishPath string `json:"publish_path"`
	ReplyPath   string `json:"reply_path"`
}
type Connection struct {
	Social            *SocialConfig     `json:"social"`
	Type              string            `json:"type"`
	Enabled           bool              `json:"enabled"`
	URL               string            `json:"url"`
	Account           string            `json:"account"`
	Device            string            `json:"device"`
	Profile           string            `json:"profile"`
	Secret            string            `json:"secret"`
	Auth              string            `json:"auth"`
	Username          string            `json:"username"`
	Password          string            `json:"password"`
	Token             string            `json:"token"`
	AllowAll          bool              `json:"allow_all"`
	SendPath          string            `json:"send_path"`
	IDPath            string            `json:"id_path"`
	StatusPath        string            `json:"status_path"`
	StatusValue       any               `json:"status_value"`
	Fields            map[string]string `json:"fields"`
	ObserveReceipts   bool              `json:"observe_receipts"`
	ObserveChanges    bool              `json:"observe_changes"`
	InboundMedia      bool              `json:"inbound_media"`
	InboundAudio      bool              `json:"inbound_audio"`
	InboundVideo      bool              `json:"inbound_video"`
	OutboundAudio     bool              `json:"outbound_audio"`
	OperatorPreview   bool              `json:"operator_preview"`
	OperatorMedia     bool              `json:"operator_media"`
	OperatorActions   bool              `json:"operator_actions"`
	AutoRead          bool              `json:"auto_read"`
	AutoTyping        bool              `json:"auto_typing"`
	ActivePresence    bool              `json:"active_presence"`
	ExperimentalMedia bool              `json:"allow_experimental_media"`
	MediaDownloadPath string            `json:"media_download_path"`
	Allowed           []string          `json:"allowed"`
	Blocked           []string          `json:"blocked"`
}
type Envelope struct {
	Event     string          `json:"event"`
	DeviceID  string          `json:"device_id"`
	SessionID string          `json:"session_id"`
	ProfileID string          `json:"profile_id"`
	Payload   json.RawMessage `json:"payload"`
}
type Message struct{ Account, Device, Chat, Target, Sender, ID, Text, QuoteID, MediaKind, AttachmentID string }
type payload struct {
	ID               string `json:"id"`
	ChatID           string `json:"chat_id"`
	ThreadID         string `json:"thread_id"`
	From             string `json:"from"`
	Body             string `json:"body"`
	IsFromMe         *bool  `json:"is_from_me"`
	IsGroup          bool   `json:"is_group"`
	Recovered        bool   `json:"recovered"`
	Source           string `json:"source"`
	ViewOnce         bool   `json:"view_once"`
	Ephemeral        bool   `json:"ephemeral"`
	ReplyToMessageID string `json:"reply_to_message_id"`
	RepliedToID      string `json:"replied_to_id"`
	ReplyTo          struct {
		MessageID string `json:"message_id"`
		ID        string `json:"id"`
	} `json:"reply_to"`
	Type string `json:"type"`
}

var (
	idPattern      = regexp.MustCompile("^[!-~]{1,191}$")
	connPattern    = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,63}$")
	numeric        = regexp.MustCompile("^[0-9]{1,191}$")
	jid            = regexp.MustCompile("^[0-9]+@(s[.]whatsapp[.]net|lid)$")
	profilePattern = regexp.MustCompile("^[a-zA-Z0-9_-]{1,191}$")
)

func (c Connection) Validate(id string) error {
	if !connPattern.MatchString(id) || !idPattern.MatchString(c.Account) || len(c.Secret) < 32 || len(c.Secret) > 1024 {
		return errors.New("invalid gateway ID, account or secret")
	}
	if c.Type == "telegram" {
		if c.URL != "" && c.URL != "https://api.telegram.org" {
			return errors.New("Telegram gateway uses the fixed official HTTPS API")
		}
		if !regexp.MustCompile(`^[0-9]{4,20}:[A-Za-z0-9_-]{20,256}$`).MatchString(c.Token) {
			return errors.New("invalid Telegram bot token")
		}
		if c.Auth != "" && c.Auth != "none" {
			return errors.New("Telegram does not use gateway basic/bearer auth")
		}
		if c.Device != "" || c.Profile != "" || c.Social != nil || c.MediaDownloadPath != "" {
			return errors.New("Telegram cannot use GOWA/GramRift/generic-only options")
		}
		if c.AllowAll {
			return errors.New("Telegram requires an explicit sender allowlist")
		}
		for _, sender := range c.Allowed {
			if !numeric.MatchString(sender) {
				return errors.New("Telegram allowlist must contain numeric user IDs")
			}
		}
		for _, sender := range c.Blocked {
			if !numeric.MatchString(sender) {
				return errors.New("Telegram blocklist must contain numeric user IDs")
			}
		}
	} else {
		u, e := url.Parse(c.URL)
		if e != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("invalid gateway URL")
		}
	}
	if c.Type == "email" {
		if !validEmailAddress(c.Account) || c.AllowAll || len(c.Allowed) == 0 || c.Device != "" || c.Profile != "" || c.Social != nil || c.MediaDownloadPath != "" || c.InboundMedia || c.InboundAudio || c.InboundVideo {
			return errors.New("invalid email gateway configuration")
		}
		if c.Auth != "bearer" && c.Auth != "none" {
			return errors.New("email gateway requires bearer or none authentication")
		}
		if c.SendPath != "" && !pathPattern.MatchString(c.SendPath) {
			return errors.New("invalid email send path")
		}
		for _, address := range append(append([]string{}, c.Allowed...), c.Blocked...) {
			if !validEmailAddress(address) {
				return errors.New("email allowlist must contain email addresses")
			}
		}
	}
	if c.Type != "gowa" && c.Type != "gramrift" && c.Type != "generic" && c.Type != "telegram" && c.Type != "email" {
		return errors.New("gateway adapter not migrated")
	}
	switch c.Auth {
	case "basic":
		if c.Username == "" || c.Password == "" {
			return errors.New("missing basic credentials")
		}
	case "bearer":
		if c.Token == "" {
			return errors.New("missing bearer token")
		}
	case "none", "":
	default:
		return errors.New("unsupported authentication")
	}
	if c.Type == "gramrift" && (c.Auth != "bearer" || !numeric.MatchString(c.Account) || !profilePattern.MatchString(fallback(c.Profile, "default"))) {
		return errors.New("GramRift requires a numeric account and scoped bearer key")
	}
	if c.Type == "generic" {
		if !pathPattern.MatchString(c.SendPath) || !fieldPath.MatchString(c.IDPath) || (c.StatusPath != "" && !fieldPath.MatchString(c.StatusPath)) {
			return errors.New("invalid generic delivery contract")
		}
		if _, err := c.genericFields(); err != nil {
			return err
		}
	}
	if (c.AutoRead || c.AutoTyping || c.ActivePresence) && c.Type != "gowa" {
		return errors.New("automatic activity actions require GOWA; GramRift scoped keys do not authorize these actions")
	}
	if c.ActivePresence && c.Device == "" {
		return errors.New("activity presence requires an explicitly pinned GOWA device")
	}
	if c.Social != nil && (c.Type != "generic" || (c.Social.PublishPath != "" && !pathPattern.MatchString(c.Social.PublishPath)) || (c.Social.ReplyPath != "" && !pathPattern.MatchString(c.Social.ReplyPath))) {
		return errors.New("invalid social contract")
	}
	if c.MediaDownloadPath != "" && (c.Type != "generic" || !pathPattern.MatchString(c.MediaDownloadPath)) {
		return errors.New("invalid media download path")
	}
	if c.Device != "" && !idPattern.MatchString(c.Device) {
		return errors.New("invalid device")
	}
	if len(c.Allowed) > 1000 || len(c.Blocked) > 1000 {
		return errors.New("too many sender IDs")
	}
	if c.OutboundAudio {
		switch c.Type {
		case "gowa", "telegram":
		case "gramrift":
			if !c.ExperimentalMedia {
				return errors.New("GramRift outbound audio requires allow_experimental_media")
			}
		default:
			return errors.New("outbound audio is only supported by WhatsApp, Instagram or Telegram gateways")
		}
	}
	return nil
}
func fallback(v, f string) string {
	if v != "" {
		return v
	}
	return f
}
func Verify(secret, signature string, body []byte) bool {
	if len(secret) < 32 || len(signature) != 71 || !strings.HasPrefix(signature, "sha256=") {
		return false
	}
	got, err := hex.DecodeString(signature[7:])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(mac.Sum(nil), got)
}
func Decode(body []byte) (Envelope, error) {
	var e Envelope
	if len(body) > 65536 || !utf8.Valid(body) {
		return e, errors.New("invalid envelope")
	}
	err := json.Unmarshal(body, &e)
	if err != nil || e.Event == "" {
		return e, errors.New("invalid envelope")
	}
	return e, nil
}
func (c Connection) allows(sender string) bool {
	if c.Type == "email" {
		sender = strings.ToLower(strings.TrimSpace(sender))
	}
	ids := []string{sender}
	if c.Type == "gowa" && strings.HasSuffix(sender, "@s.whatsapp.net") {
		ids = append(ids, strings.SplitN(sender, "@", 2)[0])
	}
	for _, s := range c.Blocked {
		for _, id := range ids {
			if s == id || c.Type == "email" && strings.EqualFold(s, id) {
				return false
			}
		}
	}
	if c.AllowAll && c.SupportsAllowAll() {
		return true
	}
	for _, s := range c.Allowed {
		for _, id := range ids {
			if s == id || c.Type == "email" && strings.EqualFold(s, id) {
				return true
			}
		}
	}
	return false
}

// SupportsAllowAll reports channels where the operator can turn the sender
// allowlist off and accept all direct customers.
func (c Connection) SupportsAllowAll() bool {
	return c.Type == "gowa" || c.Type == "gramrift"
}

// InboundSenderPolicyConfigured reports whether direct inbound messages have an accepted sender policy.
// WhatsApp and Instagram support either an explicit allowlist or the allow-all toggle; other gateways require an explicit allowlist.
func (c Connection) InboundSenderPolicyConfigured() bool {
	if c.AllowAll && c.SupportsAllowAll() {
		return true
	}
	return len(c.Allowed) > 0
}
func NormalizeText(c Connection, e Envelope) (Message, error) {
	var m Message
	if !c.Enabled || e.Event != "message" || e.DeviceID != c.Account {
		return m, errors.New("event or account not accepted")
	}
	var p payload
	if err := json.Unmarshal(e.Payload, &p); err != nil {
		return m, errors.New("invalid payload")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(e.Payload, &raw); err != nil {
		return m, errors.New("invalid payload")
	}
	if p.IsFromMe == nil || *p.IsFromMe || p.IsGroup || p.Recovered || p.Source == "history_recovery" || p.ViewOnce || p.Ephemeral {
		return m, errors.New("not a fresh inbound direct message")
	}
	kind, attachment, err := c.mediaEnvelope(raw, p.Type)
	if err != nil {
		return m, err
	}
	text := strings.TrimSpace(p.Body)
	if text == "" && kind != "" {
		text = "[Customer sent an attachment without a caption]"
	}
	if text == "" || utf8.RuneCountInString(text) > 2000 {
		return m, errors.New("invalid text")
	}
	for _, id := range []string{e.DeviceID, p.ID, p.ChatID, p.From} {
		if !idPattern.MatchString(id) {
			return m, errors.New("invalid message identifiers")
		}
	}
	m = Message{Account: e.DeviceID, Chat: p.ChatID, Sender: p.From, ID: p.ID, Text: text, MediaKind: kind, AttachmentID: attachment}
	switch c.Type {
	case "gowa":
		if !jid.MatchString(p.ChatID) || p.ChatID != p.From {
			return Message{}, errors.New("not a direct WhatsApp conversation")
		}
		m.Device = fallback(c.Device, fallback(e.SessionID, e.DeviceID))
		m.Target = p.ChatID
	case "gramrift":
		profile := fallback(c.Profile, "default")
		if e.ProfileID != "" && e.ProfileID != profile {
			return Message{}, errors.New("profile mismatch")
		}
		m.Device = profile
		m.Target = fallback(p.ThreadID, p.ChatID)
		if !numeric.MatchString(p.ChatID) || !numeric.MatchString(p.From) || !numeric.MatchString(m.Target) {
			return Message{}, errors.New("invalid Instagram conversation")
		}
	case "generic":
		m.Device = fallback(e.SessionID, e.DeviceID)
		m.Target = p.ChatID
	default:
		return Message{}, errors.New("unsupported adapter")
	}
	if !idPattern.MatchString(m.Device) || !c.allows(m.Sender) {
		return Message{}, errors.New("sender or device not allowed")
	}
	for _, q := range []string{p.RepliedToID, p.ReplyToMessageID, p.ReplyTo.MessageID, p.ReplyTo.ID} {
		if idPattern.MatchString(q) {
			m.QuoteID = q
			break
		}
	}
	return m, nil
}
func (m Message) Keys(gateway string) (scope, event string) {
	h := func(values ...string) string {
		b, _ := json.Marshal(values)
		s := sha256.Sum256(b)
		return hex.EncodeToString(s[:])
	}
	return h(gateway, m.Account, m.Chat, m.Sender), h(gateway, m.Account, m.Chat, m.ID)
}
func ParseConnections(raw []byte) (map[string]Connection, error) {
	if len(raw) > 1024*1024 {
		return nil, errors.New("gateway config too large")
	}
	var c map[string]Connection
	if err := json.Unmarshal(raw, &c); err != nil || c == nil {
		return nil, errors.New("invalid gateway JSON object")
	}
	for id, v := range c {
		if v.Enabled {
			if err := v.Validate(id); err != nil {
				return nil, err
			}
		}
	}
	return c, nil
}

var pathPattern = regexp.MustCompile("^/([A-Za-z0-9_-]+/)*[A-Za-z0-9_-]+$")
var fieldPath = regexp.MustCompile("^[A-Za-z0-9_]+([.][A-Za-z0-9_]+)*$")
var fieldName = regexp.MustCompile("^[A-Za-z0-9_]{1,64}$")

func (c Connection) genericFields() (map[string]string, error) {
	out := map[string]string{"chat": "chat_id", "text": "message"}
	for k, v := range c.Fields {
		switch k {
		case "chat", "text", "reply", "account", "device":
		default:
			return nil, errors.New("invalid field mapping")
		}
		if !fieldName.MatchString(v) {
			return nil, errors.New("invalid field name")
		}
		out[k] = v
	}
	seen := map[string]bool{}
	for _, v := range out {
		if seen[v] {
			return nil, errors.New("duplicate field name")
		}
		seen[v] = true
	}
	return out, nil
}

func ChatKey(gateway, account, chat string) string {
	b, _ := json.Marshal([]string{gateway, account, chat})
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
func ValidRemoteID(id string) bool { return idPattern.MatchString(id) }
func ValidChat(kind, chat string) bool {
	if kind == "gowa" {
		return jid.MatchString(chat)
	}
	return kind == "gramrift" && numeric.MatchString(chat)
}

func present(v json.RawMessage) bool {
	s := strings.TrimSpace(string(v))
	return s != "" && s != "null" && s != "false" && s != "[]" && s != "{}" && s != "\"\""
}

var attachmentPattern = regexp.MustCompile("^[a-f0-9]{64}$")

func (c Connection) AllowsMedia(kind string) bool {
	if c.Type == "telegram" {
		switch kind {
		case "image", "document":
			return c.InboundMedia
		case "audio":
			return c.InboundAudio
		}
		return false
	}
	if c.Type == "gramrift" && !c.ExperimentalMedia {
		return false
	}
	if c.Type == "generic" {
		return c.InboundMedia && c.MediaDownloadPath != "" && (kind == "image" || kind == "document")
	}
	switch kind {
	case "image":
		return c.InboundMedia
	case "document":
		return c.Type == "gowa" && c.InboundMedia
	case "audio":
		return c.InboundAudio
	case "video":
		return c.InboundVideo && c.OperatorPreview
	}
	return false
}
func (c Connection) mediaEnvelope(raw map[string]json.RawMessage, typ string) (string, string, error) {
	for _, k := range []string{"interactive_reply", "selection", "sticker", "gif"} {
		if present(raw[k]) {
			return "", "", errors.New("unsupported event")
		}
	}
	if c.Type == "gramrift" {
		if present(raw["attachments"]) {
			var schema int
			var list []struct {
				ID          string `json:"id"`
				Type        string `json:"type"`
				DownloadURL string `json:"download_url"`
			}
			if json.Unmarshal(raw["schema_version"], &schema) != nil || schema != 2 || json.Unmarshal(raw["attachments"], &list) != nil || len(list) != 1 {
				return "", "", errors.New("invalid normalized attachment")
			}
			a := list[0]
			if a.Type != typ || !c.AllowsMedia(a.Type) || !attachmentPattern.MatchString(a.ID) || a.DownloadURL != "/media/"+a.ID {
				return "", "", errors.New("unsupported attachment")
			}
			return a.Type, a.ID, nil
		}
		for _, k := range []string{"image", "document", "audio", "video"} {
			if present(raw[k]) {
				return "", "", errors.New("legacy media unsupported")
			}
		}
	} else {
		if present(raw["attachments"]) {
			return "", "", errors.New("unsupported attachments")
		}
		kind := ""
		for _, k := range []string{"image", "document", "audio", "video"} {
			if present(raw[k]) {
				if kind != "" || !c.AllowsMedia(k) {
					return "", "", errors.New("unsupported media")
				}
				kind = k
			}
		}
		if kind != "" {
			return kind, "", nil
		}
	}
	if typ != "" && typ != "text" {
		return "", "", errors.New("non-text event")
	}
	return "", "", nil
}
