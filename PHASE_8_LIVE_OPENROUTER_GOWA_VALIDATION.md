# Phase 8 — Live OpenRouter (Gemma / Free Router) + Existing GOWA Validation

**Date:** 2026-12-22

**Repository:** `D:\chatbot\ChiChi`

**Branch:** `main`

**HEAD:** `34be867cf0f0644586fa02da9890e2abf1bcc09a`

**Overall result:** Live OpenRouter fallback `openrouter/free` + Google ADK + existing GOWA WhatsApp **round trip PASS** for two authorized inbound turns, after one automatic retry per turn. Primary `google/gemma-4-26b-a4b-it:free` **FAIL** (upstream HTTP `429`). **Model-request budget deviation FAIL:** 11 model requests were made against a 10-request maximum because an unplanned second inbound WhatsApp message arrived and was processed before the worker was stopped. Controlled pilot remains **NO-GO** pending remaining external gates and pilot-owner approval.

---

## 1. Staging topology

All live validation ran in an isolated, disposable staging environment outside the repository, removed after testing:

| Component | Configuration | Status |
|---|---|---|
| ChiChi staging binary | Built from current working tree into temporary staging directory | **PASS** |
| Staging PostgreSQL | Disposable `postgres:16.16-alpine`, `127.0.0.1:55438`, DB `chichi_live`, synthetic credentials | **PASS** |
| Migrations | 41 migrations applied (`migrate --force`) | **PASS** |
| Staging application | `APP_ENV=production`, `127.0.0.1:18301` via `0.0.0.0`, `APP_URL=https://staging.chichi.local` | **PASS** |
| Live-messaging phase | Initially `CHICHI_GO_LIVE=false` for setup/probe, then restarted with `CHICHI_GO_LIVE=true`; `/api/version` returned `live_messaging:true` | **PASS** |
| Shared stores | `CACHE_STORE=database`, `SESSION_DRIVER=database`, `QUEUE_CONNECTION=database`, `DB_QUEUE=chatbot` | **PASS** |
| Queue worker | Guarded `queue:work --queue=chatbot --sleep=1`, one worker | **PASS** |
| Gateway config | Private staging `CHICHI_GATEWAYS_FILE` with gateway `gowa`; explicit sandbox allowlist; `allow_all=false`; `observe_receipts=true` | **PASS** |
| Gateway reachability | Container `gowa-whatsapp_go-1` reached staging `/up` through `host.docker.internal:18301` | **PASS** |
| Synthetic business | `ChiChi Sandbox Store` via `CHICHI_BUSINESS_NAME` and seeded DB rows | **PASS** |
| Staging health/readiness | `/up` `200`, `/api/health/ready` `200` (`status=ready`, database `ok`), `/api/version` `200` | **PASS** |
| Existing GOWA | Existing `gowa-whatsapp_go-1` untouched except temporary device webhook configuration; read-only status/API checks | **PASS** |
| Recipient allowlist | One authorized recipient (`***1626`); no `allow_all`; no other recipients | **PASS** |
| Existing app on `:8081` | Not targeted or modified; no listener observed during validation; no `.env` change | **UNTOUCHED** |
| Cleanup | Staging app/worker stopped, `chichi-live-pg` removed, staging directory/scripts/key file removed | **PASS** |

Synthetic staging records created before cleanup:

- Business: `ChiChi Sandbox Store`
- Published product: `SANDBOX-RAIN-1` — `Sandbox Rain Jacket`, price minor `49900000` (`IDR 499,000.00`), currency `IDR`, stock `3`, published `true`
- Unpublished product: `SANDBOX-UNPUBLISHED-1` — `Sandbox Unpublished Jacket`, stock `99`, published `false`
- Knowledge document: `sandbox-returns-policy` — `Sandbox Returns Policy`, body: `Synthetic sandbox policy: returns are accepted within 14 days with a receipt.`, published `true`

