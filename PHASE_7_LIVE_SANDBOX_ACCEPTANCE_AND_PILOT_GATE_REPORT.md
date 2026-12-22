# Phase 7 — Authorized Live Sandbox Validation and Controlled Pilot Gate Report

**Repository:** `D:\chatbot\ChiChi`

**Date:** 2026-12-21

**Branch:** `main`

**HEAD:** `34be867cf0f0644586fa02da9890e2abf1bcc09a`

**Final classification:** **READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING**

**Controlled production pilot decision:** **NO-GO**

---

## 1. Executive decision

**Final classification: `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`.**

**Controlled production pilot GO/NO-GO: NO-GO.**

Phase 7 validated the application, configuration, PostgreSQL deployment, TLS protocol layer, cross-process webhook ordering, monitoring/alerting path, encrypted backup/restore, failure recovery, and security behavior in isolated disposable infrastructure. It also found and fixed three genuine application defects (shared-cache failover validation, PostgreSQL case-sensitive search, and missing structured access logs for standard-route middleware failures).

However, no authorized live AI provider credentials, messaging-channel sandbox ownership, public TLS/domain staging, external monitoring backend, off-host backup destination, or real business-operator usability participants were available. Live provider/channel acceptance, real TLS/domain acceptance, real human usability, race detection, and production infrastructure validation therefore remain **NOT TESTED / NOT RUN / BLOCKED**. This classification does **not** authorize a live pilot or production rollout.

No production deployment, production database access, customer contact, real payment/booking/refund, or change to the existing application on port `8081` was performed.

---

## 2. Source branch, HEAD, and working-tree state

Observed before and after Phase 7 work:

| Item | Value |
|---|---|
| Current branch | `main` |
| HEAD commit | `34be867cf0f0644586fa02da9890e2abf1bcc09a` |
| Commit subject | `34be867 Redesign dashboard UI, add dark mode, feature flags and built-in agents` |
| Working tree | Dirty/uncommitted; Phase 1–6 work and unrelated files preserved |
| Commits created | None |
| Pushes performed | None |
| Branches created/switched | None |
| Reset/clean/revert/stash | None |
| Production deployment | None |
| Existing application on `:8081` | Left untouched (PID `31940` before and after) |

### Preserved work

- `go.mod`, `go.sum`, and `chichi-fullscreen.patch` were preserved.
- Existing Phase 1–6 implementation, tests, docs, deleted legacy runtime files, and prior reports (`PHASE_4_INDEPENDENT_ADK_ACCEPTANCE_REPORT.md`, `PHASE_5_REAL_WORLD_ACCEPTANCE_REPORT.md`, `PHASE_6_PRODUCTION_READINESS_REPORT.md`) were not overwritten.
- Pre-existing untracked/modified files unrelated to Phase 7 were left in place.

### Phase 7 changes

- `services/configcheck/configcheck.go` — reject production `CACHE_STORE=failover` unless its first store is shared; clarify validation error.
- `docs/CONFIGURATION.md`, `docs/PRODUCTION_DEPLOYMENT.md` — document shared primary cache/lock requirement.
- `services/agent/catalog.go` — portable case-insensitive catalog/knowledge search.
- `services/mcpserver/server.go` — portable case-insensitive MCP catalog/knowledge search.
- `services/requestlog/requestlog.go` — log rendered middleware failures/short-circuits on standard routes.
- `tests/feature/phase7_live_sandbox_and_pilot_gate_test.go` — Phase 7 regression tests.
- `PHASE_7_LIVE_SANDBOX_ACCEPTANCE_AND_PILOT_GATE_REPORT.md` — this report.

All temporary staging scripts, binaries, certificates, credentials, databases, processes, and logs were kept outside the repository and removed after acceptance.

---

## 3. Phase 6 baseline verification

- Re-read `PHASE_6_PRODUCTION_READINESS_REPORT.md`; it contains all 26 required sections and classified Phase 6 as `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`.
- Confirmed current branch/HEAD matched the Phase 7 baseline requirements and that prior uncommitted work was preserved.
- Phase 6 application safeguards remained present and were re-exercised in Phase 7:
  - Production configuration validation and startup preflight.
  - Trusted proxy/host configuration and untrusted forwarded-header stripping.
  - Structured `http_request` logging with request IDs and sanitized route patterns.
  - `/up`, `/api/health/live`, `/api/health/ready`, and accurate `/api/version`.
  - Admin/WebChat/MCP rate limits.
  - Opt-in workspace-scoped retention pruning with audit.
  - Per-conversation ingest lock and ordered queue dispatch.
  - ADK-only runtime architecture.
- Phase 6's known gaps (actual TLS/domain staging, live providers/channels, human usability, race detection, external monitoring/backup automation) were treated as open items, not assumed passing.
- Phase 6 defects remained fixed under full regression on SQLite and PostgreSQL; no Phase 6 change was reverted or weakened.

---

## 4. Pilot configuration selected

### Candidate intended controlled-pilot configuration

