package webchat

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"app/services"
	"app/services/agent"
	"app/services/gateways"
	"app/services/observability"
	webchatsvc "app/services/webchat"
)

//go:embed widget.js
var widgetJS []byte

type apiError struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func enabled(r *http.Request) bool {
	s := services.From(r.Context())
	return s.Features.WebChatEnabled && s.LiveEnabled
}

// cors validates the exact Origin allowlist and writes CORS headers. It
// returns false after writing an error when the origin is not allowed.
func cors(w http.ResponseWriter, r *http.Request, cfg webchatsvc.Config) bool {
	origin := r.Header.Get("Origin")
	normalized, err := webchatsvc.NormalizeOrigin(origin)
	allowed := false
	if err == nil {
		for _, candidate := range cfg.AllowedOrigins {
			if candidate == normalized {
				allowed = true
				break
			}
		}
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, apiError{Error: "origin not allowed"})
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Vary", "Origin")
	return true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON request")
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("trailing request content")
	}
	return nil
}

func bearer(r *http.Request) string {
	value := r.Header.Get("Authorization")
	if !strings.HasPrefix(value, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(value, "Bearer "))
}

// Widget serves the embeddable, dependency-free website chat widget.
func Widget(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(widgetJS)
}

// Session creates a resumable visitor session. The raw token is returned once
// and only its hash is stored.
func Session(w http.ResponseWriter, r *http.Request) {
	if !enabled(r) {
		writeJSON(w, http.StatusNotFound, apiError{Error: "web chat disabled"})
		return
	}
	cfg := webchatsvc.ConfigFromEnv()
	if r.Method == http.MethodOptions {
		cors(w, r, cfg)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, apiError{Error: "method not allowed"})
		return
	}
	if !cors(w, r, cfg) {
		return
	}
	var body struct {
		VisitorID string `json:"visitor_id"`
		Subject   string `json:"subject"`
		Signature string `json:"signature"`
	}
	if err := decodeJSON(w, r, &body, 8192); err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{Error: err.Error()})
		return
	}
	token, session, err := webchatsvc.CreateSession(r.Context(), cfg, r.Header.Get("Origin"), body.VisitorID, body.Subject, body.Signature)
	if err != nil {
		writeJSON(w, http.StatusForbidden, apiError{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "session": session})
}

// Messages handles visitor sends (POST) and polling reads (GET).
func Messages(w http.ResponseWriter, r *http.Request) {
	if !enabled(r) {
		writeJSON(w, http.StatusNotFound, apiError{Error: "web chat disabled"})
		return
	}
	cfg := webchatsvc.ConfigFromEnv()
	if r.Method == http.MethodOptions {
		cors(w, r, cfg)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !cors(w, r, cfg) {
		return
	}
	origin := r.Header.Get("Origin")
	token := bearer(r)
	if r.Method == http.MethodGet {
		session, err := webchatsvc.Authenticate(r.Context(), token)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, apiError{Error: "session expired or invalid"})
			return
		}
		normalized, err := webchatsvc.NormalizeOrigin(origin)
		if err != nil || normalized != session.Origin {
			writeJSON(w, http.StatusForbidden, apiError{Error: "origin mismatch"})
			return
		}
		afterID, _ := strconv.ParseInt(r.URL.Query().Get("after_id"), 10, 64)
		if afterID < 0 {
			afterID = 0
		}
		messages, err := webchatsvc.ListMessages(r.Context(), session.Workspace, session.ConversationID, afterID, 100)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, apiError{Error: "messages unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": session.Status, "session": session, "messages": messages})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, apiError{Error: "method not allowed"})
		return
	}
	var body struct {
		Text       string                      `json:"text"`
		Attachment *webchatsvc.AttachmentInput `json:"attachment,omitempty"`
	}
	if err := decodeJSON(w, r, &body, 8*1024*1024); err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{Error: err.Error()})
		return
	}
	visitorMessage, session, err := webchatsvc.SendVisitorMessage(r.Context(), cfg, token, origin, body.Text, body.Attachment)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "session") || strings.Contains(err.Error(), "origin") || strings.Contains(err.Error(), "token") {
			status = http.StatusUnauthorized
		}
		writeJSON(w, status, apiError{Error: err.Error()})
		return
	}
	if session.Status != "human_pending" {
		replyAndStore(r.Context(), session, visitorMessage)
		if updated, err := webchatsvc.SessionForConversation(r.Context(), session.Workspace, session.ConversationID); err == nil {
			session = updated
		}
	}
	messages, err := webchatsvc.ListMessages(r.Context(), session.Workspace, session.ConversationID, visitorMessage.ID-1, 100)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, apiError{Error: "messages unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": session.Status, "messages": messages})
}

