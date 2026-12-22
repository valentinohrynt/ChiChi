# Phase 6 — Production Readiness Hardening and Controlled Pilot Preparation Report

**Repository:** `D:\chatbot\ChiChi`

**Date:** 2026-12-21

**Branch:** `main`

**HEAD:** `34be867cf0f0644586fa02da9890e2abf1bcc09a`

**Final classification:** **READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING**

---

## 1. Executive summary

Phase 6 hardened ChiChi's operational surface and validated the new safeguards with controlled local and disposable-database tests. It did **not** deploy to production, contact real customers, call live external providers/channels, or change the existing application on port `8081`.

Completed work:

- Added a production configuration validator (`chichi:config-check`) and a production startup preflight that fails safely before serving/worker startup on critical configuration errors without printing secret values.
- Added `TRUSTED_PROXIES` and `TRUSTED_HOSTS` configuration for real reverse-proxy deployments; untrusted forwarded headers are stripped by the framework, verified by a trusted-proxy test.
- Added structured JSON access logging with `service=chichi`, `environment`, `request_id`, `method`, sanitized route pattern, actual status, duration, and outcome. Standard/streaming handlers are wrapped to capture real status without logging raw paths, tokens, headers, or bodies.
- Added `GET /api/health/live` and `GET /api/health/ready` (bounded DB check, fail-closed `503` on database unavailability) and corrected `/api/version` to report actual `live_messaging` state.
- Added application-level rate limits for administrator authentication failures, admin routes, WebChat session/message/stream endpoints, and MCP HTTP requests; webhook endpoints intentionally remain protected by signature/allowlist/dedup and reverse-proxy policies to preserve provider retry windows.
- Extended the opt-in `CHICHI_RETENTION_DAYS` cleanup to bounded, workspace-scoped stale ADK/WebChat session pruning with audit events, preserving active and other-workspace data.
- Prepared production deployment, reverse proxy/TLS, native MySQL/PostgreSQL backup and restore, monitoring/alerting, and controlled-pilot runbooks.
- Fixed a genuine concurrency/ordering defect: concurrent same-conversation webhook ingestion could enqueue jobs out of message order, causing repeated `earlier conversation turn unresolved` retries and failed jobs/backlog. Per-conversation ingest locking now keeps message insertion and job dispatch order aligned.
- Verified native PostgreSQL 16.16 and MySQL 8.4 backup/restore into disposable databases, including app startup/readiness/authenticated read-only admin checks against restored databases.
- Verified database interruption recovery (PostgreSQL container stop/start) with the staging app remaining alive, readiness failing closed, no orphan rows, and clean recovery.
- Verified actual staging process restart recovery for an in-flight durable workflow waiting for human approval, including duplicate approval rejection and idempotent replay.
- Ran bounded synthetic WebChat/ADK load and a 20-second soak test, provider timeout/failure recovery, and signed mock-gateway queue backlog/worker tests.
- All required Go tests, `go vet`, TypeScript typecheck, frontend production build, and `git diff --check` pass. `go test -race` was not run because CGO/C compiler is unavailable.

**Final classification:** **READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING** — see section 26. This classification does **not** authorize production rollout. Live external credentials/sandboxes, real TLS/reverse-proxy staging, human usability, race detection, and external monitoring/backup automation remain prerequisites.

---

## 2. Source branch, HEAD, and working-tree state

Observed baseline and final state:

| Item | Value |
|---|---|
| Current branch | `main` |
| HEAD commit | `34be867cf0f0644586fa02da9890e2abf1bcc09a` |
| Commit subject | `34be867 Redesign dashboard UI, add dark mode, feature flags and built-in agents` |
| Working tree | Dirty/uncommitted; prior Phase 1–5 work preserved |
| Commits created | None |
| Pushes performed | None |
| Branches created/switched | None |
| Reset/clean/revert/stash | None |
| Production deployment | None |
| Existing port `8081` | Left untouched (PID 31940 before and after) |

### Preserved pre-existing unrelated work

- `go.mod`, `go.sum` — pre-existing modified files, preserved.
- `chichi-fullscreen.patch` — pre-existing untracked file, preserved.
- All Phase 1–5 implementation work, assets, tests, documentation, deleted legacy runtime files, and previous acceptance reports (`PHASE_4_...`, `PHASE_5_...`) were left intact.
- No existing files were overwritten or discarded; all edits were incremental and scoped to Phase 6.

### Phase 6 files added

- `PHASE_6_PRODUCTION_READINESS_REPORT.md` (this report)
- `services/configcheck/configcheck.go`
- `commands/config_check.go`
- `services/requestlog/requestlog.go`
- `services/requestlimits/limits.go`
- `handlers/admin/ratelimit.go`
- `preflight.go`
- `tests/feature/phase6_production_readiness_test.go`
- `docs/PRODUCTION_DEPLOYMENT.md`
- `docs/BACKUP_AND_DISASTER_RECOVERY.md`
- `docs/OPERATIONS_AND_MONITORING.md`
- `docs/CONTROLLED_PILOT_RUNBOOK.md`

### Phase 6 files modified

- `main.go` — production preflight before server/worker startup.
- `bootstrap/app.go` — trusted proxy/host wiring, structured log base fields, request-log middleware, `chichi:config-check` registration.
- `services/services.go` — trusted proxy/host fields and `CHICHI_PAYMENT_API_KEY` runtime option propagation.
- `routes/api.go` — JSON liveness/readiness endpoints and accurate `/api/version`.
- `routes/web.go` — admin route throttle and failed-auth limiter.
- `routes/webhooks.go` — WebChat/MCP rate limits and standard-handler logging wrappers.
- `services/inbox/store.go` — per-conversation ingest lock and ordered dispatch fix.
- `services/inbox/memory.go` — bounded stale-session retention with audit.
- `services/requestlog/requestlog.go` — request access logging and standard-handler wrapper.
- `.env.example` — production security baseline hints and retention documentation.
- `docs/OPERATIONS.md`, `docs/CONFIGURATION.md`, `docs/INSTALLATION.md`, `docs/README.md`, `docs/OPERATIONS_EVOLUTION.md`, `docs/MEMORY.md` — links/adoption of Phase 6 operational guidance.

Final `git status --short` shows the combined pre-existing dirty working tree plus the Phase 6 files above. `git diff --check` passes. No commit or push was made.

---

## 3. Phase 5 baseline verification

- Read `PHASE_5_REAL_WORLD_ACCEPTANCE_REPORT.md` and re-checked its code/tests in the current tree.
- Phase 5's classification (`READY FOR LIMITED SANDBOX USE`) was treated as a baseline, not proof of production readiness or clean Git state.
- Phase 5 defect fixes remain present and covered in the final `go test -count=1 ./...` run:
  - ADK provider-attempt usage rows in `chichi_ai_usage` (`services/agent/metrics.go`).
  - Observability model/agent span double-count filtering (`services/observability/observability.go`).
  - WebChat fail-closed live switch (`handlers/webchat/webchat.go`).
  - Simple Reports zero-activity filtering (`resources/js/components/SimpleReports.tsx`).
  - Best-effort usage telemetry recovery (`recordAttemptUsage`).
- Phase 5 all-package test result reproduced in the final Phase 6 suite; no Phase 5 acceptance report was overwritten.
- Existing port `8081` process and prior staging cleanup were not disturbed.