| Dimension | Selected candidate | Rationale / status |
|---|---|---|
| AI provider | **OpenRouter** (candidate; model not selected) | Existing root `.env` already sets `AI_PROVIDER=openrouter`; OpenRouter is the configured intended provider direction. `AI_API_KEY` and `AI_MODEL` are empty. **NOT TESTED.** |
| Messaging channel | **WhatsApp via GOWA** (candidate sandbox only) | GOWA is the primary first-channel adapter supported by the project and has local tooling/tests; however no authorized sandbox account, gateway ownership, or allowlisted real/sandbox recipient was supplied. Existing local GOWA containers were **not** assumed authorized and were not used. **NOT TESTED.** |
| Workspace | Single isolated `default` workspace | Matches ChiChi's isolated-deployment model and pilot runbook. |
| Administrator | One named administrator | Not supplied/authorized; local staging used a synthetic administrator only. |
| Database | **PostgreSQL 16.16** | Selected as intended production-like backend for coordination, multi-instance readiness, and full Phase 7 compatibility/backup testing. |
| Shared infrastructure | `CACHE_STORE=database`, `SESSION_DRIVER=database`, `QUEUE_CONNECTION=database`, shared PostgreSQL | Required for cross-process ingest locks, rate limits, sessions, and durable queue workers. |
| Tools/permissions | Restricted support assistant with read-only catalog/knowledge tools; no payments/booking/refunds; human escalation available | Staging used synthetic catalog/knowledge and local mock provider/gateway. No live financial side effects. |
| Recipients | Synthetic/sandbox allowlisted recipients only | No authorized real recipient existed. All staging recipients were synthetic. |

### Why the pilot remains blocked

No authorized live provider + channel combination exists in the environment. The candidate configuration is suitable for the first controlled pilot once credentials, sandbox account ownership, authorized recipients, and operator approvals are supplied.

---

## 5. Authorization and credential-availability status

Credential availability was checked without printing values:

| Requirement | Observation | Result |
|---|---|---|
| Live AI provider API key | Root `.env`: `AI_API_KEY` empty, `AI_MODEL` empty; no provider credential present in process environment | **MISSING / BLOCKED** |
| Messaging gateway credentials / sandbox ownership | Root `.env`: `CHICHI_GATEWAYS_FILE` empty; no authorized GOWA/GramRift/Telegram/Email sandbox account or recipient allowlist supplied | **MISSING / BLOCKED** |
| Existing local GOWA container | Present (`gowa-whatsapp_go-1` on `:3000`) but ownership/authorization for Phase 7 testing was not established | **NOT USED / NOT ASSUMED AUTHORIZED** |
| Production DNS/certificate | No authorized staging domain, certificate, or TLS reverse-proxy infrastructure supplied | **MISSING / BLOCKED** |
| External log/alert destination | No authorized external collector/alert receiver supplied | **MISSING / NOT TESTED** (local receiver used instead) |
| Off-host backup destination | No authorized off-host encrypted storage supplied | **MISSING / NOT TESTED** (local isolated vault used instead) |
| Real business operators | No participants recruited/consented for Phase 7 | **MISSING / NOT TESTED** |
| Named pilot owner sign-off | Not supplied | **BLOCKED** |

No credentials were requested to be pasted in the terminal or report. No secrets were printed, committed, or included in test output/logs.

---

## 6. Live provider validation

### Status: **NOT TESTED — BLOCKED**

No authorized OpenRouter, OpenAI, Gemini, Ollama, or external OpenAI-compatible credentials/sandbox were available. No live provider call was made, and no live provider result is claimed.

| Required live check | Result | Notes |
|---|---|---|
| Credential authentication | **NOT TESTED** | No live credential supplied |
| Model availability | **NOT TESTED** | `AI_MODEL` empty |
| Basic text generation | **NOT TESTED** | — |
| ADK tool declarations | **NOT TESTED** live; synthetic ADK tests pass | Existing/local tests cover ADK tool schemas and execution |
| Tool-call round trip | **NOT TESTED** live; local mock provider round trip passed | Staging mock provider returned ADK `search_offerings`/`finish` calls through ADK |
| Tool-result handling | **NOT TESTED** live; local synthetic product result verified | `P7 Rain Jacket`/`IDR 499.00`/`Stock: 7` matched PG data; unpublished product absent |
| Multi-turn context | **NOT TESTED** live; automated local scenario passed on SQLite and PostgreSQL | `TestPhase5BusinessScenariosAThroughF` |
| Structured output | **NOT TESTED** live | No provider account |
| Usage metadata / cost attribution | **NOT TESTED** live; local synthetic usage rows verified | 69 local mock provider calls; 3 error rows; tokens recorded; provider-reported-cost rows 0 (estimated cost not conflated with reported cost) |
| Provider latency / timeout | **NOT TESTED** live; local synthetic timeout verified | Local 7s hang vs 3s provider timeout: request failed safely in ~3.06s with HTTP 200 user-safe unavailable message and `chichi_ai_usage` status 504 |
| Rate-limit handling | **NOT TESTED** live; existing adapter/unit tests pass | No live 429 sandbox |
| Invalid credential handling | **NOT TESTED** live; local synthetic 401 verified | Local mock 401 produced safe unavailable response and usage row 401; no secret leaked |
| Safe fallback | **NOT TESTED** live; fallback disabled in candidate staging config | Existing Phase 4 fallback tests pass; no live fallback provider |

### ADK-only runtime verification

- No second agent runtime was introduced.
- Full regression suites (SQLite and PostgreSQL) include ADK-only architecture and runtime selection tests: `TestADKOnlyArchitecture...`, Phase 4 ADK lifecycle, tool security, delegation, workflow, and routing tests.
- Local staging WebChat execution ran through ADK with the mock OpenAI-compatible provider adapter and synthetic business data.
- Provider adapters did not bypass ADK in tested paths; usage records and trace/audit paths were exercised by full suite and staging.

---

## 7. Live messaging channel validation

### Status: **NOT TESTED — BLOCKED**

