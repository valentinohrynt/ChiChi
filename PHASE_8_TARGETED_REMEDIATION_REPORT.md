# Phase 8 Targeted Remediation Report — OpenRouter Response Reliability, Retry Safety & Hard Request Budget

**Date:** 2026-12-22

**Repository:** `D:\chatbot\ChiChi`

**Branch:** `main`

**HEAD:** `34be867cf0f0644586fa02da9890e2abf1bcc09a`

**Remediation classification:** **B. REMEDIATION COMPLETE — FIXED MODEL UPSTREAM BLOCKED**

**Controlled production pilot:** **NO-GO** (implementation remediation does not authorize a pilot)

---

## 1. Executive summary

- Investigated and reproduced the Phase 8 `invalid response` failure. It originated in ChiChi's ADK `respond` tool enforcement, not in OpenRouter response parsing.
- Fixed the tool surface so `respond` is withdrawn after verified tool results, kept `finish` required for grounded answers, and replaced the ambiguous error with classified, specific validation errors.
- Fixed failed-attempt session corruption by buffering each ADK invocation's session events/state in memory and committing atomically only on success or intentional human handoff. Failed runs, cancellations and process crashes leave no partial session events; concurrent commit conflicts are rejected rather than overwriting another turn's session.
- Made response validation strict and classified: empty responses, truncated `length`/`max_tokens` responses, multiple tool calls, malformed tool arguments and malformed/empty `respond` payloads fail with `invalid_model_output`/validation errors instead of being silently accepted.
- Added a cross-process, database-backed acceptance-run model-request budget with atomic pre-transmission reservation, non-refundable reservations, ledger metadata, dedicated non-retryable `budget_exhausted` classification, inbox preservation of exhausted inbound events, and fail-closed behavior when the guard is misconfigured.
- Verified the hard budget with 12 concurrent OS processes against disposable PostgreSQL: exactly 5 requests transmitted with limit 5, 7 rejected before transmission, no ledger overrun, and reservations retained after a simulated helper crash.
- Verified OpenRouter adapter routing to `POST https://openrouter.ai/api/v1/chat/completions` with exact fixed model `google/gemma-4-26b-a4b-it:free` (no Google API bypass, no dynamic router substitution).
- Ran one live staging probe through the guarded ChiChi provider path with `google/gemma-4-26b-a4b-it:free`: OpenRouter returned **HTTP 429**; the single reserved unit was consumed (`1/5`). Per the strict rules there was no retry, no fallback model, and no live ADK/Gemma compatibility claim.
- All mandatory Go/frontend regression checks pass; race detection is **NOT RUN** because CGO is disabled and no compiler is available. All staging resources, test containers, logs and temporary files were removed. No WhatsApp messages were sent and GOWA was untouched.

---

## 2. Branch, HEAD, and working-tree state

| Check | Observed |
|---|---|
| Branch | `main` |
| HEAD | `34be867cf0f0644586fa02da9890e2abf1bcc09a` |
| Branch changes / commits / pushes | None |
| Reset / clean / revert / stash | None |
| `git diff --check` | **PASS** (clean) |
| Working-tree status entries | 166 (`150` pre-existing Phase 1–8 entries plus remediation source/test/migration files and reports) |
| Repository `.env` SHA-256 | `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19` (unchanged) |
| Acceptance budget variables in repo `.env` | None |
| Active provider key in repo `.env` | None (the `AI_API_KEY` line has no value) |
| Existing reports | Preserved unmodified |

Remediation touched only the scoped areas:

- `services/acceptancebudget/` (new budget guard)
- `database/migrations/acceptance_budget.go`, `database/migrations/migrations.go`, `database/migrations/migration_test.go`
- `services/agent/adk/model.go`, `services/agent/adk/runtime.go`, `services/agent/adk/session_store.go`
- `services/agent/adk_tools.go`, `services/agent/providers/{openai,gemini,provider,router}.go`
- `services/inbox/process.go`, `services/services.go`
- Targeted tests in `services/agent/`, `services/agent/adk/`, `tests/feature/phase8_targeted_remediation_test.go`, `tests/feature/phase8_acceptance_budget_test.go`

---

## 3. Phase 8 live acceptance evidence reviewed

Primary evidence reviewed: `PHASE_8_LIVE_OPENROUTER_GOWA_VALIDATION.md`.