func replyAndStore(ctx context.Context, session webchatsvc.Session, visitor webchatsvc.Message) {
	svc := services.From(ctx)
	traceID, idErr := observability.NewID()
	if idErr != nil || traceID == "" {
		traceID = fmt.Sprintf("wc-%d", time.Now().UnixNano())
	}
	runID, idErr := observability.NewID()
	if idErr != nil || runID == "" {
		runID = fmt.Sprintf("wcr-%d", time.Now().UnixNano())
	}
	incomingSpan := recordWebchatSpan(ctx, session.Workspace, traceID, runID, "", "gateway", "incoming_message", "completed", time.Now().UTC(), nil, map[string]any{"conversation_status": session.Status})
	ai, _, err := services.AIConfig(ctx)
	if err != nil {
		recordWebchatSpan(ctx, session.Workspace, traceID, runID, incomingSpan, "gateway", "webchat_reply", "failed", time.Now().UTC(), err, nil)
		_, _ = webchatsvc.AppendMessage(ctx, session.Workspace, session.ConversationID, "system", "The assistant is temporarily unavailable. Please try again later.", nil)
		return
	}
	if strings.TrimSpace(visitor.Content) == "" {
		_, _ = webchatsvc.AppendMessage(ctx, session.Workspace, session.ConversationID, "system", "Only text questions can be processed for this attachment. Please add a text description.", nil)
		return
	}
	historyMessages, _ := webchatsvc.ListMessages(ctx, session.Workspace, session.ConversationID, 0, 20)
	history := []agent.Turn{}
	for _, msg := range historyMessages {
		if msg.ID == visitor.ID || (msg.Role != "visitor" && msg.Role != "agent" && msg.Role != "operator") {
			continue
		}
		if msg.Role == "visitor" {
			history = append(history, agent.Turn{Customer: msg.Content, Assistant: ""})
		} else if len(history) > 0 && history[len(history)-1].Assistant == "" {
			history[len(history)-1].Assistant = msg.Content
		}
	}
	// Drop any dangling visitor turn before pairing.
	cleanHistory := []agent.Turn{}
	for _, turn := range history {
		if turn.Customer != "" && turn.Assistant != "" {
			cleanHistory = append(cleanHistory, turn)
		}
	}
	businessLanguage := ""
	if profile, _, err := services.LoadBusinessProfile(ctx); err == nil {
		businessLanguage = profile.Language
	}
	options := agent.RunOptions{Vector: svc.Vector, DefaultLanguage: businessLanguage, Embedding: agent.DocumentEmbedding{Key: svc.Vector.VoyageKey, Model: svc.Vector.Model}, Workspace: session.Workspace, SessionID: session.ConversationID, RunID: runID, TraceID: traceID, ParentSpanID: incomingSpan}
	if studio, rev, err := agent.LoadStudio(ctx); err == nil {
		options.AgentRevision = rev
		if runtime := studio.Select("webchat"); runtime != nil {
			options.Studio = runtime
		}
	}
	if visitor.Attachment != nil && (visitor.Attachment.Kind == "image" || visitor.Attachment.Kind == "document") {
		if raw, err := base64.StdEncoding.DecodeString(visitor.Attachment.DataBase64); err == nil {
			options.Attachments = []gateways.Attachment{{Kind: visitor.Attachment.Kind, MIME: visitor.Attachment.MIME, Bytes: raw}}
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, 65*time.Second)
	defer cancel()
	outcome, runErr := agent.RunDetailed(runCtx, ai, visitor.Content, cleanHistory, "", options)
	answer := outcome.Output
	if errors.Is(runErr, agent.ErrHumanHandoff) {
		recordWebchatSpan(ctx, session.Workspace, traceID, runID, incomingSpan, "human_approval", "human_handoff", "waiting_approval", time.Now().UTC(), nil, nil)
		_ = webchatsvc.SetStatus(ctx, session.Workspace, session.ConversationID, "human_pending")
		_, _ = webchatsvc.AppendMessage(ctx, session.Workspace, session.ConversationID, "system", "This conversation has been handed to a human operator.", nil)
		return
	}
	if runErr != nil || strings.TrimSpace(answer) == "" {
		recordWebchatSpan(ctx, session.Workspace, traceID, runID, incomingSpan, "gateway", "webchat_reply", "failed", time.Now().UTC(), runErr, nil)
		_, _ = webchatsvc.AppendMessage(ctx, session.Workspace, session.ConversationID, "system", "The assistant is temporarily unavailable. Please try again later or ask for a human.", nil)
		return
	}
	if len([]rune(answer)) > 4000 {
		answer = string([]rune(answer)[:4000])
	}
	_, appendErr := webchatsvc.AppendMessage(ctx, session.Workspace, session.ConversationID, "agent", answer, nil)
	status := "completed"
	if appendErr != nil {
		status = "failed"
	}
	recordWebchatSpan(ctx, session.Workspace, traceID, runID, incomingSpan, "gateway", "webchat_reply", status, time.Now().UTC(), appendErr, map[string]any{"outcome": "agent_reply"})
}

func recordWebchatSpan(ctx context.Context, workspace, traceID, runID, parentSpanID, kind, name, status string, started time.Time, runErr error, attributes map[string]any) string {
	if !services.From(ctx).Features.OpenTelemetryEnabled {
		return ""
	}
	if workspace == "" {
		workspace = "default"
	}
	spanID, err := observability.NewID()
	if err != nil {
		return ""
	}
	ended := time.Now().UTC()
	if started.IsZero() {
		started = ended
	}
	merged := map[string]any{"channel": "webchat", "workspace": workspace}
	for key, value := range attributes {
		merged[key] = value
	}
	errorText := ""
	if runErr != nil {
		errorText = runErr.Error()
		if len(errorText) > 1000 {
			errorText = errorText[:1000]
		}
	} else if message, ok := attributes["error"].(string); ok {
		errorText = message
		delete(merged, "error")
	}
	_ = observability.RecordTrace(ctx, observability.Trace{
		TraceID: traceID, SpanID: spanID, ParentSpanID: parentSpanID, RunID: runID, Workspace: workspace,
		Kind: kind, Name: name, Status: status, StartedAt: started, EndedAt: ended,
		DurationMS: ended.Sub(started).Milliseconds(), Attributes: merged, Error: errorText,
	})
	return spanID
}

// Stream is a bounded server-sent events endpoint using Authorization bearer
// auth (no session token is placed in a URL). Clients reconnect with after_id.
func Stream(w http.ResponseWriter, r *http.Request) {
	if !enabled(r) {
		writeJSON(w, http.StatusNotFound, apiError{Error: "web chat disabled"})
		return
	}
	cfg := webchatsvc.ConfigFromEnv()
	if r.Method == http.MethodOptions {
		if cors(w, r, cfg) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, apiError{Error: "method not allowed"})
		return
	}
	if !cors(w, r, cfg) {
		return
	}
	session, err := webchatsvc.Authenticate(r.Context(), bearer(r))
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, apiError{Error: "session expired or invalid"})
		return
	}
	normalized, err := webchatsvc.NormalizeOrigin(r.Header.Get("Origin"))
	if err != nil || normalized != session.Origin {
		writeJSON(w, http.StatusForbidden, apiError{Error: "origin mismatch"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, apiError{Error: "streaming unsupported"})
		return
	}
	lastID, _ := strconv.ParseInt(r.URL.Query().Get("after_id"), 10, 64)
	if lastID < 0 {
		lastID = 0
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	deadline := time.NewTimer(25 * time.Second)
	defer deadline.Stop()
	heartbeat := time.NewTicker(10 * time.Second)
	defer heartbeat.Stop()
	poll := time.NewTicker(400 * time.Millisecond)
	defer poll.Stop()
	_, _ = io.WriteString(w, ": connected\n\n")
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-deadline.C:
			return
		case <-heartbeat.C:
			_, _ = io.WriteString(w, ": ping\n\n")
			flusher.Flush()
		case <-poll.C:
			messages, err := webchatsvc.ListMessages(r.Context(), session.Workspace, session.ConversationID, lastID, 100)
			if err != nil {
				continue
			}
			for _, message := range messages {
				raw, err := json.Marshal(message)
				if err != nil {
					continue
				}
				_, _ = fmt.Fprintf(w, "id: %d\nevent: message\ndata: %s\n\n", message.ID, raw)
				lastID = message.ID
			}
			if len(messages) > 0 {
				flusher.Flush()
			}
		}
	}
}

// ResetStatus lets an operator set a conversation back to active or closed.
func ResetStatus(ctx context.Context, workspace, conversationID, status string) error {
	return webchatsvc.SetStatus(ctx, workspace, conversationID, status)
}