No real customer or business data was used.

---

## 2. Model configuration

Configuration schema inspection:

- Supported legacy keys are `AI_PROVIDER`, `AI_API_KEY`, and `AI_MODEL` (`services/services.go`, `services/agent/agent.go`).
- `AI_BASE_URL` is **not** a supported ChiChi environment variable; no application code reads it. The OpenRouter adapter uses built-in `https://openrouter.ai/api/v1` (`services/agent/providers/provider.go`). It was not added to staging config.
- Initial requested default: `google/gemma-4-26b-a4b-it:free`. OpenRouter's public catalog listed it, but two live generation attempts returned upstream HTTP `429` from Google AI Studio (section 4).
- Per the fallback instruction, the staging default was changed to **`openrouter/free`** (OpenRouter Free Models Router; publicly listed with `tools`, `tool_choice`, and `structured_outputs` support).
- Legacy `agent.Config.Validate` rejects OpenRouter model IDs beginning with `openrouter/`. Without changing application code, the fallback was configured through ChiChi's existing unified provider route:
  - `AI_PROVIDER=openrouter`
  - `AI_MODEL=openrouter/free`
  - `CHICHI_UNIFIED_PROVIDER_ENABLED=true`
  - Provider ID `openrouter-free`, type `openrouter`, model `openrouter/free`, base URL `https://openrouter.ai/api/v1`, `max_retries=0`
  - Route ID `default`, primary `openrouter-free`, no fallback providers, `max_attempts=1`, `max_cost_microusd=0`
  - Built-in agent profile `template-customer-support-assistant` with its existing instructions unchanged, `route_id=default`
- The OpenRouter API key was supplied through an ACL-restricted temporary file and injected only into the staging app/worker process environment. It was never written into repository `.env`, staging `.env`, logs, or this report; the temporary key file was deleted after process startup.
- `chichi:config-check` exited `0` with `Configuration is valid.` both with `CHICHI_GO_LIVE=false` and with `CHICHI_GO_LIVE=true` while the key was present in the process environment.

---

## 3. OpenRouter credential availability (presence only)

| Check | Result |
|---|---|
| Credential supplied for authorized staging test | **YES** (presence only; value not displayed or stored in report) |
| Credential stored in repo `.env` or staging `.env` | **NO** |
| Credential injected into staging process environment only | **YES** |
| Credential present in staging logs (exact value or key prefix pattern) | **NO** |
| Credential persisted in temporary staging files after cleanup | **NO** |
| Permanent environment/user/machine variables modified | **NO** |

**Security note:** The credential was provided directly in chat for this test; rotate it afterward per normal secret-handling policy. No credential value is reproduced in this report.

---

## 4. Model connectivity result

### Primary model: `google/gemma-4-26b-a4b-it:free` — **FAIL (upstream rate limited)**

| Step | Result |
|---|---|
| Public model catalog check | `GET https://openrouter.ai/api/v1/models` → `200`; model listed; `tools` and `tool_choice` supported; pricing `0` |
| Attempt 1 — direct bounded request | HTTP `429` in `582 ms`; `error.message = Provider returned error`; no usage returned |
| Controlled cooldown | Waited `60` seconds; no aggressive retry loop |
| Attempt 2 — single cooldown retry | HTTP `429` in `421 ms`; `error_code = 429`; `provider_name = Google AI Studio`; upstream message: `google/gemma-4-26b-a4b-it:free is temporarily rate-limited upstream` |
| Further Gemma retries | **NONE** — stopped after the controlled retry |
| ADK with Gemma | **NOT RUN** — no successful model connectivity |

### Fallback model: `openrouter/free` — **PASS (connectivity and live ADK)**