Key factual observations preserved from that report:

- Two live WhatsApp turns used `openrouter/free`, which dynamically routed to different free upstream models.
- On both turns, the first attempt completed model/tool calls including `search_offerings` / `get_offering_details`, then failed at `tool_call respond` with the worker error `invalid response`.
- Each queue job retried once; the retry completed with one model call and a successful `respond`; no duplicate outbound reply was sent.
- The first attempt had two model calls plus the catalog tool result before the failed `respond`; the retry had one model call and no new catalog tool execution, meaning the persisted ADK session carried prior tool-result context into the retry.
- The authorization test exceeded the 10-request validation budget (`11` requests) because an unplanned second inbound WhatsApp message was processed before the worker was stopped. This was classified as a process-control failure.
- `google/gemma-4-26b-a4b-it:free` remained unverified: direct attempts returned HTTP `429` from upstream Google AI Studio through OpenRouter; Gemma ADK was **NOT RUN**.

---

## 4. `invalid response` root cause

### Exact origin

The string `invalid response` was generated by ChiChi, not OpenRouter or Google ADK:

- `services/agent/adk_tools.go` → `adkTurnToolState.handleRespond` returned `errors.New("invalid response")` in two cases:
  1. malformed/empty/oversized `reply` argument;
  2. `s.resultCount() > 0`.
- Phase 8 trace order ruled out response parsing/provider errors: the provider returned HTTP `200`, the catalog tool completed, and only the final `tool_call respond` failed.

### Failure mechanics

1. After a catalog tool stored a verified result, `resultCount()` became `1`.
2. `dynamicTools` computed `terminal := remaining == 1 && resultCount > 0`. Because `max_calls` allowed another model step, `remaining` was greater than 1, so `defs(false, ...)` was used and continued to expose `respond` to the model alongside `finish` and catalog tools.
3. The model selected `respond` with an answer instead of `finish` with verified result IDs. `handleRespond` rejected it because verified results existed. The failure was correct policy enforcement, but the tool surface contradicted it and the error was ambiguous.
4. The failed attempt had already written user input, model calls, catalog tool call/result and the failed tool response into the persisted ADK session.
5. On queue retry, a fresh `adkTurnToolState` had an empty `results` map (result counts were per-run only). The model saw the prior tool result from persisted ADK session history and called `respond` again; the fresh handler accepted it because `resultCount() == 0`.
6. The retry therefore bypassed the required `finish` contract, and conversation history was polluted with duplicated user input and failed-attempt events. This is the exact state corruption reproduced deterministically with a local mock provider.

### Model variability contribution

`openrouter/free` selected different upstream models for turn attempts. Both observed failures exhibited the same tool-contract violation pattern rather than a provider-specific response-structure parse failure. Model variability amplified the problem (models ignored the instruction to use `finish`), but the actual defects were ChiChi's tool declaration/handler mismatch and per-run retry state handling, not an OpenRouter parsing bug.

### Duplicate business-action risk

The live evidence showed no duplicate outbound reply: the outbound send occurs after the final answer is persisted, and the `chichi_messages` state machine treats `sending`/`delivery_unknown` conservatively. However, retries could re-execute side-effecting tools; existing request/custom-tool persistence already keyed them idempotently by message/action identity, and this was preserved and covered by new failure-injection tests. The new buffered session commit prevents failed attempts from polluting conversation/session state.

---

## 5. Exact source functions involved

| Area | Functions |
|---|---|
| Ambiguous failure and tool contract | `adkTurnToolState.dynamicTools`, `adkTurnToolState.handleRespond`, `adkTurnToolState.makeSpec`, `adkTurnToolState.storeResult` in `services/agent/adk_tools.go` |
| Retry state corruption | `Native.Run` in `services/agent/adk/runtime.go`; `DBSessionService.Get/Create/AppendEvent` and new buffered `turnSessionTracker` / `DBSessionService.commitTurnSession` in `services/agent/adk/session_store.go` |
| Response validation | `ModelAdapter.responseToADK` in `services/agent/adk/model.go`; `parseOpenAIResponse` in `services/agent/providers/openai.go`; `parseGeminiResponse` in `services/agent/providers/gemini.go` |
| Provider egress / budget | `openAIProvider.do`, `geminiProvider.do`, `budgetGuardError` in providers; `Router.Complete` in `services/agent/providers/router.go`; `acceptancebudget.Reserve/Complete/Current/Exhausted` in `services/acceptancebudget/acceptancebudget.go` |
| Budget exhaustion at inbox | `inbox.Process.Handle` and `markBudgetExhausted` in `services/inbox/process.go`; `providers.IsBudgetExhausted` in `services/agent/providers/provider.go` |
| Schema / options | `createAcceptanceBudget` in `database/migrations/acceptance_budget.go`; migration registration in `database/migrations/migrations.go`; acceptance env allowlist in `services/services.go` |

