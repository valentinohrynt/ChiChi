# Phase 8 — Authorized Live Acceptance and Final Pilot Authorization Gate Report

**Repository:** `D:\chatbot\ChiChi`

**Date:** 2026-12-21

**Branch:** `main`

**HEAD:** `34be867cf0f0644586fa02da9890e2abf1bcc09a`

**Previous classification:** `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`

**Phase 8 final classification:** **READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING**

**Phase 8 controlled production pilot GO/NO-GO:** **NO-GO**

---

## 1. Executive decision

**Exact final classification: `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`.**

**Controlled production pilot GO/NO-GO: NO-GO.**

Phase 8 completed the independent operational acceptance that did not require external authorization: a full disposable PostgreSQL `chichi start` supervisor rehearsal (server, catalog worker, scheduler, chatbot worker, health checks, log routing, worker crash restart, shutdown, upgrade, application-only rollback, isolated restore, and fail-closed configuration preflight), and a multi-worker topology investigation.

The multi-worker investigation found one genuine operational defect: duplicate `queue:work` processes for the same queue could consume retries out of order and permanently fail same-conversation jobs (26 of 30 failed in the unguarded probe). This was fixed with a shared-cache one-worker-per-queue lease. Duplicate workers are now rejected, one worker drains ordered conversations cleanly, and a replacement worker takes over after an abrupt crash once the short lease expires. All regression suites pass on SQLite and PostgreSQL.

No live OpenRouter credential/model, authorized WhatsApp/GOWA sandbox account/recipient, real public TLS domain/certificate, external monitoring destination, off-host encrypted backup destination, real business-operator participants, or named pilot-owner authorization was available. Those checks remain **NOT TESTED / BLOCKED**.

No production deployment, live pilot activation, real customer message, external financial transaction, or change to the existing application on port `8081` was performed.

---

## 2. Branch, HEAD, and working tree

Observed at Phase 8 start and end:

| Item | Value |
|---|---|
| Branch | `main` |
| HEAD | `34be867cf0f0644586fa02da9890e2abf1bcc09a` |
| Working tree | Intentionally dirty/uncommitted; Phase 1–7 work preserved |
| Commits created / pushes | None |
| Branch changes | None |
| Reset / clean / revert / stash | None |
| Production deployment | None |
| Existing app on `:8081` | Untouched (PID `31940`) |

### Preserved baseline

- Both Phase 8 `git diff --check` and final checks passed.
- `go.mod`, `go.sum`, `chichi-fullscreen.patch`, all earlier Phase 1–7 implementation/tests/docs, and all four earlier acceptance reports remain preserved.
- Previous reports were not overwritten.

### Phase 8 changes

| File | Change |
|---|---|
| `services/workerguard/workerguard.go` | New shared-cache lease enforcing one active `queue:work` per queue name |
| `services/workerguard/workerguard_test.go` | Regression test for duplicate blocking, distinct-queue allowance, release/reacquire |
| `queue_worker_guard.go` | Main-package wrapper for guarded `queue:work` execution and lease loss exit |
| `main.go` | Routes `queue:work` through guarded worker runner after existing preflight |
| `docs/PRODUCTION_DEPLOYMENT.md` | Documents duplicate-worker rejection, lease recovery, and shared-cache requirement |
| `docs/OPERATIONS_AND_MONITORING.md` | Documents worker lease rejection as an alertable operation signal |
| `PHASE_8_AUTHORIZED_LIVE_ACCEPTANCE_AND_PILOT_AUTHORIZATION_REPORT.md` | This report |

All temporary staging directories, disposable PostgreSQL, scripts, binaries, synthetic credentials, logs, and mock services were removed after verification.

---

## 3. Authorization status

Credentials and authorization availability were checked without displaying values:

| Requirement | Observation | Status |
|---|---|---|
| Authorized OpenRouter API credential | Root `.env`: `AI_API_KEY` empty; no OpenRouter/OS credential environment variable set | **MISSING / BLOCKED** |
| Valid OpenRouter model and bounded-test permission | `AI_MODEL` empty; no model authorization supplied | **MISSING / BLOCKED** |
| Authorized WhatsApp/GOWA sandbox account | `CHICHI_GATEWAYS_FILE` empty; no authorized sandbox account supplied | **MISSING / BLOCKED** |
| Confirmed gateway account ownership | Not supplied | **MISSING / BLOCKED** |
| Allowlisted test recipient controlled by tester | Not supplied | **MISSING / BLOCKED** |
| Permission to send bounded synthetic test messages | Not supplied | **MISSING / BLOCKED** |
| Named sandbox-account owner | Not supplied | **MISSING / BLOCKED** |
| Authorized public staging domain/certificate | No domain, public certificate, DNS, or reverse-proxy infrastructure supplied | **MISSING / BLOCKED** |
| External monitoring/alert destination | No authorized external collector or alert receiver supplied | **MISSING / BLOCKED** |
| Authorized off-host encrypted backup destination | No authorized storage destination or key management supplied | **MISSING / BLOCKED** |
| Real business-operator usability participants | 0 recruited/consented participants | **MISSING / NOT TESTED** |
| Named pilot owner approval | Not supplied | **MISSING / BLOCKED** |

The existing local `gowa-whatsapp_go-1` container was **not** assumed authorized and was not used. No secrets were printed, logged, inserted into the report, or sent to any external service.

---

## 4. Selected provider and channel

The Phase 7 candidate remains the selected intended pilot configuration, but it is **not authorized/active**:

| Component | Selected candidate | Phase 8 status |
|---|---|---|
| AI provider | OpenRouter | **BLOCKED — no credential/model authorization** |
| Messaging channel | WhatsApp/GOWA sandbox | **BLOCKED — no authorized account/ownership/recipient** |
| Database | PostgreSQL 16.16 | Validated in disposable production-like staging |
| Workspace | `default` (isolated deployment) | Validated; single isolated deployment model |
| Agent runtime | Google ADK for Go | Retained; full regression passed |
| Deployment/worker model | `chichi start` supervisor with one active worker per queue | Verified and enforced via shared-cache lease |
| Pilot test data | Synthetic only | Used in all local staging |
| External financial actions | None | Not configured/tested |

Live integration testing stopped at the authorization gate; no source code or configuration was changed to bypass missing credentials or ownership.

---

## 5. Live OpenRouter evidence

### Status: **NOT TESTED — BLOCKED — AUTHORIZATION REQUIRED**

No live OpenRouter request was made. A local synthetic OpenAI-compatible mock provider was used only for deployment/rollback regression and is **not** live provider acceptance.

| Required live check | Result | Reason / note |
|---|---|---|
| Authentication | **NOT TESTED** | `AI_API_KEY` empty |
| Model availability | **NOT TESTED** | `AI_MODEL` empty |
| Basic text generation | **NOT TESTED** | No credential |
| Error response/latency/rate-limit/invalid-credential live behavior | **NOT TESTED** | No live sandbox |
| ADK initialization and user input submission | **NOT TESTED** live | Local synthetic ADK/mock path only |
| ADK tool declaration + actual authorized tool invocation | **NOT TESTED** live | Local mock product tool flow passed; not live acceptance |
| Tool result returned to model and final response | **NOT TESTED** live | Local mock only |
| Usage accounting / provider-reported cost / estimated cost separation | **NOT TESTED** live | Full automated local tests pass |
| Persistent ADK session behavior | **NOT TESTED** live | Existing local tests pass |
| Business workflow on live provider | **NOT TESTED** | Blocked at credential gate |
| Fallback attribution | **NOT TESTED** live | No live primary/fallback authorization |

Failure responses/secret redaction were verified only in prior local synthetic tests; they do not substitute for live provider acceptance.

---

## 6. Live WhatsApp/GOWA evidence

### Status: **NOT TESTED — BLOCKED — AUTHORIZATION REQUIRED**

