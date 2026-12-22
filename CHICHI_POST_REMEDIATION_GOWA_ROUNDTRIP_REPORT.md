# ChiChi Post-Remediation Live GOWA WhatsApp Round-Trip Report

**Date:** 2026-12-22

**Repository:** `D:\chatbot\ChiChi`

**Branch:** `main`

**HEAD:** `34be867cf0f0644586fa02da9890e2abf1bcc09a`

**Acceptance-run ID:** `phase8-postrem-gowa-20261222`

**Final classification:** **A. POST-REMEDIATION LIVE WHATSAPP ROUND TRIP PASS**

**Overall readiness:** `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`

**Controlled production pilot:** **NO-GO** (no production deployment or pilot authorization was performed)

---

## 1. Executive result

The latest remediated working tree completed one controlled live WhatsApp round trip end to end through the existing authenticated GOWA v10.8.0 installation:

`Authorized test recipient (***1626) → GOWA device webhook → isolated ChiChi staging → Google ADK for Go → OpenRouter Free (`openrouter/free`) → catalog tool → `finish` → GOWA outbound → delivered receipt`

Key results:

- Exactly one authorized inbound WhatsApp message reached isolated staging and was verified by HMAC-SHA256 signature and the one-recipient allowlist.
- Exactly one queue job ran on one guarded worker and exited after completion; no second worker started.
- Google ADK for Go executed the turn with two model calls against the unified route `default` → provider `openrouter-free` (type `openrouter`, requested model `openrouter/free`).
- Both provider requests returned HTTP `200`; the router dynamically selected two different free upstream models:
  1. `liquid/lfm-3-1.7b:free`
  2. `nvidia/nemotron-3.5-lightning:free`
- The model called `search_offerings`; after verified catalog results, `respond` was withdrawn and the terminal tool `finish` completed without `invalid response`.
- The answer correctly contained `Sandbox Rain Jacket`, SKU `SANDBOX-RAIN-1`, price `IDR 499000.00`, and stock `3`; the unpublished product did not appear.
- Exactly one outbound reply was accepted by GOWA and recorded as `sent`, with a `delivered` receipt recorded from GOWA's signed `message.ack` webhook.
- Hard acceptance budget `phase8-postrem-gowa-20261222` recorded exactly **2 / 5** reservations, both `completed` / HTTP `200`, with `is_retry=false` and `is_fallback=false`.
- No automatic queue retry, provider retry, fallback, duplicate inbound/outbound reply, or business side effect occurred.
- All disposable staging resources were removed and the GOWA device-specific webhook was restored to its original unset state. GOWA and repo `.env` were preserved.

---

## 2. Branch, HEAD, and working-tree state

Observed before and after the acceptance run:

| Item | Value |
|---|---|
| Branch | `main` |
| HEAD | `34be867cf0f0644586fa02da9890e2abf1bcc09a` |
| Working tree | Dirty/uncommitted; all Phase 1–8 work preserved |
| Commits / pushes / branch switches | None |
| Reset / clean / revert / stash | None |
| Production deployment | None |
| Existing port `8081` | No listener; untouched |
| Repository `.env` SHA-256 | `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19` (unchanged) |

No source files were modified for this acceptance run. Only this report was added.

---

## 3. Phase 8 remediation baseline verified

Before connecting the temporary GOWA webhook, the current working tree passed the existing remediation baseline:

- `services/agent/adk_tools.go`: `respond` is withdrawn from the provider-visible tool surface after verified tool results, leaving `finish` as the required terminal path; `handleRespond` returns classified errors instead of generic `invalid response`.
- `services/agent/adk/model.go`: empty/truncated (`length` / `max_tokens`), multiple-tool and malformed-argument model outputs are rejected as `invalid_model_output`.
- `services/agent/adk/runtime.go` and `session_store.go`: turn session state/events are buffered in memory and committed atomically with optimistic revision checks only on success or intentional handoff; failed attempts leave no partial state.
- `services/acceptancebudget/acceptancebudget.go`: PostgreSQL-backed reservations occur before provider HTTP transmission, are never refunded, and enforce the shared max across processes.
- `services/inbox/process.go`: `budget_exhausted` and `delivery_unknown` remain non-retryable/preserved; outbound delivery uncertainty is not replayed.
- Existing side-effect idempotency and concurrent ingest ordering tests passed.