---

## 4. Production configuration audit

### Gap matrix

| Gap | Existing implementation | Risk if unaddressed | Required action | Verification | Classification |
|---|---|---|---|---|---|
| No single production configuration validator | Framework environment parsing only | Insecure/missing production config could start or fail late with unclear errors | Add `chichi:config-check` with secret-safe output; add production startup preflight | `TestPhase6ConfigValidationDefectsAndCommand`; staging `config-check`; failing preflight test | **FIXED / VERIFIED** |
| Reverse-proxy trust not configurable from `.env` | Framework supported in code but app did not set `m.Proxies` | Incorrect client IP/scheme behind proxy or unsafe trust if wildcard | Wire `TRUSTED_PROXIES`/`TRUSTED_HOSTS` through `Configure`; validate format | Framework/Phase 6 trusted-proxy test; staging production-like requests with trusted loopback proxy | **FIXED / VERIFIED** |
| Production defaults could be insecure (memory cache/session, sync queue, debug, HTTP URL, weak/placeholder admin password) | Defaults existed in code but not validated as a production gate | Accidental insecure deployment or silent rate-limit/lock coordination failure | Add production checks for debug, HTTPS URL, admin strength, session cookie/encryption, shared cache/queue/session, APP_KEY, DB URL, retention bounds | Unit/config-check tests; bad production preflight exited 1 with expected findings | **FIXED / VERIFIED** |
| Optional integration prerequisites could be inconsistent | Individual handlers fail closed | Operator sees failure only after a request | Validate feature dependencies, WebChat origins, payments credentials/URL, requests mode/URL, TTS, vector/Qdrant, gateway config, SSO secret, provider/route warnings | Config-check test coverage; staging production deployments passed `Configuration is valid.` | **FIXED / VERIFIED** |
| `.env.example` lacked production baseline hints | Local defaults only | Operators might miss required hardening | Add commented secure production baseline (`SESSION_ENCRYPT`, secure cookie, JSON logs, trusted proxies/hosts) and retention note | Documentation/config review; builds/tests pass | **DOCUMENTED** |
| Real secrets/HTTPS/admin/provider credentials | Not present in repository or environment | Cannot validate live security/external integrations | Keep as operator/pilot prerequisites; never print secrets | Preflight/config-check sentinel test confirmed no password output | **EXTERNAL VALIDATION REQUIRED** |

### Implemented validation

`services/configcheck/configcheck.go` and `commands/config_check.go`:

- Validates `APP_KEY`/`APP_PREVIOUS_KEYS` with the configured cipher without outputting values.
- Validates `APP_URL` shape and requires `https://` in production; rejects `APP_DEBUG=true` in production.
- Validates administrator username/password length, format, and rejects common placeholder/default values.
- Validates `TRUSTED_PROXIES` via framework parser, warns on `*`, validates `TRUSTED_HOSTS`, rejects wildcard in production, and checks APP_URL host compatibility.
- Validates database URL shape and rejects `sqlite::memory:` in production.
- In production checks session security (`SESSION_HTTP_ONLY`, `SESSION_SECURE_COOKIE`, automatic secure proxy requirement, SameSite warning, encryption warning, memory driver rejection), shared `CACHE_STORE` requirement, durable `QUEUE_CONNECTION` requirement, JSON logging recommendation, log channel/retention warnings, and deployment ID warning.
- Checks feature dependencies (`MODEL_FALLBACK`→`UNIFIED_PROVIDER`, `WEBSITE_KNOWLEDGE`→`ADVANCED_RAG`, `WORKFLOW_DURABLE`→`WORKFLOW_STUDIO`, `AI_COPILOT`→`ADVANCED_CRM`), WebChat origins/live warnings/identity secret, payments credentials/URL, requests mode/URL, TTS configuration, vector/Qdrant/embedding warnings, gateway config parse validity, SSO warnings, optional relative registry paths, and legacy AI warning.
- With database checking enabled, runs bounded `SELECT 1` and verifies applied migration count against `migrations.All`.
- `chichi:config-check --skip-database` skips DB checks. Output is actionable error/warning codes + messages; no secrets are printed.

`preflight.go` runs for no-argument server, `chichi start`, `queue:work`, and `schedule:work`. It reads the `.env` from `APP_BASE_PATH` when present (otherwise framework root), and **fails production startup before listeners/workers start** when critical errors exist. Local and staging environments are unaffected.

### Staging configuration verification

- Production-like fresh PostgreSQL (`pg-prod`) and MySQL (`mysql-prod`) staging deployments: `chichi:config-check` returned `Configuration is valid.` after 41 migrations and sample catalog import; later queue/workflow staging deployment also passed after enabling workflow flags.
- Deliberately invalid production preflight test exited `1` with:
  - `production configuration check failed`
  - `config.app_key.missing`
  - `config.app_url.https`
  - `config.app_debug`
  - `config.admin.password`
  - `config.session.secure_proxy`
  - `config.cache.store`
  - no secret value printed.

### Remaining configuration limitation

Validation checks shape and known prerequisites; it cannot verify external credential ownership, live provider/channel availability, certificate validity, actual reverse-proxy TLS, or encrypted provider settings stored in the admin database.

---

## 5. Security audit

### Verified and implemented safeguards

- **Secrets:** `APP_KEY` invalid stops server startup; missing/invalid key is fatal in production preflight and config-check; no automatic key regeneration in normal startup. Admin passwords must be 16+ chars and non-placeholder in production. Config-check test with a sentinel admin password confirmed it never appears in stdout/stderr.
- **Session/browser baseline:** `.env.example` and config-check document/require `SESSION_ENCRYPT=true`, `SESSION_SECURE_COOKIE=true` (or trusted proxy setup), `SESSION_HTTP_ONLY=true`, SameSite Lax/Strict, shared database session storage in production; framework cookies remain HttpOnly by default.
- **Trusted proxy boundary:** `TRUSTED_PROXIES` only trusts configured IPs/CIDRs; untrusted peers have `Forwarded`/`X-Forwarded-*` headers stripped. Test confirmed trusted `10.0.0.1` with forwarded headers produced client `203.0.113.7` and `secure=true`; untrusted `192.0.2.1` kept `192.0.2.1` and `secure=false`.
- **Authentication/rate limiting:** admin failed auth attempts are limited per resolved client IP (10 failures per 5 minutes; 11th returns `429` with `Retry-After`), admin routes have an additional 300/min/IP bucket, WebChat session 30/min/IP, WebChat messages 120/min/IP, WebChat stream 60/min/IP, MCP HTTP 120/min/IP. Successful admin authentication clears the failure bucket. Limits use the framework cache; production config-check rejects memory/discard cache stores so limits/locks are shared.
- **Webhook protection:** webhook/payment endpoints continue to rely on secret/HMAC/signature verification, allowlists, deduplication and idempotency. No aggressive app-level IP throttle was added to webhook routes so legitimate provider retry bursts are not silently dropped; reverse-proxy rate policy is documented.
- **WebSocket/stream/headers:** request log excludes static assets, health probes, query strings, headers, cookies, bodies, tokens, and secrets; route patterns are logged. Standard/streaming handlers are wrapped to record real status and duration. Admin auth responses retain `Cache-Control: no-store, private`, `X-Frame-Options: DENY`, and `X-Content-Type-Options: nosniff`; framework security headers remain active.
- **Authorization/isolation:** existing RBAC, CSRF, auth/redirect, encryption, contact ACL/team scoping, private lookup, workflow/approved tools and idempotency tests pass in the full suite. Phase 5 WebChat live-switch fail-closed behavior retained and extended by request/route coverage.
- **Staging log hygiene check:** 13 production staging log lines (11 parsed `http_request` entries) contained `service/environment/request_id/route/status/duration_ms/outcome`; searches for admin password, PostgreSQL password, `Bearer <token>` patterns, raw feedback tokens and raw WebChat URL queries all returned false.
- **Disposable/native backup handling:** backups used temporary synthetic credentials via files/env, no production secrets printed; restore targets were explicitly empty disposable databases.