No message was sent to any real or unverified recipient. No authorized GOWA sandbox account or ownership confirmation exists. The local mock GOWA gateway was used only inside isolated staging.

| Required live check | Result | Reason / note |
|---|---|---|
| Gateway connection and authenticated account identity | **NOT TESTED** | No authorized account |
| Inbound webhook delivery | **NOT TESTED** | No authorized sandbox |
| Signature/authenticity enforcement | **NOT TESTED** live | Phase 7 local invalid-signature test passed; local mock only |
| Workspace/gateway/conversation mapping | **NOT TESTED** live | Local synthetic allowlist passed |
| Duplicate webhook handling | **NOT TESTED** live | Local synthetic duplicate/ordering tests passed |
| Authorized sender → WhatsApp/GOWA → ChiChi → ADK → tools → outbound → recipient | **NOT TESTED** | Blocked; no delivery confirmation possible |
| Outbound gateway message identifier + actual delivery state/receipt | **NOT TESTED** | Local mock returned synthetic ID; not real delivery |
| Provider/gateway timeout, outage, retry, duplicate outbound | **NOT TESTED** live | Local synthetic tests passed |
| `delivery_unknown` accurate state / no blind retries | **NOT TESTED** live | Phase 7 local synthetic verified |

Phase 7's local TLS/WebChat and mock GOWA results remain preserved, but no live channel PASS is claimed.

---

## 7. End-to-end business scenarios

### Live external scenarios A–F: **NOT TESTED — BLOCKED**

All six scenarios require the live authorized provider/channel path and therefore remain **NOT TESTED** for Phase 8 live acceptance.

| Scenario | Live status | Local synthetic evidence retained |
|---|---|---|
| A — Product discovery | **NOT TESTED live** | `TestPhase5BusinessScenariosAThroughF/A_product_discovery...` passed SQLite and PostgreSQL; Phase 7 staging local product reply verified facts; Phase 8 supervisor synthetic product tool reply included `P8 Rain Jacket`/price/stock |
| B — Business knowledge | **NOT TESTED live** | `TestPhase5BusinessScenariosAThroughF/B_business_knowledge...` passed |
| C — Multi-turn clarification | **NOT TESTED live** | `.../D_multi_turn_clarification...` passed |
| D — Restricted business request | **NOT TESTED live** | `.../C_commerce_request_review_and_confirmation_without_external_transaction` passed; no external transaction |
| E — Human escalation | **NOT TESTED live** | `.../E_escalation_holds_conversation_without_unauthorized_action` passed |
| F — Failure recovery | **NOT TESTED live** | `TestPhase5ReliabilityDeliveryRecoveryAndBacklog` and Phase 7 local synthetic timeout/gateway/DB failure tests passed |

No screenshot, mock reply, or accepted webhook is represented as live business acceptance. No payments, refunds, bookings, or financial transactions were performed.

---

## 8. Real TLS/domain staging

### Status: **NOT TESTED — BLOCKED — INFRASTRUCTURE REQUIRED**

No authorized public staging domain, public certificate, DNS change, or reverse-proxy staging infrastructure was supplied. No production DNS or certificates were modified.

- Phase 7's isolated self-signed protocol verification remains the only TLS evidence: HTTP→HTTPS redirect, certificate/hostname verification, wrong hostname/untrusted certificate rejection, forged Host `400`, Secure/HttpOnly/SameSite cookie, CSRF `403`, security headers, body-size `413`, SSE streaming, and untrusted forwarded-header stripping.
- Phase 8 did not claim real public CA/domain or production Nginx/Caddy acceptance.
- Actual staging topology, certificate chain for the chosen hostname, production firewall/internal-port isolation, and renewal behavior remain **NOT TESTED**.

---

## 9. External monitoring and alerting

### Status: **NOT TESTED — BLOCKED — EXTERNAL DESTINATION REQUIRED**

No authorized external log collector, dashboard, alert receiver, or on-call destination was supplied. No alerts were sent to real customers or external parties.

