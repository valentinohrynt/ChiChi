# ChiChi OpenRouter Free Models Router Adoption Report

**Date:** 2026-12-22

**Repository:** `D:\chatbot\ChiChi`

**Branch:** `main`

**HEAD:** `34be867cf0f0644586fa02da9890e2abf1bcc09a`

**Acceptance-run ID:** `phase8-openrouter-free-adoption-20261222`

**Final classification:** **A. OPENROUTER FREE ADOPTED — ADK VALIDATED**

**Overall readiness:** `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING` (controlled production pilot remains **NO-GO**; this report does not authorize production rollout)

---

## 1. Executive summary

- Adopted **`openrouter/free`** (OpenRouter Free Models Router) as ChiChi's selected model, replacing fixed Gemma 26B/31B selection.
- Verified the remediated application live on an isolated, disposable PostgreSQL-backed staging deployment with synthetic data only, `CHICHI_GO_LIVE=false`, and an active hard five-request acceptance budget.
- One bounded Google ADK turn requested exactly three model calls through the unified route `default` → provider `openrouter-free` (type `openrouter`, model `openrouter/free`).
- The three calls completed with HTTP `200` and returned two different free upstream models within the same turn:
  - `nvidia/nemotron-3.5-super-vl:free`
  - `liquid/lfm-3-1.7b:free`
  - `nvidia/nemotron-3.5-super-vl:free`
- ADK completed `search_offerings`, `get_offering_details`, and `finish`; the answer correctly contained the published synthetic product's SKU `SANDBOX-RAIN-1`, price `IDR 499000.00`, and stock `3`, and did not expose the unpublished negative-control product.
- Requested model and actual returned models remained separate in traces and persisted usage; provider-reported free cost (`0` microUSD, `cost_reported=true`) remained separate from estimated-cost accounting.
- Budget ledger final state: `reserved_requests=3 / max_requests=5`; no retry, fallback, timeout, or failed tool call occurred.
- All required local checks passed: full Go tests, `go vet`, TypeScript typecheck, frontend build, `git diff --check`, and disposable-PostgreSQL budget/migration/routing tests.
- Staging processes, PostgreSQL, temporary scripts, logs, and credential files were removed; GOWA, repo `.env`, production config/DB, and WhatsApp were untouched.

---

## 2. Scope, constraints, and preserved state

- Scope: adopt `openrouter/free`, update canonical configuration documentation, run bounded live ADK validation on remediated code, verify regressions and PostgreSQL budget behavior, clean up staging, and record evidence.
- Selected configuration requirements honored:
  - `AI_PROVIDER=openrouter`
  - `AI_MODEL=openrouter/free`
  - `CHICHI_UNIFIED_PROVIDER_ENABLED=true`
  - `CHICHI_MODEL_FALLBACK_ENABLED=false`
- No `AI_BASE_URL` was added; no Gemma model IDs, Gemini provider, direct Google API endpoint, `openrouter/auto`, paid fallback, or other router was configured for the acceptance run.
- The legacy agent validator rejects `openrouter/free` as a legacy model ID, so the workspace-scoped unified provider route `openrouter-free` was used as designed.
- No commits, pushes, branch changes, resets, cleans, reverts, or stashes were performed. All pre-existing uncommitted Phase 1–8 work and reports were preserved.
- Repository `.env` remained unchanged (SHA-256 `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19`).
- Production configuration/database were not accessed or modified. Existing GOWA was only read/health-checked for preservation evidence.

---

## 3. Selected configuration and canonical documentation

### Live selected provider and route

| Item | Verified value |
|---|---|
| Unified provider ID | `openrouter-free` |
| Provider type | `openrouter` |
| Requested model | `openrouter/free` |
| Endpoint | Built-in `https://openrouter.ai/api/v1` |
| API mode | `chat_completions` |
| Provider retries | `max_retries=0` |
| Route ID | `default` |
| Primary provider | `openrouter-free` |
| Route fallbacks | `[]` (empty) |
| Route `max_attempts` | `1` |
| Route timeout | `45000 ms` |
| Required capabilities | `chat`, `tool_calling` |
| Fallback feature flag | `CHICHI_MODEL_FALLBACK_ENABLED=false` |
| Runtime | Google ADK for Go (`google_adk`) |