Targeted tests run before Stage A:

- `TestPhase8RemediationCatalogToolSurfaceAndRetryRollback`
- `TestPhase8RemediationInvalidModelResponsesFailClassified`
- `TestPhase8RemediationRetryDoesNotDuplicateCustomToolAction`
- `TestPhase8RemediationRollbackPreservesPriorSuccessfulSession`
- `TestPhase8RemediationOutboundUnknownNotRetried`
- `TestPhase8OpenRouterRoutingUsesConfiguredFixedModel`
- All Phase 8 acceptance-budget single-process/429/timeout/fallback/continuation/second-inbound/process-retry tests
- `TestPhase8AcceptanceBudgetCrossProcessPostgres` against disposable PostgreSQL: 12 concurrent processes, limit 5, exactly 5 transmitted and 7 rejected, crashed reservation retained, independent budget IDs isolated
- ADK reliability tests: `TestADKRespondToolSurfaceAndValidation`, `TestModelAdapterResponseValidation`, `TestModelAdapterPropagatesActualReturnedModelAndProvider`, `TestNativeRunnerRollsBackFailedSessionInMemory`
- `TestFreeRouterModel` (legacy validator rejects `openrouter/` IDs, requiring the unified provider route)

All passed.

---

## 4. Staging topology

All staging components were created outside the repository in an ACL-restricted temporary directory and removed after the test:

| Component | Configuration |
|---|---|
| Staging binary | Built from current `main` working tree with `go build -trimpath` |
| Staging app | `127.0.0.1:18330`; `APP_ENV=production`, `APP_DEBUG=false`, `APP_URL=https://staging.chichi.local`, `CHICHI_GO_LIVE=true` (staging only) |
| One-shot ingress gate | Node HTTP gate on `0.0.0.0:18331`, forwarding only eligible traffic to the loopback app; reachable from GOWA via `host.docker.internal:18331` |
| Database | Disposable PostgreSQL `16.16-alpine` container `chichi-postrem-pg`, loopback port `55445`, database `chichi_postrem` |
| Migrations | `42 migrations ran.` |
| Config validation | `chichi:config-check` returned `Configuration is valid.` |
| Health | `/up` `200`, `/api/health/ready` `200` (`database: ok`), `/api/version` `200` (`live_messaging: true`) |
| Queue | `QUEUE_CONNECTION=database`, `DB_QUEUE=chatbot`, `CACHE_STORE=database` |
| Gateway config | Private staging `CHICHI_GATEWAYS_FILE` with one `gowa` connection (`allow_all=false`, one allowed recipient, `observe_receipts=true`) |
| Synthetic data | `ChiChi Sandbox Store`; `SANDBOX-RAIN-1` (`Sandbox Rain Jacket`, `IDR 499,000.00`, stock `3`, published); `SANDBOX-UNPUBLISHED-1` (`Sandbox Unpublished Jacket`, price minor `9900000`, stock `99`, published `false`); knowledge `sandbox-returns-policy` (`Sandbox Returns Policy`, 14-day return rule with receipt, published) |
| Existing app on `:8081` | Untouched; no listener |

The app and worker received the OpenRouter credential only via process-scoped environment/encrypted staging provider config; the key was never written to repository `.env`, staging `.env`, logs, or reports.

---

## 5. Selected provider and route

Verified through the staging admin provider page and database:

| Setting | Verified value |
|---|---|
| `AI_PROVIDER` | `openrouter` |
| `AI_MODEL` | `openrouter/free` |
| `CHICHI_UNIFIED_PROVIDER_ENABLED` | `true` |
| `CHICHI_MODEL_FALLBACK_ENABLED` | `false` |
| Provider ID | `openrouter-free` |
| Provider type | `openrouter` |
| Provider model | `openrouter/free` |
| Base URL | Built-in `https://openrouter.ai/api/v1` |
| API mode | `chat_completions` |
| Provider `max_retries` | `0` |
| Provider key stored | Encrypted staging provider store (`has_key=true`; value not exposed) |
| Route ID | `default` |
| Route primary | `openrouter-free` |
| Route fallbacks | `[]` (empty) |
| Route `max_attempts` | `1` |
| Route cost cap | `max_cost_microusd=0` |
| Required capabilities | `chat`, `tool_calling` |
| `AI_BASE_URL` | Not configured / unsupported; not added |
| Runtime | Google ADK for Go (`google_adk`) only |

No Gemma model, direct Google/Gemini API, `openrouter/auto`, paid fallback, or model substitution was configured.

---

## 6. GOWA version and device state

| Check | Result |
|---|---|
| Existing container | `gowa-whatsapp_go-1` |
| Version (`/app/info`) | `v10.8.0` |
| Container ID prefix | `7e84642af9f6` |
| Start time | `2026-12-22T02:32:11.51024854Z` (unchanged before/after) |
| State | `running` |
| Device identity (masked) | GOWA API device ID `***001`; prior Phase 8 record masked paired account `***3920` |
| Device state | `logged_in` |
| Connectivity | `is_connected=true`, `is_logged_in=true` before, during, and after |
| REST auth | Basic auth accepted for `/app/info`, `/devices`, status, and device webhook APIs |
| Device webhook before test | `webhook_url` unset, `webhook_secret_set=false`, `webhook_headers_set=false`, events empty |
| Device webhook during test | Temporarily set to `http://host.docker.internal:18331/api/webhooks/gowa`, secret set, headers unset, events `message,message.ack` |
| Device webhook after cleanup | Restored to original unset state; URL empty, secret not set, headers not set, events empty |
| Global webhook env | Unchanged (hash before/after test and after cleanup); global `webhook.site` fallback was not modified |
| Container restart / logout / re-pair | None |

The existing device account is distinct from the authorized test recipient (`***1626`).

---

## 7. Recipient authorization status (masked)

- Authorized recipient reference: `***1626` (full number not reproduced in this report, logs, or staging server logs).
- Reconstructed from the authorized local prior-run configuration without asking for or exposing the full number.
- Staging gateway allowlist contained exactly **1** recipient (`***1626`), `allow_all=false`, no wildcard, no additional recipients.
- One-shot gate allowed only the first eligible inbound message from that recipient; a distinct second message would be blocked and retained in a staging table rather than forwarded.

---

## 8. One-shot gate configuration

- Gate process: temporary Node HTTP listener on `0.0.0.0:18331`, forwarding to staging app on `127.0.0.1:18330`.
- It received only the staging allowlist identifier and staging DB credential via process environment; no OpenRouter key or GOWA credentials were passed to the gate.
- Gate behavior:
  - `message` from allowed recipient and `is_from_me=false`: first distinct message ID forwarded; duplicate delivery of the same ID forwarded so application deduplication could be exercised.
  - Distinct second eligible message: blocked before app/queue, stored in `chichi_staging_oneshot_blocked_events` for later reporting, HTTP `200 {"status":"one_shot_blocked"}`.
  - Receipt events (`message.ack`/`message.read`): always forwarded so delivery receipts are recorded.
  - Other webhook events: forwarded to the staging app.
- Gate final state after the live run:

| Counter | Count |
|---|---:|
| Eligible authorized message events | `1` |
| Forwarded message events | `1` |
| Duplicate forwarded events | `0` |
| Blocked second distinct messages | `0` |
| Stored blocked events in staging table | `0` |
| Receipt events observed | `4` |
| Other webhook events (synthetic signature checks) | `2` |

- Worker command actually supported by the current Go framework: `queue:work --queue=chatbot --max-jobs=1 --sleep=1`. The framework has no `--tries` flag; it was not passed. One guarded worker process was started by the existing `queue:work` wrapper (`workerguard` lease); no supervisor or replacement worker was started. The worker exited after processing the one job.

---

## 9. One inbound message evidence