- Phase 7's local vendor-neutral JSON collector + read-only SQL checks + local HTTP alert sink verified a path for request IDs, readiness failure, queue backlog, provider failure, `delivery_unknown`, backup failure, and 5xx visibility; that remains local evidence only.
- Phase 8 supervisor staging confirmed structured JSON `http_request` logs and worker/supervisor output route through the `chichi start` stderr/stdout stream; this is local log-routing evidence, not external collection.
- External log arrival, searchable request IDs in the production collector, dashboards, external alert delivery, retention, and paging are **NOT TESTED**.

---

## 10. Encrypted off-host backups

### Status: **NOT TESTED — BLOCKED — AUTHORIZED DESTINATION REQUIRED**

No authorized off-host storage, encryption/key-management destination, or production backup scheduler was supplied; no backup was uploaded.

- Phase 7's isolated local vault verified AES-256-GCM encryption, checksum/auth checks, ACL restrictions, 5 scheduled runs, retention to 3 snapshots, simulated failure alert, and restore into an isolated database. That remains local evidence only.
- Phase 8 service-manager/rollback rehearsal used a temporary local custom-format `pg_dump` (198,983 bytes, SHA-256 prefix `a6dfb51ea536`, 446 TOC entries) solely for isolated restore rehearsal; it was not an off-host encrypted production backup.
- **NOT TESTED:** off-host transfer/storage, production key custody/rotation, production retention on off-host storage, production scheduler/OS service registration, off-host restore, backup failure alert to external ops, and deletion protection on an authorized backup repository.
- No existing backups were deleted.

---

## 11. Race detection

### Status: **NOT RUN**

Command attempted:

```text
go test -race ./...
go: -race requires cgo; enable cgo by setting CGO_ENABLED=1
exit code 2
```

Observed prerequisites:
- `go version go1.27.1 windows/amd64`
- `CGO_ENABLED=0`; `CC=gcc`.
- `gcc`, `clang`, `cl`, `zig`, `cc` all **MISSING**.
- No toolchain was installed/replaced; no race safety is claimed.

Required prerequisite remains a CGO-enabled toolchain and working C compiler (`CGO_ENABLED=1 go test -race ./...`).

---

## 12. Multi-worker topology

### Intended pilot topology

- **One `chichi start` supervisor per isolated deployment**, starting:
  1. HTTP server
  2. catalog queue worker (`queue:work --queue=catalog`)
  3. scheduler (`schedule:work`)
  4. chatbot queue worker (`queue:work --queue=chatbot`; plus distinct shard/social queues only when opt-in `CHICHI_CHATBOT_QUEUE_SHARDS` is configured)
- Production docs explicitly prohibit duplicate worker groups for the same deployment/queue namespace. Separate queue names may run concurrently; same queue has one active worker.

### Defect discovered

An unguarded probe with two independent app servers and two `queue:work --queue=chatbot` workers against shared PostgreSQL found a real failure:
- 30 concurrent signed webhooks → all `202`; 2 workers processed same-conversation jobs out of reservation order.
- Result: only **4/30 sent**, **26/30 permanently failed** (`21` `earlier conversation turn unresolved`, `5` `conversation busy`); gateway sends `4`; 120 unresolved-turn retry log lines.
- Root cause: competing workers repeatedly hit the earlier-turn/conversation guard and consumed all 4 tries/backoffs, leaving permanently failed jobs. The earlier-turn guard and per-conversation lock are not sufficient for duplicate same-queue workers.

### Fix

- Added `services/workerguard` shared-cache lease, one lock per queue (`chichi:worker:<connection>:<queue>`), TTL 6 s, refreshed every 2 s, acquire retry every 250 ms up to 8 s.
- `queue:work` acquires all queue locks before running; release occurs on clean exit; abrupt process death leaves a short lease that expires for replacement takeover.
- Duplicate same-queue worker exits non-zero with `another queue worker is already running for <connection>:<queue>`.
- Distinct queues and configured shards lock separately and remain allowed concurrently.
- Requires production shared `CACHE_STORE` (already enforced by production config validation); process-local caches do not provide cross-process enforcement.
- Docs updated in `docs/PRODUCTION_DEPLOYMENT.md` and `docs/OPERATIONS_AND_MONITORING.md`.