---

## 6. Remediation implemented

1. **Response/tool surface alignment**
   - `dynamicTools` now omits `respond` whenever `resultCount() > 0`, while keeping `finish` and permitted catalog tools available.
   - `handleRespond` still rejects `respond` after verified results and now returns specific reasons:
     - `invalid response: verified tool results require finish`
     - `invalid response: malformed respond arguments`
     - `invalid response: respond reply is empty`
     - `invalid response: respond reply exceeds 2000 characters`
   - No validation was loosened; `finish` remains the only verified-result rendering path.

2. **Strict provider/ADK response validation**
   - `responseToADK` rejects truncated outputs (`finish_reason` `length` / `MAX_TOKENS`), multiple tool calls in one response, empty content with no tool call, and malformed/non-object tool arguments with `ErrModelOutput` (`invalid_model_output`).
   - `classifyRunError` classifies `invalid_model_output` as `validation` before generic `limit`/string checks, and `budget_exhausted` as its own non-retryable class.
   - No provider/model-name hacks were added.

3. **Atomic buffered ADK session commits**
   - Each `Native.Run` wraps the session service in `turnSessionTracker`; ADK reads/writes only an in-memory `dbSession` working copy.
   - On success, the buffered state/events are committed to storage:
     - DB sessions use one locked atomic update/insert with optimistic revision checks (`DBSessionService.commitTurnSession`).
     - In-memory/other services use a generic commit path.
   - On failed attempts, cancellation, invalid output or tool errors, nothing is written, so retries start from the previous clean session state and process crashes mid-run cannot leave partial events.
   - Human handoff intentionally commits its buffered state before returning `ErrHumanHandoff`, preserving pause/resume behavior.
   - Concurrent session commits detect revision conflicts instead of deleting/overwriting another turn's session.

4. **Hard acceptance-run request budget**
   - Added `chichi_acceptance_model_budgets` and `chichi_acceptance_model_requests` via migration `2026_12_22_300001_create_acceptance_budget` (42nd migration).
   - `Reserve` runs in `db.TransactionValueWithAttempts(ctx, 3)`: ensures the budget row, checks the limit, conditionally increments reserved count (`RowsAffected == 1`), obtains the sequence, and inserts a non-secret ledger row.
   - Reservations are made immediately before HTTP `client.Do` in the OpenAI-compatible/OpenRouter chat-completions path and Gemini generation path; embeddings are not counted.
   - `Complete` updates `result_class`, `http_status`, `timed_out` and `completed_at`; it never decrements reservations. Crashed/uncertain requests remain `reserved` and consume budget.
   - Router attaches `is_retry` and `is_fallback` metadata to the context; inbox attaches queue-retry metadata from `generation_attempts`.
   - Provider errors use dedicated `budget_exhausted` (`ErrBudgetExhausted`, non-retryable); router stops immediately and never invokes a fallback after exhaustion.
   - Inbox pre-checks `acceptancebudget.Exhausted` before starting an agent turn and also detects provider `budget_exhausted`, marks the inbound row `budget_exhausted` (payload preserved), records the failure span, and returns `nil` so the queue does not retry.
   - Inactive unless `CHICHI_ACCEPTANCE_BUDGET_ID` is set; default limit is `5`; invalid configuration or setting max without an ID fails closed before transmission. Production/staging isolation relies on process-scoped env and the unchanged repository `.env`.

---

## 7. Response-validation test results