No authorized WhatsApp/GOWA, Instagram/GramRift, Telegram, Email, or external Website Chat sandbox account/recipient was available. Local mock gateway testing is **not** live channel acceptance.

| Live channel flow/check | Result | Local synthetic evidence |
|---|---|---|
| Valid inbound webhook accepted | **NOT TESTED** live | Local signed webhooks accepted `202`; 60 concurrent + duplicate test |
| Invalid signature rejected | **NOT TESTED** live | Staging invalid signature returned `401 invalid_signature`; no message row created |
| Duplicate webhooks no duplicate action | **NOT TESTED** live | 10 concurrent duplicates across two processes → one `202`, nine `200`, one row/job |
| Workspace/conversation resolution | **NOT TESTED** live | Local allowlisted synthetic conversation processed correctly |
| Correct assistant profile | **NOT TESTED** live | Synthetic Studio `support` profile selected |
| ADK executes using intended provider | **NOT TESTED** live | Local mock provider used through ADK adapter |
| Tool permissions/business policies | **NOT TESTED** live | Restricted tools + allowlist tests passed |
| Outbound reaches authorized recipient | **NOT TESTED** live | Local mock gateway confirmed 61 synthetic sends in multi-process run |
| Delivery status accurate | **NOT TESTED** live | Gateway failure produced `delivery_unknown`; successful sends `sent` |
| Retry does not duplicate message | **NOT TESTED** live | Duplicate webhook after `delivery_unknown` did not resend; prior Phase 5/6 tests cover delivery idempotency |
| Outage fails safe | **NOT TESTED** live | Local provider timeout/503/401, gateway 500, DB stop all failed safely |
| Recovery does not replay side effects | **NOT TESTED** live | Local provider recovery succeeded; `delivery_unknown` not retried; DB recovery resumed without restart |
| Logs/traces diagnostics without message/secret leakage | **NOT TESTED** live | Local 23 log files scanned: no known secret, WebChat token, or message marker leaks |

No payments, refunds, bookings, or financial actions are part of the initial candidate pilot; no real or sandbox external transaction was performed.

---

## 8. End-to-end business acceptance

### Live external acceptance: **NOT TESTED — BLOCKED**

Scenarios A–F were not executed against a live provider and live messaging channel because those integrations were unavailable/unauthorized. No external result is fabricated.

### Local synthetic equivalents executed

All corresponding automated scenarios passed in the full SQLite and PostgreSQL suites; selected staging scenarios also ran under production-like config/TLS with local mocks.

| Scenario | Required behavior | Local synthetic evidence | Result |
|---|---|---|---|
| A — Product discovery | Match catalog facts; hide unpublished products | `TestPhase5BusinessScenariosAThroughF/A_product_discovery...` passed on SQLite & PostgreSQL; staging TLS WebChat reply matched seeded `P7 Rain Jacket`, `IDR 499.00`, `Stock: 7`, excluded `P7 Unpublished Secret Jacket` | **PASS (local synthetic)** / **NOT TESTED live** |
| B — Business knowledge | Grounded answer; refuse unsupported policy | `TestPhase5BusinessScenariosAThroughF/B_business_knowledge...` passed SQLite & PostgreSQL | **PASS (local synthetic)** / **NOT TESTED live** |
| C — Multi-turn clarification | Retain context across turns | `.../D_multi-turn_clarification...` passed SQLite & PostgreSQL | **PASS (local synthetic)** / **NOT TESTED live** |
| D — Restricted commerce action | Review/prepare/confirm; idempotent; no external transaction | `.../C_commerce_request_review_and_confirmation_without_external_transaction` passed SQLite & PostgreSQL | **PASS (local synthetic)** / **NOT TESTED live** |
| E — Human escalation | Stop unauthorized action; hold conversation for operator | `.../E_escalation_holds_conversation...` passed SQLite & PostgreSQL | **PASS (local synthetic)** / **NOT TESTED live** |
| F — Failure recovery | Safe failure; accurate status; no duplicate side effect | `TestPhase5ReliabilityDeliveryRecoveryAndBacklog` passed; staging provider timeout/503/401, gateway failure → `delivery_unknown`, DB interruption/recovery all passed | **PASS (local synthetic)** / **NOT TESTED live** |

Related verification:
- Product/knowledge search case-insensitivity was specifically tested against PostgreSQL via `TestPhase7SearchToolsAreCaseInsensitive` (passed on both SQLite and PostgreSQL).
- Staging business data was synthetic (`P7 Rain Jacket`, `P7-RAIN-1`, `P7 Returns Policy`); no real customer or product data was used.
- Provider timeout produced a safe “temporarily unavailable” reply; no fabricated answer.
- Gateway failure produced `delivery_unknown`; duplicate webhook did not create a second dispatch; no blind retry.
- Database interruption left `/up` at `200`, readiness at `503 {not_ready, database unavailable}`, failed WebChat session `500`, and recovery readiness `200` in 482 ms without restarting app processes.

---

## 9. HTTPS/TLS and reverse-proxy verification

### Real public domain/certificate acceptance: **NOT TESTED**

No authorized public/staging domain or public-CA certificate existed. Per Phase 7 instructions, an isolated self-signed test CA/server certificate and isolated Go reverse proxy were used **only for internal protocol verification**. Nginx/Caddy examples remain documentation, not a validated deployment.

### Isolated TLS protocol verification (self-signed test CA, hostname `p7.example`)

