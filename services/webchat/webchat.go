// Package webchat implements an embeddable, origin-restricted website live
// chat backend with resumable anonymous/authenticated sessions, attachments
// and operator handoff state.
package webchat

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"app/services/gateways"
	"app/services/runtimeoptions"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

type Config struct {
	Workspace      string
	AllowedOrigins []string
	IdentitySecret string
	SessionTTL     time.Duration
}

func ConfigFromEnv() Config {
	origins := []string{}
	for _, raw := range strings.Split(runtimeoptions.Get("CHICHI_WEB_CHAT_ORIGINS"), ",") {
		if normalized, err := NormalizeOrigin(raw); err == nil {
			origins = append(origins, normalized)
		}
	}
	return Config{
		Workspace: "default", AllowedOrigins: origins,
		IdentitySecret: runtimeoptions.Get("CHICHI_WEB_CHAT_IDENTITY_SECRET"),
		SessionTTL:     24 * time.Hour,
	}
}

func NormalizeOrigin(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" || len(raw) > 256 {
		return "", errors.New("origin required")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", errors.New("invalid origin")
	}
	host := strings.ToLower(u.Hostname())
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", errors.New("origin must use HTTPS (HTTP allowed only for localhost)")
	}
	port := u.Port()
	if port == "" || (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		// Validate numeric port via ParsePort-like check.
		for _, r := range port {
			if r < '0' || r > '9' {
				return "", errors.New("invalid origin port")
			}
		}
		return u.Scheme + "://" + host + ":" + port, nil
	}
	return u.Scheme + "://" + host, nil
}

