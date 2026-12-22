# ChiChi Final Pilot Readiness Closure Report

**Date:** 2026-12-22

**Repository:** `D:\chatbot\ChiChi`

**Branch:** `main`

**Baseline HEAD:** `34be867cf0f0644586fa02da9890e2abf1bcc09a`

**Final classification:** **B. READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING**

**Final decision:** **NO-GO — CONTROLLED PRODUCTION PILOT NOT AUTHORIZED**

**Overall readiness:** `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`

---

## 1. Executive decision

ChiChi's application and controlled acceptance evidence remain strong:

- Google ADK for Go is the sole agent runtime.
- The selected AI configuration is `openrouter/free` through the free-only unified route, with no paid fallback or hidden provider substitution.
- A post-remediation live WhatsApp round trip through the existing GOWA v10.8.0 installation completed with one inbound message, `search_offerings`, `finish`, delivered outbound receipt, and a hard PostgreSQL acceptance budget usage of **2 / 5** with no retry, fallback, duplicate, or business side effect.
- The full current-tree regression suite passes.

However, this closure found a concrete **pre-pilot privacy blocker** in the external GOWA configuration:

- GOWA v10.8.0 has an active global HTTPS webhook destination at **`webhook.site`** with global event filtering enabled.
- The existing device (`***001`) currently has **no device-specific webhook**, so GOWA's effective fallback routes eligible device events to the global `webhook.site` destination.
- The upstream v10.8.0 implementation confirms that global payloads can contain message content and full sender/chat JIDs; the global configuration has no secret/header requirement established and its ownership/dependency is not documented.
- GOWA was **not modified** during this closure. The destination must be explicitly authorized and safely remediated/replaced before any real device message is allowed.

All remaining external operational and human gates are still unsatisfied: real public TLS/domain/reverse-proxy staging, external log collection/alert delivery, off-host encrypted backup automation, real business-operator usability, CGO race detection, production OS service-manager installation, cross-version rollback, provider-account spending controls, and named pilot-owner authorization.

**Final classification: `B. READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`.**

**Controlled production pilot remains NO-GO.** This report does not authorize production deployment, live WhatsApp use, or a production pilot.

---

## 2. Current source branch, HEAD, and working-tree state

Observed at closure:

| Item | Value |
|---|---|
| Branch | `main` |
| HEAD | `34be867cf0f0644586fa02da9890e2abf1bcc09a` |
| Working tree | Intentionally dirty/uncommitted; all prior Phase 1–8 work and historical reports preserved |
| Commits created / pushes | None |
| Branch create/switch | None |
| Reset / clean / revert / stash | None |
| Production deployment | None |
| Existing port `8081` | No listener; untouched |
| Repository `.env` SHA-256 | `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19` (unchanged) |
| Active acceptance budget keys in repository `.env` | None |
| Non-empty `AI_API_KEY` in repository `.env` | None |

Closure changes were limited to:

- `docs/GOWA.md` — added the GOWA v10.8.0 global fallback privacy audit/remediation warning.
- `docs/CONTROLLED_PILOT_RUNBOOK.md` — added GOWA webhook-routing prerequisite, named pilot-owner prerequisite, and emergency-disable clarification for independent GOWA forwarding.
- `CHICHI_FINAL_PILOT_READINESS_CLOSURE_REPORT.md` — this report.

No application source code, runtime configuration, GOWA configuration, credentials, or historical acceptance reports were modified.

---

## 3. Prior acceptance baseline

All prior reports were preserved and used as baseline evidence:

| Report | Current role |
|---|---|
| `PHASE_4_INDEPENDENT_ADK_ACCEPTANCE_REPORT.md` | ADK-only architecture, provider/workspace isolation, SQLite/MySQL/PostgreSQL baseline |
| `PHASE_5_REAL_WORLD_ACCEPTANCE_REPORT.md` | Controlled business scenarios, Studio, reliability/observability fixes |
| `PHASE_6_PRODUCTION_READINESS_REPORT.md` | Config validation/preflight, proxy/host enforcement, logs/health/readiness, rate limits, queue ordering, retention, native MySQL/PostgreSQL backup/restore, operational docs |
| `PHASE_7_LIVE_SANDBOX_ACCEPTANCE_AND_PILOT_GATE_REPORT.md` | Isolated self-signed TLS protocol checks, monitoring/alert sink, encrypted local backup/restore, facade defects fixed |
| `PHASE_8_AUTHORIZED_LIVE_ACCEPTANCE_AND_PILOT_AUTHORIZATION_REPORT.md` | Single-worker queue lease enforcement, supervisor/reboot/rollback/restore staging, final external gate matrix |
| `PHASE_8_TARGETED_REMEDIATION_REPORT.md` | `respond`/`finish` remediation, strict response validation, atomic buffered ADK sessions, safe retry/idempotency, hard PostgreSQL request budget |
| `CHICHI_OPENROUTER_FREE_ADOPTION_REPORT.md` | `openrouter/free` adoption, unified route configuration, bounded live ADK validation using 3/5 requests |
| `CHICHI_POST_REMEDIATION_GOWA_ROUNDTRIP_REPORT.md` | Latest post-remediation live GOWA/OpenRouter Free delivered WhatsApp round trip using 2/5 requests |

No historical report was overwritten. No prior acceptance claim was promoted without current-tree supporting evidence.

---

## 4. Current OpenRouter Free and GOWA live evidence

Current selected configuration preserved in the working tree:

```text
AI_PROVIDER=openrouter
AI_MODEL=openrouter/free
CHICHI_UNIFIED_PROVIDER_ENABLED=true
CHICHI_MODEL_FALLBACK_ENABLED=false
```

Unified route verified in the latest live run:

| Setting | Value |
|---|---|
| Provider ID / type | `openrouter-free` / `openrouter` |
| Requested model | `openrouter/free` |
| Endpoint | Built-in `https://openrouter.ai/api/v1` |
| Provider retries | `0` |
| Route ID / primary | `default` → `openrouter-free` |
| Route fallbacks / attempts | `[]` / `1` |
| Cost cap | `max_cost_microusd=0` |
| Runtime | `google_adk` only |

Latest live evidence (`CHICHI_POST_REMEDIATION_GOWA_ROUNDTRIP_REPORT.md`, 2026-12-22):

- One authorized inbound WhatsApp message from `***1626` passed GOWA → staging webhook → HMAC-SHA256 verification → allowlist → Google ADK.
- Actual upstream models returned for the requested `openrouter/free`:
  1. `liquid/lfm-3-1.7b:free`
  2. `nvidia/nemotron-3.5-lightning:free`
- Tools: `search_offerings` completed; `finish` completed; no `respond` call and no `invalid response`.
- Business answer correctly contained `Sandbox Rain Jacket`, `SANDBOX-RAIN-1`, `IDR 499000.00`, stock `3`; unpublished product absent.
- Exactly one outbound reply was accepted by GOWA; receipt `delivered` was persisted from signed `message.ack`.
- Acceptance budget: **2 / 5** reservations, both completed HTTP `200`, no retry/fallback/duplicate.
- GOWA **device-specific** staging webhook was temporarily configured and then restored to unset; global GOWA webhook was not changed during that test.

No live test was repeated during this closure because no new provider/channel defect was found and the existing evidence is current for the unchanged implementation.

---

## 5. GOWA global/device webhook privacy audit

### Observed existing GOWA state (read-only)

| Item | Observed value |
|---|---|
| Container | `gowa-whatsapp_go-1` |
| Image / version | `gowa-whatsapp_go` / GOWA `v10.8.0` |
| Container start time | `2026-12-22T02:32:11.51024854Z` |
| Device state | Device masked `***001`; `logged_in`; connected/logged in true; one device registered |
| Device-specific webhook | Unset (`webhook_url=false`, `webhook_secret_set=false`, `webhook_headers_set=false`, events empty) |
| Global webhook URL | Active HTTPS destination at host **`webhook.site`**; URL path length `95` (unique path token not printed) |
| Global webhook events | `message,message.reaction,message.revoked,message.edited,message.ack,message.deleted,group.participants` |
| `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL` | `false` |
| `WHATSAPP_WEBHOOK_INCLUDE_OUTGOING` | `false` |
| `WHATSAPP_WEBHOOK_INCLUDE_RAW` | `false` |
| `WHATSAPP_WEBHOOK_IGNORE_JIDS` | Empty |
| Global webhook secret | Not present (`false`, length `0`) |
| Global webhook extra headers | Not present |
| `WHATSAPP_WEBHOOK_INSECURE_SKIP_VERIFY` | `false` (TLS verification enabled) |
| Global retry/timeout | `max_attempts=5`, `timeout=10s` |
| GOWA webhook metrics since container start | Mixed counter history: `52` attempts, `12` success, `8` failure; counters are not destination-attributed |