| Check | Observed result | Verdict |
|---|---|---|
| HTTP → HTTPS redirect | HTTP `308` to `https://p7.example/admin?x=1` | **PASS** (isolated) |
| Certificate chain validation with test CA + SNI hostname | `GET /api/health/live` → `200 {"status":"alive"}` | **PASS** (isolated) |
| Wrong hostname rejected | `ERR_TLS_CERT_ALTNAME_INVALID` | **PASS** |
| Untrusted certificate rejected without test CA | `UNABLE_TO_VERIFY_LEAF_SIGNATURE` | **PASS** |
| Trusted host restriction | Forged `Host: evil.example` over TLS → `400` | **PASS** |
| Secure session cookie | `p7_session`: `Secure`, `HttpOnly`, `SameSite=Lax` | **PASS** |
| XSRF cookie | `Secure`; intentionally readable by JS (`HttpOnly` absent) | **PASS** |
| Admin security headers | `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Cache-Control: no-store, private`; proxy adds HSTS, Referrer-Policy, Permissions-Policy | **PASS** |
| CSRF cross-site protection | Cross-site POST without token → `403`, `X-CSRF-Error: token-mismatch`; same-origin request passed CSRF (reached disabled workflow route `404`) | **PASS** |
| Trusted proxy forwarded headers | Proxy sets `X-Forwarded-Proto: https`, preserving inbound host; app treats request secure and enforces trusted host | **PASS** (isolated) |
| Untrusted forwarded headers stripped | Direct peer to app with `TRUSTED_PROXIES=10.0.0.1` sending `X-Forwarded-Proto: https` still received session cookie **without** `Secure` (HttpOnly true) | **PASS** |
| Request size limits | App webhook 70 KiB → `413`; proxy 11 MiB (limit 10 MiB) → `413` `Request body too large` | **PASS** |
| Streaming/SSE through proxy | `/api/webchat/stream` → `200 text/event-stream`; first chunk in **10 ms**, message event in **411 ms**; proxy flush not buffering | **PASS** |
| Local WebChat/TLS synthetic E2E | Session `200`, message `200`, synthetic product facts correct, unpublished product absent | **PASS (local mock)** |
| Timeouts configured | Proxy: read-header 5s, read 30s, write 200s, upstream response-header 160s, upstream dial 5s; app/agent timeouts unchanged | Configured; not load-tested against real edge |
| Internal staging ports not publicly exposed | Staging app, proxy, mocks, alert sink, PostgreSQL all bound `127.0.0.1` only | **PASS** (staging only; production firewall/NAT **NOT TESTED**) |

**Remaining:** real public CA validation, real DNS/domain, production Nginx/Caddy/firewall configuration, certificate renewal, and browser Secure-cookie behavior on the actual pilot topology remain **NOT TESTED**.

---

## 10. Multi-process webhook ordering analysis

### Implementation finding

- Phase 6's ingest ordering lock is `cache.Lock("chichi:ingest:"+scope, 30s)`.
- With `CACHE_STORE=database` (and Redis where supported), framework `DatabaseStore.AcquireLock` is a shared database-backed lock (atomic `insert or ignore` + expiry takeover in shared cache lock table), so it coordinates across independent application processes.
- With `CACHE_STORE=memory`, locks are process-local and only guarantee ordering inside one process.
- With `CACHE_STORE=failover`, framework distributed locks always use the **first** failover store. A `memory` first store would therefore be process-local even if a database store is listed as fallback.
- Production `chichi:config-check` already rejected `memory`/`discard`, but Phase 7 found it incorrectly accepted `failover` with `memory` first. **Fixed** to require a shared primary store (`database`/`redis`) for failover; production docs updated.
- Deployment constraint made explicit: multi-instance web deployments must use a shared primary cache store and shared durable queue (and shared session store); single-process/memory-cache mode must not be treated as cross-process ordering-safe.

### Isolated two-application-process test

Two independent `chichi-p7.exe` OS processes (`127.0.0.1:18187` and `127.0.0.1:18188`) shared one disposable PostgreSQL 16.16 database, `CACHE_STORE=database`, and `QUEUE_CONNECTION=database` (one chatbot worker initially paused, then started).

| Check | Observed result | Verdict |
|---|---|---|
| Concurrent same-conversation webhooks | 60 unique signed webhooks (30 per app process) → all `202`; enqueue 886 ms | **PASS** |
| Peak queue backlog | 60 jobs observed | **PASS** |
| Message ID ↔ job dispatch ordering | 60 messages + 60 jobs; `ordering_violations=0` | **PASS** |
| Duplicate prevention across processes | 10 concurrent identical webhooks split across both processes → `1×202`, `9×200`; 130 ms; exactly one message row created | **PASS** |
| Worker drain | 61 messages drained in 6,680 ms via single worker; all `sent` | **PASS** |
| Failed/stuck/orphan jobs | `jobs=0`, `failed_jobs=0`, `non_sent=0`, `delivery_unknown=0` | **PASS** |
| Outbound side-effect count | Synthetic mock gateway sent exactly 61 (one per unique incoming), 61 outbound records | **PASS** |
| Worker health after drain | Worker process alive; readiness `200` | **PASS** |

**Scope limitation:** one queue worker was staged. Multi-worker contention/sharding was not separately staged; worker execution still uses the shared per-conversation lock and row-state idempotency. PostgreSQL full suite including queue ordering test passed.

---

## 11. Concurrency and race detection

### Race detection: **NOT RUN**

```text
go test -race ./...
go: -race requires cgo; enable cgo by setting CGO_ENABLED=1
exit code 2
```

Environment observed:
- `CGO_ENABLED=0`; `CC=gcc` default.
- `gcc`, `clang`, `cl`, and `zig` are not installed.
- No CGO-enabled compiler toolchain was available; no system toolchain was installed and no fake passing result was manufactured.