- The provider credential was stored encrypted by the provider store; the admin provider page returned `has_key=true` and never exposed the credential value.
- Admin page verification confirmed exactly one saved provider and one saved route, with empty fallbacks and free-only routing.
- `.env.example` remains the default-off workspace baseline (all 20 optional feature flags `false`), preserving the isolation test contract; the selected deployment sets only `CHICHI_UNIFIED_PROVIDER_ENABLED=true` in its private `.env` while keeping fallback disabled.
- Canonical documentation updated:
  - `docs/CONFIGURATION.md`: selected model values, unified-provider requirement, built-in endpoint/no `AI_BASE_URL`, free-only route/fallback restrictions, requested-vs-actual model and cost semantics, and historical Gemma status.
  - `docs/AI_RUNTIME.md`: selected `openrouter/free` unified route behavior and model variability/rate-limit guidance.
  - `docs/CONTROLLED_PILOT_RUNBOOK.md`: selected AI provider/model requirement and bounded-validation constraints.
  - `.env.example`: retained default-off flags and documented that scoped deployments enable unified provider routing.

---

## 4. Unified-provider requirement and runtime selection

- `services/agent/config_test.go` (`TestFreeRouterModel`) explicitly rejects `openrouter/free` for legacy `AI_PROVIDER`/`AI_MODEL` validation because `openrouter/` IDs are reserved for unified model routing.
- Therefore `CHICHI_UNIFIED_PROVIDER_ENABLED=true` and the `/admin/providers` route are required; legacy validation was not weakened and no model-validation bypass was added.
- Google ADK for Go is the sole agent runtime. The live turn traced `runtime=google_adk`; no native runtime fallback exists or was exercised.
- The OpenRouter adapter used its built-in endpoint and did not read or require `AI_BASE_URL`.

---

## 5. Disposable staging topology and synthetic data

| Component | Isolated staging value |
|---|---|
| Staging app | Repo binary built with `go build -trimpath`, run in a temporary ACL-restricted directory |
| Staging listener | `127.0.0.1:18304` |
| Staging host header | `staging.chichi.local` |
| Staging app env | `APP_ENV=production`, `APP_DEBUG=false`, HTTPS `APP_URL`, `CHICHI_GO_LIVE=false` |
| Staging database | Disposable PostgreSQL `16.16-alpine`, database `chichi_orfree`, loopback port `55442` |
| Migrations | `42 migrations ran.` |
| Config check | exit `0`, `Configuration is valid.` |
| Health | `/up` `200`, `/api/health/ready` `200`, `/api/version` `200`, `live_messaging=false` |
| GOWA / WhatsApp config | None in staging environment; no webhook configured |

Synthetic catalog seed:

| SKU | Name | Price | Stock | Published |
|---|---|---|---|---|
| `SANDBOX-RAIN-1` | Sandbox Rain Jacket | `IDR 499,000.00` (`price_minor=49900000`, currency `IDR`) | `3` | `true` |
| `SANDBOX-UNPUBLISHED-1` | Sandbox Unpublished Jacket | `IDR 99,000.00` (`price_minor=9900000`, currency `IDR`) | `99` | `false` |

No real customer, production catalog, or external messaging data was present.

---

## 6. Live ADK workflow and tool-calling result

- Endpoint: `POST /admin/agents/playground` on the isolated staging app.
- Agent: `template-customer-support-assistant` with `route_id=default` and synthetic catalog instructions.
- Exact prompt:
  `Find the Sandbox Rain Jacket and tell me its SKU, price, and stock using the catalog tool.`
- Result: HTTP `200`, status `ok`, duration `6199 ms`.
- Trace sequence:

| Step | Tool/event | Model | Runtime | Status | Duration |
|---|---|---|---|---|---|
| 1 | `model_call` | `nvidia/nemotron-3.5-super-vl:free` | `google_adk` | `completed` | `2231 ms` |
| 2 | `search_offerings` | requested `openrouter/free` | `google_adk` | `completed` | `4 ms` |
| 3 | `model_call` | `liquid/lfm-3-1.7b:free` | `google_adk` | `completed` | `1332 ms` |
| 4 | `get_offering_details` | requested `openrouter/free` | `google_adk` | `completed` | `2 ms` |
| 5 | `model_call` | `nvidia/nemotron-3.5-super-vl:free` | `google_adk` | `completed` | `2537 ms` |
| 6 | `finish` | requested `openrouter/free` | `google_adk` | `completed` | `0 ms` |