| Check | Observed result |
|---|---|
| Public catalog | `openrouter/free` listed; name `Free Models Router`; context `200000`; pricing `0`; supports `tools`, `tool_choice`, `structured_outputs` |
| Authentication/model acceptance | Direct `POST /api/v1/chat/completions` → HTTP `200` |
| Latency | `1018 ms` |
| Routed upstream model (direct check) | `nvidia/nemotron-3-nano-omni-30b-a3b-reasoning:free` |
| Generation result | `finish_reason = length`; content empty because all 8 completion tokens were reasoning tokens (`reasoning_tokens=8`) under the 8-token bound |
| Usage metadata | `prompt_tokens=23`, `completion_tokens=8`, `total_tokens=31`, `cost=0`, `is_byok=false`, cached tokens `0` |
| Provider-reported cost | **Present** (`usage.cost = 0`); not conflated with estimated cost |
| Rate-limit headers | None present |

### Model-request budget: **FAIL — budget exceeded (11 vs max 10)**

| Phase | Model requests |
|---|---:|
| Gemma direct attempts (2 failed HTTP `429`) | 2 |
| `openrouter/free` direct connectivity check | 1 |
| `openrouter/free` admin Playground ADK check (2 model calls) | 2 |
| **Pre-live subtotal** | **5** |
| Live inbound turn 1 (attempt 1: 2 calls; retry attempt 2: 1 call) | 3 |
| Live inbound turn 2 (unplanned second message; attempt 1: 2 calls; retry attempt 2: 1 call) | 3 |
| **Total across validation** | **11** |

- The intended budget was 10. A second inbound WhatsApp message from the authorized recipient arrived after the requested first message; the running worker processed it and its automatic retry before the deviation was observed.
- The worker was stopped immediately after detection; no further model requests or retries were made.
- This budget exceedance is recorded as a **FAIL / process-control deviation**. No generation loops were intentionally run.

---

## 5. ADK function-calling result

### `openrouter/free` through Google ADK — **PASS**

Two live ADK paths were verified.

**A. Admin Playground (synthetic product lookup, read-only):**

- Question: `I am looking for the Sandbox Rain Jacket. Do you have it available, and what is the price and stock?`
- HTTP `200`, status `ok`, duration `2742 ms`
- Answer: `Sandbox Rain Jacket (SANDBOX-RAIN-1)`, `outerwear`, `Price: IDR 499000.00`, `Stock: 3`, `Synthetic sandbox product for live acceptance`
- Trace: `google_adk`, provider `openrouter`, model calls routed to `nvidia/nemotron-3.5-lightning:free` and `liquid/lfm-3-1.7b:free`; tools `search_offerings` and `finish` completed
- Unpublished product absent

**B. Actual live WhatsApp inbound via GOWA webhook (staging, live messaging enabled):**

| Turn | Inbound question (synthetic) | Final answer (verified grounded) | Tools executed | Attempts | Status / receipt |
|---|---|---|---|---|---:|---|
| 1 (requested) | `Hi, I am looking for the Sandbox Rain Jacket. Is it available, and what is the price and stock?` | Product: `Sandbox Rain Jacket (SKU: SANDBOX-RAIN-1)`; Price: `IDR 499,000.00`; Stock: `3 units currently in stock`; no unpublished product | `search_offerings` → `respond` | 2 (first failed at `respond` with worker error `invalid response`; retry completed) | `sent`; receipt `delivered` then `read` |
| 2 (unplanned) | `what's the color of that rain jacket bro?` | Stated catalog color information is not specified; cited description, price `IDR 499,000.00`, stock `3`; offered further catalog checks | `get_offering_details` → `respond` | 2 (first failed at `respond` with worker error `invalid response`; retry completed) | `sent`; receipt `read` |

ADK flow verified on both turns:

1. GOWA delivered a signed `message` webhook to staging; handler verified signature and returned HTTP `202`.
2. Queue worker processed the inbox row; Google ADK runtime executed authorized tool declarations.
3. Model issued a valid catalog tool call; ChiChi executed `search_offerings` / `get_offering_details`.
4. Tool result returned to the model; persisted ADK session was reused on the retry.
5. Model issued `respond`; ChiChi sent one outbound reply through GOWA; no duplicate outbound occurred.
6. Agent instructions and tool authorization were unchanged; final answers contained only verified synthetic catalog facts.
7. Unpublished product `SANDBOX-UNPUBLISHED-1` was never exposed.

### Retry behavior observed

- On both live turns, the first ADK attempt completed its model/tool calls but failed at the final `respond` tool with worker error `invalid response`.
- The queue job automatically retried after a 10-second backoff; each retry completed with one model call and one successful `respond` call. No duplicate outbound reply or duplicate message row was created.
- Traces persisted for both attempts; the persisted ADK session carried the prior tool result into the retry.

---

## 6. GOWA version and device connectivity

### Status: **PASS**

| Check | Observed result | Verdict |
|---|---|---|
| GOWA version | `v10.8.0` from `/app/info`; matches installed source | **PASS** |
| Container state | `gowa-whatsapp_go-1` running; same container ID and start time `2026-12-22T02:32:11.51024854Z` before and after tests | **PASS** |
| Health | `GET /health` → `200 OK` | **PASS** |
| REST auth | Basic auth accepted for `/app/info`, `/devices`, `/devices/:id/status`, `/devices/:id/webhook`; unauthenticated root returns `401` | **PASS** |
| Device session | 1 device; state `logged_in`; `is_connected=true`; `is_logged_in=true`; `is_business=false`; masked account `***3920` | **PASS** |
| Device webhook before test | `webhook_url` unset; `webhook_secret_set=false`; `webhook_headers_set=false` | Recorded |
| Device webhook during test | Temporarily set to `http://host.docker.internal:18301/api/webhooks/gowa`, device signing secret set, events `message,message.ack` | **PASS** |
| Container-to-staging HTTP reachability | `docker exec gowa-whatsapp_go-1 wget ... http://host.docker.internal:18301/up` → exit `0` | **PASS** |
| Device webhook after cleanup | Restored to original unset state (`webhook_url` empty, secret not set, headers not set, events empty) | **PASS** |
| Session preserved | Still `logged_in`, connected and logged in; no logout, re-pair, container restart, or replacement | **PASS** |

No GOWA container/session configuration was modified beyond the temporary device-level webhook and its restoration. Global GOWA webhook configuration was not changed.

---

## 7. Webhook authentication result

### ChiChi staging endpoint synthetic verification: **PASS**
### Actual GOWA → ChiChi signed delivery: **PASS**

| Test | Result |
|---|---|
| Valid signed `webhook.test` using staging gateway secret | `200 {"status":"verified"}` — **PASS** |
| Invalid signature | `401 {"status":"invalid_signature"}` — **PASS** |
| Gateway config loaded + admin `POST /admin/channels/test` for `gowa` | `200`, `ok=true`, `status=connected`, GOWA reached and credentials accepted — **PASS** |
| GOWA signature format compatibility | GOWA v10.8.0 `X-Hub-Signature-256` = `sha256=` HMAC-SHA256 over raw body; matches ChiChi verifier — **PASS** |
| Real inbound GOWA `message` webhook deliveries | Accepted by staging with HTTP `202` (2 queued message events); persisted as two `chichi_messages` rows and processed — **PASS** |
| Real GOWA `message.ack` receipt webhooks | Accepted with HTTP `200`; updated stored receipts (`delivered` then `read`) — **PASS** |
| Duplicate/idempotency behavior | No duplicate message rows or duplicate outbound replies for either turn (distinct message IDs; retries reused same event) — **PASS** |
| Raw request bodies/headers/secrets in app logs | None; request logger records only method/route pattern/status/duration — **PASS** |

---

## 8. Recipient authorization status

### Status: **AUTHORIZED — LIVE ROUND TRIP COMPLETE (staging only)**