### Security limitations / not tested

- No external penetration test or security review of the host/reverse proxy.
- Actual TLS termination and browser Secure-cookie behavior behind a real HTTPS reverse proxy were not staged; only header simulation and config validation were exercised.
- Rate limits are IP-based for admin/WebChat (not per authenticated business user), and webhook routes deliberately have no app-level throttle; proxy/WAF tuning is required.
- No antivirus/content-disarm, malware scanning, or external secrets-manager integration is built in. Operator must protect `.env`, gateway JSON, backups and host filesystem.
- Live OAuth/MCP/payment webhook security and real provider credential redaction were not tested with live services.

---

## 6. TLS and reverse-proxy readiness

- ChiChi's Go HTTP listener does not terminate TLS itself; production must terminate TLS at a trusted reverse proxy. This is documented in [PRODUCTION_DEPLOYMENT.md](docs/PRODUCTION_DEPLOYMENT.md).
- Added concrete Common Nginx and Caddy edge examples with HTTPS redirect, HSTS/Referrer-Policy/Permissions-Policy suggestions, upload limits, forwarded headers, SSE buffering disabled (`proxy_buffering off`/`flush_interval -1`), and read timeouts above the WebChat agent deadline.
- Wired `TRUSTED_PROXIES` and `TRUSTED_HOSTS` into `bootstrap/app.go` and validated them in `configcheck`; host allowlist defaults to `APP_URL` host and subdomains.
- Staging production-like apps used `TRUSTED_PROXIES=127.0.0.1`, `TRUSTED_HOSTS=p6.example`, `Host: p6.example`, and `X-Forwarded-Proto: https` to simulate a trusted edge; health/readiness, admin auth, workflow restart and WebChat/queue tests succeeded.
- Firewall/private-port guidance is documented: expose only the HTTPS proxy; keep app, DB, queue and workspace manager (`8090`) on loopback/private networks.

**Status:** configuration, header trust and documentation are ready; **actual TLS certificate/proxy deployment validation is NOT RUN (requires an authorized staging proxy/domain/certificate).**

---

## 7. Database compatibility

| Database / engine | Phase 6 evidence | Result |
|---|---|---|
| SQLite | Full Go test suite uses SQLite in-memory/file; Phase 5 fresh staging SQLite 41 migrations and backup/restore retained; Phase 6 config/retention/queue-order tests use SQLite | **PASS** |
| PostgreSQL | Disposable `postgres:16.16-alpine` container (port `55433`): fresh `chichi_p6` and `chichi_p6_queue` deployments ran **41 migrations**, sample import (2 offerings, 1 knowledge), config-check valid, staging app/DB interruption/recovery/workflow/queue tests passed; native backup/restore verified | **PASS** (Phase 6 focused suites; full Phase 6 feature suite not re-run against PostgreSQL) |
| MySQL | Disposable `mysql:8.4` container (port `53307`): fresh `chichi_p6` ran **41 migrations**, sample import, config-check valid; native dump/restore and restored app read-only checks passed | **PASS** (Phase 6 focused backup/restore migration/app checks; full Phase 6 feature suite not re-run against MySQL) |
| Phase 4 baseline | Full feature/migration suites passed on MySQL 8.4.13 and PostgreSQL 16.16 in Phase 4; no schema migrations were added in Phase 6 | **Preserved baseline** |

No database constraints were weakened. No Phase 6 schema migration was required; all supported internal databases used the existing additive migration set.

---

## 8. MySQL backup and restore results

Environment: disposable Docker container `chichi-p6-mysql` (`mysql:8.4`, `127.0.0.1:53307`), database `chichi_p6` containing 41 migrations and synthetic sample catalog (2 offerings, 1 knowledge). Host lacked native `mysql`/`mysqldump`, so the matching container tools were used inside the disposable container; credentials came from a private temp env file (`MYSQL_PWD`), not command-line literals or output.

Procedure and observed results:

| Step | Observed result |
|---|---|
| Backup command | `mysqldump --single-transaction --quick --routines --triggers --events --hex-blob --set-gtid-purged=OFF chichi_p6 --result-file=/tmp/chichi_p6.sql` |
| Backup artifact | Copied outside container: **92,330 bytes**, SHA-256 `E2DC784BBE689CEB4FA2634DDFE773DA23166DB37F79D7910B7BA4C8932A7F29` |
| Isolated restore target | Created empty `chichi_p6_restore` (utf8mb4); copied backup back into container and imported from the restored file |
| Restore timing | **2,583 ms** |
| Row-count verification | Original vs restored equal: `migrations=41`, `offerings=2`, `knowledge=1`, `settings=0`, `sessions=0` |
| Schema/config validation | `chichi:config-check` returned `Configuration is valid.` against restored deployment |
| App verification | Started same binary with same `APP_KEY`, restored DB, port `18090`, `CHICHI_GO_LIVE=false`; `/api/health/ready` `200` (`database: ok`), `/api/version` `200` (`live_messaging:false`), authenticated `GET /admin` `200` (9,504 bytes), WebChat endpoint `404` (fail-closed) |

No production database was touched; container/dump/temp deployment removed after testing. MySQL native backup/restore has a real verified procedure and disposable drill evidence; production credentials/permissions and off-host encryption remain operator setup.

---

## 9. PostgreSQL backup and restore results

Environment: disposable Docker container `chichi-p6-postgres` (`postgres:16.16-alpine`, `127.0.0.1:55433`), `chichi_p6`. Backups used container `pg_dump` with private temp credentials/synthetic data.

| Step | Observed result |
|---|---|
| Backup command | `pg_dump -U postgres -Fc -d chichi_p6 -f /tmp/chichi_p6.dump` |
| Backup artifact | Copied outside container: **175,632 bytes**, SHA-256 `0F4C599E4DBEEB5D2AD6520A8CC62DBE35AF11C5C3A7AC42C83F7ABB09B64D78` |
| Backup timing | **444 ms** |
| Integrity check | `pg_restore --list` succeeded; TOC showed 450 entries |
| Isolated restore target | Created empty `chichi_p6_restore`; restored from host copy using `pg_restore --exit-on-error --no-owner --no-privileges` |
| Restore timing | **1,572 ms** |
| Row-count verification | Original vs restored equal: `migrations=41`, `offerings=2`, `knowledge=1`, `settings=0`, `sessions=0` |
| Schema/config validation | `chichi:config-check` returned `Configuration is valid.` against restored deployment |
| App verification | Started same binary with same `APP_KEY`, restored DB, port `18089`, `CHICHI_GO_LIVE=false`; `/api/health/ready` `200`, `/api/version` `200` (`live_messaging:false`), authenticated `GET /admin` `200` (9,504 bytes), WebChat endpoint `404` |