### Verification after fix

Staging: two app servers (`18220`/`18221`), one active `queue:work --queue=chatbot`, a second duplicate attempt, shared PostgreSQL/database cache/queue:

| Check | Observed result | Verdict |
|---|---|---|
| Concurrent same-conversation webhooks | 30 unique signed messages → all `202` in 504 ms | **PASS** |
| Duplicate worker enforcement | Second worker exited code `1`: `another queue worker is already running for database:chatbot` | **PASS** |
| Single worker drain | 30 messages sent, distinct event keys 30, jobs 0, failed_jobs 0, gateway sends 30 | **PASS** |
| Abrupt worker crash replacement | Killed active worker; replacement acquired lease/processed new message in 4,657 ms (includes lease expiry); final 31 sent/31 gateway sends/0 failed/0 pending | **PASS** |
| Unit regression | `TestWorkerLeaseAllowsOneActiveWorkerPerQueue` — PASS on SQLite and PostgreSQL | **PASS** |

**Topology conclusion:** single active worker per queue is documented and now runtime-enforced via shared cache; multi-worker acceptance is not claimed for duplicate same-queue workers. Cross-deployment workspace isolation remains by isolated databases/keys/deployments; no cross-workspace processing observed. Multi-worker afterlease expiry with a live backlog was not separately stress-tested beyond the replacement test.

---

## 13. Human usability study

### Status: **NOT TESTED**

- **Participants: 0.**
- No real target business operators were available, recruited, or consented in this environment.
- No task completion times, help requests, navigation errors, confidence ratings, or feedback were fabricated.
- Required tasks remain unperformed: dashboard understanding, setup, assistant configuration, product entry, knowledge entry, channel status, finding/responding to a conversation, delivery-failure understanding, reports, human-intervention recognition, and safe assistant pause/disable.
- Phase 5 expert cognitive walkthrough remains the only prior usability evidence and does not replace at least three real operators.

---

## 14. Service-manager deployment and rollback

### Disposable production-like environment

- Fresh PostgreSQL 16.16 container, production configuration (`APP_ENV=production`, valid preflight/config-check), synthetic admin credentials/data, local mock provider/gateway, 41 migrations.
- Tested built-in `chichi start` supervisor in isolated staging on Windows; actual OS service-manager registration (systemd/Windows Service/Docker Compose production deployment) was **NOT TESTED**.

### Results

| Check | Observed result | Verdict |
|---|---|---|
| Application/worker/scheduler startup | `chichi start` parent + 4 children: `server`, `catalog-worker`, `chatbot-worker`, `scheduler` | **PASS** |
| Health and admin | `/up` 200, readiness 200, `/api/version` `live_messaging:true` (synthetic config), authenticated `GET /admin` 200 | **PASS** |
| Log routing | Structured JSON `http_request` entries and worker startup messages emitted through supervisor stdout/stderr | **PASS (local)** |
| Queue worker through supervisor | Signed synthetic webhook processed by supervised chatbot worker through ADK/mock provider; mock gateway outbound included `P8 Rain Jacket` verified price/stock; gateway sends 1 | **PASS (synthetic)** |
| Worker crash restart | Killed chatbot worker PID; supervisor logged restart and started new worker PID; post-restart webhook 202; messages sent 2; gateway sends 2 | **PASS** |
| Shutdown | Stop-file triggered supervisor exit code `0` in 362 ms; 0 orphan child processes; server port closed | **PASS** |
| Upgrade/migration | `migrate --force` exit 0 (`No pending migrations found.`), `config-check` valid; supervisor restart ready/admin 200; post-upgrade data visible | **PASS** |
| Application-only rollback | Previous binary artifact swapped; readiness 200, admin 200, pre/post-upgrade offerings preserved (2 rows); exit 0 on stop | **PASS (same-build artifact)** |
| Backup/restore recovery | Pre-upgrade dump 198,983 bytes, TOC 446; restore 1,278 ms; counts equal (migrations 41, offerings 2, knowledge 1, messages 2, usage 4); restored app checks passed | **PASS (isolated)** |
| Restored app fail-closed | `config-check` valid; supervisor ready 200; admin 200; `live_messaging:false`; WebChat session 404; pre-upgrade offering present; post-upgrade offering absent | **PASS** |
| Configuration preflight | Bad production config `start` exited 1 with `production configuration check failed`, secret not leaked, port 18230 not listening | **PASS** |