| Test | Outcome |
|---|---|
| `TestADKRespondToolSurfaceAndValidation` | **PASS** — initial surface includes respond/finish/search; after result respond is withdrawn and finish/search remain; respond-after-results rejected with classified reason; malformed/unknown-field/empty/oversized replies rejected; valid general reply accepted |
| `TestModelAdapterResponseValidation` | **PASS** — empty response, truncated length, truncated max_tokens, multiple tool calls, malformed/array arguments and missing tool name all rejected as `invalid_model_output`; valid final response and valid single tool call accepted |
| `TestModelAdapterPropagatesActualReturnedModelAndProvider` | **PASS** — response model and route-attempt model preserve returned provider model identity |
| `TestPhase8RemediationCatalogToolSurfaceAndRetryRollback` | **PASS** — after `search_offerings`, provider-visible tools exclude `respond` and include `finish`; invalid `finish` ID fails after result; failed attempt leaves no session; retry sees clean request (one user prompt, no stale history); `finish` returns verified catalog answer; one outbound reply; one message row |
| `TestPhase8RemediationInvalidModelResponsesFailClassified` | **PASS** — all subtests pass: empty provider response, truncated provider response, malformed tool arguments, multiple tool calls, empty respond reply; errors classified `validation`; no session state left on failure |
| `TestPhase8RemediationRollbackPreservesPriorSuccessfulSession` | **PASS** — failed second turn leaves prior successful session event count unchanged; clean retry appends events |
| `TestNativeRunnerRollsBackFailedSessionInMemory` | **PASS** — failed in-memory invocation leaves no session behind |

---

## 8. Safe retry and idempotency results

| Test / invariant | Outcome |
|---|---|
| `TestPhase8RemediationRetryDoesNotDuplicateCustomToolAction` | **PASS** — custom `post_approval` tool ran on failed attempt; retry ran same tool with same event/args; exactly one `chichi_tool_actions` row remained `pending`, no duplicate/external execution; retry request contained only clean two-message initial context |
| `TestPhase8RemediationOutboundUnknownNotRetried` | **PASS** — gateway 502 yields `delivery_unknown`, no `outgoing_id`; direct replay and `inbox.Recover` do not re-send; outbound/provider call counts stay at 1 |
| Existing queue/outbound safety tests (Phase 5) | **PASS** — `delivery_unknown` is never blindly retried; gateway acceptance with unknown result is not replayed; duplicate inbound webhook is deduplicated |
| Existing duplicate side-effect test (`TestNativeRunnerHandoffRecoveryAndDuplicateSideEffects`) | **PASS** — duplicate side-effecting tool calls in one response execute once; human-handoff session commits and resumes without replaying escalation; orphaned interrupted function call is not replayed |
| Existing Session concurrency test (`TestPhase4SessionIsolationConcurrencyAndFailureRecovery`) | **PASS** — concurrent turns do not corrupt session state; follow-up turn remains usable (validated 5 repeated runs) |
| `respond` vs outbound boundary | Confirmed `respond` only returns output; outbound message send happens once in `deliverPrepared`, after answer/trace persistence, with `sending`/`delivery_unknown` guards |

Additional failure-injection coverage: invalid/truncated/empty model responses fail before outbound; failed attempts discarded from sessions; custom action persistence is idempotent across retries; delivery uncertainty is never retried; duplicate inbound webhook behavior remains covered by existing Phase 4/5 tests.

---

## 9. Budget architecture

- **Package:** `services/acceptancebudget`
- **Environment keys (process-scoped only):**
  - `CHICHI_ACCEPTANCE_BUDGET_ID` — activates the guard; empty means inactive.
  - `CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS` — default `5` when ID set; valid integer `1..1000`.
  - `CHICHI_ACCEPTANCE_PROCESS_ID` — optional non-secret worker/process identifier stored in ledger; falls back to `hostname:pid`.
- **Storage (migration 42):**
  - `chichi_acceptance_model_budgets`: `budget_id` unique, `max_requests`, `reserved_requests`, `created_at`, `updated_at`.
  - `chichi_acceptance_model_requests`: `id`, `budget_id`, `sequence`, `process_id`, `provider`, `requested_model`, `endpoint_class`, `is_retry`, `is_fallback`, `reserved_at`, `result_class` (default `reserved`), nullable `http_status`, `timed_out`, nullable `completed_at`; unique `(budget_id, sequence)`.