No production database was touched; temp container/artifacts removed. Native PostgreSQL restore prerequisites (matching client major version, extensions if any, role grants) are documented in `docs/BACKUP_AND_DISASTER_RECOVERY.md`.

---

## 10. Backup policy and recovery objectives

Created **`docs/BACKUP_AND_DISASTER_RECOVERY.md`** covering:

- What must be backed up together: internal database, `.env`/`APP_KEY`/`APP_PREVIOUS_KEYS`, `storage/app`, gateway/plugin/MCP/CA files, and externally collected logs.
- RPO/RTO/retention/encryption/off-host/access/alerting policy template; **no unvalidated production RPO/RTO is claimed**. Measured restore times above are local dry-run measurements only.
- SQLite portable backup/restore (existing verified `chichi:backup-create`/`chichi:backup-restore`) including checksum/quick_check/empty-target rules.
- Native MySQL and PostgreSQL backup/restore commands, credential-handling guidance, restore validation and app verification.
- Restore safety: always restore into a new/empty isolated target; never overwrite a live DB; preserve `APP_KEY`; verify schema/data/readiness before cutover.
- Restore drill checklist and explicit `NOT RUN` handling when infrastructure is unavailable.
- **Data lifecycle policy:** `CHICHI_RETENTION_DAYS=0` default disables automatic pruning; when 1–3650, docs explain message erasure and bounded stale ADK/WebChat session cleanup with audit; business/financial/audit records are intentionally retained; backups retain pre-deletion data until retention expires; key backup/rotation and restore interactions documented.

**Remaining gap:** ChiChi has no built-in backup scheduler, off-host uploader, or encryption-at-rest implementation for backups. Operators must schedule commands and securely encrypt/store backups externally. The procedure is documented and locally drilled; no automated backup job was activated.

---

## 11. Logging, monitoring, and alerting readiness

### Implementation

- Framework structured `log/slog` logging supports `LOG_CHANNEL=stderr|stdout|daily` and `LOG_FORMAT=json|text`; documented production baseline is `LOG_CHANNEL=stderr`, `LOG_FORMAT=json`, bounded daily retention when using `daily`.
- `bootstrap/app.go` `LogHandler` now adds base fields `service=chichi` and `environment=<APP_ENV>` to every app/framework log record.
- New `services/requestlog` middleware emits `msg/message="http_request"` info entries with `method`, sanitized route pattern, `status`, `duration_ms`, `outcome`; framework `request_id` is attached through context. Health `/up`, `/api/health/live`, `/api/health/ready`, static assets, and widget asset requests are excluded from access logs.
- Standard/streaming handlers (webhooks, feedback, WebChat API, payment webhook, MCP) are wrapped via `requestlog.Wrap` so actual status written directly to the connection (including streams/errors) is logged with a fixed sanitized route pattern.
- Never logs raw request paths/query parameters, headers/cookies, bodies, prompts/messages, tokens, passwords, or API keys. Existing audit/traces are encrypted in DB; external log collection should ingest JSON stderr/stdout without adding sensitive payload captures.

### Staging evidence

- Production-like PostgreSQL staging app logs (stderr JSON) produced 11 parsed `http_request` entries with all required fields (`service`, `environment`, `request_id`, `method`, `route`, `status`, `duration_ms`, `outcome`) across admin provider setup, version, WebChat session/message, WebChat failure, and later workflow/webhook paths.
- Test confirmed `/api/health/live`, `/api/health/ready`, `/up` do not create access-log lines; `/feedback/secret-token-abc` logged route `/feedback/{token}` with status `404`, and the raw token never appeared in logs.
- Secret-leak checks over staging logs: admin password, PostgreSQL password, Bearer token patterns, raw feedback token, raw WebChat query URLs — all false.
- Staging DB interruption produced structured errors/warnings without secret values.

### Monitoring/alerting specification

Created **`docs/OPERATIONS_AND_MONITORING.md`** with vendor-neutral guidance:

- JSON log collection from process/container stderr, log level/package override warnings, disk/retention cautions.
- Health endpoint semantics and probe configuration.
- Signals/alerts for availability, readiness/DB, HTTP 5xx/4xx, admin auth anomalies (401/429), queue backlog/failed jobs, worker/scheduler presence, delivery states (`delivery_unknown`, `human_pending`, pending age), AI provider errors/latency/cost, webhook verification failures, backup completion/age/checksum/restore drills, and host disk/memory/CPU.
- Read-only SQL examples for delivery states, provider usage errors, and job/failed-job counts; note SQLite/MySQL/PostgreSQL date syntax differences.
- Incident quick responses (readiness 503, provider outage, `delivery_unknown`, backlog, auth/abuse, secret leak).
- Alert thresholds are explicitly labeled starter/pilot-tuning suggestions, not production-validated values. No real operator alerts were sent during testing.

**Remaining gap:** External log shipping, alert delivery, dashboards, retention, and threshold tuning are deployment/operator setup, not implemented or verified against a live observability backend.

---

## 12. Health and readiness endpoint validation

Implemented in `routes/api.go`:

| Endpoint | Contract | Verification |
|---|---|---|
| `GET /up` | Framework liveness page `200`; bypasses app middleware/dependency checks | Staging `/up` returned 200 before, during DB outage, and after restart; unit test returned 200 with unavailable DB |
| `GET /api/health/live` | `200 {"status":"alive"}`; no dependency check | Phase 6 test `TestPhase6ReadinessFailsClosed...` and staging passed |
| `GET /api/health/ready` | Bounded 2s `SELECT 1`: `200 {"status":"ready","checks":{"database":"ok"}}` or `503 {"status":"not_ready","checks":{"database":"unavailable"}}` | Unit test with `db.Unavailable` returned 503 without DB error details; staging during PostgreSQL stop returned `503` in ~2ms; after restart returned 200; final readiness after soak/load/queue tests returned 200 |
| `GET /api/version` | Actual `live_messaging` state plus app/engine/framework version (removed stale hardcoded `phase:foundation`, `live_messaging:false`) | Unit/staging tests: `live_messaging:true` in live staging app, `false` in restored read-only app; no secrets included |

Readiness intentionally reports only database dependency; it does not claim workers, scheduler, provider, or gateway health. Monitoring guide covers those separately. `/api/health/ready` timeouts/errors do not expose connection strings or stack traces.

---

## 13. Session retention and data lifecycle

### Implemented change

`services/inbox/memory.go` (`Prune`, scheduled daily as `chichi-retention`):

- Preserves `CHICHI_RETENTION_DAYS=0` as disabled (no-op); accepts 1–3650 days (out-of-range handled by config-check as error).
- Existing resolved-conversation erasure remains gated by active/unresolved checks.
- Added bounded cleanup of stale encrypted **ADK sessions** (`app_name='chichi'`, `user_id='default'`, `updated_at < cutoff`, ordered limit 100) and **WebChat sessions/messages** (`workspace='default'`, `last_seen_at < cutoff`, limit 100 sessions; messages deleted transactionally with each session).
- Writes a `retention.prune` audit event (`chichi_audit_events`, encrypted) with retention days and deletion counts when any records were removed; logs a structured `retention_pruned` info line.
- Does not delete financial/business/audit/trace/usage/workflow/document records; does not touch other workspaces in the new session cleanup; active/unresolved data is preserved.