- User explicitly authorized the test recipient ending **`***1626`**.
- Staging gateway allowlist contained exactly **1** recipient (`***1626`); `allow_all=false`; no other recipients.
- Pairing account was not inferred or added to the allowlist.
- GOWA-paired account remained masked as `***3920`.
- Two inbound messages from the authorized recipient were observed: the requested synthetic product lookup and one unplanned follow-up asking about the jacket color. Both were processed; no unauthorized sender was accepted.
- The allowlist and staging configuration were removed with the disposable staging environment.

---

## 9. Live message round-trip result

### Status: **PASS (2 live WhatsApp turns; one requested, one unplanned)**

| Step | Turn 1 | Turn 2 |
|---|---|---|
| 1. Authorized recipient sends inbound WhatsApp message | **PASS** — `03:18:23Z` | **PASS** — `03:20:01Z` (unplanned) |
| 2. GOWA delivers signed webhook to ChiChi staging | **PASS** — `POST /api/webhooks/{gateway}` → `202` | **PASS** — `POST /api/webhooks/{gateway}` → `202` |
| 3. ChiChi verifies signature | **PASS** — invalid signature path independently `401` | **PASS** |
| 4. Workspace/conversation resolved | **PASS** — workspace `default`, scope persisted | **PASS** |
| 5. Google ADK executes with `openrouter/free` route | **PASS** after 1 retry | **PASS** after 1 retry |
| 6. Authorized catalog tool executes | **PASS** — `search_offerings` | **PASS** — `get_offering_details` |
| 7. Model answers from catalog facts | **PASS** — `Sandbox Rain Jacket`, `IDR 499,000.00`, stock `3`; unpublished product absent | **PASS** — color not in catalog; cited description/price/stock without inventing color |
| 8. One outbound reply sent through GOWA | **PASS** — status `sent`, remote ID `3EB0F5BE2E4C62B26A3E2D` | **PASS** — status `sent`, remote ID `3EB061B4BE36D1BEE1F7B2` |
| 9. Outbound acceptance and delivery receipt | **PASS** — receipt `delivered`, later `read` | **PASS** — receipt `read` |

Side-effect counters during live staging:

- Inbound message rows: **2**
- Outbound replies accepted by GOWA: **2** (one per authorized inbound turn; no duplicates)
- Payment/booking/refund/financial actions: **0** (`chichi_requests=0`, `chichi_revenue_entries=0`)
- Operator media rows: **0**
- Outbound message sent after cleanup: **0**

---

## 10. Usage and observability evidence

### Live ADK usage (`chichi_ai_usage`)

All rows used provider `openrouter`, HTTP `200`, with provider-reported cost `0` (`reported_cost_microusd = 0`, `cost_reported = true` on corresponding traces). No estimated cost was invented or treated as an invoice.

| # | Routed upstream model | Duration | Input tokens | Output tokens | Reported cost micro-USD |
|---:|---|---:|---:|---:|---:|
| 1 | `nvidia/nemotron-3-ultra-550b-a55b:free` | 1975 ms | 2063 | 81 | 0 |
| 2 | `nvidia/nemotron-3-ultra-550b-a55b:free` | 1571 ms | 2257 | 176 | 0 |
| 3 | `nvidia/nemotron-3.5-super-vl:free` | 3889 ms | 2659 | 184 | 0 |
| 4 | `liquid/lfm-3-1.7b:free` | 1228 ms | 2645 | 83 | 0 |
| 5 | `nvidia/nemotron-3-ultra-550b-a55b:free` | 2033 ms | 3061 | 177 | 0 |
| 6 | `nvidia/nemotron-3.5-lightning:free` | 3643 ms | 3296 | 311 | 0 |

- Live WhatsApp totals: **6 model calls**, **15981 input tokens**, **1012 output tokens**, reported cost **0**.
- All six live calls were HTTP `200`; no HTTP `429` occurred during live WhatsApp turns.
- Provider-reported cost was present as `0` for each call (non-null); no route rates were configured.

