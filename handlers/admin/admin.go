package admin

import (
	"app/services"
	"app/services/agent"
	"app/services/crm"
	gatewaypkg "app/services/gateways"
	"app/services/inbox"
	"app/services/operators"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := services.From(r.Context())
		w.Header().Set("Cache-Control", "no-store, private")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if s.AdminUsername == "" || len(s.AdminPassword) < 16 {
			http.NotFound(w, r)
			return
		}
		u, p, ok := r.BasicAuth()
		a, b := sha256.Sum256([]byte(u)), sha256.Sum256([]byte(s.AdminUsername))
		c, d := sha256.Sum256([]byte(p)), sha256.Sum256([]byte(s.AdminPassword))
		role := ""
		if ok {
			if subtle.ConstantTimeCompare(a[:], b[:])&subtle.ConstantTimeCompare(c[:], d[:]) == 1 {
				role = "admin"
			} else if u != s.AdminUsername {
				role = operators.Authenticate(r.Context(), u, p)
			}
		}
		if user, proxyRole, verified := operators.ProxyRole(r.Context(), r); verified {
			u = user
			role = proxyRole
		}
		if role == "" {
			w.Header().Set("WWW-Authenticate", "Basic realm=ChiChi")
			http.Error(w, "Authentication required", 401)
			return
		}
		if !operators.Allows(role, r.Method, r.URL.Path) {
			http.Error(w, "Forbidden", 403)
			return
		}
		ctx := operators.WithUser(operators.WithRole(r.Context(), role), u)
		if operators.Scoped(ctx) {
			path := r.URL.Path
			if path == "/admin" || path == "/admin/" {
				http.Redirect(w, r, "/admin/crm", 303)
				return
			}
			if path == "/admin/analytics" {
				http.Error(w, "Forbidden", 403)
				return
			}
			if strings.HasPrefix(path, "/admin/messages/") {
				parts := strings.Split(strings.TrimPrefix(path, "/admin/messages/"), "/")
				id, e := strconv.ParseInt(parts[0], 10, 64)
				if e != nil || !operators.CanMessage(ctx, id) {
					http.NotFound(w, r)
					return
				}
			}
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type stateCount struct {
	Status string `json:"status"`
	Total  int64  `json:"total"`
}
type gatewayView struct {
	ID            string `json:"id"`
	Kind          string `json:"type"`
	Enabled       bool   `json:"enabled"`
	AutoRead      bool   `json:"auto_read"`
	AutoTyping    bool   `json:"auto_typing"`
	Presence      bool   `json:"presence"`
	Media         bool   `json:"media"`
	OutboundAudio bool   `json:"outbound_audio"`
	AllowAll      bool   `json:"allow_all"`
	Allowed       int    `json:"allowed"`
}
type turn struct {
	ID             int64             `json:"id"`
	Question       string            `json:"question"`
	Answer         string            `json:"answer"`
	Status         string            `json:"status"`
	CreatedAt      time.Time         `json:"created_at"`
	MediaKind      string            `json:"media_kind"`
	Preview        bool              `json:"preview"`
	Receipt        *string           `json:"receipt"`
	RemoteChange   *string           `json:"remote_change"`
	OutgoingChange *string           `json:"outgoing_change"`
	AgentTrace     []agent.TraceStep `json:"agent_trace,omitempty"`
}

type featureFlagView struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Group       string   `json:"group"`
	Enabled     bool     `json:"enabled"`
	EnvDefault  bool     `json:"env_default"`
	Overridden  bool     `json:"overridden"`
	Source      string   `json:"source"`
	Requires    []string `json:"requires,omitempty"`
	Setup       string   `json:"setup,omitempty"`
}

func Dashboard(r *web.Request) *web.Response {
	role := operators.Role(r)
	s := services.From(r)
	ai, rev, err := services.AIConfig(r)
	if err != nil {
		return web.Abort(503)
	}
	counts, err := db.Select[stateCount](r, "select status,count(*) as total from chichi_messages where status!='erased' group by status")
	if err != nil {
		return web.Abort(503)
	}
	gatewaySettings := []map[string]any{}
	gatewayRevision := ""
	if role == "admin" {
		_, gatewayRevision, _ = services.GatewaySnapshot(r)
		for id, c := range s.Gateways {
			if c.Type == "gowa" || c.Type == "gramrift" || c.Type == "telegram" || c.Type == "email" {
				gatewaySettings = append(gatewaySettings, map[string]any{"id": id, "type": c.Type, "enabled": c.Enabled, "url": c.URL, "account": c.Account, "device": c.Device, "profile": c.Profile, "auth": c.Auth, "username": c.Username, "allowed": c.Allowed, "allow_all": c.AllowAll, "blocked": c.Blocked, "auto_read": c.AutoRead, "auto_typing": c.AutoTyping, "active_presence": c.ActivePresence, "inbound_media": c.InboundMedia, "inbound_audio": c.InboundAudio, "inbound_video": c.InboundVideo, "outbound_audio": c.OutboundAudio, "operator_actions": c.OperatorActions, "operator_media": c.OperatorMedia, "operator_preview": c.OperatorPreview, "observe_changes": c.ObserveChanges, "observe_receipts": c.ObserveReceipts, "allow_experimental_media": c.ExperimentalMedia, "has_secret": c.Secret != "", "has_password": c.Password != "", "has_token": c.Token != ""})
			}
		}
	}
	gateways := []gatewayView{}
	for id, c := range s.Gateways {
		gateways = append(gateways, gatewayView{id, c.Type, c.Enabled, c.CanAutoRead(), c.CanAutoTyping(), c.CanActivePresence(), c.InboundMedia, c.SupportsOutboundAudio(), c.AllowAll, len(c.Allowed)})
	}
	rows, err := db.Select[inbox.Row](r, "select * from chichi_messages where status!='erased' order by id desc limit 30")
	if err != nil {
		return web.Abort(503)
	}
	type messageDetail struct {
		CustomerName  string   `json:"customer_name,omitempty"`
		CustomerRef   string   `json:"customer_ref,omitempty"`
		ChannelName   string   `json:"channel_name,omitempty"`
		LatestMessage string   `json:"latest_message,omitempty"`
		CustomerStage string   `json:"customer_stage,omitempty"`
		Assignee      string   `json:"assignee,omitempty"`
		Labels        []string `json:"labels,omitempty"`
	}
	messageDetails := map[int64]messageDetail{}
	fullScopes := make([]string, 0, len(rows))
	scopeByID := map[int64]string{}
	for i := range rows {
		scopeByID[rows[i].ID] = rows[i].Scope
		if !operators.Scoped(r) || operators.CanScope(r, rows[i].Scope) {
			fullScopes = append(fullScopes, rows[i].Scope)
		}
	}
	contacts, err := crm.GetMany(r, fullScopes)
	if err != nil {
		return web.Abort(503)
	}
	channelName := func(gatewayID string) string {
		if c, ok := s.Gateways[gatewayID]; ok {
			switch c.Type {
			case "gowa":
				return "WhatsApp"
			case "gramrift":
				return "Instagram"
			case "telegram":
				return "Telegram"
			case "email":
				return "Email"
			case "webchat":
				return "Website chat"
			default:
				return "Messaging"
			}
		}
		switch strings.ToLower(gatewayID) {
		case "whatsapp", "gowa":
			return "WhatsApp"
		case "instagram", "gramrift":
			return "Instagram"
		case "telegram":
			return "Telegram"
		case "email":
			return "Email"
		case "webchat", "website":
			return "Website chat"
		default:
			return "Messaging"
		}
	}
	messageRef := func(gatewayID string, m gatewaypkg.Message) string {
		ref := strings.TrimSpace(m.Chat)
		if ref == "" {
			ref = strings.TrimSpace(m.Sender)
		}
		if ref == "" {
			ref = strings.TrimSpace(m.Target)
		}
		isGOWA := false
		if c, ok := s.Gateways[gatewayID]; ok && c.Type == "gowa" {
			isGOWA = true
		} else if !ok && (strings.EqualFold(gatewayID, "whatsapp") || strings.EqualFold(gatewayID, "gowa")) {
			isGOWA = true
		}
		if isGOWA {
			ref = strings.TrimSuffix(ref, "@s.whatsapp.net")
		}
		return ref
	}
	for i := range rows {
		fullScope := scopeByID[rows[i].ID]
		detail := messageDetail{ChannelName: channelName(rows[i].GatewayID)}
		if msg, msgErr := rows[i].Message(r); msgErr == nil {
			detail.CustomerRef = messageRef(rows[i].GatewayID, msg)
			text := []rune(strings.TrimSpace(msg.Text))
			if len(text) > 160 {
				text = append(text[:160], '…')
			}
			detail.LatestMessage = string(text)
		}
		if contact, ok := contacts[fullScope]; ok {
			detail.CustomerName = strings.TrimSpace(contact.Profile.Name)
			detail.CustomerStage = contact.Stage
			detail.Assignee = crm.Assigned(contact)
			detail.Labels = contact.Profile.Labels
		}
		messageDetails[rows[i].ID] = detail
	}
	for i := range rows {
		rows[i].Scope = rows[i].Scope[:8]
	}
	type offerView struct {
		SKU         string  `json:"sku"`
		Kind        string  `json:"kind"`
		Name        string  `json:"name"`
		Category    string  `json:"category"`
		Description string  `json:"description"`
		PriceMinor  *int64  `json:"price_minor"`
		Currency    string  `json:"currency"`
		Stock       *int64  `json:"stock"`
		Published   bool    `json:"published"`
		ImageHash   *string `json:"image_hash"`
	}
	offerings, err := db.Select[offerView](r, "select sku,kind,name,category,description,price_minor,currency,stock,published,image_hash from chichi_offerings order by name limit 100")
	if err != nil {
		return web.Abort(503)
	}
	type knowledgeView struct {
		Slug      string `json:"slug"`
		Title     string `json:"title"`
		Body      string `json:"body"`
		Published bool   `json:"published"`
	}
	knowledge, err := db.Select[knowledgeView](r, "select slug,title,body,published from chichi_knowledge order by title limit 100")
	if err != nil {
		return web.Abort(503)
	}
	type usageRow struct {
		Provider string  `json:"provider"`
		Model    string  `json:"model"`
		Calls    int64   `json:"calls"`
		Inputs   *int64  `json:"inputs"`
		Outputs  *int64  `json:"outputs"`
		Latency  float64 `json:"latency"`
	}
	usage, err := db.Select[usageRow](r, "select provider,model,count(*) as calls,sum(input_tokens) as inputs,sum(output_tokens) as outputs,avg(duration_ms) as latency from chichi_ai_usage where created_at>=? group by provider,model", time.Now().UTC().Add(-30*24*time.Hour))
	if err != nil {
		return web.Abort(503)
	}
	total, err := db.SelectOne[int64](r, "select count(*) from chichi_offerings")
	if err != nil {
		return web.Abort(503)
	}
	published, err := db.SelectOne[int64](r, "select count(*) from chichi_offerings where published=?", true)
	if err != nil {
		return web.Abort(503)
	}
	indexed, err := db.SelectOne[int64](r, "select count(*) from chichi_vectors v join chichi_offerings o on o.id=v.offering_id where o.published=?", true)
	if err != nil {
		return web.Abort(503)
	}
	knowledgeTotal, err := db.SelectOne[int64](r, "select count(*) from chichi_knowledge")
	if err != nil {
		return web.Abort(503)
	}
	type indexView struct {
		ID        string    `json:"id"`
		Status    string    `json:"status"`
		Items     int64     `json:"items"`
		UpdatedAt time.Time `json:"updated_at"`
	}
	indexRuns := []indexView{}
	if role == "admin" || role == "catalog" {
		indexRuns, err = db.Select[indexView](r, "select id,status,items,updated_at from chichi_index_runs order by created_at desc limit 10")
		if err != nil {
			return web.Abort(503)
		}
	}
	type operatorView struct {
		Username string `json:"username"`
		Role     string `json:"role"`
		Enabled  bool   `json:"enabled"`
	}
	operatorRows := []operatorView{}
	if role == "admin" {
		operatorRows, err = db.Select[operatorView](r, "select username,role,enabled from chichi_operators order by username limit 100")
		if err != nil {
			return web.Abort(503)
		}
	}
	businessProfile, businessProfileRevision, err := services.LoadBusinessProfile(r)
	if err != nil {
		return web.Abort(503)
	}
	onboardingStatus, err := services.LoadOnboardingStatus(r)
	if err != nil {
		return web.Abort(503)
	}
	nowUTC := time.Now().UTC()
	todayStart := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)
	todayConversations, err := db.SelectOne[int64](r, "select count(distinct scope) from chichi_messages where status!='erased' and created_at>=?", todayStart)
	if err != nil {
		return web.Abort(503)
	}
	aiCalls24h, err := db.SelectOne[int64](r, "select count(*) from chichi_ai_usage where created_at>=?", nowUTC.Add(-24*time.Hour))
	if err != nil {
		return web.Abort(503)
	}
	section := r.URL.Query().Get("section")
	if section == "" {
		section = "overview"
	}
	agentDocuments := []agent.DocumentInfo{}
	agentIndexProgress := map[string]int{}
	embeddingReady := false
	if role == "admin" && section == "knowledge" {
		agentDocuments, err = agent.ListDocuments(r)
		if err != nil {
			return web.Abort(503)
		}
		embedding := agent.DocumentEmbedding{Key: s.Vector.VoyageKey, Model: s.Vector.Model}
		agentIndexProgress, err = agent.DocumentProgress(r, embedding)
		if err != nil {
			return web.Abort(503)
		}
		embeddingReady = embedding.Ready()
	}
	channelVerifications := map[string]services.ChannelVerification{}
	if role == "admin" {
		channelVerifications, err = services.LoadChannelVerifications(r)
		if err != nil {
			return web.Abort(503)
		}
	}
	featureFlags := []featureFlagView{}
	featureRevision := ""
	featureLocked := false
	if role == "admin" {
		state, err := services.LoadFeatureState(r)
		if err != nil {
			return web.Abort(503)
		}
		featureRevision = state.Revision
		featureLocked = state.Locked
		for _, def := range services.FeatureFlagDefs {
			_, overridden := state.Overrides[def.Key]
			if state.Locked {
				overridden = false
			}
			source := "env"
			if overridden {
				source = "dashboard"
			}
			featureFlags = append(featureFlags, featureFlagView{
				Key: def.Key, Label: def.Label, Description: def.Description, Group: def.Group,
				Enabled:    services.FeatureFlagEnabled(state.Flags, def.Key),
				EnvDefault: services.FeatureFlagEnabled(state.Env, def.Key),
				Overridden: overridden, Source: source, Requires: def.Requires, Setup: def.Setup,
			})
		}
	}
	if role != "admin" {
		ai = agent.Config{}
		rev = ""
		gateways = nil
	}
	if role != "admin" && role != "viewer" && role != "support" {
		counts = nil
		rows = nil
		usage = nil
	}
	if role != "admin" && role != "catalog" {
		offerings = nil
		knowledge = nil
		total = 0
		published = 0
		indexed = 0
		knowledgeTotal = 0
	}
	return inertia.Render("Dashboard", inertia.Props{"role": role, "index_runs": indexRuns, "operators": operatorRows, "operation": r.URL.Query().Get("operation"), "gateway_settings": gatewaySettings, "gateway_revision": gatewayRevision, "gateway_save": r.URL.Query().Get("gateway_save"), "gateway_error": r.URL.Query().Get("gateway_error"), "probe_status": r.URL.Query().Get("probe"), "section": section, "catalog_total": total, "published_total": published, "indexed_total": indexed, "knowledge_total": knowledgeTotal, "vector_enabled": s.Vector.Enabled, "memory_enabled": s.MemoryEnabled, "retention_days": s.RetentionDays, "requests_enabled": s.Requests.Enabled, "usage": usage, "live": s.LiveEnabled, "config_invalid": s.GatewayConfigInvalid, "counts": counts, "gateways": gateways, "rows": rows, "offerings": offerings, "knowledge": knowledge, "settings": map[string]any{"provider": ai.Provider, "model": ai.Model, "business": ai.Business, "has_key": ai.Key != "", "revision": rev}, "feature_flags": featureFlags, "feature_flags_revision": featureRevision, "feature_flags_locked": featureLocked, "features_saved": r.URL.Query().Get("features"), "features_error": r.URL.Query().Get("features_error"), "business": workspaceBusinessName(r), "business_profile": businessProfile, "business_profile_revision": businessProfileRevision, "onboarding": onboardingStatus, "today_conversations": todayConversations, "ai_calls_24h": aiCalls24h, "agent_documents": agentDocuments, "agent_index_progress": agentIndexProgress, "embedding_ready": embeddingReady, "message_details": messageDetails, "channel_verifications": channelVerifications, "operation_error": r.URL.Query().Get("error"), "channel_flags": map[string]bool{"telegram": s.Features.TelegramEnabled, "email": s.Features.EmailEnabled, "web_chat": s.Features.WebChatEnabled, "web_chat_origins": services.WebChatConfigured(r)}}).WithHeader("Cache-Control", "no-store, private")
}
func Detail(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return web.Abort(404)
	}
	m, err := db.SelectOne[inbox.Row](r, "select * from chichi_messages where id=? and status!='erased'", id)
	if err != nil {
		return web.Abort(404)
	}
	rows, err := db.Select[inbox.Row](r, "select * from chichi_messages where scope=? and status!='erased' order by id desc limit 30", m.Scope)
	if err != nil {
		return web.Abort(503)
	}
	turns := []turn{}
	for i := len(rows) - 1; i >= 0; i-- {
		x := rows[i]
		msg, e := x.Message(r)
		if e != nil {
			return web.Abort(503)
		}
		a := ""
		if x.Answer != nil {
			a, e = crypt.DecryptString(r, *x.Answer)
			if e != nil {
				return web.Abort(503)
			}
		}
		c, ok := services.From(r).Gateways[x.GatewayID]
		if x.Transcript != nil && x.RemoteChange == nil {
			tr, e := crypt.DecryptString(r, *x.Transcript)
			if e != nil {
				return web.Abort(503)
			}
			msg.Text += "\n[Voice transcript: " + tr + "]"
		}
		preview := ok && c.OperatorPreview && c.RouteHash() == x.RouteHash && c.AllowsMedia(msg.MediaKind) && x.RemoteChange == nil
		if x.RemoteChange != nil && *x.RemoteChange == "deleted" {
			msg.Text = "[Removed remotely]"
		}
		if x.OutgoingChange != nil && *x.OutgoingChange == "deleted" {
			a = "[Removed remotely]"
		}
		var trace []agent.TraceStep
		if x.AgentTrace != nil {
			raw, e := crypt.DecryptString(r, *x.AgentTrace)
			if e != nil || json.Unmarshal([]byte(raw), &trace) != nil {
				return web.Abort(503)
			}
		}
		turns = append(turns, turn{x.ID, msg.Text, a, x.Status, x.CreatedAt, msg.MediaKind, preview, x.Receipt, x.RemoteChange, x.OutgoingChange, trace})
	}
	paused, err := db.SelectOne[int64](r, "select count(*) from chichi_controls where scope=? and paused=?", m.Scope, true)
	if err != nil {
		return web.Abort(503)
	}
	media, err := db.Select[inbox.MediaRecord](r, "select id,kind,status,created_at from chichi_operator_media where scope=? order by created_at desc limit 30", m.Scope)
	if err != nil {
		return web.Abort(503)
	}
	c, ok := services.From(r).Gateways[m.GatewayID]
	valid := ok && c.RouteHash() == m.RouteHash && m.RemoteChange == nil
	role := operators.Role(r)
	if role == "viewer" {
		for i := range turns {
			turns[i].Preview = false
		}
	}
	customer := map[string]any{}
	customerRef := ""
	channelName := "Messaging"
	if conn, ok := services.From(r).Gateways[m.GatewayID]; ok {
		switch conn.Type {
		case "gowa":
			channelName = "WhatsApp"
		case "gramrift":
			channelName = "Instagram"
		case "telegram":
			channelName = "Telegram"
		case "email":
			channelName = "Email"
		case "webchat":
			channelName = "Website chat"
		}
	} else {
		switch strings.ToLower(m.GatewayID) {
		case "whatsapp", "gowa":
			channelName = "WhatsApp"
		case "instagram", "gramrift":
			channelName = "Instagram"
		case "telegram":
			channelName = "Telegram"
		case "email":
			channelName = "Email"
		case "webchat", "website":
			channelName = "Website chat"
		}
	}
	if msg, msgErr := m.Message(r); msgErr == nil {
		customerRef = strings.TrimSpace(msg.Chat)
		if customerRef == "" {
			customerRef = strings.TrimSpace(msg.Sender)
		}
		if customerRef == "" {
			customerRef = strings.TrimSpace(msg.Target)
		}
		if conn, ok := services.From(r).Gateways[m.GatewayID]; ok && conn.Type == "gowa" {
			customerRef = strings.TrimSuffix(customerRef, "@s.whatsapp.net")
		} else if !ok && (strings.EqualFold(m.GatewayID, "whatsapp") || strings.EqualFold(m.GatewayID, "gowa")) {
			customerRef = strings.TrimSuffix(customerRef, "@s.whatsapp.net")
		}
	}
	if contact, crmErr := crm.Get(r, m.Scope); crmErr == nil && contact.Scope != "" {
		customer["name"] = strings.TrimSpace(contact.Profile.Name)
		customer["stage"] = contact.Stage
		customer["assignee"] = crm.Assigned(contact)
		customer["labels"] = contact.Profile.Labels
		customer["notes"] = contact.Profile.Notes
		customer["since"] = contact.CreatedAt
	}
	return inertia.Render("Conversation", inertia.Props{"business": workspaceBusinessName(r), "role": role, "customer": customer, "customer_ref": customerRef, "channel_name": channelName, "operator_media": media, "can_media": valid && c.CanSendMedia(), "can_action": valid && c.Type == "gowa" && c.OperatorActions, "id": id, "gateway": m.GatewayID, "status": m.Status, "paused": paused > 0, "turns": turns})
}
func Control(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return web.Abort(404)
	}
	var f struct {
		Action string `json:"action"`
		Text   string `json:"text"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	if f.Action == "erase" && operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if inbox.Control(r, id, f.Action, f.Text) != nil {
		return web.Text("Control rejected or busy. Check the selected state and required confirmation.").WithStatus(409)
	}
	if f.Action == "erase" {
		return web.Redirect("/admin")
	}
	return web.Redirect("/admin/messages/" + strconv.FormatInt(id, 10))
}
func Settings(r *web.Request) *web.Response {
	var f struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
		Key      string `json:"key"`
		Business string `json:"business"`
		Revision string `json:"revision"`
	}
	if r.BindInto(&f) != nil || len(f.Key) > 4096 || len(f.Business) > 255 || strings.TrimSpace(f.Business) == "" {
		return web.Abort(422)
	}
	if services.SaveAI(r, agent.Config{Provider: f.Provider, Model: f.Model, Key: f.Key, Business: f.Business}, f.Revision) != nil {
		if isInertiaRequest(r) {
			return redirectWithMessage("/admin?section=configuration&operation=failed", "error", "We couldn't connect to your AI service. Check the provider, model and access key, then try again.")
		}
		return web.Text("Invalid AI settings or stale revision.").WithStatus(422)
	}
	return web.Redirect("/admin?section=configuration&operation=saved")
}

func Attachment(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	row, err := db.SelectOne[inbox.Row](r.Context(), "select * from chichi_messages where id=? and status!='erased' and remote_change is null", id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	c, ok := services.From(r.Context()).Gateways[row.GatewayID]
	if !ok || !c.OperatorPreview || c.RouteHash() != row.RouteHash {
		http.NotFound(w, r)
		return
	}
	m, err := row.Message(r.Context())
	if err != nil {
		http.NotFound(w, r)
		return
	}
	a, err := c.Download(r.Context(), m)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ext := map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp", "application/pdf": "pdf", "audio/mpeg": "mp3", "audio/ogg": "ogg", "audio/mp4": "m4a", "audio/wave": "wav", "audio/wav": "wav", "video/mp4": "mp4"}[a.MIME]
	if ext == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", a.MIME)
	w.Header().Set("Content-Disposition", "attachment; filename=attachment."+ext)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "no-store, private")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(a.Bytes)
}

func ProbeAI(r *web.Request) *web.Response {
	var f struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
		Key      string `json:"key"`
		Business string `json:"business"`
		Revision string `json:"revision"`
	}
	if r.BindInto(&f) != nil || len(f.Key) > 4096 || len(f.Business) > 255 {
		return web.Abort(422)
	}
	prev, rev, e := services.AIConfig(r)
	if e != nil || rev != f.Revision {
		return web.Redirect("/admin?section=configuration&probe=stale")
	}
	if f.Key == "" && prev.Provider == f.Provider {
		f.Key = prev.Key
	}
	c := agent.Config{Provider: f.Provider, Model: f.Model, Key: f.Key, Business: f.Business}
	if agent.Probe(r, c) != nil {
		return web.Redirect("/admin?section=configuration&probe=failed")
	}
	return web.Redirect("/admin?section=configuration&probe=ok")
}