### Verified GOWA v10.8.0 routing behavior (upstream source/docs)

From the version-matched v10.8.0 source (`webhook_forward.go`), OpenAPI, settings, and `docs/webhook-payload.md`:

- `webhookURLs := getWebhookURLsFromConfig(deviceWebhookConfig)`; if the device has no URLs, GOWA falls back to `config.WhatsappWebhook` (the global URL list).
- With `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false` (observed), a configured per-device webhook **replaces** the global targets for that device; it does not send duplicate deliveries to global. If a device webhook is unset/cleared, the global targets become active for that device.
- `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=true` would add global targets alongside a device webhook; it is not enabled.
- Event filtering uses global `WHATSAPP_WEBHOOK_EVENTS` when no device-specific event list is present; the current device has no device webhook, so the global event list applies.
- Global payload includes full WhatsApp identifiers and message fields as documented (message `body`, `chat_id`, sender/from JID and display name, message/receipt IDs, and event metadata). `INCLUDE_RAW=false` and `INCLUDE_OUTGOING=false` limit additional raw/outgoing data, but they do not remove inbound message content or identifiers.
- Newly paired devices without a device-specific webhook inherit the global fallback.

### Classification and decision

**Global webhook classification: `ACTIVE AND PRIVACY RISK`.**

- The global `webhook.site` URL is not merely historical configuration; with device `***001` currently having no device webhook, it is the effective fallback for that device's eligible events.
- No real message or synthetic payload was sent to `webhook.site` to test it. Its current ownership, intended consumer, retention behavior, and dependency status are unknown.
- Because an external third-party destination can receive real message content and identifiers, it requires explicit owner authorization. Ownership/dependency could not be established.
- **Status: `BLOCKED — ACTIVE AND PRIVACY RISK / OWNER AUTHORIZATION REQUIRED`.**
- No change was made to GOWA global or device configuration during this closure.

### Required remediation before any live pilot message

1. Obtain explicit written approval from the GOWA account/pilot owner identifying whether `webhook.site` is intentional and who depends on it. Do not assume a public webhook-testing service is approved for production.
2. Back up the current GOWA webhook configuration privately and record a rollback procedure.
3. Prefer an explicit HTTPS **device-specific** ChiChi webhook (`/api/webhooks/gowa`) with a unique staging/production secret and minimal events (`message,message.ack` required for ChiChi; adjust only with approval).
4. After owner approval, remove or repoint the global `WHATSAPP_WEBHOOK` destination in a planned GOWA configuration change/restart so that clearing or changing a device webhook cannot reactivate `webhook.site`. Verify no other app/device depends on the global URL before changing it.
5. Keep `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false` to avoid duplicate global/device deliveries.
6. Verify `GET /devices/{device_id}/webhook` and the running GOWA global configuration without printing secrets; test with synthetic signed webhooks and one bounded authorized sandbox message only after approval.
7. For emergency isolation, remember `CHICHI_GO_LIVE=false` does not stop GOWA's independent webhook forwarding; stop/disconnect GOWA or remove/repoint its webhook destination too.

This guidance was added to `docs/GOWA.md` and `docs/CONTROLLED_PILOT_RUNBOOK.md`.

---

## 6. Public HTTPS/TLS status

**Status: `NOT TESTED / BLOCKED — AUTHORIZED STAGING DOMAIN, CERTIFICATE, AND REVERSE PROXY REQUIRED`.**

No authorized public staging domain, public Certificate Authority certificate, DNS change, reverse-proxy instance, or production-like firewall topology was supplied for this closure.

Existing evidence retained:

- Phase 7 isolated self-signed test CA verified HTTP→HTTPS redirect, hostname/certificate validation, wrong-host/untrusted-cert rejection, forged Host rejection, Secure/HttpOnly/SameSite cookies, CSRF rejection, security headers, request-size bounds, SSE streaming, and untrusted forwarded-header stripping. This is **protocol-level local evidence only**, not public TLS acceptance.
- Production deployment docs contain Nginx/Caddy edge examples and trusted proxy/host/private-port guidance.

Not verified:

- Real public certificate chain/expiry/renewal and browser trust.
- Actual public DNS/domain, production reverse-proxy config, firewall/private-port isolation, real client-IP handling.
- Live webhook delivery through a real HTTPS endpoint.
- Real production cookie behavior and proxy timeout configuration.
- Public exposure audit of application/database/queue/admin ports.

---

## 7. External monitoring and alert status

**Status: `NOT TESTED / BLOCKED — AUTHORIZED EXTERNAL COLLECTOR AND ALERT DESTINATION REQUIRED`.**

ChiChi emits structured JSON logs and provides health/readiness plus vendor-neutral monitoring guidance; Phase 7 verified a local collector/read-only SQL checks/local alert sink path. No authorized external log collector, retention store, dashboard, or alert receiver was supplied, and no external test alert was sent.

Not verified:

- Actual external delivery/searchability/retention of JSON request logs and worker/supervisor logs.
- Correlation ID continuity across application and worker boundaries in an external backend.
- External alert delivery for readiness/DB failure, 5xx, backlog/worker loss, `delivery_unknown`, webhook signature failure, OpenRouter 429/latency, ADK tool failures, AI usage/cost, acceptance-budget exhaustion, backup failure/age, disk/memory pressure.
- Secret/redaction and privacy controls in the external collector.
- Page/on-call routing and acknowledgement.

The monitoring specification remains vendor-neutral and documents requested/actual model, provider-reported vs estimated cost, and warning not to assume missing cost metadata means zero.

---

## 8. Off-host backup and restore status

**Status: `NOT TESTED / BLOCKED — AUTHORIZED OFF-HOST ENCRYPTED DESTINATION, KEY CUSTODY, AND SCHEDULER REQUIRED`.**

No authorized off-host storage destination, transfer credentials, production key-management store, OS backup service, or external backup alert receiver was supplied. No backup was uploaded to any third-party service.

Existing evidence retained:

- Phase 6/7/8 verified native PostgreSQL and MySQL backup/restore in disposable Docker environments, including current 42-migration PostgreSQL restoration into an empty database (Phase 6 addendum) and local encrypted backup vault failure/restore here in isolated staging.
- Restore validation covered schema/migrations, catalog/knowledge rows, config-check, app startup/readiness, and read-only admin access on disposable data.

Not verified:

- Scheduled production backup execution under the actual OS service manager/Task Scheduler/systemd/cron.
- Off-host encrypted transfer/storage, key custody/rotation, retention and deletion protection.
- Off-host restore latency and end-to-end recovery drill.
- Backup failure/age alert delivery to external operators.
- Production RPO/RTO acceptance by the business owner.

No production RPO/RTO is claimed. The local vault/scheduler or local dump is not a substitute for off-host backup.

---

## 9. Database integrity and recovery

Retained verified evidence:

- PostgreSQL 16.16 native backup/restore drill with current schema (42 migrations) passed in disposable infrastructure: custom-format dump, integrity/TOC check, restore into empty target, matching row counts, `chichi:config-check` valid, restored app readiness/version/admin checks passed.
- MySQL 8.4 native dump/import drill passed for disposable target; no production database was touched.
- PostgreSQL database service interruption staging: liveness stayed up, readiness returned `503`, writes failed safely, then readiness recovered after service restart with no orphan/duplicate business effects.
- Durable workflow approval/run recovery across actual staging app process restart passed; duplicate approval rejected and idempotent replay verified.
- Worker lease and single-worker-per-queue enforcement tested with PostgreSQL shared cache; abrupt worker replacement recovered after lease expiry.
- Current application tree preserves migration compatibility; `go test -count=1 ./...` passed in closure.

Limitations:

- MySQL interruption/failover and corruption/disk-failure recovery remain **NOT TESTED**.
- Full application feature suite on PostgreSQL/MySQL beyond recorded Phase 8 PostgreSQL full run and Phase 6 focused native checks was not repeated for this closure; no application code changed in this closure.
- Production database credentials/roles, backup encryption key custody, and production restore cutover remain external operator responsibilities / **NOT TESTED**.