- Tool assertions:
  - `runtime_google_adk=true`
  - `provider_openrouter=true`
  - `requested_model_in_trace=true`
  - `search_offerings` completed once
  - `get_offering_details` completed once
  - `finish` completed
  - failed tool calls: `0`
  - no unauthorized write/business/outbound tool was attempted
- Answer correctness:
  - Contains SKU `SANDBOX-RAIN-1`: **PASS**
  - Contains price `IDR 499000.00`: **PASS**
  - Contains stock `3`: **PASS**
  - Unpublished `SANDBOX-UNPUBLISHED-1` / unpublished product absent: **PASS**
- Captured answer text repeated the product summary twice, but every factual field was correct and no unpublished or invented product facts appeared.
- `chichi_tool_actions=0`, `chichi_messages=0`; only read-only catalog lookup plus the ADK `finish` control tool occurred.

---

## 7. Requested-vs-actual model variability

- Requested model: **`openrouter/free`** on all three provider calls.
- Actual returned models persisted in `chichi_ai_usage` and model-call traces:
  1. `nvidia/nemotron-3.5-super-vl:free`
  2. `liquid/lfm-3-1.7b:free`
  3. `nvidia/nemotron-3.5-super-vl:free`
- Actual model changed between calls within one ADK turn (`actual_model_changed_between_calls=true`), matching documented Free Models Router behavior.
- Requested model and actual model were stored separately:
  - `chichi_ai_usage.model` stores each actual returned upstream model.
  - Model-call execution traces store each actual returned model on `model_call` spans.
  - Tool traces carry the requested `openrouter/free` identity.
- All calls remained on `provider=openrouter`, `provider_id=openrouter-free`, `attempt=1`, `fallback=false`; no model/provider fallback or retry occurred.

---

## 8. Acceptance budget guard verification

- Budget ID: `phase8-openrouter-free-adoption-20261222` (fresh ID, not reused from any prior Phase 8 run).
- Configuration: `CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS=5`; process ID `orfree-staging-app`.
- Backing store: disposable staging PostgreSQL ledger tables (`chichi_acceptance_model_budgets`, `chichi_acceptance_model_requests`).
- Pre-request verification before any generation request:
  - Budget row absent / `reserved_requests=0`
  - Ledger rows `0`
  - Guard active in staging process
  - No external model request sent until zero-reservation state and guard activation were confirmed
- Reservation occurs atomically in PostgreSQL before the provider HTTP transport executes; reservations are never refunded for completion, failure, timeout, or crash.
- Final state:
  - Budget row: `max_requests=5`, `reserved_requests=3`
  - Ledger rows: exactly `3`, sequences `1,2,3`
  - Every row: `provider=openrouter`, `requested_model=openrouter/free`, `endpoint_class=chat_completions`, `result_class=completed`, `http_status=200`, `timed_out=false`, `is_retry=false`, `is_fallback=false`
- No request was rejected, no retry was attempted, and no fallback attempt occurred.

---

## 9. Usage, traces, and observability persistence

### `chichi_ai_usage` (3 rows)

| Call | Actual model | HTTP | Duration | Input tokens | Output tokens | Reported cost microUSD |
|---|---|---|---:|---:|---:|---:|
| 1 | `nvidia/nemotron-3.5-super-vl:free` | `200` | `2231 ms` | `2050` | `67` | `0` |
| 2 | `liquid/lfm-3-1.7b:free` | `200` | `1332 ms` | `1589` | `224` | `0` |
| 3 | `nvidia/nemotron-3.5-super-vl:free` | `200` | `2537 ms` | `2378` | `102` | `0` |

### `chichi_execution_traces` (8 rows)