### Execution traces (`chichi_execution_traces`, observability enabled)

28 trace rows across 4 trace IDs (two attempts per turn):

- **Turn 1 attempt 1 (failed):** gateway `incoming_message` completed; `agent_run` failed; `google_adk` failed; 2 `model_call` rows completed; `search_offerings` completed; `tool_call respond` failed (`invalid response`); `inbound_processing` failed.
- **Turn 1 attempt 2 (completed):** `incoming_message` completed; `agent_run` completed; `google_adk` completed; 1 `model_call` completed (`nvidia/nemotron-3.5-super-vl:free`, 2659/184 tokens); `tool_call respond` completed; `outbound_message` completed.
- **Turn 2 attempt 1 (failed):** gateway `incoming_message` completed; `agent_run` failed; `google_adk` failed; 2 `model_call` rows completed (`liquid/lfm-3-1.7b:free`, `nvidia/nemotron-3-ultra-550b-a55b:free`); `get_offering_details` completed; `tool_call respond` failed; `inbound_processing` failed.
- **Turn 2 attempt 2 (completed):** `incoming_message` completed; `agent_run` completed; `google_adk` completed; 1 `model_call` completed (`nvidia/nemotron-3.5-lightning:free`, 3296/311 tokens); `tool_call respond` completed; `outbound_message` completed.

### Persistent ADK session and message state

- `chichi_adk_sessions`: **1 row** (`app_name=chichi`, `user_id=default`), updated during the second live turn; session state reused on retries.
- `chichi_messages`: **2 rows**, both `status=sent`, `receipt=read`, `generation_attempts=2`; each row persisted `agent_trace` (1056 bytes) and `agent_id=template-customer-support-assistant`.
- `chichi_ai_usage`: **6 rows**, all provider/model/token/cost fields persisted.
- `chichi_requests`: **0 rows**; `chichi_revenue_entries`: **0 rows**; `chichi_operator_media`: **0 rows**.
- Queue: **0 queued jobs**, **0 failed jobs** at cleanup; worker stopped immediately after budget-deviation detection.

### Log hygiene

- Staging app/worker logs scanned after live turns: no OpenRouter key, key prefix, admin password, GOWA password, webhook secret, or full authorized phone number.
- App request log recorded route patterns only (e.g., `POST /api/webhooks/{gateway}` `202`/`200`); no request bodies or headers.
- Staging logs and temporary files were deleted with the staging directory.

---

## 11. Failures and limitations

1. **Gemma upstream rate limit (FAIL):** `google/gemma-4-26b-a4b-it:free` is listed by OpenRouter but returned HTTP `429` from upstream Google AI Studio on both initial attempt and one controlled 60-second cooldown retry. No live Gemma ADK test was possible. No further Gemma retries were attempted.
2. **Model-request budget exceeded (FAIL):** total live validation made **11 model requests** against a maximum of **10** because an unplanned second inbound WhatsApp message from the authorized recipient triggered another full turn (3 requests) before the worker was stopped. The worker was terminated immediately on detection; no additional requests were made. This is a validation-control deviation.
3. **Free-router reliability / retry behavior (limitation):** `openrouter/free` dynamically routed calls to different free upstream models. On both live turns the first attempt failed at the final `respond` tool with `invalid response`; automatic queue retries succeeded using the persisted ADK session. The replies were delivered correctly and without duplicates, but production reliability must account for retries, latency and variable model behavior. This retry path also contributed to the budget exceedance.
4. **Fallback schema path:** ChiChi's legacy validator rejects `openrouter/` IDs. Fallback was tested through the existing unified provider route without code changes; production/pilot config must use this documented unified-provider path for `openrouter/free`.
5. **Live transport was staging-internal HTTP:** GOWA delivered webhooks to staging via `host.docker.internal:18301` over HTTP with a shared device webhook secret; staging was bound during the test only and removed. Public HTTPS/domain/TLS ingress was not part of this live channel test.
6. **GOWA webhook routing temporarily changed:** device webhook was set only for staging acceptance and restored to its original unset state. Global webhook remains unchanged (`webhook.site`, no persistent global secret); no container restart or session re-pair occurred.
7. **Existing app on `:8081`:** not modified or targeted; no listener was present during validation.
8. **Credential exposure:** the OpenRouter key was provided in chat for this test; rotate it after acceptance. It was not written to repo `.env`, logs, or this report; staging copies were removed.
9. **Controlled-pilot gates remain:** production TLS/domain, external monitoring, off-host backup, real human usability, race detection, production service-manager deployment/rollback, and named pilot-owner approval are still untested/unapproved (section 14).