| Evidence | Observed result |
|---|---|
| Authorized recipient message delivery | **1** inbound message from `***1626` |
| GOWA signed `message` webhook to staging | `POST /api/webhooks/{gateway}` → `202` at `2026-12-22T05:58:57.708Z` |
| HMAC-SHA256 signature verification | **PASS** (valid synthetic `webhook.test` `200 verified`; invalid signature `401 invalid_signature`; live GOWA delivery accepted `202`) |
| Recipient allowlist check | **PASS** (only allowlisted recipient; `allow_all=false`) |
| Workspace/conversation | `default` / conversation scope resolved by gateway and chat |
| `chichi_messages` rows | **1** |
| Message ID / created time | `id=1`; created `2026-12-22T05:58:57.701Z` |
| Status / attempts / outbound | `status=sent`, `generation_attempts=1`, `outgoing_id=3EB087256FECE0251B3889` |
| Receipt | `delivered` (stored at `2026-12-22T05:59:02.685Z`; GOWA receipt webhook HTTP `200`) |
| Duplicate inbound rows | **0** |
| Other message rows | **0** |

---

## 10. Webhook signature and routing evidence

- Device webhook override URL was exactly `http://host.docker.internal:18331/api/webhooks/gowa`; it overrode the untouched global fallback for this device.
- GOWA delivered the real message webhook to the staging gate and staging app accepted and verified it.
- Synthetic pre-message check through the staging gate:
  - Valid HMAC-SHA256 `webhook.test` with staging gateway secret → HTTP `200`, `{"status":"verified"}`.
  - Invalid signature → HTTP `401`, `{"status":"invalid_signature"}`.
- App logs recorded sanitized route patterns only; no webhook secret, OpenRouter key, GOWA credentials, full recipient number, or raw message contents were logged.
- GOWA global webhook environment remained unchanged; original device webhook state was restored without restarting the container.

---

## 11. ADK tool execution evidence

Decrypted agent trace and persisted execution traces:

| Step | Tool/event | Runtime | Provider / model | Status | Duration | Tokens |
|---|---|---|---|---|---|---:|
| 1 | `model_call` | `google_adk` | `openrouter` / `liquid/lfm-3-1.7b:free` | completed | `1468 ms` | `1489` in / `130` out |
| 2 | `search_offerings` | `google_adk` | provider `openrouter`, requested `openrouter/free` | completed | `3 ms` | — |
| 3 | `model_call` | `google_adk` | `openrouter` / `nvidia/nemotron-3.5-lightning:free` | completed | `2159 ms` | `2191` in / `118` out |
| 4 | `finish` | `google_adk` | provider `openrouter`, requested `openrouter/free` | completed | `0 ms` | — |

- Runtime verified as `google_adk`; provider `openrouter`; provider ID `openrouter-free`; attempt `1`; fallback `false` on both model calls.
- `search_offerings` completed (authorized catalog lookup).
- `finish` completed as the terminal tool.
- `respond` did not execute and no `invalid response` occurred.
- Failed tool calls: `0`.
- `chichi_adk_sessions`: **1** session row persisted with completed turn state; no partial failed attempt session created (`generation_attempts=1`).
- Execution traces: **8** rows total (`gateway incoming_message`, `agent agent_run`, `runtime google_adk`, 2 × `model_call provider_call`, `retrieval search_offerings`, `tool_call finish`, `gateway outbound_message`).
- `chichi_tool_actions=0`; no custom side-effecting tool executed.

---

## 12. `respond`/`finish` behavior

- After `search_offerings` produced verified results, the current remediation withheld `respond` from the tool surface and exposed/kept `finish` as the required terminal path.
- Model call 2 selected `finish`; the turn completed successfully with a grounded answer.
- No `respond` call appeared in the persisted agent trace.
- No `invalid response`, `invalid_model_output`, malformed arguments, truncated response, or failed tool result occurred.
- The successful turn committed one ADK session row atomically; no failed-attempt history was present.

---

## 13. Outbound GOWA submission and delivery receipt