---

## 10. Cost and provider reliability governance

### Verified

- Selected route is free-only: provider `openrouter`, model `openrouter/free`, provider `max_retries=0`, route `max_attempts=1`, fallbacks empty, `CHICHI_MODEL_FALLBACK_ENABLED=false`, no direct Google/Gemini API, no `openrouter/auto`, no paid fallback configured.
- Latest live successful turns used free model candidates observed in OpenRouter responses (`liquid/lfm-3-1.7b:free`, `nvidia/nemotron-3.5-lightning:free`); earlier live run observed other `:free` models. Requested vs actual model identities and provider-reported/estimated cost were kept separate.
- Provider HTTP 429 is classified as `rate_limited`; timeout/status/budget-exhaustion behavior is covered by targeted tests; reservations are atomic, non-refundable, and shared across processes in PostgreSQL (`12` concurrent processes / limit `5` verified).
- No production acceptance-budget environment keys or active OpenRouter key exist in repository `.env`.
- Acceptance budget is a bounded acceptance control only, not a production spending quota or account cap.

### Not verified / required

- OpenRouter account spending limit, credits/purchases restriction, key-specific limits, usage alert configuration, and billing-owner approval: **NOT TESTED** (no authorized account inspection; no billing changes made).
- Production policy approval for monthly spend cap/alert thresholds, provider-outage/rate-limit handling, human handoff behavior, emergency AI disablement, and no-paid-fallback rule: operational policy is documented in the pilot runbook; named owner acceptance is **NOT TESTED / BLOCKED**.
- Dynamic free-model availability and cost metadata may vary; cannot treat `max_cost_microusd=0` as proof of provider-account spend control.

---

## 11. Human usability results

**Status: `NOT TESTED — 0 REAL BUSINESS-OPERATOR PARTICIPANTS`.**

No real target business operators were recruited, consented, or observed in this closure. No task completion rates, timings, confidence, or feedback are fabricated. All twelve required usability tasks (dashboard understanding, onboarding, assistant setup, product/knowledge entry, channel status, locating/replying to a conversation, delivery-failure understanding, reports, human-intervention recognition, safe pause/disable) remain unperformed by real operators.

Prerequisite: recruit and consent at least 3 (aim for 5) real target operators, run the synthetic workspace study per the protocol, and record findings before pilot authorization.

---

## 12. Race detection

**Status: `NOT RUN`.**

- Host: Go `go1.27.1 windows/amd64`, `CGO_ENABLED=0`, `CC=gcc`, no `gcc`, `clang`, or `cl` installed on Windows.
- WSL Ubuntu is present and has `gcc` 15.2.0 but **no Go toolchain** (`command -v go` absent; no `/usr/local/go/bin/go`).
- No host toolchain was installed, replaced, or modified.
- `go test -race ./...` exits with: `go: -race requires cgo; enable cgo by setting CGO_ENABLED=1` (exit `2`).

Required prerequisite: a disposable/Linux environment with a Go toolchain and working C compiler, then run `CGO_ENABLED=1 go test -race ./...`. No concurrency/race safety is claimed from a successful non-race suite.

---

## 13. Service-manager deployment and rollback

**Status: `PARTIAL / NOT TESTED — ACTUAL OS SERVICE MANAGER REQUIRED`.**

Retained Phase 8 isolated Windows staging evidence:

- Built-in `chichi start` supervisor launched HTTP server, catalog worker, chatbot worker, and scheduler; health/admin checks passed.
- Worker crash restarted under supervisor; graceful stop-file shutdown exited `0` with no orphan children.
- Additive migration upgrade, same-build application artifact swap/rollback, and isolated PostgreSQL restore into empty target passed.
- Bad production configuration failed closed at startup without leaking secrets.

Limits / unverified:

- Actual intended production OS service-manager registration/installation, boot auto-start, service-account filesystem permissions, process ownership, log path permissions, and recovery policy: **NOT TESTED**.
- Windows Service/Task Scheduler and Linux systemd are distinct; a systemd example in docs does not prove Windows deployment or vice versa.
- Application-only rollback used a same-build copy, not a previous released binary/version; cross-version additive-schema rollback: **NOT TESTED**.
- POSIX/systemd signal drain behavior: **NOT RUN**.
- Forward-only migration recovery via verified backup restore is documented and locally tested; destructive production rollback is not authorized.