---

## 12. Exact tests and outcomes

| Test / check | Outcome |
|---|---|
| Git `main` / HEAD unchanged / `git diff --check` | **PASS** |
| Repository `.env` unchanged (SHA-256 matched preflight hash) | **PASS** |
| Public OpenRouter model catalog (`GET /api/v1/models`) | **PASS** — `google/gemma-4-26b-a4b-it:free` and `openrouter/free` listed; tools supported |
| Gemma direct generation attempt 1 | **FAIL** — HTTP `429`, `582 ms`, provider error |
| Gemma controlled cooldown retry after `60 s` | **FAIL** — HTTP `429`, `421 ms`, upstream Google AI Studio rate limit |
| Gemma ADK test | **NOT RUN** — blocked by connectivity `429` |
| Staging build + PostgreSQL + 41 migrations | **PASS** |
| Staging `chichi:config-check` (live off / live on) | **PASS** — `Configuration is valid.` both; key only in process env |
| Provider `openrouter-free` save via admin API | **PASS** — `302` |
| Route `default` save via admin API | **PASS** — `302`, model `openrouter/free`, `max_attempts=1`, `max_retries=0` |
| Built-in Studio profile save via admin API | **PASS** — `302`, profile `template-customer-support-assistant` unchanged |
| `openrouter/free` direct connectivity generation | **PASS** — HTTP `200`, `1018 ms`; usage 23/8/31; cost `0` reported |
| Staging health/readiness/live version | **PASS** — `/up` `200`, `/api/health/ready` `200`, `/api/version` `live_messaging:true` |
| GOWA channel probe `POST /admin/channels/test` | **PASS** — `200`, `ok=true`, `status=connected` |
| GOWA device webhook configured for staging | **PASS** — URL matched, secret set, events `message,message.ack`, headers unset |
| GOWA container reachability to staging | **PASS** — `wget` exit `0` |
| Synthetic signed `webhook.test` | **PASS** — `200 verified`; invalid signature `401` |
| Live inbound message 1 delivered from GOWA | **PASS** — `202` webhook, message row persisted |
| Live inbound message 2 delivered from GOWA (unplanned) | **PASS** — `202` webhook, message row persisted |
| Live ADK product lookup turn 1 | **PASS after 1 retry** — `search_offerings` + `respond`; grounded answer `Sandbox Rain Jacket`, `IDR 499,000.00`, stock `3`; unpublished absent |
| Live ADK follow-up turn 2 | **PASS after 1 retry** — `get_offering_details` + `respond`; invented no color; cited verified catalog fields |
| Outbound GOWA delivery turn 1 | **PASS** — remote ID `3EB0F5BE2E4C62B26A3E2D`; receipt `delivered` then `read` |
| Outbound GOWA delivery turn 2 | **PASS** — remote ID `3EB061B4BE36D1BEE1F7B2`; receipt `read` |
| Duplicate rows / duplicate outbound replies | **PASS** — 2 inbound rows, 2 outbound replies; no duplicate per turn |
| `chichi_ai_usage` persistence | **PASS** — 6 rows, all HTTP `200`, tokens persisted, reported cost `0` (non-null) |
| `chichi_execution_traces` persistence | **PASS** — 28 rows across 4 trace groups; failed attempts and successful retries recorded |
| ADK session persistence | **PASS** — 1 row persisted |
| Log secret/phone hygiene | **PASS** — no key, key prefix, passwords, webhook secret, or full recipient number in logs |
| Model-request budget (max 10) | **FAIL** — 11 requests total (5 pre-live + 6 live turns) |
| GOWA session/container preserved during and after tests | **PASS** — v10.8.0, logged in/connected, same container ID/start time; device webhook restored |
| Payment/booking/refund side effects | **PASS** — 0 requests/revenue/media rows |
| Temporary staging DB/process/key/staging-file cleanup | **PASS** |
| Remaining external production gates | **NOT TESTED / BLOCKED** |

