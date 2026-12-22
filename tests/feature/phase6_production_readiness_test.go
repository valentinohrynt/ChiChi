package feature_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"app/bootstrap"
	"app/routes"
	"app/services"
	"app/services/configcheck"
	"app/services/gateways"
	"app/services/inbox"
	"app/services/observability"
	"app/tests"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func p6BaseEnv(overrides map[string]string) map[string]string {
	env := map[string]string{
		"APP_ENV":               "testing",
		"APP_DEBUG":             "false",
		"APP_KEY":               crypt.GenerateKey(crypt.AES256CBC),
		"APP_URL":               "http://127.0.0.1:8081",
		"BCRYPT_ROUNDS":         "4",
		"BROADCAST_CONNECTION":  "discard",
		"CACHE_STORE":           "memory",
		"DATABASE_URL":          "sqlite::memory:",
		"FEATURE_STORE":         "memory",
		"INERTIA_SSR":           "false",
		"MAIL_MAILER":           "log",
		"OTEL_SDK_DISABLED":     "true",
		"QUEUE_CONNECTION":      "sync",
		"SESSION_DRIVER":        "memory",
		"SMS_SENDER":            "log",
		"WORKFLOW_STORE":        "memory",
		"CHICHI_ADMIN_USERNAME": "admin",
		"CHICHI_ADMIN_PASSWORD": "0123456789abcdef",
	}
	for key, value := range overrides {
		env[key] = value
	}
	return env
}

func p6ProductionEnv(overrides map[string]string) map[string]string {
	env := map[string]string{
		"APP_ENV":                         "production",
		"APP_DEBUG":                       "false",
		"APP_URL":                         "https://pilot.example",
		"APP_KEY":                         crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL":                    "postgres://app:secret@db.internal:5432/chichi?sslmode=require",
		"CHICHI_ADMIN_USERNAME":           "pilot-admin",
		"CHICHI_ADMIN_PASSWORD":           "P6-Pilot-Admin-Pass-9381",
		"SESSION_DRIVER":                  "database",
		"SESSION_SECURE_COOKIE":           "true",
		"SESSION_HTTP_ONLY":               "true",
		"SESSION_SAME_SITE":               "lax",
		"SESSION_ENCRYPT":                 "true",
		"CACHE_STORE":                     "database",
		"QUEUE_CONNECTION":                "database",
		"LOG_FORMAT":                      "json",
		"LOG_CHANNEL":                     "stderr",
		"LOG_LEVEL":                       "info",
		"CHICHI_DEPLOYMENT_ID":            "p6-config-check",
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		"CHICHI_RETENTION_DAYS":           "30",
		"TRUSTED_PROXIES":                 "10.0.0.0/8",
		"TRUSTED_HOSTS":                   "pilot.example",
	}
	for key, value := range overrides {
		env[key] = value
	}
	return env
}

func p6ErrorCode(report configcheck.Report, code string) bool {
	for _, finding := range report.Findings {
		if finding.Severity == configcheck.Error && finding.Code == code {
			return true
		}
	}
	return false
}