### Regression test

`TestPhase6RetentionPrunesStaleSessionsWithAuditAndPreservesActiveData`:

- With retention 30 days, inserted old/new ADK rows, old/new WebChat sessions/messages, and an old row in `other-workspace`.
- After `inbox.Prune`: old `default` ADK/WebChat data deleted; new `default` rows preserved; `other-workspace` old rows preserved; audit `retention.prune` has counts `adk_sessions=1`, `webchat_sessions=1`, `webchat_messages=1`.
- With retention disabled (`CHICHI_RETENTION_DAYS=0`), old ADK row remained.

### Policy/limitations

- Lifecycle policy documented in `docs/BACKUP_AND_DISASTER_RECOVERY.md` and `docs/MEMORY.md`; backups retain deleted rows until backup expiry.
- `chichi-retention` runs in the scheduler; actual scheduler execution was not separately staged with aged data, but the direct `inbox.Prune` logic and audit are tested. No automatic age-based pruning exists when retention is 0; operators must choose and review retention settings. No legal-hold flag or per-workspace retention configuration was added (single-workspace deployment model; default workspace scoped).

---

## 14. Database interruption recovery

Controlled staging: production-like app (`pg-prod`, port `18087`) against disposable PostgreSQL 16.16 container, synthetic WebChat + local mock provider.

| Step | Observed result |
|---|---|
| Before outage | WebChat session/message succeeded; DB counts before stop: sessions 2, webchat messages 4, AI usage 2 |
| Simulate interruption | `docker stop chichi-p6-postgres` |
| Liveness during outage | `GET /up` → `200`; app process PID remained alive |
| Readiness during outage | `GET /api/health/ready` → `503` `{"status":"not_ready","checks":{"database":"unavailable"}}` in ~2ms |
| Write during outage | `POST /api/webchat/session` → `500` fail safely; no orphan session created |
| Restore DB service | `docker start chichi-p6-postgres`; PostgreSQL ready in ~431ms |
| Recovery | Readiness returned `200`; post-outage WebChat session/message succeeded; app PID unchanged (no restart) |
| Post-recovery DB counts | sessions 3 (+1), webchat messages 6 (+2), AI usage 3 (+1), ADK sessions 3, `delivery_unknown=0` |
| Duplicate/side-effect check | No duplicate outbound or orphan session; message/usage deltas matched exactly one recovered turn |

**Verdict:** **PASS** for PostgreSQL service interruption in isolated staging. MySQL database interruption and database corruption/disk failure scenarios were **NOT RUN** separately.

---

## 15. Durable workflow recovery

### Existing regression coverage

Full suite passes:
- `TestWorkflowVersionsRollbackAndDurableApproval` (fresh engine/store instance reading persisted DB run/approval/checkpoint, duplicate idempotency replay).
- `TestWorkflowApprovalGatedEmailNodeIdempotency`, `TestAgentADKDelegationAndLegacyRuntimeNormalization`, workflow integration/isolation tests; no architecture change to workflow durable stores.

### Actual staging process restart evidence

Controlled PostgreSQL staging deployment (`queue-prod`, port `18095`), workflow Studio/durable flags enabled:

1. Published `p6-restart-flow` with `incoming_message` → `human_approval` → `end` (`302`).
2. Ran via `/admin/workflows/run` with idempotency key `p6-restart-idem`; returned `run_id` `008c8983c6ceed32d13e65aac9378c9b`, status `waiting_approval`, approval ID present.
3. Stopped the staging server process (PID 36308) and started a fresh process (PID 26172) on the same port/DB/config.
4. After restart, `/admin/workflows/run?id=...` debug showed status `waiting_approval`, approval pending, events 3 — persisted state recovered.
5. Approved via `/admin/workflows/approvals` (`APPROVE`) → `302`; debug showed status `completed`, checkpoint sequence 3.
6. Duplicate approval attempt → `409`; idempotent replay of run idempotency key → `200` same run ID, status `completed`.

**Verdict:** **PASS** for durable workflow run/approval recovery across actual server process restart. The test workflow used human approval/end nodes (no external side effect); side-effecting workflow idempotency is covered by existing workflow/booking/audio tests, not a live external service.

---

## 16. Concurrency and idempotency tests

### Existing coverage retained (full suite)

- Concurrent booking creation idempotency (`TestConcurrentBookingCreationIsIdempotent`).
- Concurrent ADK turns on one conversation do not corrupt session state (`TestPhase4SessionIsolationConcurrencyAndFailureRecovery/concurrent_turns...`).
- Duplicate webhook deduplication (Phase 4 channel tests, Telegram, Phase 5 commerce duplicate confirmation).
- Provider interruption, failed delivery `delivery_unknown` never retried, scheduled recovery exactly once, Phase 5 backlog recovery.
- Studio stale revision rejection/rollback, provider/route stale revision, payment idempotency/webhooks, workflow idempotency, integration auth/authorization concurrency tests.

### New Phase 6 concurrency defect found and fixed

During a staging 100-webhook burst for one conversation using the database queue, only 7 messages were sent after 90s while 93 remained pending and 93 jobs exhausted retries with `earlier conversation turn unresolved`. Root cause: `inbox.Enqueue` locked per event key and dispatched jobs outside the lock, so concurrent same-conversation messages could insert message rows in one order and enqueue jobs in another; the worker requires earlier message IDs to resolve before later turns, causing retries/failures/backlog.

Fix in `services/inbox/store.go`:

- Lock key is now the conversation `scope` (`chichi:ingest:<scope>`), ensuring same-conversation message insertion and job dispatch are serialized while different conversations remain concurrent.
- Dispatch occurs inside the lock so queue job order matches message ID order.
- Added short bounded polling (`acquireIngestLock`, 10ms, 5s max) instead of the framework's 250ms blocking helper to avoid artificial latency/timeouts under bursts; timeout returns an error so provider can retry safely.
- Duplicate detection remains inside the lock; duplicate events return duplicate without a second dispatch.

Regression `TestPhase6ConcurrentConversationIngestPreservesQueueOrder`: 24 concurrent same-scope `inbox.Enqueue` calls against a fresh database-queued test app; asserts 24 message rows and 24 jobs whose payload event keys follow message ID order. Staging re-test (fresh `chichi_p6_queue` PostgreSQL DB/gateway):

- 100 concurrent signed same-scope webhooks: `202` ×100, enqueue 1,780ms; all **100** messages `sent`, **0** failed jobs, **0** remaining jobs, **100** mock-gateway outbound sends, peak queue backlog **100**, total elapsed 17,522ms, worker alive after drain, readiness `200`; worker memory max 47,665,152 bytes.

**Verdict:** **PASS** for controlled concurrency/idempotency; the discovered ordering defect is fixed with regression coverage and staging verification.

---

## 17. Load and soak test results

All tests were bounded synthetic local tests against the production-like staging app/PostgreSQL with local mock provider/gateway; no real AI provider or customer channel was contacted. CPU usage and long-duration multi-hour soak were not measured.

### Bounded WebChat/ADK concurrency test

