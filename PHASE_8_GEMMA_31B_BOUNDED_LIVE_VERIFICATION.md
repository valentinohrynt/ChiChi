# Phase 8 — Bounded Gemma 4 31B Free Live Verification

**Date:** 2026-12-22

**Repository:** `D:\chatbot\ChiChi`

**Branch:** `main`

**HEAD:** `34be867cf0f0644586fa02da9890e2abf1bcc09a`

**Final classification:** **C. GEMMA 31B UPSTREAM BLOCKED — HTTP 429**

---

## 1. Acceptance-run ID

`phase8-gemma-31b-live-20261222`

- Fresh acceptance-run ID; no previous Phase 8 budget ID was reused.
- Shared by the isolated staging application (`CHICHI_ACCEPTANCE_PROCESS_ID=gemma31b-staging-app`) and the direct provider probe process (`CHICHI_ACCEPTANCE_PROCESS_ID=gemma31b-direct-probe`).
- Existing PostgreSQL-backed acceptance budget used; no new budget implementation was added for this run.

---

## 2. Requested model ID

- Provider: `openrouter`
- Requested model: `google/gemma-4-31b-it:free`
- API endpoint: OpenRouter built-in `https://openrouter.ai/api/v1` (`/chat/completions`)
- `AI_PROVIDER=openrouter`, `AI_MODEL=google/gemma-4-31b-it:free` in isolated staging configuration
- `AI_BASE_URL` was not added or used.
- No dynamic router (`openrouter/free`), no Gemma 26B model, no other Gemma variant, no direct Google AI API, and no automatic model substitution were configured or used.

---

## 3. Catalog availability

Checks performed via public OpenRouter catalog metadata only (no generation charge, no generation budget consumption):

### Models catalog (`GET https://openrouter.ai/api/v1/models` → HTTP 200)

- Exact model ID listed: `google/gemma-4-31b-it:free`
- Name: `Google: Gemma 4 31B (free)`
- Context length: `262144`
- Pricing: prompt `0`, completion `0`
- Supported parameters include: `tools=true`, `tool_choice=true`, `structured_outputs=false`
- Modality: `text+image+video->text`
- Top provider metadata: context length `262144`, max completion tokens `32768`, moderated `false`

### Endpoint metadata (`GET https://openrouter.ai/api/v1/models/google/gemma-4-31b-it:free/endpoints` → HTTP 200)

- Endpoint count: `1`
- Endpoint provider: **`Google AI Studio`**
- Endpoint name: `Google AI Studio | google/gemma-4-31b-it-20260402:free`
- Endpoint context: `262144`
- Endpoint pricing: prompt `0`, completion `0`, discount `0`
- Supported parameters: `reasoning`, `include_reasoning`, `max_tokens`, `temperature`, `top_p`, `seed`, `response_format`, `tools`, `tool_choice`

The currently listed free variant is served by Google AI Studio. Catalog presence does not prove inference availability, and changing the Gemma variant does not remove upstream capacity constraints.

---

## 4. Credential availability (presence only)

| Check | Result |
|---|---|
| Existing authorized OpenRouter credential available for isolated staging test | **YES** (presence only; value not displayed) |
| Injected only into isolated staging processes | **YES** — staging app and direct probe process environments |
| Stored in repository `.env` | **NO** |
| Stored in staging `.env` or source/report files | **NO** |
| Present in logs or probe output | **NO** |
| Temporary key file removed before generation requests | **YES** |
| Repository `.env` unchanged | **YES** — SHA-256 `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19` |

No credential value is reproduced in this report.

---

## 5. Budget configuration

| Setting | Value |
|---|---|
| Budget ID | `phase8-gemma-31b-live-20261222` |
| Maximum model-generation requests | `5` (`CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS=5`) |
| Backing store | Disposable PostgreSQL 16.16 staging database |
| Migrations | `42 migrations ran.` |
| Config check | exit `0`, `Configuration is valid.` |
| Staging live messaging | `false` (`CHICHI_GO_LIVE=false`) |
| Pre-request budget row | `0` reservations |
| Pre-request ledger rows | `0` |
| Shared budget participants | Staging app + direct probe process |
| Guard path | ChiChi provider adapter (`services/agent/providers`) → `acceptancebudget.Reserve` → HTTP transport |
| Automatic retry / fallback | Disabled / not configured |
| GOWA / WhatsApp config | None present in staging env |