func TestPhase6ConfigValidationDefectsAndCommand(t *testing.T) {
	validEnv := config.NewEnv(p6ProductionEnv(nil))
	cfg := config.FromEnv(validEnv)
	svc := services.New(validEnv, nil)
	if report := configcheck.ValidateConfig(cfg, &svc, true); report.Fatal() || report.Warnings() != 0 {
		t.Fatalf("valid production config findings: %#v", report.Findings)
	}

	badEnv := config.NewEnv(p6ProductionEnv(map[string]string{
		"APP_KEY":                         "",
		"APP_DEBUG":                       "true",
		"APP_URL":                         "http://insecure.example",
		"CHICHI_ADMIN_PASSWORD":           "changeme-password",
		"SESSION_DRIVER":                  "memory",
		"SESSION_SECURE_COOKIE":           "false",
		"SESSION_HTTP_ONLY":               "false",
		"CACHE_STORE":                     "memory",
		"QUEUE_CONNECTION":                "sync",
		"DATABASE_URL":                    "sqlite::memory:",
		"TRUSTED_PROXIES":                 "not-an-ip",
		"TRUSTED_HOSTS":                   "*",
		"CHICHI_RETENTION_DAYS":           "-1",
		"CHICHI_MODEL_FALLBACK_ENABLED":   "true",
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "false",
		"CHICHI_WEB_CHAT_ENABLED":         "true",
		"CHICHI_WEB_CHAT_ORIGINS":         "",
		"CHICHI_PAYMENT_ENABLED":          "true",
		"CHICHI_STRIPE_API_KEY":           "",
		"CHICHI_STRIPE_WEBHOOK_SECRET":    "",
		"CHICHI_GATEWAYS_FILE":            "C:/nonexistent/p6-gateways.json",
	}))
	badCfg := config.FromEnv(badEnv)
	badSvc := services.New(badEnv, nil)
	report := configcheck.ValidateConfig(badCfg, &badSvc, true)
	for _, code := range []string{
		"config.app_key.missing",
		"config.app_debug",
		"config.app_url.https",
		"config.admin.password",
		"config.session.memory",
		"config.session.secure",
		"config.session.http_only",
		"config.cache.store",
		"config.queue.connection",
		"config.database.sqlite_memory",
		"config.trusted_proxies.invalid",
		"config.trusted_hosts.wildcard",
		"config.retention_days",
		"config.feature.chichi_model_fallback_enabled",
		"config.webchat.origins_missing",
		"config.payments.credentials",
		"config.gateways.invalid",
	} {
		if !p6ErrorCode(report, code) {
			t.Errorf("missing expected config error %q in %#v", code, report.Findings)
		}
	}
	if report.Warnings() == 0 {
		t.Fatal("expected actionable warnings alongside errors")
	}

	const sentinel = "SentinelP6AdminSecret-9381"
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_ADMIN_USERNAME": "cfg-admin",
		"CHICHI_ADMIN_PASSWORD": sentinel,
		"APP_URL":               "://invalid-url",
	}))
	failed := client.Command("chichi:config-check --skip-database")
	failed.AssertFailed()
	if !strings.Contains(failed.Stderr, "config.app_url.invalid") || strings.Contains(failed.Stderr, sentinel) || strings.Contains(failed.Stdout, sentinel) {
		t.Fatalf("config-check failure output unsafe or incomplete: stdout=%q stderr=%q", failed.Stdout, failed.Stderr)
	}

	okClient := tests.New(t, adminEnv(nil))
	ok := okClient.Command("chichi:config-check")
	ok.AssertSuccessful()
	if !strings.Contains(ok.Stderr, "Configuration is valid") {
		t.Fatalf("config-check success output: stdout=%q stderr=%q", ok.Stdout, ok.Stderr)
	}
}