- Concurrency 8 workers, each created a session and sent 8 turns (64 messages), keep-alive HTTP.
- Duration: **820 ms**; throughput **78.05 messages/s**; **0 errors**; statuses: session `200` ×8, message `200` ×64.
- Session latency: avg 48.26ms, min 35.8ms, p50 46.44ms, p95/p99 61.24ms, max 61.24ms.
- Message latency: avg 93.52ms, min 72.14ms, p50 91.03ms, p95 122.14ms, p99 129.07ms, max 129.07ms.
- App working set: before 36,106,240 bytes → max 51,003,392 → after 51,838,976 bytes.
- Mock provider working set: before 60,686,336 → max 63,225,856 → after 63,008,768 bytes.
- PostgreSQL connections: before 2 → max 9 → after 9; final readiness `200`.
- Provider stats at end: count 67 (includes prior setup smoke calls; no provider error status was observed).

### 20-second bounded soak

- Concurrency 8, duration 20,057ms, 3 turns per session, each session fresh visitor/origin-compatible forwarded IP; all requests returned `200`; **0 errors**.
- Completed: **643 sessions**, **1,921 messages**; throughput **95.78 messages/s**.
- Session latency: avg 9.99ms, min 6.91, p50 9.41, p95 12.3, p99 32.0, max 35.94ms.
- Message latency: avg 79.95ms, min 65.49, p50 78.75, p95 93.92, p98/p99 105.68, max 117.34ms.
- App working set: before 51,838,976 → max 51,838,976 → after 49,963,008 bytes (no upward growth observed in this short window).
- Mock provider working set: before 63,008,768 → max 64,802,816 → after 64,802,816 bytes.
- PostgreSQL connections: before 9 → max 9 → after 9.
- DB deltas: sessions +643, `chichi_webchat_messages` +3,842 (2 per visitor/agent message sequence including existing history behavior), `chichi_ai_usage` +1,921, `chichi_execution_traces` +11,526; final readiness `200`.

### Provider timeout/failure behavior

Staging mock provider set to hang 7,000ms against a route/provider timeout of 5,000ms:

- Message request failed safely in **5,074ms**, returned user-safe `temporarily unavailable` state with no fabricated agent reply; readiness remained `200`.
- Restoring mock mode to normal: next session/message recovered successfully in **65ms** with a normal reply.

### Queue backlog/worker test

- Fresh staging PostgreSQL DB `chichi_p6_queue`, port `18095`, database queue, one `queue:work --queue=chatbot` worker, mock GOWA gateway and mock provider.
- 100 signed allowlisted same-conversation webhooks enqueued concurrently in **1,780ms**; peak `jobs` backlog **100**.
- All **100** messages became `sent`; `jobs=0`, `failed_jobs=0`, gateway outbound sends `100`; total elapsed **17,522ms**; worker remained alive; worker working-set max **47,665,152 bytes**; readiness `200`.

**Scope limitation:** these are synthetic local measurements, not a production capacity guarantee. Queue consumer concurrency=1/worker scaling, database failover, multi-hour memory behavior, provider rate-limit storms, and live provider latency were not soak-tested.

---

## 18. Race detection result

Command attempted:

```text
go test -race ./...
```

Observed output/exit:

```text
go: -race requires cgo; enable cgo by setting CGO_ENABLED=1
RACE_EXIT=2
```

Environment:

- `go env CGO_ENABLED` = `0` (`CC` defaults to `gcc`).
- `gcc`, `clang`, and `cl` are not installed (`MISSING`).
- Toolchain was not changed/reinstalled, per Phase 6 rules.

**Status: NOT RUN.** Required prerequisites: CGO-enabled Go toolchain with a working C compiler. Exact command in a suitable Linux or MinGW-w64 Windows environment:

```bash
CGO_ENABLED=1 go test -race ./...
```

No race-detection PASS is claimed.

---

## 19. Deployment and rollback procedure

Created **`docs/PRODUCTION_DEPLOYMENT.md`** with an executable operator procedure covering:

1. Supported runtime/build requirements (Go 1.27+, Node version from `package.json`, Poppler/Tesseract optional, database choices).
2. Required `.env` values and secret handling; production config baseline and config-check.
3. Frontend build/static asset embedding; Dockerfile/compose behavior.
4. Database preparation and forward-only migrations (`migrate --force`, one runner).
5. `chichi start` process supervision (server + catalog/chatbot workers + scheduler), systemd example, graceful shutdown, optional bounded worker restart, Docker notes.
6. Nginx/Caddy reverse-proxy/TLS examples, trusted proxies, firewall/private ports, SSE streaming settings, security headers.
7. Health checks (`/up`, `/api/health/live`, `/api/health/ready`, `/api/version`) and log collection.
8. Fresh installation steps.
9. Upgrade maintenance procedure with mandatory backup/restore verification.
10. Distinct rollback guidance:
    - application-only rollback (previous binary, additive tables left intact);
    - rollback after database migration (forward-only, restore verified backup to new empty target, maintenance window, data-loss caveat);
    - disaster recovery from backup (isolated restore/validation before cutover; never overwrite live data).
11. Operational limitations (no built-in TLS, SQLite-only portable backup, single isolated workspace model, config-check does not test live providers/channels).

Staging evidence supporting the procedure: binary build, fresh migrations (41), config-check, production-like startup on ports 18087/18090/18095, graceful stop/restart for workflow/DB interruption, native backup/restore and restored app startup. **Not run:** actual systemd/cron/system service installation, real reverse-proxy/TLS certificate cutover, rolling production deploy, and production rollback rehearsal.

---

## 20. Configuration validation

- Added `chichi:config-check [--skip-database]` command in `commands/config_check.go`; registered in `bootstrap/app.go`.
- Added `services/configcheck/configcheck.go` with secret-safe fatal errors vs warnings, feature dependency checks, DB connectivity/migration checks.
- Added `preflight.go` production startup gate in `main.go` for no-arg server and `start`, `queue:work`, `schedule:work`.
- Added regression tests `TestPhase6ConfigValidationDefectsAndCommand` (valid production config 0 errors/0 warnings; invalid production config expected 17 error codes plus warnings; command failure/success; sentinel secret absent from output).
- Added `TRUSTED_PROXIES`/`TRUSTED_HOSTS` support in `bootstrap/app.go` and `services/services.go`, with validation in `configcheck` and trusted-proxy behavior test.
- Staging production configs passed `Configuration is valid.`; invalid production preflight failed closed before listening; staging HTTP/logging/readiness verified actual runtime path.

---

## 21. Controlled pilot plan

Created **`docs/CONTROLLED_PILOT_RUNBOOK.md`** and completed planning without activating a live pilot:

- **Scope:** one isolated deployment/workspace, one named business administrator, one authorized AI provider/model route, one verified messaging channel initially (synthetic/explicitly authorized allowlisted customers only), restricted commerce/tool permissions, no automatic external payment/booking side effects.
- **Limits:** per-route `max_cost_microusd` guard (plus provider-account monthly billing alerts; no built-in monthly quota), Agent Studio `max_calls`/`max_depth`, explicit sender allowlists and rate limits, human supervision/handoff queue.
- **Prerequisites:** authorized provider/channel sandbox ownership/credentials; DNS/TLS/reverse proxy/trusted proxies; `chichi:config-check` pass; dedicated DB/migrations; verified backup + restore drill with same `APP_KEY`; external JSON log collection and alert delivery; restricted tool/knowledge setup; channel webhook/allowlist/dedup/outbound sandbox verification; operator training.
- **Activation:** baseline freeze, backup/verify, configure only required flags/providers/channel with `CHICHI_GO_LIVE=false`, preflight/health/log checks, enable live switch narrowly, synthetic allowlisted smoke, bounded observation window, checkpoint review against success metrics/stop conditions.
- **Emergency disable/rollback:** stop live switch/service, disable features, reconcile `delivery_unknown` externally without blind retries, rollback application/config or restore verified backup into new empty target, never overwrite live DB.
- **Success metrics/stop conditions:** readiness stability, zero duplicate outbound/unauthorized side effects, verified facts/handoffs, cost/error bounds, no secret leakage; immediate pause on data loss/duplicate delivery/unreconciled uncertainty/security/backup failure.
- **Current status:** live credentials and authorized sandbox ownership were not provided in this environment, so live activation remains **BLOCKED / NOT TESTED**. Existing application `CHICHI_GO_LIVE` and port `8081` were not altered.