---

## 14. Worker/concurrency restrictions

Verified/enforced current behavior:

- One active worker per queue is enforced with a shared-cache renewable lease (`workerguard`); duplicate same-queue worker exits non-zero. Different queues/shards lock independently.
- Production config validation requires a shared `CACHE_STORE` (database/redis or failover primary shared), shared session/queue stores, and bounded retention; memory cache/session or sync queue are rejected in production validation.
- Same-conversation webhook ingest is serialized with conversation-scoped locking and in-lock job dispatch, preserving message/job ordering; staging burst verified 100/100 sent with 0 failed jobs.
- Conversation earlier-turn guard, durable queue retries, queue worker lease, outbound `delivery_unknown` non-retry, and side-effect idempotency tests pass in full suite.
- Accepted pilot topology: one `chichi start` supervisor per deployment, one worker per queue namespace; do not run duplicate same-queue workers.

Limits:

- Long multi-hour soak and production capacity/SLO validation: **NOT TESTED**; Phase 6/8 bounded local load/soak evidence only.
- Multi-worker after lease expiry under large backlog stress beyond recorded replacement test not re-run; production single-worker topology is required.
- Worker/scheduler external monitoring depends on the unresolved external monitoring gate.

---

## 15. Security review

Verified current-tree controls (retained from Phase 6–8 and full regression):

- Production preflight/config validation fails closed on missing/invalid `APP_KEY`, insecure production URL/debug, weak/placeholder admin password, insecure session/cache/queue settings, invalid trusted proxy/host wildcard, database URL issues, and inconsistent feature flags; outputs actionable codes without secret values.
- Trusted proxy/host enforcement strips forwarded headers from untrusted peers; admin Basic auth, RBAC/scoped operators, encrypted credentials/config/sessions/provider configs, CSRF, secure/HttpOnly/SameSite cookie guidance, rate limits, upload/media limits, SSRF/redirect restrictions, webhook HMAC/signature/allowlist/dedup, WebChat fail-closed live flag, and tool authorization/idempotency controls are present and covered by full suite.
- ADK-only runtime and response/tool/session remediation preserved; no weakness introduced.
- Structured request logs use sanitized route patterns and do not log bodies, tokens, secrets, or full recipient numbers.
- Retention disabled by default (`CHICHI_RETENTION_DAYS=0`), opt-in bounded workspace-scoped session cleanup with audit; financial/customer/audit data not auto-deleted.
- Acceptance budget is inactive unless process-scoped ID configured; no acceptance keys in repository `.env`; no production keys/passwords in reports.
- GOWA global/device webhook behavior was audited read-only; no secret values printed.

Security/privacy blockers:

- **Active global `webhook.site` fallback on GOWA is a privacy risk** until ownership/approval and remediation are completed (section 5). This must be resolved before any live device message.
- External penetration test, host/reverse-proxy hardening, production secret manager/key rotation, external log retention/access controls, provider account permissions, and production database role isolation: **NOT TESTED / EXTERNAL**.
- No full production security sign-off can be claimed from local/isolated evidence.

---

## 16. Defects fixed

No new application source defect was identified in this closure; no source code was changed and no tests were weakened.

Documentation/operational hardening applied:

- `docs/GOWA.md`: documented GOWA v10.8.0 global-vs-device webhook behavior, active-fallback fallback risk, no-unintended-`webhook.site` audit requirement, minimal event/secret setup, owner-approved remediation, and emergency isolation limitation of `CHICHI_GO_LIVE=false`.
- `docs/CONTROLLED_PILOT_RUNBOOK.md`: added GOWA effective global/per-device webhook verification, named pilot-owner prerequisite, and GOWA-independent emergency disable requirement.

Prior Phase 8 application defects remain fixed and regression-covered:

- `respond`/`finish` tool-surface contract and classified response validation.
- Buffered/atomic ADK session commit with optimistic revision protection.
- Safe retry/idempotency and non-retryable `delivery_unknown`/`budget_exhausted`.
- Shared PostgreSQL acceptance budget across processes.
- Per-queue worker lease preventing duplicate same-queue worker failures.