Before the first generation request:

- Disposable PostgreSQL started and migrations applied.
- Fresh budget ID activated in staging app environment and probe process environment.
- Shared budget verified at `reserved_requests=0`, ledger rows `0`.
- Staging app health: `/up` `200`, `/api/health/ready` `200`, `/api/version` `200` with `live_messaging=false`.
- No external generation request was sent until the guard was active and zero-reservation state verified.

---

## 6. Direct generation result

**Result:** **FAIL — OpenRouter HTTP 429**

Exactly one bounded direct generation request was made through ChiChi's OpenRouter provider adapter:

- Request path: staged helper process → ChiChi `providers.NewProvider` (`TypeOpenRouter`) → ChiChi `openAIProvider.Complete` → `acceptancebudget.Reserve` → `POST https://openrouter.ai/api/v1/chat/completions`
- Model: `google/gemma-4-31b-it:free`
- Synthetic prompt: `Reply with exactly: Gemma 4 31B is available through OpenRouter.`
- Output limit: `128` tokens, non-streaming
- HTTP status: **`429`**
- Duration: **`610 ms`**
- Provider error classification: `rate_limited` (`error_kind=rate_limited`)
- Sanitized provider error message: `Provider returned error`
- Tool-call output: none
- Exit code: `1`

Per the strict rules, the test stopped immediately after the HTTP 429:

- **No retry** was attempted.
- **No cooldown retry** was made.
- **No fallback provider/model** was used.
- **No switch to `openrouter/free`** occurred.
- **No automatic ADK execution** was started.
- Remaining budget was not spent repeating the failure.

---

## 7. Actual returned model and provider metadata

| Item | Result |
|---|---|
| Requested provider | `openrouter` |
| Requested model | `google/gemma-4-31b-it:free` |
| Actual returned model | **None** — no successful generation response |
| Actual response content | **None** — request failed with HTTP 429 |
| Live response upstream provider field | Not returned; sanitized adapter error only (`Provider returned error`) |
| Catalog endpoint provider metadata | Sole listed free endpoint provider: **Google AI Studio** |
| Direct Google API bypass | **No** — request went through ChiChi's OpenRouter adapter to OpenRouter; no direct Google endpoint configured |
| Model substitution | **None** |

Because no successful model response was returned, no actual-model identity or Gemma 31B inference compatibility is claimed from this run.

---

## 8. ADK function-calling result

**Status:** **NOT RUN — BLOCKED BY DIRECT GENERATION HTTP 429**

- Staging database was seeded before the probe with:
  - Published synthetic product: `GEMMA-TEST-001` — `Gemma Sandbox Test Jacket`, price minor `25000000` (`IDR 250,000.00`), currency `IDR`, stock `4`, published `true`
  - Negative control: `GEMMA-NEG-001` — `Gemma Hidden Negative Control`, price minor `99000000`, stock `99`, published `false`
- No Google ADK agent turn was executed because the direct probe failed.
- No tool calls (`search_offerings`, `finish`, etc.) were made against the live model.
- No answer, SKU, price, stock, or negative-control assertion was satisfied by a live run because no model turn occurred.
- No ADK session rows were created.
- No WhatsApp/GOWA input was used or routed.

---

## 9. Usage and execution trace

| Evidence | Live result |
|---|---|
| `chichi_ai_usage` rows | `0` — no successful model response; direct probe is not an ADK agent turn |
| `chichi_execution_traces` rows | `0` — no ADK execution |
| `chichi_adk_sessions` rows | `0` |
| `chichi_messages` rows | `0` |
| `chichi_tool_actions` rows | `0` |
| Acceptance budget ledger | `1` reservation (HTTP 429) |

The only live usage/accounting evidence is the shared budget ledger record for the failed probe; no token usage, model trace, or ADK session was produced.

---

## 10. Budget ledger and request count

### Shared budget final state

| Field | Value |
|---|---|
| Budget ID | `phase8-gemma-31b-live-20261222` |
| Maximum requests | `5` |
| Total reservations | `1` |
| Total transmitted generation requests | `1` |
| Remaining unreserved capacity | `4` |
| Refunds | `0` |
| Requests bypassing guard | `0` |
| Maximum exceeded | **No** (`1 <= 5`) |