| Evidence | Observed result |
|---|---|
| Logical outbound replies created | **1** |
| Outbound reply status | `sent` |
| GOWA remote message ID | `3EB087256FECE0251B3889` |
| Outbound trace span | `gateway` / `outbound_message` completed (`265 ms`) |
| GOWA acceptance | Accepted via GOWA v10.8.0 `POST /send/message` with confirmed message ID |
| Delivery receipt | `delivered` persisted in `chichi_messages.receipt` |
| Receipt delivery path | Signed GOWA `message.ack` webhook → staging HTTP `200` → receipt updated |
| Duplicate outbound replies | **0** |
| `delivery_unknown` / retry | None |
| Additional outbound / WhatsApp messages after test | None |

`delivered` meets the required delivery acknowledgment for PASS. No `read` receipt was required for delivery PASS; GOWA receipt events were forwarded and processed during the run.

---

## 14. Actual upstream model identities

- Requested model on every provider call: **`openrouter/free`**.
- Provider: **`openrouter`**, provider ID `openrouter-free`, built-in OpenRouter `/api/v1/chat/completions`.
- Actual returned upstream models in order:
  1. **`liquid/lfm-3-1.7b:free`** — model call 1, `200`, `1468 ms`, tokens `1489/130`, reported cost `0` microUSD, `cost_reported=true`.
  2. **`nvidia/nemotron-3.5-lightning:free`** — model call 2, `200`, `2159 ms`, tokens `2191/118`, reported cost `0` microUSD, `cost_reported=true`.
- The router selected two different free upstream models within the same single ADK turn, matching documented `openrouter/free` variability.
- Requested model and actual model remained separate in `chichi_ai_usage` and execution traces/tool spans.
- No model substitution outside the selected OpenRouter route occurred.

---

## 15. Usage and cost accounting

- `chichi_ai_usage` rows: **2** (one per actual model call), both provider `openrouter`, HTTP `200`.
- Model-call trace rows: **2**, `cost_reported=true`, `cost_microusd=0`.
- Agent aggregate trace row: provider `openrouter`, actual model from last provider span, aggregate tokens `3680` input / `248` output, `cost_microusd=0`, `cost_reported=false` (not misrepresented as provider-reported cost).
- Provider-reported cost is recorded only when present; missing provider cost is never converted into a reported zero. Local estimated cost remains a separate accounting concept; no estimated cost was merged into provider-reported cost.
- No usage or trace rows were created for any non-model tool span beyond persisted tool/gateway spans.
- No paid fallback or cost-incurring route was configured (`max_cost_microusd=0`).
- Staging observability persisted the complete turn; no secret or message-content leakage was found in application/worker/gate logs.

---

## 16. Hard request-budget ledger

| Item | Observed value |
|---|---|
| Acceptance-run ID | `phase8-postrem-gowa-20261222` |
| Maximum requests | `5` |
| Pre-message reserved / ledger rows | `0` / `0` |
| Pre-message budget row | `5|0` |
| Final budget row | `5|2` (`max_requests=5`, `reserved_requests=2`) |
| Ledger rows | 2, sequences `1` and `2` |
| Process ID in ledger | `postrem-staging-worker` |
| Provider / requested model | `openrouter` / `openrouter/free` |
| Endpoint class | `chat_completions` |
| `is_retry` / `is_fallback` | `false` / `false` for both |
| `result_class` / HTTP status / timeout | `completed` / `200` / `false` for both |
| Reserved timestamps | `05:58:58.289Z`, `05:58:59.762Z` |
| Completed timestamps | `05:58:59.753Z`, `05:59:01.899Z` |
| Refunded reservations | **0** |
| Requests bypassing budget | **0** |
| Provider/fallback requests outside OpenRouter | **0** |

Both staging app and worker used staging-scoped configuration with the same budget ID and max; repository `.env` had no acceptance or provider credentials.

---

## 17. Retry and duplicate-prevention outcome