- **Atomicity:** reservation occurs in a database transaction before `client.Do`; conditional update (`reserved_requests < limit`) with `RowsAffected` check prevents overrun; unique sequence ledger row is inserted in the same transaction. On guard/exhaustion failure the request never reaches the transport.
- **Conservative accounting:** reservation is never refunded; completion only updates metadata; simulated process exit after reserve leaves `result_class=reserved` and the unit consumed.
- **Metadata:** ledger stores only non-secret accounting data — no API keys, Authorization headers, prompts or response bodies.
- **Isolation:** guard inactive unless budget ID is present; repository `.env` has no acceptance keys; production-like staging ran with process-scoped env only; `CHICHI_ACCEPTANCE_*` options are read from env/process configuration, not persisted in the repository.

---

## 10. Cross-process budget enforcement tests

**Single-process/default tests (SQLite test DB):**

- `TestPhase8AcceptanceBudgetSingleProcessAndDefaultLimit/default_five_requests_exhausted_atomically`: **PASS** — with only budget ID set, exactly 5 provider requests transmitted; 6th returned `budget_exhausted` before transport; status `5/5`; 5 ledger rows with exact provider/model/endpoint/process/result metadata.
- `.../misconfigured_guard_fails_closed_before_transmission`: **PASS** — max configured without ID failed closed; transport hits `0`.

**Disposable PostgreSQL cross-process test (`TestPhase8AcceptanceBudgetCrossProcessPostgres`):**

Executed against a disposable `postgres:16.16-alpine` container and freshly created/migrated temporary database; container and database were removed afterward.

- **12 concurrent helper OS processes, limit 5:** **PASS**
  - 5 helpers returned `HELPER=OK`
  - 7 helpers returned `HELPER=BUDGET_EXHAUSTED`
  - mock external transport received exactly **5** requests
  - shared budget row `max_requests=5`, `reserved_requests=5`
  - exactly 5 ledger rows, sequences `1..5`, distinct process IDs, exact requested model, provider `openrouter`, result `completed`
- **Crashed reservation never released:** **PASS** — helper reserved sequence 1 then exited without completion; ledger remained `reserved`, reserved count `1/2`; next helper consumed sequence 2 and succeeded; third helper was rejected before network (network hits stayed at 2 for that budget).
- **Independent budget IDs:** **PASS** — two helper processes with different budget IDs each had independent limit `1`, both succeeded and each row recorded `reserved_requests=1`.

**Other budget tests:**

- `TestPhase8AcceptanceBudgetTimeoutAnd429ConsumeUnits`: **PASS** — provider timeout consumed one unit and recorded `result_class=timeout`, `timed_out=true`, null status; HTTP 429 consumed one unit and recorded `http_error`/`429`; subsequent requests blocked at limit.
- `TestPhase8AcceptanceBudgetFallbackAndAutomaticRetryConsumeUnits`: **PASS** — primary 503 + fallback 200 consumed 2 units with second row `is_fallback=true`; provider `max_retries=1` retry consumed 2 units with second row `is_retry=true`; fallback provider was not called when limit 1 was exhausted after primary.
- `TestPhase8AcceptanceBudgetToolContinuationExhaustion`: **PASS** — ADK first call returned a tool call; tool continuation was rejected before network with provider error class `budget_exhausted`; exactly one transport hit; no partial session left.
- `TestPhase8AcceptanceBudgetSecondInboundCannotExceedLimit`: **PASS** — second inbound row became `budget_exhausted` without provider/gateway call and without retryable error; replay did nothing.
- `TestPhase8AcceptanceBudgetProcessRetryConsumesAdditionalUnit`: **PASS** — first queue attempt failed on HTTP 503 (ledger row 1 `http_error`, `is_retry=false`); second process attempt succeeded (ledger row 2 `completed`, `is_retry=true`); one outbound call.

---

## 11. Budget exhaustion behavior

Verified by the tests above:

- Reservation failure returns `budget_exhausted` before external transmission; transport is not invoked.
- `ProviderError.Kind = budget_exhausted`; `Retryable()` is `false`; router returns immediately and does not try fallbacks.
- ADK `classifyRunError` returns class `budget_exhausted`.
- Inbox pre-check and provider-error handler mark the message `budget_exhausted`, preserve its payload, record failure span, and return `nil` so the queue job completes rather than retrying/requeueing.
- No automatic retry, no fallback provider, no repeated generation loop, and no outbound reply on exhausted turns.
- No mechanism returns a reserved unit on fail/error/timeout/crash; only a successful reservation consumes exactly one unit.