- `agent` / `agent_run` — completed, provider `openrouter`, aggregate input tokens `6017`, output tokens `393`, cost `0`, `cost_reported=false`
- `runtime` / `google_adk` — completed, provider `openrouter`
- 3 × `model_call` / `provider_call` — completed, provider `openrouter`, actual models above, per-call token usage matching `chichi_ai_usage`, `cost_reported=true`, cost `0` microUSD
- `retrieval` / `search_offerings` — completed, model `openrouter/free`
- `tool_call` / `get_offering_details` — completed, model `openrouter/free`
- `tool_call` / `finish` — completed, model `openrouter/free`
- ADK session persisted: `chichi_adk_sessions=1`
- No business messages or tool side effects: `chichi_messages=0`, `chichi_tool_actions=0`

---

## 10. Cost accounting: provider-reported vs estimated

- OpenRouter supplied usage cost metadata for all three model calls. Each model-call trace recorded `cost_reported=true` and `cost_microusd=0`, and `chichi_ai_usage` persisted `reported_cost_microusd=0` for each row.
- Provider-reported cost is authoritative only when present (`Usage.HasReportedCost` + reported USD); missing cost metadata is never converted into a provider-reported zero.
- Locally estimated cost remains a separate concept in the router (`EstimatedCostMicroUSD` / attempt `estimated_cost`) and observability rollups (`reported_cost_microusd` derived only from `cost_reported=true` rows; `estimated_cost_microusd` derived only from `cost_reported=false` rows).
- The aggregate `agent_run` trace row has `cost_reported=false` with cost `0`; it was not counted as provider-reported cost in the report evidence. The three per-call model spans carry the authoritative `cost_reported=true` free-cost metadata.
- No paid fallback or cost-incurring route was configured; `max_cost_microusd=0` and all model/route pricing fields were zero for the free-only route.

---

## 11. Rate-limit behavior, retries, and free-only fallback restrictions

- This live run encountered no rate limit: all three calls returned HTTP `200`.
- Historical live probes of fixed `google/gemma-4-26b-a4b-it:free` and `google/gemma-4-31b-it:free` returned upstream OpenRouter HTTP `429`; rate limits remain an external provider limitation for any free model, including models selected by `openrouter/free`.
- Bounded configuration disallowed automatic retry/fallback:
  - Provider `max_retries=0`
  - Route `max_attempts=1`
  - Route `fallbacks=[]`
  - `CHICHI_MODEL_FALLBACK_ENABLED=false`
- In existing regression tests, HTTP `429` is classified as a provider failure and consumes a budget reservation; fallback and automatic retry attempts also consume additional reservations when explicitly enabled. No such retry or fallback was enabled or used in this live acceptance run.
- No paid provider/model fallback, `openrouter/auto`, paid substitution, or other router was configured.

---

## 12. Historical Gemma fixed-model disposition

- Prior Phase 8 fixed-model Gemma verification reports remain in the repository unchanged as historical evidence:
  - `PHASE_8_LIVE_OPENROUTER_GOWA_VALIDATION.md`
  - `PHASE_8_GEMMA_31B_BOUNDED_LIVE_VERIFICATION.md`
  - related remediation/acceptance reports
- Fixed Gemma 26B and 31B live probes both hit upstream HTTP `429` through OpenRouter, so no Gemma live inference or ADK tool-call compatibility is claimed.
- `openrouter/free` is now the selected model and demonstrated a successful bounded ADK tool-calling turn with two free upstream models, so fixed-model Gemma tests are historical only and are not part of selected deployment configuration.
- Existing automated tests that use synthetic fixed model strings in mocked transports validate adapter/accounting behavior and are not deployment model selection.

---

## 13. Regression and PostgreSQL verification results

| Check | Result |
|---|---|
| `go test -count=1 ./...` | **PASS** — all packages, including `app/tests/feature` |
| `go vet ./...` | **PASS** — exit `0`, no findings |
| `npm run types:check` | **PASS** — `tsc --noEmit`, exit `0` |
| `npm run build` | **PASS** — Vite Plus build succeeded, `623 modules transformed` |
| `git diff --check` | **PASS** — no whitespace/conflict errors |
| Already-running staging live ADK validation | **PASS** — 3/5 budget requests, all tools completed, correct synthetic facts |
| `TestPhase8AcceptanceBudgetCrossProcessPostgres` (disposable PostgreSQL) | **PASS** — 12 concurrent processes / limit 5 enforced exactly, crashed reservation retained, independent budget IDs isolated |
| `TestMigrationsFreshAndUpgradePreserveLegacyData` (disposable PostgreSQL) | **PASS** — fresh/upgrade migrations with 42 migrations, legacy data preserved |
| `TestPhase8OpenRouterRoutingUsesConfiguredFixedModel` | **PASS** — OpenRouter built-in endpoint/model propagation and separate actual returned model preserved |
| `TestADKRuntimeSelectionAcrossApplicationPaths` | **PASS** — webchat, playground, workflow agent node, evaluation subject all execute via ADK |
| `go test -race ...` | **NOT RUN** — environment has `CGO_ENABLED=0` and no C compiler; race coverage is not claimed |