---

## 17. Regression test results

Current closure commands on current working tree (2026-12-22):

| Command | Result |
|---|---|
| `go test -count=1 ./...` | **PASS** — all packages, including `app/tests/feature` (`11.769s`), ADK/provider/queue/retention/config tests |
| `go vet ./...` | **PASS** — exit `0` |
| `npm run types:check` | **PASS** — exit `0` |
| `npm run build` | **PASS** — Vite Plus build, `623 modules transformed`, built in `518ms` |
| `git diff --check` | **PASS** |
| `npm run check` | **FAIL** — pre-existing formatting issues in 22 unrelated files, identical to earlier known result; files left untouched, no frontend source changed in this closure |
| `go test -race ./...` | **NOT RUN** — exit `2`, `-race requires cgo`, `CGO_ENABLED=0`, no Windows C compiler; WSL has gcc but no Go toolchain |

Retained prior-tree evidence not repeated without change:

- Disposable PostgreSQL cross-process budget test (12 processes / limit 5) and full PostgreSQL suite (Phase 8).
- Native MySQL/PostgreSQL dump/restore drills and current 42-migration PostgreSQL restore (Phase 6 addendum/Phase 8).
- PostgreSQL service interruption recovery, durable workflow restart recovery, bounded 100-webhook queue drain, load/soak, worker crash/restart, supervisor shutdown/upgrade/rollback/restore (Phase 6/8).
- Latest live OpenRouter Free/GOWA round trip (Phase 8 post-remediation report) remains current evidence; not repeated.

---

## 18. All NOT TESTED / NOT RUN / BLOCKED items

### NOT TESTED

- GOWA global `webhook.site` destination ownership, authorization, retention, and dependency; whether it previously received real events cannot be determined from aggregate counters.
- Real public HTTPS/TLS domain, public CA certificate, renewal, reverse-proxy/firewall/private-port topology.
- External log shipping/collector search/retention and external alert delivery/on-call paging.
- Off-host encrypted backup storage, key custody/rotation, production scheduler execution, off-host restore, backup failure alerts.
- OpenRouter account spending limits, credit/purchase restrictions, key limits, usage notifications, billing-owner authorization.
- Real business-operator usability (0 participants; all 12 tasks unperformed).
- Actual production OS service-manager installation (Windows Service/Task Scheduler/systemd/Docker production), boot auto-start, service-account permissions, log paths, recovery policy.
- Cross-version application rollback against a prior released artifact/schema; POSIX signal-based graceful drain behavior.
- Production legal/retention approval before enabling `CHICHI_RETENTION_DAYS > 0`.
- Production external penetration test, real host/reverse-proxy security audit, production secrets management/key rotation.
- Full live emergency-disable/kill-switch drill including independent GOWA webhook isolation.

### NOT RUN

- `go test -race ./...` (CGO/compiler prerequisite unavailable in one environment).
- Long-duration multi-hour soak, CPU profiling, production capacity/quota/SLO validation.
- MySQL interruption/corruption/failover drill (intended primary PostgreSQL path has native restore evidence).
- Live provider/channel rate-limit storm and provider outage storm (bounded functional/mock tests retained).

### BLOCKED

- **GOWA webhook privacy gate** — active global `webhook.site` destination with current device fallback; requires owner authorization and safe device/global remediation.
- **Public TLS/domain staging** — no authorized domain/certificate/reverse-proxy infrastructure.
- **External monitoring/alerting** — no authorized collector/alert destination.
- **Off-host encrypted backup** — no authorized storage/key custody/scheduler.
- **Real operator usability** — no recruited/consented participants.
- **Named pilot owner** — no owner acceptance of scope, risk, spend, retention, RPO/RTO, stop conditions, and emergency-disable procedure.
- **Controlled production pilot activation** — blocked by the above.

### FAIL (tooling only, pre-existing)

- `npm run check` fails on 22 pre-existing formatting issues in unrelated files; not caused by closure docs/report and left untouched. TypeScript check and production build pass.

---

## 19. Pilot checklist