### Caveats / limits

- Application-only rollback used two copies of the same current build because no previous released binary artifact/version was supplied; cross-version additive-schema rollback was **NOT TESTED**. Migration rollback is forward-only; recovery was tested by isolated backup restore, not down-migration.
- The rehearsal ran on Windows; POSIX signal-based graceful drain behavior under systemd/Linux was **NOT RUN**. Actual systemd/Windows Service/Docker Compose production service installation, boot auto-start, and production rollback rehearsal remain **NOT TESTED**.

---

## 15. Security verification

| Area | Phase 8 status / evidence |
|---|---|
| Authentication/RBAC/workspace isolation | Full SQLite and PostgreSQL suites passed, including Phase 4/5/6/7 auth, authorization, tenant/workspace isolation, admin, MCP, approval, and tool tests |
| Production preflight | Bad production `chichi start` failed closed before listener; secret redaction in output verified |
| ADK-only runtime & tool authorization | Full suite passed; no second runtime or provider/channel adapter change |
| Public WebChat fail-closed / trusted proxy / cookies / CSRF / rate limits | Phase 7 isolated protocol evidence retained; full suites pass; no Phase 8 change to these controls |
| Webhook signatures/idempotency | Phase 7 local invalid signature/allowlist/duplicate/delivery-unknown tests retained; full suite passes |
| Session/credential encryption & retention | Full suites pass; no schema or retention behavior change in Phase 8 |
| Backup access controls | Phase 7 local vault/key ACL evidence retained; Phase 8 temp restore dump used isolated local files and was removed; off-host destination security **NOT TESTED** |
| Log/secret hygiene | 31 staging log/evidence files scanned for synthetic admin password, provider key, gateway secret, DB password, and APP_KEY: **0 hits**; no secrets printed or written to reports |
| Queue lease safety | Guard logs/errors contain only connection/queue names; duplicate worker rejected; no test weakened |
| External live configuration | Live test configuration was not created/changed; no production secrets touched; live auth/channel security **BLOCKED** |

No unresolved critical/high-severity application defect was found in the tested scope after the worker-lease fix. External penetration testing and real deployment security validation remain **NOT TESTED**.

---

## 16. Defects fixed

| # | Defect / root cause | Impact | Fix | Regression / evidence |
|---|---|---|---|---|
| 1 | Duplicate `queue:work` processes for the same queue were only discouraged in docs, not prevented. Competing workers reserve same-conversation jobs out of order and repeatedly hit `earlier conversation turn unresolved` / `conversation busy`, exhausting retries. | High operational reliability: unguarded dual-worker staging lost **26/30** same-conversation messages to permanent failed jobs. | Added `services/workerguard` shared-cache per-queue lease; `main.go` routes `queue:work` through guarded worker runner; duplicate worker exits non-zero; 6 s renewable lease allows crash recovery; docs updated. | `TestWorkerLeaseAllowsOneActiveWorkerPerQueue` (SQLite & PostgreSQL); staging duplicate-worker rejection + 30/30 single-worker drain + abrupt-kill replacement recovery |

### Phase 7 defects retained