---

## 12. OpenRouter routing verification

`TestPhase8OpenRouterRoutingUsesConfiguredFixedModel` (**PASS**) verified with a captured transport and deterministic mock response:

- Provider config type: `openrouter`; model: `google/gemma-4-26b-a4b-it:free`.
- Captured request: `POST https://openrouter.ai/api/v1/chat/completions`.
- Request body `model` exactly `google/gemma-4-26b-a4b-it:free`.
- No request to `googleapis.com`; adapter uses its built-in OpenRouter base URL and does not read an `AI_BASE_URL` variable.
- Returned model identity preserved: mock upstream returned a distinct model ID and `Response.Provider` remained `openrouter`, `Response.Model` preserved the returned ID.
- `agent.Config{Provider: "openrouter", Model: "google/gemma-4-26b-a4b-it:free", Key: "..."}` passes validation.
- Live staging config used `AI_PROVIDER=openrouter`, `AI_MODEL=google/gemma-4-26b-a4b-it:free`; no dynamic `openrouter/free` route or fallback provider was configured. The routing chain is `ChiChi provider adapter → OpenRouter API` as verified by source/unit evidence.

---

## 13. Fixed Gemma model availability

Public OpenRouter catalog check on 2026-12-22 (`GET https://openrouter.ai/api/v1/models` → HTTP `200`):

- Listed: **YES** — exact ID `google/gemma-4-26b-a4b-it:free`
- Name: `Google: Gemma 4 26B A4B  (free)`
- Context length: `262144`
- Pricing: prompt `0`, completion `0`
- Capabilities advertised: `tools=true`, `tool_choice=true`, `structured_outputs=false`
- Modality: `text+image+video->text`
- No catalog metadata retrieval counts as a generation request.

---

## 14. Live model test result

### Status: **FAIL — upstream OpenRouter HTTP 429 (fixed model blocked)**

- Isolated disposable staging environment:
  - staging binary built from current working tree
  - disposable PostgreSQL `postgres:16.16-alpine` on `127.0.0.1:55440`, DB `chichi_remediation`
  - `42 migrations ran.`
  - `chichi:config-check` exited `0`, `Configuration is valid.`
  - `APP_ENV=production`, `CHICHI_GO_LIVE=false`, unified provider enabled, telemetry enabled
  - No GOWA configuration, no `CHICHI_GATEWAYS_FILE`, no live messaging; no WhatsApp messages sent
  - Synthetic offering `GEMMA-RAIN-1` seeded for an ADK test that was not reached
  - Acceptance budget env: `CHICHI_ACCEPTANCE_BUDGET_ID=phase8-remediation-live-gemma-20261222`, `CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS=5`, `CHICHI_ACCEPTANCE_PROCESS_ID=remediation-staging-app`
  - Budget ledger rows before live test: `0`; budget rows: `0`
- **Single live direct generation probe** via `POST /admin/settings/probe` → `agent.Probe` → OpenRouter adapter for `google/gemma-4-26b-a4b-it:free`:
  - HTTP redirect location: `/admin?section=configuration&probe=failed`
  - Budget ledger row sequence `1`: provider `openrouter`, requested model `google/gemma-4-26b-a4b-it:free`, endpoint `chat_completions`, result `http_error`, HTTP status `429`, `timed_out=false`, `is_retry=false`, `is_fallback=false`, process `remediation-staging-app`
  - Budget reserved counter: `1/5`
- **Stopped immediately** after the 429. No retry, no cooldown retry, no fallback provider, no dynamic `openrouter/free` substitution.
- Live ADK tool-call validation with Gemma: **NOT RUN / BLOCKED** by the HTTP 429 probe result.
- The provider error detail was not exposed by the admin probe response; no extra external call was made to enrich it. Sanitized result recorded in the budget ledger is the status/classification above.

---

## 15. Actual model identity evidence