### Ledger row

| Field | Value |
|---|---|
| Sequence | `1` |
| Process ID | `gemma31b-direct-probe` |
| Provider | `openrouter` |
| Requested model | `google/gemma-4-31b-it:free` |
| Endpoint class | `chat_completions` |
| Result class | `http_error` |
| HTTP status | `429` |
| Timed out | `false` |
| Retry | `false` |
| Fallback | `false` |

The staging application process recorded `0` reservations; the direct probe process recorded the single reservation. No second sequence row exists; no additional generation request was sent. The reservation was not refunded.

---

## 11. Error details, if any

- **Classification:** `rate_limited` from ChiChi's provider error taxonomy.
- **HTTP status:** `429`.
- **Sanitized message:** `Provider returned error`.
- **Latency:** `610 ms`.
- **Failure stage:** OpenRouter API response, before response parsing/tool-call execution.
- **No** credential error, budget-exhaustion error, configuration error, timeout, malformed tool-call error, or ADK application error occurred.
- The probe output and staging logs contained no credential value or credential prefix pattern; no extra request was made to retrieve fuller provider error metadata because the strict stop-on-429 rule applied.

---

## 12. Cleanup verification

| Check | Result |
|---|---|
| Staging application process | **Stopped** (`app_alive_after_stop=false`) |
| Disposable PostgreSQL container `chichi-gemma31b-pg` | **Removed** (`staging_pg_exists=false`) |
| Staging directory `chichi-gemma31b-20261222` | **Removed** (`staging_dir_exists=false`) |
| Temporary key file | **Removed** (`key_file_exists=false`) |
| Temporary helper source/binaries/logs/staging `.env` | Removed with staging directory |
| Temporary run script and summary file | Removed after verification |
| Remaining `chichi-gemma31b*` / `gemma31b-*` temp artifacts | `0` |
| Ports `18303` / `55441` | Closed / not listening |
| Port `8081` | Untouched / no listener during verification |
| Existing GOWA container | Untouched — same start time `2026-12-22T02:32:11.51024854Z`, running, device `logged_in`, connected/logged in, device webhook unset, secret unset |
| GOWA config/webhook changes | None |
| WhatsApp messages sent | `0` |
| Repository `.env` | Unchanged (SHA-256 verified) |
| Production configuration/database | Unchanged |
| Git branch / HEAD | `main` / `34be867cf0f0644586fa02da9890e2abf1bcc09a` |
| Commits / pushes / branches / reset / stash | None |
| Existing reports | Preserved unmodified |

---

## 13. Remaining limitations

1. **Gemma 4 31B live inference remains blocked:** OpenRouter returned HTTP 429 from the free-model path. No live ADK tool-calling compatibility could be established.
2. **Catalog presence is not availability:** the model is listed with zero pricing, tools/tool_choice support, and a single Google AI Studio endpoint, but catalog metadata does not guarantee upstream inference capacity. Switching from Gemma 26B to 31B did not remove the upstream rate constraint in this run.
3. **No ADK evidence for Gemma 31B:** no model-generated tool call, `search_offerings` execution, final response, usage rows, execution traces, or ADK session persistence exists for this run.
4. **No WhatsApp traffic:** no GOWA configuration, callback, or message traffic was authorized or performed.
5. **Provider detail limited:** the adapter returned a sanitized HTTP 429 message; no extra live request was attempted to enrich upstream provider metadata.
6. **Controlled production pilot remains NO-GO:** prior outstanding TLS/domain, monitoring, off-host backup, human usability, race detection, service-manager deployment/rollback, and pilot-owner approval gates remain unresolved. This run does not authorize pilot activation.

---

## 14. Final classification

**C. GEMMA 31B UPSTREAM BLOCKED — HTTP 429**

- Model tested: `google/gemma-4-31b-it:free` through ChiChi's OpenRouter adapter.
- Direct generation: HTTP `429`, `rate_limited`, `610 ms`, one budget reservation (`1/5`), no retry/fallback.
- ADK function-calling test: **NOT RUN** because direct generation failed.
- No WhatsApp or GOWA changes/messages.
- Staging cleanup: disposable staging app/PG/files/key removed and ports closed.
- Report path: `PHASE_8_GEMMA_31B_BOUNDED_LIVE_VERIFICATION.md`