func TestPhase6RequestLoggingMatchesTheHealthContract(t *testing.T) {
	var logs bytes.Buffer
	requestLogger := slog.New(web.LogHandler(slog.NewJSONHandler(&logs, nil))).With("service", "chichi", "environment", "testing")
	previousLogger := slog.Default()
	slog.SetDefault(requestLogger)
	t.Cleanup(func() { slog.SetDefault(previousLogger) })
	options := bootstrap.Options()
	options.Env = config.NewEnv(p6BaseEnv(nil))
	options.Logger = requestLogger
	client := laraveltest.New(t, options, laraveltest.RefreshDatabase)

	client.Get("/api/health/live").AssertOK().AssertSee(`"alive"`)
	client.Get("/api/health/ready").AssertOK().AssertSee(`"database":"ok"`)
	client.Get("/api/version").AssertOK().AssertSee(`"live_messaging":false`)
	client.Get("/feedback/secret-token-abc").AssertStatus(404)

	logText := logs.String()
	if !strings.Contains(logText, `"msg":"http_request"`) {
		t.Fatalf("expected structured request log: %s", logText)
	}
	if strings.Contains(logText, "secret-token-abc") || strings.Contains(logText, `"/api/health/ready"`) || strings.Contains(logText, `"/api/health/live"`) {
		t.Fatalf("request log leaked token or logged health probes: %s", logText)
	}
	if !strings.Contains(logText, `"route":"/api/version"`) || !strings.Contains(logText, `"route":"/feedback/{token}"`) {
		t.Fatalf("route patterns missing from request log: %s", logText)
	}
	foundRequest := false
	for _, line := range strings.Split(strings.TrimSpace(logText), "\n") {
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) != nil || entry["msg"] != "http_request" {
			continue
		}
		if entry["service"] != "chichi" || entry["environment"] != "testing" || entry["method"] == "" || entry["status"] == nil || entry["duration_ms"] == nil || entry["outcome"] == nil || entry["request_id"] == nil {
			t.Fatalf("incomplete request log entry: %#v", entry)
		}
		foundRequest = true
	}
	if !foundRequest {
		t.Fatalf("no request entry decoded from logs: %s", logText)
	}
}

func TestPhase6ReadinessFailsClosedAndTrustedProxyHeadersAreScoped(t *testing.T) {
	options := bootstrap.Options()
	options.Env = config.NewEnv(p6BaseEnv(nil))
	options.DB = db.Unavailable(errors.New("offline"))
	unavailable := laraveltest.New(t, options)
	unavailable.Get("/up").AssertOK()
	unavailable.Get("/api/health/live").AssertOK().AssertSee(`"alive"`)
	unavailable.Get("/api/health/ready").AssertStatus(503).AssertSee(`"status":"not_ready"`).AssertSee(`"database":"unavailable"`)

	options = bootstrap.Options()
	options.Env = config.NewEnv(p6BaseEnv(map[string]string{"TRUSTED_PROXIES": "10.0.0.0/8"}))
	options.Routes.API = func(route *routing.Router, cfg *config.Config) {
		routes.API(route, cfg)
		route.Get("/p6-ip", func(r *web.Request) *web.Response {
			return web.JSON(map[string]any{"ip": r.IP(), "secure": r.IsSecure()})
		})
	}
	proxyClient := laraveltest.New(t, options)
	trusted := proxyClient.WithIP("10.0.0.1").WithHeader("X-Forwarded-For", "203.0.113.7").WithHeader("X-Forwarded-Proto", "https").Get("/api/p6-ip")
	trusted.AssertOK().AssertSee(`"ip":"203.0.113.7"`).AssertSee(`"secure":true`)
	untrusted := proxyClient.WithIP("192.0.2.1").WithHeader("X-Forwarded-For", "203.0.113.7").WithHeader("X-Forwarded-Proto", "https").Get("/api/p6-ip")
	untrusted.AssertOK().AssertSee(`"ip":"192.0.2.1"`).AssertSee(`"secure":false`)
}

func TestPhase6AdminAndWebChatRateLimits(t *testing.T) {
	admin := tests.New(t, adminEnv(nil))
	failedAuth := admin.WithHeader("Authorization", adminBasic("admin", "wrong-password-0123456789"))
	for i := 0; i < 10; i++ {
		failedAuth.Get("/admin").AssertStatus(401)
	}
	blocked := failedAuth.Get("/admin")
	blocked.AssertStatus(429)
	if blocked.Header.Get("Retry-After") == "" {
		t.Fatalf("admin rate limit missing Retry-After: %#v", blocked.Header)
	}

	const origin = "https://p6-rate.example"
	webchat := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE": "true", "CHICHI_WEB_CHAT_ENABLED": "true", "CHICHI_WEB_CHAT_ORIGINS": origin,
	}))
	originClient := webchat.WithHeader("Origin", origin)
	for i := 0; i < 30; i++ {
		originClient.PostJSON("/api/webchat/session", map[string]any{}).AssertOK()
	}
	limited := originClient.PostJSON("/api/webchat/session", map[string]any{})
	limited.AssertStatus(429)
	if limited.Header.Get("Retry-After") == "" {
		t.Fatalf("webchat rate limit missing Retry-After: %#v", limited.Header)
	}
}