| Check | Result |
|---|---|
| Queue job executions | **1** (`services/inbox.Process`, `3.98s`) |
| Worker process | Exited normally after one job; no replacement/supervisor started |
| `failed_jobs` / remaining `jobs` | `0` / `0` |
| Inbound message rows | `1` |
| Outbound logical replies | `1` |
| Current message status / receipt | `sent` / `delivered` |
| `generation_attempts` | `1` |
| Provider retries / fallback | `0` / `0` |
| Duplicate inbound event forwarded | `0` |
| Second distinct message blocked | `0` received |
| `delivery_unknown` | `0` |
| Business actions (`chichi_tool_actions`, `chichi_requests`, revenue, booking, payment links) | `0` each |
| WhatsApp messages sent after cleanup | `0` |

The one-shot gate, recipient allowlist, worker `--max-jobs=1`, and existing idempotency/retry guards prevented duplicate processing. No failed job needed retry; no retry occurred.

---

## 18. Any failure classification

None. The live round trip met all success criteria and is classified **A. POST-REMEDIATION LIVE WHATSAPP ROUND TRIP PASS**.

Earlier Stage A setup attempts failed only in local staging automation (GOWA helper response branch, PowerShell array/count handling, PostgreSQL readiness timing). They made zero external model requests and zero WhatsApp inbound/outbound messages; each safe-failed cleanup ran before the live Stage A readiness gate was reached. Those setup issues were corrected before the single authorized live run.

---

## 19. Cleanup confirmation

- Worker exited after one job; staging app and gate processes stopped.
- Disposable PostgreSQL container `chichi-postrem-pg` removed.
- Staging directory, logs, gateway JSON, `.env`, database seed/state files, temporary scripts, and gate template removed; no `postrem` temp artifacts remain.
- Temporary ports `18330`, `18331`, `55445` confirmed closed.
- GOWA device-specific webhook restored with `PATCH` HTTP `200`; verified:
  - `webhook_url` empty
  - `webhook_secret_set=false`
  - `webhook_headers_set=false`
  - `webhook_events` empty
- Global GOWA webhook configuration untouched (`global_webhook_env_present=true`, `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`, env hash unchanged during test).
- GOWA container preserved: same ID prefix `7e84642af9f6`, same start time `2026-12-22T02:32:11.51024854Z`, still running; device `logged_in`, `connected=true`, `logged_in=true`.
- Existing containers left untouched: `gowa-whatsapp_go-1`, `packident-postgres-1` (healthy), `drift-tidb-1` (pre-existing exited).
- Port `8081` had no listener and was untouched; no production config/database changed.
- Log hygiene scan: no OpenRouter key/pattern, GOWA credentials, generated admin/DB passwords, webhook secret, or full recipient number appeared in staging logs.
- Repository `.env` SHA-256 unchanged (`2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19`).

---

## 20. Remaining production blockers

The live test validates post-remediation OpenRouter Free + ADK tool-calling + existing GOWA delivery in isolated staging. It does not authorize production rollout. Remaining gates remain:

1. Public HTTPS/TLS ingress, real domain/certificate, trusted reverse-proxy validation, firewall/private-port verification.
2. External monitoring/alerting/log shipping, alert delivery, and off-host encrypted backup automation.
3. Real human operator usability validation with representative users.
4. CGO-enabled race detection (`CGO_ENABLED=1 go test -race ./...`); current environment has no compiler/CGO.
5. Production service-manager deployment, rolling upgrade, and rollback/restore rehearsal.
6. Long-duration soak, provider rate-limit/storm behavior, and production spend governance for dynamic `openrouter/free` model selection.
7. Explicit named pilot-owner authorization and retained evidence for the authorized provider/channel sandbox.

**Overall readiness remains:** `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`

**Production pilot:** **NO-GO** without the external gates above.

---

## 21. Final verdict

**A. POST-REMEDIATION LIVE WHATSAPP ROUND TRIP PASS**

One authorized inbound WhatsApp message from `***1626` completed through GOWA → isolated staging → Google ADK → OpenRouter Free (`openrouter/free`) → `search_offerings` → `finish` → one outbound reply → GOWA `delivered` receipt. Budget usage was **2 / 5** (`completed`, HTTP `200`), with no retry, fallback, duplicate, unauthorized business action, or secret leakage. GOWA was restored to its original device-webhook state and all disposable staging infrastructure was removed.

This verdict does not authorize production deployment; controlled production pilot remains **NO-GO**.