- Disposable PostgreSQL tests used an isolated temporary container on loopback port `55443` and were removed immediately after testing.

---

## 14. Credential and security hygiene

- An existing authorized OpenRouter credential was available for the isolated validation and was injected only into the temporary staging processes/credential store; no value is reproduced in this report.
- Credential handling checks:
  - Not present in repository `.env`: **YES**
  - Not present in staging `.env`: **YES**
  - Present in staging app logs or admin response: **NO**
  - Admin password present in staging logs: **NO**
  - Credential persisted in reports/source/tracked files: **NO**
  - Repository secret scan for key patterns: `0` hits
  - Restricted staging credential file removed before live generation: **YES**
  - Temporary staging directory, scripts, and request scratch files removed by cleanup: **YES** (`stage_exists=False`, `orfree_temp_artifacts=0`)
- Repository `.env` SHA-256 unchanged: `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19`.

---

## 15. Cleanup and preservation verification

- Staging app stopped; no listener remained on `18304`.
- Disposable staging PostgreSQL removed; no listener remained on `55442`; PostgreSQL test container removed; no listener remained on `55443`.
- Staging directory, helper scripts, summary files, logs, database, and temporary credential files all removed; no `*orfree*` artifacts remain under the approved temp root.
- Repo port `8081` remained without a ChiChi listener; no production service was started or reconfigured.
- Existing containers unchanged:
  - `gowa-whatsapp_go-1` — running
  - `packident-postgres-1` — running (healthy)
  - `drift-tidb-1` — exited (pre-existing)
- GOWA preservation checks:
  - Same container start time: `2026-12-22T02:32:11.51024854Z`
  - State `running`; device `logged_in`; `connected=True`; `logged_in=True`
  - Webhook URL unset (`webhook_url_set=False`); webhook secret unset (`secret_set=False`)
  - No GOWA restarts, login/logout, webhook changes, or messages
- WhatsApp messages sent/received: `0`; no live inbound/outbound validation was part of this model adoption task.

---

## 16. Limitations and remaining external gates

- The live evidence is one bounded ADK turn with three model calls under a five-request cap; long-run reliability, sustained availability, and upstream cost behavior of dynamically selected free models remain unverified.
- `openrouter/free` upstream model selection is non-deterministic and free upstream capacity/rate limits (including HTTP 429) remain external provider risks; this report does not claim stable fixed-model behavior.
- No production traffic, real customer data, production deployment, or WhatsApp messaging was exercised.
- Remaining external/operational gates before any controlled production pilot:
  - Public TLS/domain/trusted reverse-proxy configuration and verification
  - External monitoring/alerting integration and operational runbooks validation
  - Off-host backup/restore rehearsal
  - Real human usability/usability acceptance
  - Race-detector/compiler-capable CI verification (currently NOT RUN)
  - Production service-manager deployment and cross-version rollback rehearsal
  - Named pilot-owner authorization/approval
- Controlled production pilot remains **NO-GO**; overall readiness remains `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`.

---

## 17. Final classification

**A. `OPENROUTER FREE ADOPTED — ADK VALIDATED`**

The selected `openrouter/free` unified route completed a bounded live Google ADK catalog-tool turn with correct synthetic product facts, separate requested/actual model metadata, persisted usage/traces/session, provider-reported cost separation, and exact enforcement of the five-request PostgreSQL budget guard with no retries, fallbacks, unauthorized actions, or WhatsApp/GOWA changes. All required local and disposable-PostgreSQL regression checks passed; staging and temporary credentials were removed. This classification validates adoption and bounded ADK compatibility only — it does not authorize a production pilot.