- Failover cache primary shared-store validation (`TestPhase7FailoverCacheRequiresSharedPrimaryStore`).
- PostgreSQL case-insensitive catalog/knowledge search (`TestPhase7SearchToolsAreCaseInsensitive`).
- Standard-route middleware failure structured logging (`TestPhase7StandardRouteMiddlewareFailuresAreLogged`).

No Phase 7 defect was reopened; all full suites passed after Phase 8 changes. No unrelated code was refactored.

---

## 17. Full regression results

| Command / suite | Environment | Result |
|---|---|---|
| `go test -count=1 ./...` | SQLite default harness | **PASS** — all packages; `app/tests/feature` 12.297 s; `app/services/workerguard` 0.791 s |
| `CHICHI_TEST_DATABASE_URL=postgres://.../chichi_p8_tests?... go test -p 1 -count=1 ./...` | Disposable PostgreSQL 16.16 | **PASS** — all packages; migrations 1.838 s; feature 21.650 s; workerguard 2.043 s |
| `go test -count=1 ./services/workerguard ./ -run 'TestWorkerLease|TestWorkerRestart' -v` | SQLite | **PASS** |
| `go vet ./...` | — | **PASS** |
| `npm run types:check` | Frontend TypeScript | **PASS** |
| `npm run build` | Frontend build | **PASS** (`✓ built in 575ms`) |
| `git diff --check` | Repository | **PASS** |
| `go test -race ./...` | Race detector | **NOT RUN** — exit 2, CGO disabled/no C compiler |
| `chichi:config-check` disposable production configs | PostgreSQL 16.16 | **PASS** — `Configuration is valid.` |
| Supervisor startup/restart/shutdown/upgrade/rollback/restore rehearsal | Isolated production-like staging | **PASS** (limits noted in section 14) |
| Single-worker queue enforcement + crash lease recovery | Isolated PostgreSQL staging | **PASS** |
| Live OpenRouter provider tests | — | **NOT TESTED / BLOCKED** |
| Live WhatsApp/GOWA channel tests | — | **NOT TESTED / BLOCKED** |
| Real public TLS/domain staging | — | **NOT TESTED / BLOCKED** |
| External monitoring/alert destination | — | **NOT TESTED / BLOCKED** |
| Off-host encrypted backup automation | — | **NOT TESTED / BLOCKED** |
| Real business-operator usability study | — | **NOT TESTED** (0 participants) |

---

## 18. NOT TESTED / NOT RUN / BLOCKED items

### NOT TESTED

- Live OpenRouter authentication, model availability, text generation, ADK live tool round trip, structured output, live rate limits/timeouts/invalid credentials/fallback, live usage/cost attribution.
- Live WhatsApp/GOWA connection/ownership, inbound webhook, full message round trip, real delivery confirmation, duplicates/outages on live gateway.
- Live business scenarios A–F on external provider/channel; all external payments/refunds/bookings/TTS/STT/Voyage/Qdrant/website crawl/MCP/OAuth.
- Real public-domain/certificate/TLS reverse-proxy staging and production firewall/network isolation.
- External log shipping, production dashboards/searchable request IDs, external alert delivery/on-call paging.
- Off-host encrypted backup storage, production key management, production scheduler service, off-host restore.
- Real human business-operator usability study (0 participants).
- Production systemd/Windows Service/Docker Compose service installation, boot auto-start, and production rollback rehearsal.
- Cross-version application rollback against a previous released binary/schema.
- Production legal/retention approval before enabling `CHICHI_RETENTION_DAYS > 0`.

### NOT RUN

- `go test -race ./...` — **NOT RUN**: CGO_ENABLED=0 and no gcc/clang/cl/zig/cc; no toolchain replaced.
- POSIX signal-based graceful worker/server drain under systemd/Linux (staging on Windows used `chichi start`; shutdown exit 0/no orphan verified locally).
- Multi-worker same-queue stress after lease expiry with a large backlog (duplicate workers now rejected; replacement after abrupt kill tested with one message).
- MySQL full suite/interruption drill (intended pilot database PostgreSQL; full PG suite passed).
- Long-duration production soak/CPU profiling (Phase 6 bounded local baseline only).
- Real external provider/channel rate-limit storm testing.