No source code, tests, dependencies, or production configuration were changed during this live validation; only this report was updated.

---

## 13. Cleanup confirmation

- Staging app process (PID `6300`) and queue worker (PID `12120`) stopped; worker was stopped immediately when the budget deviation was detected and the app was stopped during cleanup.
- Temporary PostgreSQL container `chichi-live-pg` removed.
- Temporary staging directory `<local-protected-temp-dir>`, setup helper script, synthetic database, staging `.env`, logs, gateway config, and temporary key file removed; no `chichi-live*` temp artifacts remain.
- Ports `18301` and `55438` closed; port `8081` had no listener and was untouched.
- GOWA device webhook cleared (`PATCH` `200`); verified `webhook_url` empty, secret not set, headers not set, events empty; original global delivery behavior restored.
- Existing GOWA container `gowa-whatsapp_go-1`: same container ID and start time (`2026-12-22T02:32:11.51024854Z`), still running, device still `logged_in`/connected; no restart, logout, reset, or re-pair.
- Repository `.env` untouched (SHA-256 `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19`).
- No OpenRouter API key remains in temporary files or logs; staging PostgreSQL removed. No further model requests were made after the worker stop.
- No messages sent after cleanup; two live replies were sent during the test only to the authorized recipient.

---

## 14. Remaining blockers

### Resolved in this acceptance run

- Authorized test recipient supplied (`***1626`) and staging allowlist configured with exactly 1 recipient.
- GOWA device webhook routed to isolated staging with shared signing secret; live signed webhook, ADK tool calls, outbound delivery, and delivery/read receipts verified; webhook restored afterward.

### Still required before a controlled production pilot (NO-GO)

1. **Public HTTPS/TLS ingress and trusted-proxy/domain validation:** live test used staging-internal HTTP only; real public domain, certificate, TLS termination, and trusted proxy behavior remain **NOT TESTED**.
2. **External monitoring and alerting + off-host backup/restore:** production observability export, alert routing, and off-host backup recovery remain **NOT TESTED**.
3. **Model reliability and cost governance:** `google/gemma-4-26b-a4b-it:free` was rate-limited upstream (`429`), and `openrouter/free` required one retry per live turn and routed across varying free upstream models. Define production model/fallback policy and bounded retry/cost controls; acknowledge the validation budget exceedance.
4. **Real human usability and pilot-owner approval:** zero external participants tested; named pilot-owner sign-off is required.
5. **Release/runtime gates:** CGO race detection (`go test -race ./...` unavailable in this environment: `-race requires cgo`), production OS service-manager deployment, and cross-version rollback remain **NOT TESTED / BLOCKED**.
6. **Credential rotation:** rotate the OpenRouter key that was pasted in chat for this test.

**Next required action:** decide whether to proceed to controlled-pilot preparation by addressing model reliability/retry governance, completing the remaining external production gates, and obtaining pilot-owner approval; keep production `CHICHI_GO_LIVE` disabled until then.