**Prerequisite:** `CGO_ENABLED=1` with a working C compiler, then `go test -race ./...` in a suitable Linux or MinGW-w64 environment. Race safety is **not claimed**.

### Concurrency verification completed

- Two-process ingest ordering and duplicate prevention (section 10): **PASS**.
- Phase 7 regression cases:
  - `TestPhase7FailoverCacheRequiresSharedPrimaryStore` — PASS SQLite & PostgreSQL.
  - `TestPhase7SearchToolsAreCaseInsensitive` — PASS SQLite & PostgreSQL.
  - `TestPhase7StandardRouteMiddlewareFailuresAreLogged` — PASS SQLite & PostgreSQL.
- Full suite retained concurrent booking idempotency, ADK session concurrency/isolation, workflow idempotency, webhook duplicate/dedup, and provider fallback tests: **PASS** on SQLite and PostgreSQL.
- Staging failure tests verified provider timeout/503/401, gateway failure → `delivery_unknown`, duplicate retry safety, DB outage/readiness fail-closed/recovery, and no blind retry: **PASS**.

---

## 12. Human usability results

### Status: **NOT TESTED**

- **Real business-operator participants: 0.**
- No usability sessions were conducted because no real target operators were available/recruited for this environment.
- No task completion times, navigation findings, confidence ratings, or user quotes were fabricated.
- Phase 5's expert cognitive walkthrough remains the only prior usability evidence; it does not replace real target-operator testing.
- The 12 required tasks (dashboard comprehension, setup, assistant configuration, product/knowledge entry, channel status, finding/responding to conversations, failure comprehension, reports, human-intervention recognition, safe assistant pause) remain **NOT TESTED** with real operators.

**Required next step:** recruit at least three (target five) consenting real target business operators and run the controlled synthetic-workspace usability study described in Phase 7 section 11. Fix only material usability defects found.

---

## 13. Monitoring and alerting results

### Isolated self-hosted/vendor-neutral path exercised

A local Node JSON log collector + read-only PostgreSQL checks + HTTP alert dispatcher sent test alerts to a non-customer local HTTP alert sink. This verifies a vendor-neutral path is workable; it is not a claim that an external production monitoring stack was deployed or validated.

### Results

| Signal | Evidence | Verdict |
|---|---|---|
| Structured app logs collected | 90 `http_request` entries parsed across app instances | **PASS** |
| Request correlation IDs preserved | 90 unique `request_id` values; 0 required fields missing | **PASS** |
| Access log includes middleware failures | DB outage WebChat `500` recorded as `http_request` after fix; `http_5xx` alert received | **PASS** |
| Secrets/sensitive content redacted | 23 log files scanned; app key/admin/provider/gateway/DB secrets, WebChat bearer token, synthetic message marker: all absent | **PASS** |
| Application failures visible | 1 framework error line + 1 structured `http_request` 5xx entry captured | **PASS** |
| Database readiness failure visible | Readiness poll saw `503`; `readiness_failure` alert delivered; recovery observed | **PASS** |
| Queue backlog observable | Peak 61 jobs; `queue_backlog` alert delivered at 60 jobs | **PASS** |
| Provider errors/latency observable | 69 mock provider usage rows; 3 error rows (`504`, `503`, `401`); max latency 3,000 ms; provider failure alerts delivered | **PASS (local)** |
| Delivery failure/unknown observable | Gateway failure → `delivery_unknown`; alert delivered; no retry | **PASS (local)** |
| Backup failure observable | Failed backup job logged `pg_dump_failed`; `backup_failure` alert delivered | **PASS** |
| AI usage/cost review | Usage summary: 69 calls, 400 input tokens, 133 output tokens, 0 provider-reported cost rows; full suite verifies estimated vs reported cost separation | **PASS (local tests)** |
| Alert delivery to non-customer test destination | 7 alerts delivered across 6 rules: `queue_backlog`, `backup_failure`, `provider_failure` (×2), `delivery_unknown`, `readiness_failure`, `http_5xx` | **PASS** |

**Remaining:** real production log shipping, dashboard/query layer, on-call routing, alert deduplication/escalation, retention, and external alert delivery to authorized pilot operators are **NOT TESTED** (no external infrastructure supplied).

---

## 14. Automated backup and restore results

### Intended pilot database: PostgreSQL 16.16

An isolated executable backup job (`backup-job.js`) and isolated scheduler loop were tested against disposable PostgreSQL; backup files were encrypted with AES-256-GCM using a random 32-byte test key in a restricted temp key file, stored in a temp vault whose ACL allowed only the current user and `SYSTEM`.

### Backup automation evidence