| Gate | Evidence / Date | Result | Limitation / responsible prerequisite |
|---|---|---|---|
| ADK-only architecture | Phase 4–8 + current `go test ./...` 2026-12-22 | **PASS** | Sole runtime; no second runtime/provider architecture change |
| OpenRouter Free selected model | Current config, adoption report, latest live round trip 2026-12-22 | **PASS** | Dynamic free models; provider account spend controls not verified |
| Free-only route / no paid fallback | Current route/admin verification + tests | **PASS** | `max_cost_microusd=0` is route guard, not account quota |
| GOWA channel live round trip | Post-remediation report: delivered receipt, budget 2/5, 2026-12-22 | **PASS** | Staging device webhook restored to unset; global fallback now active |
| GOWA webhook privacy | Read-only v10.8.0 audit 2026-12-22 | **BLOCKED** | Active global `webhook.site` fallback; owner/authorization required |
| Production configuration / preflight | Phase 6/8 + current tree tests | **PASS (local/staging)** | Actual production `.env`/secrets/deployment NOT TESTED |
| Public HTTPS/TLS / reverse proxy | Phase 7 self-signed protocol only; closure audit | **NOT TESTED / BLOCKED** | Authorized domain/cert/proxy owner required |
| PostgreSQL backup/restore | Phase 6/7/8 + current 42-migration disposable restore | **PASS (isolated)** | Production credentials/cutover NOT TESTED |
| Off-host encrypted backup | No authorized destination | **NOT TESTED / BLOCKED** | Storage/key/scheduler owner required |
| External monitoring & alerts | Local collector/sink only | **NOT TESTED / BLOCKED** | Collector/alert receiver owner required |
| Human usability (≥3 operators) | 0 participants | **NOT TESTED / BLOCKED** | Recruit/consent real target operators |
| Concurrency / queue topology | Worker lease, queue-order, PG budget tests | **PASS (bounded)** | Long-duration capacity/SLO NOT TESTED |
| Race detection | Host/WSL check 2026-12-22 | **NOT RUN** | CGO+compiler in same environment required |
| OS service-manager deployment | Local `chichi start` supervisor staging | **PARTIAL / NOT TESTED** | Actual Windows/Linux service installation NOT TESTED |
| Upgrade/rollback | Additive migration/restore/same-build swap evidence | **PARTIAL** | Cross-version rollback NOT TESTED |
| Cost/reliability governance | Free-only route, 429/budget tests, runbook policy | **PARTIAL** | Provider account limits/owner spend policy NOT TESTED |
| GOWA account/recipient ownership | Existing device + authorized recipient in prior reports; global destination ownership unknown | **PARTIAL / BLOCKED** | Global webhook.site owner/dependency must be established |
| Named pilot owner approval | No named owner acceptance supplied | **BLOCKED** | Business/pilot owner required |
| Emergency disable | Local live-off/WebChat fail-closed evidence; GOWA independent delivery risk identified | **PARTIAL / NOT TESTED (live)** | Full kill-switch + GOWA isolation drill required |

---

## 20. Final GO/NO-GO decision

**Decision: `NO-GO` for controlled production pilot.**

**Final classification: `B. READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`.**

Basis:

- The application and controlled acceptance baseline remain strong, with no unresolved critical application code defect in the tested scope.
- The remaining mandatory pilot gates are external authorization, infrastructure, human, or operational dependencies, plus the newly identified active GOWA global webhook privacy risk.
- The active `webhook.site` fallback and unresolved external gates prevent authorizing any live production pilot. This is not a production deployment authorization and does not permit enabling `CHICHI_GO_LIVE=true` in production.

---

## 21. Exact next action and responsible prerequisite owner

**Single most important next action:** resolve the **GOWA webhook privacy gate** before any live device message — the named GOWA account/pilot owner must confirm ownership/dependency of the active global `webhook.site` destination, approve its removal or replacement, and authorize an explicit HTTPS device-specific ChiChi webhook with a unique secret and minimal event selection.

**Responsible owner:** named GOWA account owner / pilot owner (not yet supplied).

After that approval/remediation, the remaining prerequisite owners must complete the authorized public HTTPS/TLS reverse-proxy staging, external monitoring/alert destination, off-host encrypted backup/scheduler, at least three real operator usability sessions, CGO race detection, production OS service-manager/rollback rehearsal, provider account spending controls, and final named pilot-owner sign-off before re-evaluating GO.