func (c Config) allowsOrigin(origin string) bool {
	normalized, err := NormalizeOrigin(origin)
	if err != nil {
		return false
	}
	for _, allowed := range c.AllowedOrigins {
		if allowed == normalized {
			return true
		}
	}
	return false
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func randomToken(bytesCount int) (string, error) {
	b := make([]byte, bytesCount)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func randomID() (string, error) { return randomToken(16) }

type Session struct {
	ID              string    `json:"id"`
	Workspace       string    `json:"workspace"`
	Origin          string    `json:"origin"`
	ConversationID  string    `json:"conversation_id"`
	Status          string    `json:"status"`
	AuthenticatedAs string    `json:"authenticated_as,omitempty"`
	ExpiresAt       time.Time `json:"expires_at"`
	CreatedAt       time.Time `json:"created_at"`
	LastSeenAt      time.Time `json:"last_seen_at"`
}

// SignIdentity is used by a trusted host backend to assert an authenticated
// visitor subject to the widget session endpoint.
func SignIdentity(secret, subject, visitorID string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(subject + "|" + visitorID))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func CreateSession(ctx context.Context, cfg Config, origin, visitorID, subject, signature string) (string, Session, error) {
	var session Session
	if !cfg.allowsOrigin(origin) {
		return "", session, errors.New("origin not allowed")
	}
	normalizedOrigin, _ := NormalizeOrigin(origin)
	if visitorID != "" && len(visitorID) > 128 {
		return "", session, errors.New("invalid visitor ID")
	}
	if len(subject) > 128 {
		return "", session, errors.New("invalid subject")
	}
	if subject != "" {
		if len(cfg.IdentitySecret) < 32 {
			return "", session, errors.New("authenticated webchat identity is not configured")
		}
		expected := SignIdentity(cfg.IdentitySecret, subject, visitorID)
		if len(signature) > 128 || subtle.ConstantTimeCompare([]byte(signature), []byte(expected)) != 1 {
			return "", session, errors.New("invalid visitor identity signature")
		}
	}
	workspace := cfg.Workspace
	if workspace == "" {
		workspace = "default"
	}
	ttl := cfg.SessionTTL
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if ttl < 5*time.Minute || ttl > 7*24*time.Hour {
		return "", session, errors.New("invalid webchat session TTL")
	}
	token, err := randomToken(32)
	if err != nil {
		return "", session, err
	}
	id, err := randomID()
	if err != nil {
		return "", session, err
	}
	conversationID, err := randomID()
	if err != nil {
		return "", session, err
	}
	now := time.Now().UTC()
	var visitorHash any
	if visitorID != "" {
		visitorHash = digest(visitorID)
		count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_webchat_sessions where workspace=? and visitor_hash=? and expires_at>?", workspace, visitorHash, now)
		if err != nil {
			return "", session, err
		}
		if count >= 20 {
			return "", session, errors.New("too many active webchat sessions")
		}
	}
	var subjectValue any
	if subject != "" {
		subjectValue = subject
	}
	expires := now.Add(ttl)
	if _, err := db.Exec(ctx, "insert into chichi_webchat_sessions (id,workspace,token_hash,visitor_hash,origin,conversation_id,status,subject,expires_at,last_seen_at,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?)",
		id, workspace, digest(token), visitorHash, normalizedOrigin, conversationID, "active", subjectValue, expires, now, now, now); err != nil {
		return "", session, err
	}
	session = Session{ID: id, Workspace: workspace, Origin: normalizedOrigin, ConversationID: conversationID, Status: "active", AuthenticatedAs: subject, ExpiresAt: expires, CreatedAt: now, LastSeenAt: now}
	return token, session, nil
}

type sessionRow struct {
	ID             string    `db:"id"`
	Workspace      string    `db:"workspace"`
	Origin         string    `db:"origin"`
	ConversationID string    `db:"conversation_id"`
	Status         string    `db:"status"`
	Subject        *string   `db:"subject"`
	ExpiresAt      time.Time `db:"expires_at"`
	CreatedAt      time.Time `db:"created_at"`
	LastSeenAt     time.Time `db:"last_seen_at"`
}

func sessionFromRow(row sessionRow) Session {
	session := Session{ID: row.ID, Workspace: row.Workspace, Origin: row.Origin, ConversationID: row.ConversationID, Status: row.Status, ExpiresAt: row.ExpiresAt, CreatedAt: row.CreatedAt, LastSeenAt: row.LastSeenAt}
	if row.Subject != nil {
		session.AuthenticatedAs = *row.Subject
	}
	return session
}

func Authenticate(ctx context.Context, token string) (Session, error) {
	if len(token) < 20 || len(token) > 128 || strings.ContainsAny(token, " \t\r\n") {
		return Session{}, errors.New("invalid webchat token")
	}
	row, err := db.SelectOne[sessionRow](ctx, "select id,workspace,origin,conversation_id,status,subject,expires_at,created_at,last_seen_at from chichi_webchat_sessions where token_hash=?", digest(token))
	if err != nil {
		return Session{}, errors.New("webchat session unavailable")
	}
	if !time.Now().UTC().Before(row.ExpiresAt) {
		return Session{}, errors.New("webchat session expired")
	}
	_, _ = db.Exec(ctx, "update chichi_webchat_sessions set last_seen_at=? where id=?", time.Now().UTC(), row.ID)
	return sessionFromRow(row), nil
}

type AttachmentInput struct {
	Name       string `json:"name"`
	MIME       string `json:"mime,omitempty"`
	Kind       string `json:"kind"`
	DataBase64 string `json:"data_base64"`
}

type Attachment struct {
	Name       string `json:"name"`
	MIME       string `json:"mime"`
	Kind       string `json:"kind"`
	DataBase64 string `json:"data_base64"`
}

// ValidateAttachmentInput enforces kind-specific content checks, size limits
// and safe filenames.
func ValidateAttachmentInput(input *AttachmentInput) (*Attachment, error) {
	if input == nil {
		return nil, nil
	}
	if input.Kind != "image" && input.Kind != "document" && input.Kind != "audio" {
		return nil, errors.New("unsupported webchat attachment kind")
	}
	if len(input.DataBase64) > 7*1024*1024 {
		return nil, errors.New("attachment too large")
	}
	raw, err := base64.StdEncoding.DecodeString(input.DataBase64)
	if err != nil {
		return nil, errors.New("invalid attachment encoding")
	}
	validated, err := gateways.ValidateAttachment(raw, input.Kind)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(strings.NewReplacer("\\", "_", "/", "_", "\r", "", "\n", "", "\x00", "").Replace(input.Name))
	if name == "" {
		name = "attachment"
	}
	if len(name) > 120 {
		name = name[:120]
	}
	return &Attachment{Name: name, MIME: validated.MIME, Kind: validated.Kind, DataBase64: base64.StdEncoding.EncodeToString(validated.Bytes)}, nil
}

type Message struct {
	ID             int64       `json:"id"`
	ConversationID string      `json:"conversation_id"`
	Role           string      `json:"role"`
	Content        string      `json:"content"`
	Attachment     *Attachment `json:"attachment,omitempty"`
	CreatedAt      time.Time   `json:"created_at"`
}

type messagePayload struct {
	Content    string      `json:"content"`
	Attachment *Attachment `json:"attachment,omitempty"`
}

func validRole(role string) bool {
	switch role {
	case "visitor", "agent", "operator", "system":
		return true
	default:
		return false
	}
}

func storeMessage(ctx context.Context, workspace, conversationID, role, content string, attachment *Attachment) (Message, error) {
	var message Message
	if strings.TrimSpace(workspace) == "" || len(workspace) > 64 || len(conversationID) == 0 || len(conversationID) > 64 || !validRole(role) || len(content) > 16000 || len([]rune(content)) > 4000 {
		return message, errors.New("invalid webchat message")
	}
	if attachment != nil && len(attachment.DataBase64) > 7*1024*1024 {
		return message, errors.New("attachment too large")
	}
	raw, err := json.Marshal(messagePayload{Content: content, Attachment: attachment})
	if err != nil || len(raw) > 8*1024*1024 {
		return message, errors.New("webchat message too large")
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return message, err
	}
	now := time.Now().UTC()
	id, err := db.Table("chichi_webchat_messages").InsertGetID(ctx, db.Values{
		"workspace": workspace, "conversation_id": conversationID, "role": role,
		"ciphertext": sealed, "created_at": now,
	})
	if err != nil {
		return message, err
	}
	message = Message{ID: id, ConversationID: conversationID, Role: role, Content: content, Attachment: attachment, CreatedAt: now}
	return message, nil
}

func SendVisitorMessage(ctx context.Context, cfg Config, token, origin, text string, input *AttachmentInput) (Message, Session, error) {
	session, err := Authenticate(ctx, token)
	if err != nil {
		return Message{}, session, err
	}
	normalizedOrigin, err := NormalizeOrigin(origin)
	if err != nil || normalizedOrigin != session.Origin {
		return Message{}, session, errors.New("origin mismatch")
	}
	if session.Status == "closed" {
		return Message{}, session, errors.New("conversation closed")
	}
	text = strings.TrimSpace(text)
	if text == "" && input == nil {
		return Message{}, session, errors.New("message empty")
	}
	if len([]rune(text)) > 4000 {
		return Message{}, session, errors.New("message too long")
	}
	attachment, err := ValidateAttachmentInput(input)
	if err != nil {
		return Message{}, session, err
	}
	message, err := storeMessage(ctx, session.Workspace, session.ConversationID, "visitor", text, attachment)
	return message, session, err
}

func AppendMessage(ctx context.Context, workspace, conversationID, role, content string, attachment *Attachment) (Message, error) {
	if workspace == "" {
		workspace = "default"
	}
	if attachment != nil {
		validated, err := ValidateAttachmentInput(&AttachmentInput{Name: attachment.Name, MIME: attachment.MIME, Kind: attachment.Kind, DataBase64: attachment.DataBase64})
		if err != nil {
			return Message{}, err
		}
		attachment = validated
	}
	return storeMessage(ctx, workspace, conversationID, role, content, attachment)
}

func ListMessages(ctx context.Context, workspace, conversationID string, afterID int64, limit int) ([]Message, error) {
	if workspace == "" || len(conversationID) == 0 || len(conversationID) > 64 || afterID < 0 {
		return nil, errors.New("invalid message query")
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := db.Select[struct {
		ID         int64     `db:"id"`
		Ciphertext string    `db:"ciphertext"`
		Role       string    `db:"role"`
		CreatedAt  time.Time `db:"created_at"`
	}](ctx, "select id,ciphertext,role,created_at from chichi_webchat_messages where workspace=? and conversation_id=? and id>? order by id asc limit ?", workspace, conversationID, afterID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Message, 0, len(rows))
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		var payload messagePayload
		if err := json.Unmarshal([]byte(raw), &payload); err != nil {
			return nil, errors.New("webchat message corrupted")
		}
		out = append(out, Message{ID: row.ID, ConversationID: conversationID, Role: row.Role, Content: payload.Content, Attachment: payload.Attachment, CreatedAt: row.CreatedAt})
	}
	return out, nil
}

func ListSessions(ctx context.Context, workspace string, limit int) ([]Session, error) {
	if workspace == "" {
		workspace = "default"
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := db.Select[sessionRow](ctx, "select id,workspace,origin,conversation_id,status,subject,expires_at,created_at,last_seen_at from chichi_webchat_sessions where workspace=? order by last_seen_at desc limit ?", workspace, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Session, 0, len(rows))
	for _, row := range rows {
		out = append(out, sessionFromRow(row))
	}
	return out, nil
}

func SetStatus(ctx context.Context, workspace, conversationID, status string) error {
	if workspace == "" || len(conversationID) == 0 || (status != "active" && status != "human_pending" && status != "closed") {
		return errors.New("invalid webchat status update")
	}
	res, err := db.Exec(ctx, "update chichi_webchat_sessions set status=?,updated_at=? where workspace=? and conversation_id=?", status, time.Now().UTC(), workspace, conversationID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("webchat conversation not found")
	}
	return nil
}

func SessionForConversation(ctx context.Context, workspace, conversationID string) (Session, error) {
	row, err := db.SelectOne[sessionRow](ctx, "select id,workspace,origin,conversation_id,status,subject,expires_at,created_at,last_seen_at from chichi_webchat_sessions where workspace=? and conversation_id=?", workspace, conversationID)
	if err != nil {
		return Session{}, err
	}
	return sessionFromRow(row), nil
}

var conversationPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func ValidConversationID(id string) bool { return conversationPattern.MatchString(id) }