| Step | Observed result | Verdict |
|---|---|---|
| Isolated schedule/executable job | Scheduler ran 5 ticks at 2,000 ms intervals; 5/5 completed | **PASS (isolated local)** |
| Backup format | `pg_dump -Fc` custom format; plaintext 419,092 bytes; encrypted 419,128 bytes; TOC entries 446 | **PASS** |
| Encryption/auth/integrity | AES-256-GCM header + IV + tag; ciphertext SHA-256, plaintext SHA-256, `pg_restore --list` verified | **PASS** |
| Backup duration | 467, 458, 478, 519, 482 ms across 5 runs | Recorded |
| Access permissions | Vault/key ACL: only `<local-user>` full control and `SYSTEM`; no Users/Everyone | **PASS (temp infra)** |
| Retention | Retention configured 3; after 5 runs exactly 3 `.p7bak` + 3 manifests remained; 2 older synthetic pairs removed | **PASS (test vault only)** |
| Failure simulation | `P7_BACKUP_DB=p7_missing_db` → exit 1, `pg_dump_failed`, 158 ms, no partial artifact; `backup_failure` alert delivered | **PASS** |
| Restore into isolated target | New clean `chichi_p7_restore`; restore 1,825 ms; counts equal: migrations 41, offerings 2, knowledge 1, provider_configs 1, settings 1, webchat_sessions 1, webchat_messages 2, messages 61, jobs 0, failed_jobs 0, ai_usage 63, audit_events 3, traces 0 | **PASS** |
| Relationship/data verification | WebChat orphan rows 0 original/restored; synthetic offering and knowledge exact match | **PASS** |
| Restored app startup | `chichi:config-check` valid; `/up` 200; readiness 200; `/api/version` 200 (`live_messaging:false`); authenticated `GET /admin` 200 (21,204 bytes); WebChat 404 fail-closed; restored offering read `P7-RAIN-1|P7 Rain Jacket|49900|7` | **PASS** |

### Policy / RPO / RTO distinction

- Isolated test backup cadence was 2 seconds for 5 ticks; restore time measured 1.825 s for the test dataset. These are **test drill observations**, not a production RPO/RTO commitment.
- Production backup frequency, retention duration, off-host encrypted storage, key management, and restore RTO must be configured and accepted by the pilot owner.
- **Off-host storage and production OS scheduler service were NOT TESTED** because no authorized external storage/scheduler was supplied. The local scheduler loop is not a substitute for managed production scheduling/off-host backup.

---

## 15. Security review

### Phase 6/7 areas re-inspected

| Area | Review / verification | Finding |
|---|---|---|
| Production preflight/config validation | Reviewed fail-closed path; fixed failover-cache production gap; valid staging config passed; tests pass | **No unresolved critical defect**; gap fixed |
| Trusted proxy/host | `TRUSTED_PROXIES`/`TRUSTED_HOSTS` wiring reviewed; TLS staging trusted/untrusted tests passed; forged Host rejected `400` | **PASS** |
| Rate limits | Admin auth/admin, WebChat, MCP limits present; existing tests pass; standard-route middleware limit rejection now logged | **PASS** |
| Session/cookie security | Database sessions, encryption, Secure/HttpOnly/SameSite Lax verified through isolated TLS; untrusted HTTP did not receive Secure flag | **PASS** |
| CSRF | Cross-site request without token → `403 token-mismatch`; same-origin accepted | **PASS** |
| Request logging / secret redaction | 90 entries parsed; only route patterns/status/timing/IDs; 23 log files no secret/token/message-leak | **PASS** |
| Retention pruning | Bounded, workspace-scoped, audited; disabled by default; tests pass; no regression | **PASS** (approval for enabling still required) |
| Concurrent ingest | Shared DB cache lock works across two app processes; failover primary constrained; duplicates safe | **PASS** |
| Webhook signature / allowlist | Invalid signature `401`, no row; unauthorized recipient ignored, no row; duplicates safe | **PASS (local)** |
| Provider credential encryption | Stored encrypted; public views redact key; logs cleared secret scan; tests pass | **PASS (local)** |
| ADK session encryption / workspace isolation | Existing Phase 4/5/6 tests pass on SQLite and PostgreSQL | **PASS** |
| MCP authorization | Existing MCP auth/allowlist/revocation tests pass; search queries now case-insensitive and scoped | **PASS** |
| Prompt injection boundaries | Phase 4 context/tool security tests pass; no new runtime/prompt path added | **PASS** |
| Tool authorization / approvals / confirmations | Existing booking/commerce/workflow approval tests pass; no external transaction performed | **PASS (sync/local)** |
| File upload constraints | Webhook/app-size limits verified (`413`); MCP/payment/WebChat limits remain in code; existing tests pass | **PASS (tested limits)** |
| Fail-safe recovery | Provider/gateway/DB outages fail closed; `delivery_unknown` never retried; DB recovery resumed without app restart | **PASS** |
| Multi-instance assumptions | Shared primary cache/queue required and validated in production config; documented | **Explicitly constrained** |
| Production TLS/firewall/secrets | Real domain/cert, external log store, off-host backup, production secrets management | **NOT TESTED / BLOCKED** |

No new critical/high-severity application security vulnerability was found in the tested scope after fixes. External penetration test and real infrastructure review were not performed.

---

## 16. Defects fixed

| # | Defect / root cause | Severity/impact | Minimal fix | Regression evidence |
|---|---|---|---|---|
| 1 | Production config accepted `CACHE_STORE=failover` if **any** failover store was shared, even when the **first** store was `memory`. Framework distributed locks always use only the first failover store, so ingest ordering and rate limits could silently become process-local. | High (configuration/coordination) | Require failover primary store to be `database` or `redis`; update docs | `TestPhase7FailoverCacheRequiresSharedPrimaryStore` (all subtests pass on SQLite & PostgreSQL) |
| 2 | Catalog and knowledge search used case-sensitive `LIKE` against mixed-case data. SQLite/MySQL behaved case-insensitively, but PostgreSQL returned no results for lower/upper-case mismatches; staging product discovery failed under PostgreSQL. Affected ADK tools (`search_offerings`, `get_knowledge`) and MCP `catalog_search`/`knowledge_search`. | High (business answers/data retrieval on PostgreSQL) | Normalize query terms with `strings.ToLower` and compare `lower(column) like ?` in both agent tools and MCP server | `TestPhase7SearchToolsAreCaseInsensitive` (ADK + MCP subtests pass on SQLite & PostgreSQL); staging PG WebChat product discovery verified; full PG suite passed |
| 3 | Structured `http_request` logs skipped standard routes entirely in middleware, assuming the handler wrapper would log them. When route middleware failed before the handler (throttle `429`, cache/DB failure `500`), no access-log entry or 5xx metric was emitted. | Medium (observability/alerting) | Request logging now emits a structured entry for standard-route rendered middleware short-circuits/failures; normal streaming handlers still log via `Wrap` | `TestPhase7StandardRouteMiddlewareFailuresAreLogged` (pass SQLite & PostgreSQL); staging DB outage `/api/webchat/session` `500` logged and `http_5xx` alert delivered |