- **Requested provider:** `openrouter` (confirmed by staging env and provider code).
- **Requested model:** `google/gemma-4-26b-a4b-it:free` (exact in staging env, config validation, ledger row `requested_model`).
- **Actual returned model:** **NOT AVAILABLE** for the live probe because OpenRouter returned HTTP 429 with no successful generation response; no actual-model claim is made.
- **Upstream provider:** not asserted from the remediation probe beyond the OpenRouter error status; Phase 8's earlier direct evidence had shown upstream Google AI Studio metadata, which remains historical evidence only.
- **Deterministic tests** verify the adapter preserves actual returned model IDs separately from requested model IDs when a response succeeds (`TestModelAdapterPropagatesActualReturnedModelAndProvider`, `TestPhase8OpenRouterRoutingUsesConfiguredFixedModel`).
- `google/gemma-4-26b-a4b-it:free` was **not executed** in the live ADK test; no compatibility claim is made.

---

## 16. ADK tool-call compatibility result

| Model / path | Result |
|---|---|
| Live `google/gemma-4-26b-a4b-it:free` through ChiChi/Google ADK | **NOT RUN / BLOCKED** — upstream HTTP 429 on the budgeted direct probe; per rules stopped before ADK |
| Fixed-model routing through ChiChi OpenRouter adapter | **PASS in deterministic tests** — exact host/path/model propagation verified |
| ADK contract after remediation (deterministic mock providers) | **PASS** — `search_offerings` → `finish` flow works; `respond` withdrawn after results; `finish` with invalid IDs rejected; invalid/empty/truncated/multiple-tool responses fail safely; custom action retry idempotent |
| Historical Phase 8 `openrouter/free` ADK turns | Not a Gemma compatibility result; historical evidence only |

No tool authorization was loosened, no verification contract weakened, and no real WhatsApp message was sent during remediation.

---

## 17. Usage and observability result

- Live Gemma probe returned HTTP `429`; no Gemma token usage or model response usage metadata was produced.
- No live ADK turn ran, so no Gemma `chichi_ai_usage` or execution trace rows were generated in staging before cleanup.
- Budget ledger captured the accounting record (sequence 1, provider, requested model, endpoint class, `http_error`, status `429`, not retry/fallback, process ID).
- Existing usage/trace/session/observability tests across the repository passed in the full regression run, including ADK route attribution and persistence.
- Staging PostgreSQL (including ledger, migrations, synthetic records and any staging logs) was removed after validation.

---

## 18. Security and secret hygiene

- Existing OpenRouter key was injected into the isolated staging process environment from an ACL-restricted temporary file (`owner: current user; SYSTEM`), then the temporary key file was deleted before the external probe.
- The key was not written to the repository `.env`, staging `.env`, database provider configuration, reports, logs, or screenshots.
- Staging log scan: exact key absent, key-prefix pattern absent, admin password absent.
- Staging `.env` had no `AI_API_KEY` entry; repository `.env` had no active provider key and unchanged SHA-256.
- No full phone numbers, customer payloads, credentials or raw provider responses are included in this report.
- No GOWA changes, restarts, logout/re-pair, global webhook changes, or WhatsApp outbound/inbound messages occurred.
- Staging app, disposable PostgreSQL, ACL temp directory, helper scripts, logs, state and all temporary key files were removed; no `chichi-remediation*` or `chichi-live*` temp artifacts remain.

---

## 19. Full regression results

| Command / suite | Result |
|---|---|
| `go test -count=1 ./...` | **PASS** — all packages, including `app/tests/feature` |
| `go vet ./...` | **PASS** — exit `0`, no output |
| `npm run types:check` | **PASS** — exit `0` |
| `npm run build` | **PASS** — Vite Plus build succeeded, 623 modules transformed |
| `git diff --check` | **PASS** |
| Disposable PostgreSQL budget cross-process test | **PASS** — `TestPhase8AcceptanceBudgetCrossProcessPostgres` (12 concurrent processes / limit 5, crash reservation, independent IDs) |
| Disposable PostgreSQL migration test | **PASS** — `TestMigrationsFreshAndUpgradePreserveLegacyData` with 42 migrations |
| `go test -race ...` | **NOT RUN** — `go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`; environment has `CGO_ENABLED=0` and no `gcc` available |
| Live fixed-model generation probe | **FAIL** — OpenRouter HTTP 429 |
| Live fixed-model ADK tool-call test | **NOT RUN** — blocked by 429 |
| Live WhatsApp test | **NOT RUN** during remediation; out of scope and no messages sent |

---