---

## 22. Defects fixed and regression tests

### Phase 6 defects fixed

| # | Defect | Root cause / impact | Fix | Regression / evidence |
|---|---|---|---|---|
| 1 | No production configuration validation/startup fail-safe; trusted proxy env not wired | Missing/weak production settings could start or run behind proxy incorrectly | Added `configcheck`, `config-check` command, production preflight; wired `TRUSTED_PROXIES`/`TRUSTED_HOSTS` | `TestPhase6ConfigValidationDefectsAndCommand`; trusted proxy test in `TestPhase6ReadinessFailsClosed...`; invalid preflight exited 1; staging valid configs passed |
| 2 | No structured application request logging; first implementation missed real status/duration for standard handlers | Standard `http.Handler` routes stream/write directly, so middleware could not see actual status; raw paths could leak tokens | Added `requestlog` middleware for web handlers + `requestlog.Wrap` for standard/streaming routes; log sanitized route pattern and real status after handler; base `service/environment` log attrs | `TestPhase6RequestLoggingMatchesTheHealthContract`; staging 11 parsed production log entries; token/secret leak checks false |
| 3 | Missing health/readiness dependency endpoint and stale `/api/version` phase/live flag | Liveness `/up` does not prove DB readiness; version hardcoded false | Added `/api/health/live`, `/api/health/ready` bounded DB check, accurate `/api/version` | Phase 6 readiness tests; staging DB outage 503/restart 200 |
| 4 | Missing application-level abuse limits for admin auth/admin endpoints and public WebChat/MCP routes | Public/long-running endpoints relied only on external proxy | Added auth failure limiter and route throttles via shared cache; documented proxy/webhook policy | `TestPhase6AdminAndWebChatRateLimits` (10 failures→429; 30 sessions→429) |
| 5 | Stale ADK/WebChat session rows were not covered by opt-in retention and retention actions lacked audit trail | Operational session data accumulated; cleanup not auditable | Extended `inbox.Prune` with bounded workspace-scoped session/message pruning and `retention.prune` audit | `TestPhase6RetentionPrunesStaleSessionsWithAuditAndPreservesActiveData` |
| 6 | Concurrent same-conversation webhook ingestion could reorder queue jobs vs message IDs | `inbox.Enqueue` locked per event and dispatched outside lock; worker guarded earlier unresolved turns, causing retry exhaustion/failed jobs/backlog (observed 7/100 sent, 93 pending/failed) | Lock by conversation scope and dispatch inside lock; short bounded polling for lock acquisition | `TestPhase6ConcurrentConversationIngestPreservesQueueOrder` (24 concurrent); staging 100 same-scope webhooks all 100 sent, 0 failed jobs |

No Phase 6 defect required changing ADK-only architecture, weakening assertions, or relaxing security controls. Existing Phase 5 defect fixes remain intact.

---

## 23. Full test results

### Final automated commands (working tree, after all Phase 6 code changes)

```text
go test -count=1 ./...
```

**PASS** — all packages with tests passed:

- `app`, `app/database/migrations` (41 migration/schema tests)
- `app/services/agent`, `app/services/agent/adk`, `app/services/agent/context`, `app/services/agent/providers`, `app/services/agent/structured`, `app/services/agent/tokenizer`
- `app/services/automation`, `app/services/backup`, `app/services/booking`, `app/services/crm`, `app/services/datasource`, `app/services/evaluation`, `app/services/gateways`, `app/services/integrations`, `app/services/knowledge`, `app/services/observability`, `app/services/operators`, `app/services/payments`, `app/services/queuerouting`, `app/services/rag`, `app/services/speech`, `app/services/vector`, `app/services/webchat`, `app/services/workflow`, `app/services/workflowapp`, `app/services/workspacedirectory`
- `app/tests/feature` — **12.999s**, includes Phase 4, Phase 5 and Phase 6 acceptance tests

Packages without test files were reported as `[no test files]`; no package failure.

```text
go vet ./...
git diff --check
```

**PASS** (`FINAL_P6_VET_DIFF_OK`).

```text
npm run types:check
npm run build
```

**PASS** (`tsc --noEmit`; production build completed `✓ built in 645ms`, `FINAL_P6_FRONTEND_OK`).

Targeted Phase 6 tests included:

```text
go test -count=1 ./tests/feature -run TestPhase6 -v
```

All passed: config validation/command, request logging/health contract, readiness/trusted proxies, admin/WebChat rate limits, concurrent conversation queue ordering, retention pruning.

### Additional disposable/staging checks

- Native MySQL dump/restore: PASS (section 8).
- Native PostgreSQL dump/restore: PASS (section 9).
- Staging PostgreSQL DB interruption/recovery: PASS (section 14).
- Staging workflow process restart/recovery: PASS (section 15).
- Staging queue burst/worker test: PASS (section 17).
- Synthetic bounded load/soak/timeout: PASS (section 17).
- `go test -race ./...`: NOT RUN (section 18).

---

## 24. NOT TESTED / NOT RUN / BLOCKED items

### Live external validation — NOT TESTED

- OpenAI, Google Gemini, OpenRouter, Ollama, and external OpenAI-compatible provider calls: **NOT TESTED** (no authorized credentials; Ollama unreachable).
- WhatsApp/GOWA, Instagram/GramRift, Telegram, Email, external Website Chat live sandbox deliveries: **NOT TESTED** (no authorized sandbox accounts/credentials; local GOWA container not used without confirmed ownership).
- Real payment/refund webhooks, booking provider reservations, external TTS/STT, Voyage/Qdrant, website crawling, MCP/stdio external tools, OAuth/IdP live flows: **NOT TESTED**.
- Human usability with real business operators: **NOT TESTED** (0 participants; expert walkthrough from Phase 5 baseline only; no new human trial in Phase 6).

### Environment-limited — NOT RUN

- `go test -race ./...`: **NOT RUN** — CGO_ENABLED=0, no C compiler; prerequisite `CGO_ENABLED=1` + gcc/clang/MinGW.
- Actual TLS termination/certificate validation and production reverse-proxy deployment: **NOT RUN** — requires authorized staging domain/certificate/proxy.
- Full Phase 6 feature/migration suites against MySQL/PostgreSQL: **NOT RUN** — Phase 6 ran focused migration/backup/restore/app checks on both; Phase 4 full-suite results remain baseline.
- MySQL database interruption/failover and corruption-recovery drill: **NOT RUN** — only PostgreSQL interruption staged.
- Production systemd/service-manager deployment, rolling upgrade and rollback rehearsal: **NOT RUN** (procedures documented; staging process start/stop/migration/restore/restart exercised only).
- Long-duration multi-hour soak and CPU profiling: **NOT RUN** (20s soak + bounded concurrency only; memory/DB connections measured).
- External log shipping/dashboard/alert delivery and backup scheduler/off-host upload/encryption-at-rest automation: **NOT RUN** (configuration/spec documented only).