func TestPhase6ConcurrentConversationIngestPreservesQueueOrder(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "p6-ingest-order.sqlite")
	env := p6BaseEnv(map[string]string{
		"DATABASE_URL":     "sqlite:" + filepath.ToSlash(dbPath),
		"CACHE_STORE":      "memory",
		"QUEUE_CONNECTION": "database",
	})
	options := bootstrap.Options()
	options.Env = config.NewEnv(env)
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()
	ctx := client.Context()
	connection := gateways.Connection{
		Type: "gowa", Enabled: true, URL: "http://127.0.0.1:39999",
		Account: "p6-device", Device: "p6-device", Auth: "none",
		Secret: strings.Repeat("q", 40), Allowed: []string{"6281234567890@s.whatsapp.net"},
	}
	const total = 24
	var wait sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan error, total)
	for i := 0; i < total; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			message := gateways.Message{
				Account: "p6-device", Device: "p6-device",
				Chat: "6281234567890@s.whatsapp.net", Target: "6281234567890@s.whatsapp.net", Sender: "6281234567890@s.whatsapp.net",
				ID: fmt.Sprintf("p6-order-%02d", index), Text: "order test",
			}
			if _, err := inbox.Enqueue(ctx, "p6-wa", connection, message); err != nil {
				errs <- err
			}
		}(i)
	}
	close(start)
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent enqueue: %v", err)
	}
	messages, err := db.Select[struct {
		ID       int64  `db:"id"`
		EventKey string `db:"event_key"`
	}](ctx, "select id,event_key from chichi_messages where gateway_id=? order by id", "p6-wa")
	if err != nil || len(messages) != total {
		t.Fatalf("message rows: %v count=%d", err, len(messages))
	}
	jobs, err := db.Select[struct {
		Payload string `db:"payload"`
	}](ctx, "select payload from jobs order by id")
	if err != nil || len(jobs) != total {
		t.Fatalf("job rows: %v count=%d", err, len(jobs))
	}
	position := make(map[string]int, total)
	for i, row := range messages {
		position[row.EventKey] = i
	}
	last := -1
	for i, job := range jobs {
		found := -1
		for key, pos := range position {
			if strings.Contains(job.Payload, key) {
				found = pos
				break
			}
		}
		if found < 0 {
			t.Fatalf("job %d payload does not contain a known event key", i)
		}
		if found <= last {
			t.Fatalf("job order does not match conversation message order: job=%d message_position=%d previous=%d", i, found, last)
		}
		last = found
	}
}