## 20. Outstanding limitations

1. **Fixed Gemma remains upstream-blocked (external):** OpenRouter returned HTTP `429` on the one guarded live probe. No retries were attempted and no live ADK/Gemma compatibility was established. A later separately authorized run may succeed if upstream availability changes, but this report claims neither.
2. **Historical dynamic router behavior remains a production concern:** `openrouter/free` still routes dynamically and previously failed closed at `respond`; the remediation fixes ChiChi's contract handling, but production model reliability and cost policy still need an explicit owner decision. This remediation did not substitute the dynamic router for Gemma.
3. **Gemma structured outputs not advertised:** catalog metadata reports `structured_outputs=false` for the fixed model; ChiChi's ADK path was validated at adapter/tool-contract level only in deterministic tests, not live with Gemma.
4. **Budget is acceptance-only and egress-path-bound:** it activates only with `CHICHI_ACCEPTANCE_BUDGET_ID`, counts requests through ChiChi provider adapters, and does not intercept arbitrary direct curl/third-party scripts. Acceptance runbooks must route all generation through the guarded application process. Production must not inherit temporary acceptance variables.
5. **Live observability for Gemma not exercised:** only the budget ledger recorded the failed probe; no live ADK usage/traces/session evidence exists for Gemma.
6. **Remaining pilot/readiness gates unchanged:** public HTTPS/TLS domain validation, external monitoring/alerting, off-host backup/restore, real human usability, race detection (CGO unavailable), production service-manager deployment/cross-version rollback, and named pilot-owner approval remain **NOT TESTED / BLOCKED**.
7. **No WhatsApp remediation traffic:** GOWA was intentionally not linked to staging and no inbound/outbound live channel test was run in this phase.

---

## 21. Git state and cleanup

- Branch: `main`; HEAD: `34be867cf0f0644586fa02da9890e2abf1bcc09a`.
- No commits, pushes, branch creation/switching, reset, clean, revert, or stash.
- Pre-existing Phase 1–8 working-tree changes and prior reports preserved.
- `.env` SHA-256 unchanged (`2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19`); no acceptance budget variables present.
- `git diff --check` clean.
- Staging app PID `16796` stopped; disposable PostgreSQL container `chichi-remediation-pg` removed.
- Temporary staging directory `<local-protected-temp-dir>` and all scripts/logs/state/empty secret files removed; no `chichi-remediation*` or `chichi-live*` temp artifacts remain.
- Ports `18302` and `55440` closed; port `8081` untouched (no listener); no production configuration or database changed.
- Existing GOWA container `gowa-whatsapp_go-1` unchanged: same start time `2026-12-22T02:32:11.51024854Z`, running, device `logged_in`, connected/logged in, device webhook unset, no messages sent.
- Disposable PostgreSQL containers used for tests (`chichi-pg-verify`, `chichi-remediation-pg`) removed; only pre-existing containers remain (`gowa-whatsapp_go-1`, `packident-postgres-1`; exited `drift-tidb-1`).

---

## 22. Final readiness classification

**B. REMEDIATION COMPLETE — FIXED MODEL UPSTREAM BLOCKED**

- Application defects (`invalid response` tool-surface/validation defect, failed-attempt session corruption, ambiguous response classification, retry side-effect exposure) are resolved with regression tests.
- Safe retry/idempotency tests pass, including session preservation/rollback, custom tool action idempotency, and outbound `delivery_unknown` non-retry.
- Hard request budget is proven across independent OS processes on disposable PostgreSQL (exactly 5 transmitted under 12 concurrent processes with limit 5; crash reservation retained; exhausted turns non-retryable and never transmitted).
- OpenRouter routing is verified for the fixed model through ChiChi's existing adapter without Google API bypass or dynamic router substitution.
- Live fixed Gemma verification returned OpenRouter HTTP `429` on the single bounded probe, consuming `1/5`; no retry/fallback was performed and no Gemma ADK compatibility claim is made.

**Controlled production pilot remains NO-GO**: outstanding public TLS/domain, monitoring/off-host backup, real human usability, race detection, production service-manager/rollback, and named pilot-owner approval gates remain unresolved. A future fixed-Gemma live verification requires a separately authorized bounded run with a fresh acceptance budget ID after upstream availability is restored; do not switch to `openrouter/free`.