No Phase 7 change weakened tests, disabled security checks, added a second runtime, or introduced unrelated refactoring. Temporary local mock/proxy test-script issues encountered during staging (mock provider matching system prompt text; proxy host forwarding in the test proxy) were corrected in disposable staging tooling and are not application defects.

---

## 17. Regression and compatibility results

### Final required commands

| Command | Database / scope | Result |
|---|---|---|
| `go test -count=1 ./...` | SQLite (default test harness) | **PASS** — all test packages pass; `app/tests/feature` 13.757s |
| `CHICHI_TEST_DATABASE_URL=postgres://.../chichi_p7_tests?... go test -p 1 -count=1 ./...` | PostgreSQL 16.16 disposable | **PASS** — all test packages pass; `database/migrations` 1.894s; `app/tests/feature` 21.505s |
| `go test -count=1 ./tests/feature -run TestPhase7 -v` | SQLite & PostgreSQL | **PASS** — all Phase 7 tests/subtests |
| `go test -count=1 ./tests/feature -run 'TestPhase5BusinessScenariosAThroughF'` | PostgreSQL | **PASS** — all synthetic scenarios |
| `go vet ./...` | — | **PASS** |
| `npm run types:check` | Frontend TypeScript | **PASS** |
| `npm run build` | Frontend production build | **PASS** (`✓ built in 648ms`) |
| `git diff --check` | Repository | **PASS** |
| `go test -race ./...` | Race detector | **NOT RUN** — exit 2, `-race requires cgo`, `CGO_ENABLED=0`, no gcc/clang/cl/zig |

### Disposable staging verification summary

| Area | Result |
|---|---|
| Production `chichi:config-check` on PostgreSQL staging | **PASS** — `Configuration is valid.` |
| Production preflight/startup with invalid config (Phase 6 baseline, rechecked) | **PASS** fail-closed, no secrets printed |
| TLS self-signed protocol suite | **PASS** (isolated protocol only; real domain/public cert **NOT TESTED**) |
| Local WebChat TLS + mock provider synthetic product discovery | **PASS** |
| Two-process webhook ordering + duplicate prevention + queue drain | **PASS** |
| Provider timeout/503/401 safe failure + recovery | **PASS** (local mock) |
| Gateway failure → `delivery_unknown` + duplicate retry safety | **PASS** (local mock) |
| Database stop/readiness 503/live 200/restart recovery | **PASS** |
| Monitoring collector + 6 alert rules delivered | **PASS** (local sink) |
| Encrypted scheduled backup, retention, ACL, failure | **PASS** (local vault; off-host **NOT TESTED**) |
| Encrypted restore, row/relationship verification, restored app | **PASS** |
| Log secret/token/message-marker scan (23 files) | **PASS** — zero leaks |

### Database compatibility

- **SQLite:** full package suite passed.
- **PostgreSQL 16.16 (intended pilot backend):** full package suite passed against a disposable server; 41 migrations; encrypted backup/restore + restore app verified; DB outage/recovery verified; case-insensitive search fix verified.
- **MySQL 8.4:** Phase 6 native backup/restore and focused checks remain baseline; Phase 7 did not re-run MySQL full suite or MySQL outage drill. Not the intended pilot backend.

---

## 18. Remaining NOT TESTED / NOT RUN / BLOCKED items

### NOT TESTED

- **Live AI providers:** OpenRouter, OpenAI, Gemini, Ollama, external OpenAI-compatible endpoints — all live provider checks in section 6 (credentials, model, text, ADK tool round trip, structured output, usage/cost, live latency/rate limits/invalid credentials/fallback).
- **Live messaging channels:** WhatsApp/GOWA, Instagram/GramRift, Telegram, Email, external Website Chat live sandbox round trips, real recipient delivery confirmation, channel outage/retry behavior.
- **Live external business side effects:** payments, refunds, external booking providers, TTS/STT, Voyage/Qdrant, website crawling, external MCP/stdio tools, OAuth/IdP flows.
- **Real human business-operator usability:** 0 participants; all 12 usability tasks unperformed.
- **Real public-domain TLS/certificate/reverse-proxy deployment** and production firewall exposure.
- **External production monitoring/alert backend**, dashboards, on-call alert delivery, metrics retention.
- **Off-host encrypted backup storage**, production OS scheduler (Task Scheduler/systemd/cron), production key management.
- **Production deployment, service-manager supervision, rolling upgrade, and production rollback rehearsal**.
- **Legal/retention policy approval** before enabling `CHICHI_RETENTION_DAYS > 0`.

### NOT RUN

