// Package configcheck validates ChiChi's effective configuration without
// printing secret values. Fatal errors block production startup; warnings are
// actionable operational or integration hardening findings.
package configcheck

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"app/database/migrations"
	"app/services"
	"app/services/runtimeoptions"
	"app/services/speech"
	"app/services/webchat"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

type Finding struct {
	Severity Severity `json:"severity"`
	Code     string   `json:"code"`
	Message  string   `json:"message"`
}

type Report struct {
	Findings []Finding `json:"findings"`
}

type Options struct {
	CheckDatabase bool
}

func (r *Report) Add(severity Severity, code, message string) {
	r.Findings = append(r.Findings, Finding{Severity: severity, Code: code, Message: message})
}

func (r Report) Errors() int {
	count := 0
	for _, finding := range r.Findings {
		if finding.Severity == Error {
			count++
		}
	}
	return count
}

func (r Report) Warnings() int {
	count := 0
	for _, finding := range r.Findings {
		if finding.Severity == Warning {
			count++
		}
	}
	return count
}

func (r Report) Fatal() bool {
	return r.Errors() > 0
}

var (
	adminUsernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	hostPattern          = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]{0,252})?$`)
)

// Validate checks the running application's effective configuration and,
// when requested, verifies database connectivity and migration state.
func Validate(ctx context.Context, cfg *config.Config, svc *services.Services, options Options) Report {
	report := ValidateConfig(cfg, svc, cfg.App.Env == config.Production)
	if !options.CheckDatabase {
		return report
	}
	if _, err := db.SelectOne[int64](ctx, "select 1"); err != nil {
		report.Add(Error, "config.database.unreachable", "Database connectivity check failed; verify DATABASE_URL and that the database service is available.")
		return report
	}
	applied, err := db.SelectOne[int64](ctx, "select count(*) from migrations")
	if err != nil {
		report.Add(Error, "config.database.migrations", "Database is reachable but the migrations table is unavailable; run chichi migrate --force.")
		return report
	}
	if applied < int64(len(migrations.All)) {
		report.Add(Error, "config.database.pending_migrations", fmt.Sprintf("Database has %d applied migrations; %d are defined. Run chichi migrate --force before serving traffic.", applied, len(migrations.All)))
	}
	return report
}

// ValidateConfig performs the side-effect-free checks shared by the
// chichi:config-check command and production startup preflight.
func ValidateConfig(cfg *config.Config, svc *services.Services, production bool) Report {
	var report Report
	if cfg == nil || svc == nil {
		report.Add(Error, "config.internal", "Application configuration could not be loaded.")
		return report
	}
	add := func(severity Severity, code, message string) { report.Add(severity, code, message) }

	// Core encryption configuration.
	if _, err := crypt.New(cfg.App.Key, cfg.App.Cipher, cfg.App.PreviousKeys...); err != nil {
		if errors.Is(err, crypt.ErrMissingKey) {
			add(Error, "config.app_key.missing", "APP_KEY is missing. Run chichi key:generate only for a new installation; never regenerate a key for existing encrypted data.")
		} else {
			add(Error, "config.app_key.invalid", "APP_KEY or APP_PREVIOUS_KEYS is not valid for the configured APP_CIPHER.")
		}
	}

	appURL, urlErr := parseAppURL(cfg.App.URL)
	if urlErr != nil || appURL == nil {
		add(Error, "config.app_url.invalid", "APP_URL must be a valid absolute HTTP(S) URL without credentials, query, or fragment.")
	} else if production && !strings.EqualFold(appURL.Scheme, "https") {
		add(Error, "config.app_url.https", "APP_URL must use https:// in production.")
	}

	if production && cfg.App.Debug {
		add(Error, "config.app_debug", "APP_DEBUG must be false in production.")
	}

	// Database URL shape (never includes credentials in messages).
	checkDatabaseURL(cfg.Database.URL, production, add)

	// Administrator credentials.
	checkAdmin(svc.AdminUsername, svc.AdminPassword, production, add)

	// Reverse proxy and host trust configuration.
	if len(svc.TrustedProxies) > 0 {
		if _, err := web.ParseProxies(svc.TrustedProxies...); err != nil {
			add(Error, "config.trusted_proxies.invalid", "TRUSTED_PROXIES must contain only IP addresses, CIDR networks, or *.")
		}
		for _, entry := range svc.TrustedProxies {
			if strings.TrimSpace(entry) == "*" && production {
				add(Warning, "config.trusted_proxies.wildcard", "TRUSTED_PROXIES=* trusts the immediate peer; ensure a reverse proxy blocks direct access to ChiChi.")
			}
		}
	}
	if len(svc.TrustedHosts) > 0 {
		for _, pattern := range svc.TrustedHosts {
			pattern = strings.ToLower(strings.TrimSpace(pattern))
			valid := pattern == "*"
			if strings.HasPrefix(pattern, "*.") {
				valid = hostPattern.MatchString(strings.TrimPrefix(pattern, "*."))
			} else if pattern != "" {
				valid = hostPattern.MatchString(pattern)
			}
			if !valid {
				add(Error, "config.trusted_hosts.invalid", "TRUSTED_HOSTS must contain host patterns such as example.com, *.example.com, or *.")
			}
			if pattern == "*" && production {
				add(Error, "config.trusted_hosts.wildcard", "TRUSTED_HOSTS=* disables host validation in production.")
			}
		}
		if appURL != nil && appURL.Hostname() != "" && !hostTrusted(strings.ToLower(appURL.Hostname()), svc.TrustedHosts) {
			add(Error, "config.trusted_hosts.app_url", "TRUSTED_HOSTS does not allow the APP_URL host; requests would be rejected.")
		}
	}

	driver := strings.ToLower(strings.TrimSpace(cfg.Session.Driver))
	cacheStore := strings.ToLower(strings.TrimSpace(cfg.Cache.Store))
	queueConnection := strings.ToLower(strings.TrimSpace(cfg.Queue.Default))
	if connection, ok := cfg.Queue.Connections[cfg.Queue.Default]; ok && connection.Driver != "" {
		queueConnection = strings.ToLower(connection.Driver)
	}
	if production {
		if !cfg.Session.HTTPOnly {
			add(Error, "config.session.http_only", "SESSION_HTTP_ONLY must be true in production.")
		}
		if cfg.Session.Secure == config.SecureNever {
			add(Error, "config.session.secure", "SESSION_SECURE_COOKIE must not be false in production.")
		} else if cfg.Session.Secure == config.SecureAuto && len(svc.TrustedProxies) == 0 {
			add(Error, "config.session.secure_proxy", "SESSION_SECURE_COOKIE is auto and no TRUSTED_PROXIES are configured; set SESSION_SECURE_COOKIE=true or configure trusted reverse proxies.")
		} else if cfg.Session.Secure == config.SecureAuto {
			add(Warning, "config.session.secure_auto", "SESSION_SECURE_COOKIE is auto; verify X-Forwarded-Proto from the trusted proxy or set SESSION_SECURE_COOKIE=true.")
		}
		if cfg.Session.SameSite == http.SameSiteNoneMode {
			add(Warning, "config.session.same_site_none", "SESSION_SAME_SITE=none broadens cross-site cookie use; verify CSRF and HTTPS isolation.")
		}
		if !cfg.Session.Encrypt && driver != "cookie" {
			add(Warning, "config.session.encrypt", "SESSION_ENCRYPT is false for server-side session storage; enable it to encrypt stored session payloads.")
		}
		if driver == "memory" {
			add(Error, "config.session.memory", "SESSION_DRIVER=memory cannot persist sessions across restarts; use database, redis, or file in production.")
		}
		sharedCache := cacheStore == "database" || cacheStore == "redis"
		if cacheStore == "failover" {
			// Distributed locks always use the primary (first) failover store;
			// a shared fallback does not make lock ordering cross-process safe.
			sharedCache = false
			if len(cfg.Cache.FailoverStores) > 0 {
				primary := strings.ToLower(strings.TrimSpace(cfg.Cache.FailoverStores[0]))
				sharedCache = primary == "database" || primary == "redis"
			}
		}
		if !sharedCache {
			add(Error, "config.cache.store", "CACHE_STORE must use a shared persistent primary store such as database or redis in production (failover locks always use the first store); memory/discard cannot coordinate locks, ordering, or rate limits across processes.")
		}
		if queueConnection == "sync" || queueConnection == "discard" || queueConnection == "null" || queueConnection == "" {
			add(Error, "config.queue.connection", "QUEUE_CONNECTION must be a durable queue such as database (or cloud/redis) in production; sync/discard queues cannot provide durable workers.")
		}
		logJSON := strings.EqualFold(cfg.Log.Format, "json")
		hasStream := false
		hasDaily := false
		for _, channel := range cfg.Log.Channels {
			if strings.EqualFold(channel.Format, "json") {
				logJSON = true
			}
			switch strings.ToLower(channel.Name) {
			case "stderr", "stdout":
				hasStream = true
			case "daily":
				hasDaily = true
			}
		}
		if !logJSON {
			add(Warning, "config.log.json", "LOG_FORMAT=json is recommended in production for structured collection and alerting.")
		}
		if !hasStream {
			add(Warning, "config.log.channels", "LOG_CHANNEL has no stderr/stdout output; ensure daily files are collected and monitored externally.")
		}
		if hasDaily && cfg.Log.Days == 0 {
			add(Warning, "config.log.daily_retention", "LOG_DAILY_DAYS=0 keeps daily log files indefinitely; set a bounded retention period.")
		}
		if strings.TrimSpace(runtimeoptions.Get("CHICHI_DEPLOYMENT_ID")) == "" {
			add(Warning, "config.deployment_id", "CHICHI_DEPLOYMENT_ID is not set; give each deployment a unique identifier for operational trace attribution.")
		}
	}

	if svc.RetentionDays < 0 || svc.RetentionDays > 3650 {
		add(Error, "config.retention_days", "CHICHI_RETENTION_DAYS must be 0 (disabled) or between 1 and 3650 days.")
	}

	// Gateway configuration is fail-closed.
	if svc.GatewayConfigInvalid {
		add(Error, "config.gateways.invalid", "CHICHI_GATEWAYS_FILE is configured but cannot be read or parsed; fix the private gateway configuration.")
	}
	if svc.LiveEnabled {
		enabledGateways := 0
		for _, connection := range svc.Gateways {
			if connection.Enabled {
				enabledGateways++
			}
		}
		if enabledGateways == 0 && !svc.Features.WebChatEnabled {
			add(Warning, "config.live.no_channel", "CHICHI_GO_LIVE=true but no enabled messaging gateway or WebChat channel is configured.")
		}
	}
	if svc.AutoReplyEnabled && !svc.LiveEnabled {
		add(Error, "config.auto_reply.live_disabled", "CHICHI_AUTO_REPLY_ENABLED=true requires CHICHI_GO_LIVE=true; automatic AI replies remain disabled and outbound delivery stays blocked.")
	}
	if svc.AutoReplyEnabled && !svc.InboundEnabled {
		add(Warning, "config.auto_reply.inbound_disabled", "CHICHI_AUTO_REPLY_ENABLED=true while CHICHI_INBOUND_ENABLED=false; inbound messages cannot trigger automatic replies.")
	}

	flags := svc.Features
	requireFlag := func(enabled bool, flag, required string) {
		if enabled && !services.FeatureFlagEnabled(flags, required) {
			add(Error, "config.feature."+strings.ToLower(flag), flag+" requires "+required+"=true.")
		}
	}
	requireFlag(flags.ModelFallbackEnabled, "CHICHI_MODEL_FALLBACK_ENABLED", "CHICHI_UNIFIED_PROVIDER_ENABLED")
	requireFlag(flags.WebsiteKnowledgeEnabled, "CHICHI_WEBSITE_KNOWLEDGE_ENABLED", "CHICHI_ADVANCED_RAG_ENABLED")
	requireFlag(flags.WorkflowDurableEnabled, "CHICHI_WORKFLOW_DURABLE_ENABLED", "CHICHI_WORKFLOW_STUDIO_ENABLED")
	requireFlag(flags.AICopilotEnabled, "CHICHI_AI_COPILOT_ENABLED", "CHICHI_ADVANCED_CRM_ENABLED")
	if flags.VisualRerankingEnabled && !flags.VisualHashSearchEnabled {
		add(Warning, "config.feature.visual_reranking", "CHICHI_VISUAL_RERANKING_ENABLED has no effect unless CHICHI_VISUAL_HASH_SEARCH_ENABLED=true.")
	}
	if flags.VisualHashSearchEnabled && !flags.LocalVectorEnabled && !svc.Vector.Enabled {
		add(Warning, "config.feature.visual_backend", "CHICHI_VISUAL_HASH_SEARCH_ENABLED has neither CHICHI_LOCAL_VECTOR_ENABLED nor CHICHI_VECTOR_ENABLED=true.")
	}
	if strings.TrimSpace(runtimeoptions.Get("CHICHI_EMBEDDING_PROVIDER_ID")) != "" && !flags.UnifiedProviderEnabled {
		add(Warning, "config.feature.embedding_provider", "CHICHI_EMBEDDING_PROVIDER_ID requires CHICHI_UNIFIED_PROVIDER_ENABLED=true.")
	}

	// WebChat configuration.
	originsRaw := runtimeoptions.Get("CHICHI_WEB_CHAT_ORIGINS")
	validOrigins, invalidOrigins := 0, 0
	for raw := range strings.SplitSeq(originsRaw, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if _, err := webchat.NormalizeOrigin(raw); err != nil {
			invalidOrigins++
		} else {
			validOrigins++
		}
	}
	if invalidOrigins > 0 {
		severity := Warning
		if flags.WebChatEnabled {
			severity = Error
		}
		add(severity, "config.webchat.origins", "CHICHI_WEB_CHAT_ORIGINS contains an invalid origin; use exact HTTPS origins (HTTP is allowed only for localhost).")
	}
	if flags.WebChatEnabled {
		if validOrigins == 0 {
			add(Error, "config.webchat.origins_missing", "CHICHI_WEB_CHAT_ENABLED=true requires at least one valid CHICHI_WEB_CHAT_ORIGINS entry.")
		}
		if !svc.LiveEnabled {
			add(Warning, "config.webchat.not_live", "CHICHI_WEB_CHAT_ENABLED=true while CHICHI_GO_LIVE=false; visitor endpoints remain unavailable until live messaging is enabled.")
		}
	}
	if secret := runtimeoptions.Get("CHICHI_WEB_CHAT_IDENTITY_SECRET"); secret != "" && len(secret) < 32 {
		add(Warning, "config.webchat.identity_secret", "CHICHI_WEB_CHAT_IDENTITY_SECRET is shorter than 32 characters; authenticated visitor identity signing stays disabled.")
	}

	// Optional integrations validate only when configured.
	if flags.PaymentEnabled {
		key := strings.TrimSpace(runtimeoptions.Get("CHICHI_STRIPE_API_KEY"))
		if key == "" {
			key = strings.TrimSpace(runtimeoptions.Get("CHICHI_PAYMENT_API_KEY"))
		}
		secret := strings.TrimSpace(runtimeoptions.Get("CHICHI_STRIPE_WEBHOOK_SECRET"))
		if key == "" || len(secret) < 16 {
			add(Error, "config.payments.credentials", "CHICHI_PAYMENT_ENABLED=true requires CHICHI_STRIPE_API_KEY (or CHICHI_PAYMENT_API_KEY) and a 16+ character CHICHI_STRIPE_WEBHOOK_SECRET.")
		}
		if base := strings.TrimSpace(runtimeoptions.Get("CHICHI_STRIPE_BASE_URL")); base != "" {
			if _, err := parseHTTPURL(base, false); err != nil {
				add(Error, "config.payments.base_url", "CHICHI_STRIPE_BASE_URL must be a valid HTTPS URL without credentials, query, or fragment.")
			}
		}
	}
	if flags.TTSEnabled {
		if _, err := speech.ConfiguredTTS(); err != nil {
			add(Warning, "config.speech.tts", "CHICHI_TTS_ENABLED=true but TTS configuration is incomplete: "+err.Error())
		}
	}
	if svc.Requests.Enabled {
		switch svc.Requests.Mode {
		case "local":
		case "http":
			if _, err := parseHTTPURL(svc.Requests.URL, false); err != nil || !strings.HasPrefix(strings.ToLower(svc.Requests.URL), "https://") {
				add(Error, "config.requests.url", "CHICHI_REQUESTS_MODE=http requires CHICHI_REQUESTS_URL to be a valid HTTPS URL without credentials or fragment.")
			}
		default:
			add(Error, "config.requests.mode", "CHICHI_REQUESTS_MODE must be local or http.")
		}
	}
	if svc.Vector.Enabled {
		if strings.TrimSpace(svc.Vector.VoyageKey) == "" || strings.TrimSpace(svc.Vector.Model) == "" {
			add(Warning, "config.vector.embedding", "CHICHI_VECTOR_ENABLED=true but Voyage embedding key/model are incomplete; vector operations stay unavailable.")
		}
		if _, err := parseHTTPURL(svc.Vector.QdrantURL, true); err != nil {
			add(Error, "config.vector.qdrant_url", "QDRANT_URL must be a valid HTTP(S) URL without credentials, query, or fragment.")
		}
	}
	if secret := runtimeoptions.Get("CHICHI_SSO_PROXY_SECRET"); secret != "" && len(secret) < 32 {
		add(Warning, "config.sso.secret", "CHICHI_SSO_PROXY_SECRET is shorter than 32 characters; trusted-proxy SSO stays disabled.")
	}
	if runtimeoptions.Get("CHICHI_SSO_ADMIN_SUBJECT") != "" && runtimeoptions.Get("CHICHI_SSO_PROXY_SECRET") == "" {
		add(Warning, "config.sso.admin_subject", "CHICHI_SSO_ADMIN_SUBJECT is set without CHICHI_SSO_PROXY_SECRET; trusted-proxy SSO stays disabled.")
	}
	for _, variable := range []string{"CHICHI_PLUGIN_CATALOG_FILE", "CHICHI_MCP_STDIO_FILE"} {
		if value := strings.TrimSpace(runtimeoptions.Get(variable)); value != "" && !filepath.IsAbs(value) {
			add(Warning, "config."+strings.ToLower(variable)+".path", variable+" should be an absolute path to a host-owned private file.")
		}
	}
	if err := svc.AI.Validate(); err != nil && !flags.UnifiedProviderEnabled {
		add(Warning, "config.ai.legacy", "Legacy AI_PROVIDER/AI_API_KEY/AI_MODEL are incomplete and unified providers are disabled; configure an AI provider before running assistants.")
	}
	return report
}

func checkDatabaseURL(raw string, production bool, add func(Severity, string, string)) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		add(Error, "config.database.url_missing", "DATABASE_URL is required.")
		return
	}
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(lower, "sqlite:"):
		rest := strings.TrimSpace(raw[len("sqlite:"):])
		if rest == "" || rest == "//" {
			add(Error, "config.database.sqlite_path", "DATABASE_URL must name a SQLite database file.")
			return
		}
		if rest == ":memory:" {
			if production {
				add(Error, "config.database.sqlite_memory", "DATABASE_URL must not use sqlite::memory: in production; data would be lost on restart.")
			} else {
				add(Warning, "config.database.sqlite_memory", "sqlite::memory: is disposable and loses all data on restart.")
			}
		}
	case strings.HasPrefix(lower, "mysql:"), strings.HasPrefix(lower, "mariadb:"), strings.HasPrefix(lower, "postgres:"), strings.HasPrefix(lower, "postgresql:"):
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || strings.Trim(u.Path, "/") == "" {
			add(Error, "config.database.url_invalid", "DATABASE_URL must be a valid MySQL, MariaDB, or PostgreSQL URL with a host and database name.")
		}
	default:
		add(Error, "config.database.url_scheme", "DATABASE_URL must use a supported internal database scheme (sqlite, mysql, mariadb, postgres, or postgresql).")
	}
}

func checkAdmin(username, password string, production bool, add func(Severity, string, string)) {
	missing := strings.TrimSpace(username) == "" || password == ""
	weak := password != "" && (len(password) < 16 || password == username || placeholderPassword(password))
	invalidUser := username != "" && !adminUsernamePattern.MatchString(username)
	severity := Warning
	if production {
		severity = Error
	}
	switch {
	case missing:
		add(severity, "config.admin.missing", "CHICHI_ADMIN_USERNAME and CHICHI_ADMIN_PASSWORD are required for administrator access (16+ character password).")
	case invalidUser:
		add(severity, "config.admin.username", "CHICHI_ADMIN_USERNAME must contain only letters, digits, dots, underscores, or hyphens (1-64 characters).")
	case weak:
		add(severity, "config.admin.password", "CHICHI_ADMIN_PASSWORD must be at least 16 characters and must not be a placeholder or equal to the username.")
	}
}

func placeholderPassword(password string) bool {
	lower := strings.ToLower(password)
	for _, marker := range []string{"changeme", "change-me", "change_me", "password", "letmein", "replace-me", "replace_me", "example", "defaultpassword", "0123456789abcdef"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func parseAppURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return nil, errors.New("invalid URL")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid URL")
	}
	if scheme := strings.ToLower(u.Scheme); scheme != "https" && scheme != "http" {
		return nil, errors.New("unsupported URL scheme")
	}
	return u, nil
}

func parseHTTPURL(raw string, allowLocalHTTP bool) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("empty URL")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid URL")
	}
	if len(raw) > 2048 {
		return nil, errors.New("URL too long")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "https" {
		return u, nil
	}
	if scheme == "http" && allowLocalHTTP && isLocalHost(u.Hostname()) {
		return u, nil
	}
	return nil, errors.New("unsupported URL scheme")
}

func isLocalHost(host string) bool {
	host = strings.ToLower(host)
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func hostTrusted(host string, patterns []string) bool {
	for _, pattern := range patterns {
		pattern = strings.ToLower(strings.TrimSpace(pattern))
		if pattern == "*" {
			return true
		}
		if parent, ok := strings.CutPrefix(pattern, "*."); ok {
			if strings.HasSuffix(host, "."+parent) && len(host) > len(parent)+1 {
				return true
			}
			continue
		}
		if pattern == host {
			return true
		}
	}
	return false
}