func TestPhase6RetentionPrunesStaleSessionsWithAuditAndPreservesActiveData(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_RETENTION_DAYS": "30"}))
	ctx := client.Context()
	now := time.Now().UTC()
	old := now.Add(-45 * 24 * time.Hour)
	ciphertext, err := crypt.EncryptString(ctx, "{}")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		app, user, session string
		updated            time.Time
	}{
		{"chichi", "default", "p6-old-adk", old},
		{"chichi", "default", "p6-new-adk", now},
		{"chichi", "other-workspace", "p6-other-adk", old},
	} {
		if _, err := db.Exec(ctx, "insert into chichi_adk_sessions (app_name,user_id,session_id,ciphertext,revision,updated_at,created_at) values (?,?,?,?,?,?,?)",
			row.app, row.user, row.session, ciphertext, "rev1", row.updated, row.updated); err != nil {
			t.Fatal(err)
		}
	}
	insertSession := func(id, workspace, conversation string, lastSeen time.Time, expires time.Time) {
		t.Helper()
		if _, err := db.Exec(ctx, "insert into chichi_webchat_sessions (id,workspace,token_hash,visitor_hash,origin,conversation_id,status,subject,expires_at,last_seen_at,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?)",
			id, workspace, "token-"+id, nil, "https://p6.example", conversation, "active", nil, expires, lastSeen, lastSeen, lastSeen); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, "insert into chichi_webchat_messages (workspace,conversation_id,role,ciphertext,created_at) values (?,?,?,?,?)",
			workspace, conversation, "visitor", ciphertext, lastSeen); err != nil {
			t.Fatal(err)
		}
	}
	insertSession("p6-old-web", "default", "p6-old-conversation", old, old.Add(24*time.Hour))
	insertSession("p6-new-web", "default", "p6-new-conversation", now, now.Add(24*time.Hour))
	insertSession("p6-other-web", "other-workspace", "p6-other-conversation", old, old.Add(24*time.Hour))

	if err := inbox.Prune(ctx); err != nil {
		t.Fatalf("retention prune: %v", err)
	}
	if n, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where session_id=?", "p6-old-adk"); err != nil || n != 0 {
		t.Fatalf("stale ADK session retained: %v count=%d", err, n)
	}
	if n, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where session_id in (?,?)", "p6-new-adk", "p6-other-adk"); err != nil || n != 2 {
		t.Fatalf("active/other-workspace ADK sessions not preserved: %v count=%d", err, n)
	}
	if n, err := db.SelectOne[int64](ctx, "select count(*) from chichi_webchat_sessions where id=?", "p6-old-web"); err != nil || n != 0 {
		t.Fatalf("stale WebChat session retained: %v count=%d", err, n)
	}
	if n, err := db.SelectOne[int64](ctx, "select count(*) from chichi_webchat_messages where conversation_id=?", "p6-old-conversation"); err != nil || n != 0 {
		t.Fatalf("stale WebChat messages retained: %v count=%d", err, n)
	}
	if n, err := db.SelectOne[int64](ctx, "select count(*) from chichi_webchat_sessions where id in (?,?) and status='active'", "p6-new-web", "p6-other-web"); err != nil || n != 2 {
		t.Fatalf("active/other-workspace WebChat sessions not preserved: %v count=%d", err, n)
	}
	if n, err := db.SelectOne[int64](ctx, "select count(*) from chichi_webchat_messages where conversation_id in (?,?)", "p6-new-conversation", "p6-other-conversation"); err != nil || n != 2 {
		t.Fatalf("active/other-workspace WebChat messages not preserved: %v count=%d", err, n)
	}
	audit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Action: "retention.prune", Limit: 10})
	if err != nil || len(audit) != 1 || audit[0].Outcome != "success" {
		t.Fatalf("retention audit missing: %v %#v", err, audit)
	}
	if audit[0].Details["adk_sessions"] != float64(1) || audit[0].Details["webchat_sessions"] != float64(1) || audit[0].Details["webchat_messages"] != float64(1) {
		t.Fatalf("retention audit details: %#v", audit[0].Details)
	}

	disabled := tests.New(t)
	dctx := disabled.Context()
	if _, err := db.Exec(dctx, "insert into chichi_adk_sessions (app_name,user_id,session_id,ciphertext,revision,updated_at,created_at) values (?,?,?,?,?,?,?)",
		"chichi", "default", "p6-disabled-adk", ciphertext, "rev1", old, old); err != nil {
		t.Fatal(err)
	}
	if err := inbox.Prune(dctx); err != nil {
		t.Fatal(err)
	}
	if n, err := db.SelectOne[int64](dctx, "select count(*) from chichi_adk_sessions where session_id=?", "p6-disabled-adk"); err != nil || n != 1 {
		t.Fatalf("disabled retention deleted data: %v count=%d", err, n)
	}
}