- `go test -race ./...` — **NOT RUN**: CGO disabled and no C compiler/toolchain; prerequisite `CGO_ENABLED=1` + gcc/clang/MinGW.
- Multi-worker (more than one queue worker) contention/sharding test — **NOT RUN** (single worker staged with shared conversation lock; architecture/config constraint documented).
- MySQL full feature suite / MySQL DB interruption drill — **NOT RUN** in Phase 7 (Phase 6 baseline only).
- Long-duration multi-hour soak and CPU profiling — **NOT RUN** in Phase 7 (Phase 6 bounded 20s synthetic soak retained as baseline).
- Real systemd/Windows service deployment and production rollback — **NOT RUN**.
- Full provider/channel rate-limit storm against live accounts — **NOT RUN**.

### BLOCKED

- **Controlled live pilot activation** — **BLOCKED** pending:
  1. Authorized OpenRouter (or selected provider) credential, model selection, spend limit/account ownership.
  2. Authorized WhatsApp/GOWA (or selected channel) sandbox account, gateway ownership, allowlisted synthetic recipient, channel secret.
  3. Authorized staging domain, public TLS certificate, reverse-proxy/firewall topology.
  4. External monitoring/alert receiver and off-host encrypted backup destination.
  5. At least 3 (ideally 5) real business-operator usability participants and findings.
  6. Named pilot owner acceptance of scope, RPO/RTO, retention policy, spending limits, stop conditions, and emergency disable procedure.
  7. Race detection in a supported toolchain environment.

---

## 19. Pilot readiness checklist

| Requirement | Status | Evidence / gap |
|---|---|---|
| Full regression suite passes | **PASS** | SQLite and PostgreSQL full suites pass |
| No unresolved critical/high application defects in tested scope | **PASS** | 3 defects fixed and regression-tested; external scope untested |
| ADK-only architecture intact | **PASS** | Full tests + code review; no second runtime |
| Business workflows pass against selected live provider | **BLOCKED** | No authorized live provider credential; local mock only |
| Selected channel passes full live sandbox round trip | **BLOCKED** | No authorized channel sandbox/recipient; local mock only |
| Production secrets/config validated | **PARTIAL** | Isolated production config valid; real production secrets/secret manager NOT TESTED |
| Actual HTTPS/TLS and reverse-proxy topology verified | **PARTIAL / NOT TESTED** | Isolated protocol verified with self-signed cert; real domain/cert/proxy NOT TESTED |
| Session/cookie security verified | **PASS (isolated)** | Secure/HttpOnly/Lax verified through TLS proxy |
| Trusted proxy/host behavior verified | **PASS** | Trusted host 400, untrusted forwarded headers stripped, config validation |
| Auth, RBAC, workspace isolation pass | **PASS** | Full SQLite + PostgreSQL suites; local webhook/security checks |
| No unresolved critical security issue | **NO KNOWN ISSUE in tested scope** | External pen test not performed |
| Intended database backup/restore verified | **PASS (PostgreSQL isolated)** | Encrypted scheduled job, restore, counts, restored app readiness |
| Backup automation and alerting verified | **PARTIAL** | Local scheduler loop + failure alert verified; production scheduler/off-host storage NOT TESTED |
| Monitoring/error visibility operational | **PARTIAL / PASS (local path)** | 6 alert rules delivered locally; external production collector NOT TESTED |
| Recovery/rollback procedures executable | **PARTIAL** | Provider/gateway/DB recovery and restore verified; production service-manager rollback NOT RUN |
| Queue/worker behavior understood | **PASS** | Two-process ingest + single worker drain verified; multi-worker NOT RUN |
| Retention safe/configurable | **PASS (default off)** | Bounds validated; policy approval for enabling required |
| Concurrency assumptions explicit/enforced | **PASS** | Shared primary cache/queue required; failover memory primary now rejected; documented |
| Spending/usage controls configured | **PARTIAL / BLOCKED** | Route cost cap/Studio limits exercised synthetically; live provider account monthly cap NOT TESTED |
| Real operator usability validation complete | **BLOCKED** | 0 participants |
| Named pilot owner accepted responsibility | **BLOCKED** | Not supplied |
| Test recipients/channel ownership explicitly authorized | **BLOCKED** | Not supplied |
| Emergency disable procedure verified | **PARTIAL** | `CHICHI_GO_LIVE=false` restored app WebChat 404; live provider/channel kill-switch drill NOT TESTED |
| Pilot scope/stop conditions documented | **PASS** | `docs/CONTROLLED_PILOT_RUNBOOK.md` exists; owner sign-off missing |
| Race detection completed where supported | **NOT RUN** | Missing CGO/C compiler; explicitly disclosed |

---

## 20. Final GO / NO-GO decision

**Decision: NO-GO for controlled production pilot activation.**

**Final classification: `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`.**

Rationale:
- The application and operational baseline is materially stronger in Phase 7: three real defects were fixed, full regression passes on both SQLite and the intended PostgreSQL backend, two-process webhook ordering was proven with shared database locking, TLS protocol/cookie/CSRF/header/streaming behavior passed isolated testing, encrypted backup/retention/failure alerting/restore and restored-app verification passed, and a vendor-neutral monitoring/alerting path delivered all six required alert classes with zero detected secret/message leaks.
- This is **not** sufficient for `READY FOR CONTROLLED PRODUCTION PILOT` because no live provider or channel was tested, no real operator usability evidence exists, no public TLS/domain or production reverse-proxy topology was validated, external monitoring and off-host backup infrastructure were not deployed, race detection could not run, and no pilot owner/account ownership authorization was supplied.
- **Do not activate a live pilot or enable third-party customer messaging until the blocked items in sections 18 and 19 are completed with explicit owner sign-off.**