### External authorization / infrastructure — BLOCKED

- Controlled live pilot activation: **BLOCKED** pending authorized provider/channel sandbox credentials and ownership sign-off, production-like TLS/proxy staging, backup/restore policy approval, monitoring setup, and pilot owner sign-off.

---

## 25. Remaining production blockers

1. **Live provider/channel sandbox acceptance** for the intended pilot provider and channel (currently NOT TESTED; must use authorized credentials/accounts and synthetic/allowlisted recipients).
2. **Real HTTPS/TLS reverse-proxy staging** with certificate, secure cookies, forwarded headers, firewall/private-port checks, and SSE timeout validation (documented, not staged with real TLS).
3. **Human operator usability trial** with real business users (currently 0 participants; Simple Mode expert walkthrough only).
4. **Race detection** must run in a CGO-enabled environment with a C compiler (`CGO_ENABLED=1 go test -race ./...`).
5. **External log collection/alerting and backup automation** must be deployed and tested (structured logs/health/readiness code is ready; no external collector, off-host encrypted backup job, or alert delivery verified).
6. **Production deployment/rollback rehearsal** under the real service manager/reverse proxy, including migration rollback/restore decision drill (procedures documented; only local staging process restart/restore verified).
7. **MySQL/PostgreSQL full-suite regression and MySQL interruption/corruption drill** if those engines will be production primary (Phase 6 focused checks passed, full Phase 6 suite not re-run there).
8. **Retention/legal policy approval** before enabling `CHICHI_RETENTION_DAYS>0`; default 0 remains safe/no automatic pruning.
9. **Long-duration soak/load and provider rate-limit/storm testing** plus external provider spend cap verification (no built-in monthly billing quota).
10. **External side-effect sandbox** for payments/booking/tools/OAuth/MCP if enabled beyond the initial single-channel pilot.

---

## 26. Final readiness classification

# READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING

**Basis:** Phase 6 application and operational hardening is substantially complete for local/controlled environments. Production configuration validation and startup fail-safe, trusted-proxy/session/security baseline, structured logging, liveness/readiness, rate limiting, opt-in session retention with audit, native MySQL/PostgreSQL backup/restore drills, database interruption recovery, durable workflow process-restart recovery, queue ordering fix, bounded load/soak, and deployment/pilot documentation were implemented and verified with **no unresolved critical application defect** in the tested scope.

**Why not READY FOR CONTROLLED PRODUCTION PILOT:** Live external provider and channel integrations remain **NOT TESTED** because no authorized credentials/sandbox accounts were available; actual TLS/reverse-proxy staging, real human operator usability, race detection, external log/alerting and backup automation, and production deployment/rollback rehearsal remain outstanding. This classification does **not** authorize production rollout or a live pilot. Complete the prerequisites in sections 24-25 and obtain explicit pilot-owner authorization before enabling `CHICHI_GO_LIVE` anywhere outside disposable test infrastructure.

---

## Current-tree re-verification addendum (2026-12-22)

This addendum records a read-only verification of the current dirty working tree (`main`, HEAD `34be867cf0f0644586fa02da9890e2abf1bcc09a`, 168 status entries, no commits/pushes/branch changes). It preserves the original Phase 6 evidence above while confirming the current tree still satisfies the Phase 6 safeguards after later uncommitted work (including migration 42 for the acceptance budget ledger).

### Current commands

| Command | Result |
|---|---|
| `go test -count=1 ./...` | **PASS** — all packages, including `app/tests/feature` (`10.845s`) |
| `go test -count=1 -v ./tests/feature -run '^TestPhase6'` | **PASS** — all 6 Phase 6 tests (config validation/command, request logging, readiness/proxy trust, rate limits, concurrent ingest order, retention) |
| `go vet ./...` | **PASS** — exit `0` |
| `npm run types:check` | **PASS** — exit `0` |
| `npm run build` | **PASS** — 623 modules transformed, Vite Plus build succeeded |
| `git diff --check` | **PASS** |
| `go test -race ./...` | **NOT RUN** — current environment still has `CGO_ENABLED=0`, `CC=gcc`, and no `gcc`/`clang`/`cl` compiler |
| `npm run check` (repo-wide) | **FAIL** — reports pre-existing formatting issues in 22 unrelated files; those files were not modified by Phase 6 and were left untouched to preserve existing work. `types:check` and production build pass; Phase 6 changed no frontend source files. |

### Current-schema native backup/restore re-drill

Disposable Docker containers `postgres:16.16-alpine` (`127.0.0.1:55444`) and `mysql:8.4` (`127.0.0.1:53308`) were created with synthetic credentials/data only and removed after the drill. No production database or real customer data was used.

| Engine | Current migrations | Backup / integrity | Restore + validation | Restored app check |
|---|---|---|---|---|
| PostgreSQL | `42` (source = restored) | `pg_dump -Fc`: `180,949` bytes, SHA-256 `0900B4E6AF40FA8EF7B7E92E4472E5EC19A4B7AE3B2B85561A5A599ACA8A36DF`; `pg_restore --list` showed `458` TOC entries; backup `287 ms` | `pg_restore --exit-on-error --no-owner --no-privileges` into empty `chichi_p6r_restore`: `1,261 ms`; counts match `migrations=42, offering=1, knowledge=1, budget=0`; `chichi:config-check` returned `Configuration is valid.` | `/up` `200`, `/api/health/ready` `200` (`database: ok`), `/api/version` `200` (`live_messaging:false`), authenticated `GET /admin` `200`; no generated secret in staging logs |
| MySQL | `42` (source = restored) | `mysqldump --single-transaction --quick --routines --triggers --events --hex-blob --set-gtid-purged=OFF`: `94,610` bytes, SHA-256 `13534AAB65AB5DA2650049B1A854DB1CDEC5D77557DF9CEB0A9BD552A09F1018`; backup `411 ms` | Import into empty `chichi_p6r_restore` (`utf8mb4`): `2,677 ms`; counts match `migrations=42, offering=1, knowledge=1, budget=0`; `chichi:config-check` returned `Configuration is valid.` | `/up` `200`, `/api/health/ready` `200` (`database: ok`), `/api/version` `200` (`live_messaging:false`), authenticated `GET /admin` `200`; no generated secret in staging logs |

Both disposable containers, temporary staging directories, `.env`/credential material, backup copies and scripts were removed; current check confirmed zero remaining test containers/artifacts and no listener on `55444`/`53308`/`18321`/`18322`. Port `8081`, existing GOWA/PostgreSQL containers, repository `.env`, and production data were untouched.

### Classification after re-verification

The final classification remains **B. READY FOR PILOT PREPARATION - EXTERNAL VALIDATION PENDING**. No unresolved critical application defect was found in the tested current-tree scope. Live external provider/channel sandbox validation, real TLS/reverse-proxy staging, human operator usability, race detection, external monitoring/log shipping and backup automation, production service-manager deployment/rollback rehearsal, and explicit pilot-owner authorization remain outstanding; this does not authorize production rollout.