### BLOCKED

- **Live pilot activation / authorization** is blocked pending:
  1. Authorized OpenRouter credential, valid model ID, bounded-use permission, and account/spend controls.
  2. Authorized WhatsApp/GOWA sandbox account, ownership confirmation, allowlisted test recipient, and permission for bounded synthetic messages.
  3. Authorized public staging domain/certificate/reverse-proxy topology.
  4. Authorized external monitoring/alert destination.
  5. Authorized off-host encrypted backup destination and scheduler.
  6. At least 3 real target business-operator usability participants and findings.
  7. Named pilot owner acceptance of scope, spending, retention, RPO/RTO, stop conditions, and emergency-disable procedure.

---

## 19. Final pilot checklist

| Requirement | Status | Evidence / gap |
|---|---|---|
| Authorized OpenRouter authentication + ADK execution | **BLOCKED** | No credentials/model |
| Authorized WhatsApp/GOWA inbound-to-outbound round trip + delivery confirmation | **BLOCKED** | No sandbox account/recipient |
| Synthetic business workflows on live integration path | **NOT TESTED live** | Local synthetic passed; live blocked |
| Real public staging TLS/domain verification | **BLOCKED** | No domain/certificate/proxy |
| Auth, workspace isolation, proxy trust, cookies, CSRF | **PASS (automated/Phase 7 isolated)** | Full suites pass |
| No unresolved critical/high security defect in tested scope | **PASS** | No new critical issue; external pen test absent |
| PostgreSQL backup/restore | **PASS (isolated)** | Phase 7 encrypted + Phase 8 service-manager restore |
| Automated off-host backup verified | **BLOCKED / NOT TESTED** | No authorized destination/scheduler |
| Monitoring + external alert delivery operational | **BLOCKED / NOT TESTED** | Local path only |
| Service-manager startup and rollback rehearsal | **PASS (local supervisor)** | `chichi start` roles, restart, stop, upgrade, rollback, restore, preflight; OS service manager **NOT TESTED** |
| Queue topology explicit/enforced | **PASS** | Shared-cache one-worker-per-queue lease; duplicate rejection + crash replacement verified; docs updated |
| At least 3 real business operators complete usability study | **BLOCKED** | 0 participants |
| Named pilot owner accepts responsibility | **BLOCKED** | Not supplied |
| Sandbox channel + recipient authorization recorded | **BLOCKED** | Not supplied |
| Spending/usage controls established | **PARTIAL / BLOCKED** | Local route cap/limits exist; live account spend controls absent |
| Emergency disable procedure verified | **PARTIAL** | Restored live-off app WebChat 404 verified; live channel kill-switch drill blocked |
| Pilot scope, duration, monitoring, stop conditions documented | **PASS** | `docs/CONTROLLED_PILOT_RUNBOOK.md`; owner sign-off missing |
| Race detection where supported | **NOT RUN** | CGO/compiler prerequisite missing; disclosed |

---

## 20. GO/NO-GO decision

**Decision: NO-GO for controlled production pilot.**

**Final classification: `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`.**

Rationale:
- Phase 8 fixed the remaining tested operational topology defect: single-worker-per-queue is now runtime-enforced with crash recovery and documented; service-manager startup, worker restart, shutdown, upgrade, application-only rollback, backup restore, and preflight fail-closed rehearsal passed in disposable production-like PostgreSQL staging; full SQLite and PostgreSQL regression suites pass.
- Classification is **not** promoted to `READY FOR CONTROLLED PRODUCTION PILOT` because no authorized live provider/channel evidence exists, no real public TLS/domain or external monitoring/off-host backup infrastructure was validated, no real human usability study occurred, race detection could not run, and no pilot owner authorization was supplied. A local mock or same-build staging result cannot satisfy those mandatory gates.
- Do not activate a live pilot or enable real customer messaging until the blocked authorization items and external validation requirements above are completed and explicitly approved.
