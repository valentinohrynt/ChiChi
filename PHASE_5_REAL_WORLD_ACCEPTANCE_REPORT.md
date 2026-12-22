# Phase 5 — Real-World Staging Acceptance and Production-Readiness Assessment

**Repository:** `D:\chatbot\ChiChi`

**Acceptance date:** 2026-12-21

**Branch:** `main`

**Source revision:** `34be867cf0f0644586fa02da9890e2abf1bcc09a` (`34be867 Redesign dashboard UI, add dark mode, feature flags and built-in agents`)

**Working tree:** dirty/uncommitted; prior work preserved

**Final classification:** **READY FOR LIMITED SANDBOX USE**

---

## 1. Executive summary

Phase 5 evaluated ChiChi's current working tree through a real isolated staging application, automated end-to-end business flows, Agent Studio administrative workflows, reliability and recovery tests, observability and usage-accounting checks, SQLite backup/restore, and an expert cognitive walkthrough of Simple Mode.

The main conclusions are:

- **ADK-only architecture remains intact.** Phase 4 established Google ADK for Go as the sole agent runtime; all Phase 4 regression and architecture tests still pass in the final full suite. No runtime selector or legacy executor was reintroduced.
- **Core business scenarios work under controlled local infrastructure.** Product discovery, grounded knowledge and no-match refusal, multi-turn clarification, human escalation, ADK supervisor delegation, and GOWA/WhatsApp commerce review/confirmation passed using deterministic local provider and signed mock gateway servers. No external transaction, payment link, or live customer data was used.
- **Real staging process recovery passed.** A WebChat turn with a simulated provider timeout failed safely, the application process was stopped and restarted, and the next turn resumed the same encrypted ADK session with prior conversation history and no duplicate messages.
- **Agent Studio administrative workflow passed.** Provider/route setup, document upload, assistant creation, Playground ADK execution, stale-revision rejection, update, rollback, invalid-provider rejection, and audit records were verified through the administrative HTTP surface.
- **Simple Mode onboarding and operator tasks completed without console errors.** Expert cognitive walkthrough completed onboarding steps 1–7 and tasks covering business profile, knowledge, products, inbox search, human reply, delivery-failure review, and reports. No real human participants were available, so human usability remains **NOT TESTED**.
- **Five Phase 5 defects were found and fixed with regression coverage:**
  1. ADK executions did not populate `chichi_ai_usage` after the legacy executor removal.
  2. Observability model-usage and agent-breakdown reports double-counted nested runtime/tool/model spans.
  3. WebChat accepted visitor sessions when `CHICHI_WEB_CHAT_ENABLED=true` even if `CHICHI_GO_LIVE=false`; Simple Mode also displayed Website Chat as connected in that state.
  4. Simple Reports rendered all 30 reporting days, including zero-activity days, making the report noisy.
  5. Best-effort usage telemetry could panic package-level tests that run without an application context; it is now explicitly best-effort.
- **All required build and automated checks pass:** `go test -count=1 ./...`, `go vet ./...`, `npm run types:check`, `npm run build`, and `git diff --check`. `go test -race` was **NOT RUN** because `CGO_ENABLED=0` and no C compiler is available.
- **No live external provider or channel sandbox was validated.** Authorized live credentials/sandbox accounts were not available, and Ollama was unreachable. All live OpenAI, Gemini, OpenRouter, Ollama, OpenAI-compatible, WhatsApp/GOWA, Instagram/GramRift, Telegram, Email, external WebChat, payments, booking, speech, Voyage/Qdrant, MCP, and OAuth acceptance items remain **NOT TESTED**.
- **No production deployment was performed.** The isolated staging app on port `18085` and mock provider on port `18086` were stopped; temporary staging/restore directories, scripts, and screenshots were removed. The pre-existing app on port `8081` was left untouched.

**Final readiness classification: READY FOR LIMITED SANDBOX USE** — see section 16.

---

## 2. Source revision, Git branch, and working-tree preservation

| Item | Observed value |
|---|---|
| Branch | `main` |
| HEAD commit | `34be867cf0f0644586fa02da9890e2abf1bcc09a` |
| Commit subject | `34be867 Redesign dashboard UI, add dark mode, feature flags and built-in agents` |
| Working tree | Dirty; includes prior Phase 1–4 uncommitted work and Phase 5 changes |
| Commits created | None |
| Pushes performed | None |
| Branches created/switched | None |
| Reset/clean/revert performed | None |
| Production deployment | None |

### Pre-existing unrelated changes preserved

| File | Status |
|---|---|
| `go.mod` | Modified pre-existing; preserved untouched |
| `go.sum` | Modified pre-existing; preserved untouched |
| `chichi-fullscreen.patch` | Untracked pre-existing; preserved untouched |

### Existing uncommitted implementation work preserved

All prior Phase 1–4 work was preserved, including Simple Mode pages/components, official channel assets, Phase 3/4 handlers/services/tests, ADK-only migration changes, documentation updates, and the Phase 4 report. No existing uncommitted work was discarded, overwritten, reset, or cleaned.

### Files added/modified by Phase 5

**Added:**

- `tests/feature/phase5_real_world_acceptance_test.go`
- `PHASE_5_REAL_WORLD_ACCEPTANCE_REPORT.md` (this report)

**Modified production/configuration files:**

- `services/agent/metrics.go` — rewrote ADK provider-attempt usage recording into `chichi_ai_usage`.
- `services/agent/runtime_exec.go` — calls `recordAttemptUsage` after the ADK run metrics snapshot and merges router cost attribution while preserving ADK token totals.
- `services/observability/observability.go` — filters `UsageByModel` to `kind='model_call'` and agent `Breakdown` to `kind='agent'` to stop nested-span double counting.
- `handlers/webchat/webchat.go` — WebChat API now requires both `CHICHI_WEB_CHAT_ENABLED` and `CHICHI_GO_LIVE=true`.
- `services/features.go` — Website live chat flag guidance now states that live visitor traffic requires `CHICHI_GO_LIVE=true`.
- `resources/js/components/SimpleChannels.tsx` — Website Chat status now distinguishes “Not live” from connected when live messaging is off.
- `resources/js/components/SimpleReports.tsx` — daily report shows only days with conversation activity and uses clearer heading/description.
- `.env.example`, `docs/CONFIGURATION.md`, `docs/INSTALLATION.md` — document the WebChat live-messaging requirement.

**Modified tests:**

- `tests/feature/observability_test.go` — realistic nested trace fixture and corrected non-double-counted expectations.
- `tests/feature/phase5_real_world_acceptance_test.go` — new Phase 5 acceptance coverage.
- `tests/feature/webchat_test.go`, `tests/feature/runtime_selection_paths_test.go`, `tests/feature/automatic_observability_test.go`, `tests/feature/phase4_independent_adk_acceptance_test.go` — add `CHICHI_GO_LIVE=true` to existing WebChat test environments now that WebChat correctly fails closed without it.

### Current Git status summary

- Branch remains `main` at the original HEAD.
- Tracked modifications, deleted legacy runtime files, and untracked prior-phase implementation/assets remain in the working tree.
- `git status --short` shows the combined Phase 1–5 work; no commits or pushes were made.
- `git diff --check` passes.

---

## 3. Acceptance scope, environment, and verification commands

### Isolated staging environment

- Staging copy: `<local-protected-temp-dir>` (removed after validation).
- Fresh staging `.env` with a temporary synthetic `APP_KEY` and synthetic admin/provider credentials (not reproduced in this report).
- Database: `sqlite:storage/chichi-phase5.sqlite`; fresh migration run applied **41 migrations**.
- Staging application URL: `http://127.0.0.1:18085`.
- Controlled local model provider: `http://127.0.0.1:18086` (mock OpenAI-compatible provider requiring the ADK `respond` tool in requests).
- Controlled signed mock gateways for WhatsApp/GOWA and WebChat tests.
- Synthetic data only: synthetic business `Toko P5 Sejahtera`, synthetic customers/messages, synthetic products/knowledge, and synthetic provider keys.
- Existing application on `:8081` was not disturbed.

### Final verification commands and observed results

```text
go test -count=1 ./...
```

Result: **PASS** — all 29 packages passed, including `app/services/agent`, `app/services/observability`, `app/services/webchat`, `app/database/migrations`, and `app/tests/feature` (`11.471s`).

```text
go vet ./...
git diff --check
```

Result: **PASS** — `FINAL_P5_VET_DIFF_OK`.

```text
npm run types:check
npm run build
```

Result: **PASS** — TypeScript check passed; production build completed (`✓ built in 573ms`, `FINAL_P5_FRONTEND_OK`).

```text
npx vp check <25 changed frontend files>
```

Result: **PASS** — all 25 files correctly formatted; no warnings, lint errors, or type errors in 24 checked source files.

```text
go test -count=1 ./tests/feature -run 'TestPhase5|TestWebChat|TestADKRuntimeSelectionAcrossApplicationPaths|TestWebChatAutomaticTracingAndUnifiedProvider|TestObservabilityTracesAuditCostsAndPerformance' -v
```

Result: **PASS** — Phase 5 acceptance, WebChat, runtime-selection, and observability tests passed.

```text
go test -race ./...
```

Result: **NOT RUN** — `CGO_ENABLED=0` and no C compiler (`gcc`/`clang`) available. Not reported as passing.

### Staging backup/restore verification

```text
chichi:backup-create --output storage/backups
chichi:backup-restore --archive <archive> --target <temp-restore-dir> --confirm-restore RESTORE
```

Result: **PASS** — a 45,902-byte archive was created; restore verified SQLite `quick_check` and checksums and restored `.env` and the database into the temporary restore directory. Portable backup/restore is SQLite-only; MySQL/PostgreSQL require native database tools.

### Cleanup verification

- Stopped staging app on port `18085` and mock provider on port `18086`.
- Removed staging directory, restore directory, temporary scripts, token files, and temporary screenshots.
- Confirmed staging directory absent and only port `8081` remains listening among `8081`, `18085`, and `18086`.

---

## 4. Live provider validation (where authorized)

### Live external providers — NOT TESTED

| Provider | Live sandbox result | Reason |
|---|---|---|
| OpenAI | **NOT TESTED** | No authorized live credentials present |
| Google Gemini | **NOT TESTED** | No authorized live credentials present |
| OpenRouter | **NOT TESTED** | No authorized live credentials present |
| Ollama (local external service) | **NOT TESTED** | Ollama endpoint unreachable |
| OpenAI-compatible external endpoint | **NOT TESTED** | No authorized endpoint/credentials present |

No live provider result was fabricated or inferred. No live external provider calls were made.

### Controlled provider validation performed

- Deterministic local OpenAI-compatible HTTP mock server validated real ADK tool declarations, tool-call round trips, provider fallback, timeout handling, usage rows, and cost attribution.
- Phase 4 provider-adapter matrix (`TestPhase4ProviderMatrixThroughADKModelAdapter`) passed all five provider adapters through the ADK model adapter with deterministic local mocks; this remains in the passing full suite. This is **controlled adapter validation**, not live provider acceptance.
- Phase 5 fallback test observed: primary provider `429` → fallback provider `200`; two provider attempts recorded; ADK tokens `10` input / `5` output; estimated cost `20` micro-USD; one runtime trace.

**Verdict:** Live provider acceptance **NOT TESTED**; controlled local provider behavior **PASS**.

---

## 5. Live channel validation (where authorized)

### Live external channels — NOT TESTED

| Channel | Live sandbox result | Reason |
|---|---|---|
| WhatsApp / GOWA | **NOT TESTED** | No authorized sandbox account/credentials; local GOWA container was not used without confirmed authorized sandbox ownership |
| Instagram / GramRift | **NOT TESTED** | No authorized sandbox account/credentials |
| Telegram Bot API | **NOT TESTED** | No authorized bot sandbox/credentials |
| Email provider | **NOT TESTED** | No authorized email sandbox/credentials |
| External Website Chat deployment | **NOT TESTED** | No external website deployment or authorized live visitor sandbox |
| Payments, booking, speech/TTS/STT, Voyage/Qdrant, MCP, OAuth external services | **NOT TESTED** | No authorized credentials or external sandbox services |

### Controlled channel validation performed

- **WebChat real staging process:** same visitor token across provider-timeout failure, app stop/restart, and recovery; session and message history preserved; no duplicate messages; encrypted session storage verified.
- **WebChat live switch:** fixed to fail closed unless both `CHICHI_WEB_CHAT_ENABLED=true` and `CHICHI_GO_LIVE=true`; `TestPhase5WebChatRequiresLiveMessagingSwitch` verifies disabled `404` and enabled `200`.
- **GOWA/WhatsApp mock:** signed webhook → inbox worker → ADK → mock GOWA outbound, including commerce review/confirmation, duplicate-webhook idempotency, failed-delivery state, provider interruption recovery, and scheduled backlog recovery.
- **Phase 4 mock channel baseline:** GOWA/WhatsApp, Instagram/GramRift, and Email signed webhook/mock gateway inbound→ADK→outbound tests remain passing. Telegram inbound signature/allowlist/dedupe and outbound adapter contract are covered separately by mocks; combined live Telegram flow was not run.
- Official channel icons for WhatsApp, Instagram, Telegram, Email, and WebChat loaded in the Simple Mode onboarding walkthrough.

**Verdict:** Live channel acceptance **NOT TESTED**; controlled/mock channel and staging WebChat behavior **PASS**.

---

## 6. End-to-end business scenarios (A–G)

All scenarios used deterministic local provider and/or mock gateway infrastructure, synthetic data, and no external side effects unless explicitly noted. They are **controlled acceptance tests**, not live external acceptance.

| Scenario | Observed result | Evidence | Verdict |
|---|---|---|---|
| **A — Product discovery with accurate catalog facts** | Visitor asked for a waterproof rain jacket; ADK called `search_offerings`, then `finish`; reply included `Red Rain Jacket`, `IDR 499.00`, `Stock: 3`; unpublished `Unpublished Secret Jacket` never appeared in reply or provider tool-result snapshot; one ADK session created | `TestPhase5BusinessScenariosAThroughF/A_product_discovery_with_accurate_catalog_facts` | **PASS** (controlled local provider) |
| **B — Business knowledge grounded and refuses unsupported policy** | Return policy answered with `Returns are accepted within 14 days` and `Source: Returns Policy`; unsupported lifetime-warranty question returned `No matching document evidence was found` and did not fabricate a policy; same ADK session retained | `TestPhase5BusinessScenariosAThroughF/B_business_knowledge_grounded_and_refuses_unsupported_policy` | **PASS** (controlled local provider) |
| **C — Commerce request review and confirmation without external transaction** | Signed GOWA webhook → inbox → ADK `get_offering_details` and `prepare_business_request`; draft review contained `CHECKOUT REQUEST REVIEW`, product, `IDR 100.00`, and `CONFIRM <code>`; before confirmation request was `draft` and payment links `0`; `CONFIRM` receipt said `received for business review` and `not paid or guaranteed booked`; confirmation did not call AI; request became `received`; duplicate confirmation webhook returned `200` with no extra outbound; exactly 2 outbound messages to mock gateway | `TestPhase5BusinessScenariosAThroughF/C_commerce_request_review_and_confirmation_without_external_transaction` | **PASS** (mock GOWA, no external transaction) |
| **D — Multi-turn clarification remembers context** | First turn asked “What color and size are you looking for?”; second turn “Red, size medium” returned `Red Trail Jacket`; provider snapshots contained prior user message and assistant clarification | `TestPhase5BusinessScenariosAThroughF/D_multi-turn_clarification_remembers_context` | **PASS** (controlled local provider) |
| **E — Escalation holds conversation without unauthorized action** | Controlled provider invoked `escalate_human`; WebChat returned status `human_pending` and message that conversation was handed to a human operator; `chichi_tool_actions` count `0`; `chichi_payment_links` count `0` | `TestPhase5BusinessScenariosAThroughF/E_escalation_holds_conversation_without_unauthorized_action` | **PASS** (controlled local provider) |
| **F — Supervisor delegates to specialist through ADK** | Parent profile exposed `delegate_agent`; parent delegated to `specialist`; specialist returned `Specialist resolved the request.`; provider observed 2 requests (delegation then specialist `respond`); one persistent ADK session | `TestPhase5BusinessScenariosAThroughF/F_supervisor_delegates_to_specialist_through_ADK` | **PASS** (controlled local provider) |
| **G — Real staging provider timeout, process restart, and recovery** | Provider timeout (`500ms`) produced system-unavailable reply; staging app was stopped and restarted; second WebChat turn with same token returned `staging-p5-reply-2-users-2-tools-0`; provider saw `userCount=2`, `sawHistory=true`; 4 total messages with no duplicates; DB: sessions `1`, `chichi_ai_usage` `2` (1 success / 1 failure), traces runtime `2` / agent `2` / model_call `2`, tool actions `0`, payment links `0`, plaintext session matches `0` | Isolated staging app on `:18085` with mock provider on `:18086`; database probe | **PASS** (controlled local provider, real process restart) |

### Additional staging smoke check after enabling live switch

After syncing the final working tree and setting staging `CHICHI_GO_LIVE=true`:

- `POST /api/webchat/session` returned `200`.
- `POST /api/webchat/messages` returned `200` with a mock-provider reply containing `staging-p5-reply-`.
- `GET /api/version` returned application `ChiChi` and engine `laravel-go`.
- No live external provider or customer channel was contacted.

---

## 7. Agent Studio validation

`TestPhase5AgentStudioAdministrativeWorkflow` exercised the administrative workflow end to end through the same HTTP endpoints an administrator uses:

1. **Provider and route setup:** saved provider `p5-studio-provider` and route `p5-studio-route` via `/admin/providers`; `/admin/providers` displayed both; provider/route snapshots stored encrypted per workspace.
2. **Document upload:** uploaded `P5 Studio Policy` via `/admin/agents/documents`; `agent.ListDocuments` returned one document with the expected title.
3. **Assistant creation:** saved `P5 Sales Assistant` with instructions, provider ID, commerce mode, restricted tools, tool allowlist (`search_offerings`, `get_offering_details`, `get_knowledge`), human handoff, document assignment, lexical retrieval, and WhatsApp gateway mapping via `/admin/agents`; redirect included `result=saved`; loaded revision changed from `env`; saved profile matched all fields; `/admin/agents` displayed the assistant and provider.
4. **Playground execution through ADK:** `POST /admin/agents/playground` for `p5-assistant` executed through ADK: provider requests included ADK `search_offerings`; two model calls (search + finish) returned `P5 Studio Widget`; trace contained `Runtime: google_adk`; exactly one ADK session was created.
5. **Stale revision handling:** updating with stale revision `env` returned `409`.
6. **Update:** saving with current revision returned `302`; name changed to `P5 Sales Assistant v2`, instructions updated, revision changed.
7. **Rollback:** rollback to prior revision returned `302`; original name/instructions restored and a new revision was created.
8. **Invalid provider rejection:** saving an assistant referencing `missing-provider` returned `422` and left saved configuration unchanged.
9. **Audit:** `agent_studio.publish` audit records were present (`>= 2`); `agent_studio.rollback` audit count was `1`.

**Verdict:** **PASS** via administrative HTTP and ADK Playground tests. Browser visual re-test of Agent Studio was not performed in Phase 5; Simple Mode browser walkthrough was the browser UI scope.

---

## 8. Simple Mode usability evaluation

### Method and limitation

An **expert cognitive walkthrough** was performed by the agent using Playwright Chromium at viewport `1280x1000` against the isolated staging application on `http://127.0.0.1:18085`, with synthetic seeded conversations and mock provider responses. No real business operators participated.

**Human usability: NOT TESTED — 0 participants.** No human comprehension, confidence, error-recovery, or satisfaction metrics are claimed. The recorded timings below are automated wall-clock durations including browser waits and are not human benchmarks.

### Onboarding (steps 1–7)

- Completed onboarding steps 1–7 without console or page errors.
- All 5 official channel icons loaded: WhatsApp, Instagram, Telegram, Email, WebChat.
- Onboarding test assistant produced a reply through the mock provider.
- Finishing setup redirected to `/admin?section=overview&operation=saved`.
- Dashboard displayed setup checklist `4/6` complete, `2` conversations today, `1` needs attention, and `1` delivered.
- No console errors or uncaught page errors occurred across the walkthrough.

### Operator tasks

| Task | Observed result | Automated duration |
|---|---|---|
| Update business profile | Saved `Waterproof jackets, hiking gear and outdoor accessories. Free delivery over Rp250.000.`; redirect `?section=company&operation=saved`; confirmation “Your changes were saved.” | `1567ms` |
| Add business knowledge | Added `Shipping Policy` / `Orders placed before noon ship within two business days.`; saved and listed as `Available To Assistant` | `1676ms` |
| Add product | Added `P5 Browser Jacket` (Outerwear, IDR, price `499.00`, stock `3`, description); redirect `?section=catalog&operation=saved` | `1593ms` |
| Find customer conversation | Inbox search for `Siti` filtered to the seeded conversation; opened `/admin/messages/1` | `1683ms` |
| Reply to customer | Found seeded `human_pending` conversation for `Rina Pratama`; opened `/admin/messages/3`; used `Pause assistant`, `Reply to customer`, and `Send reply`; reply recorded | `2911ms` (combined find + pause + reply) |
| Understand delivery failure | Selected `Needs attention` filter; opened `/admin/messages/2`; conversation displayed plain-language delivery status “Delivery needs verification” for `delivery_unknown` | `1666ms` |
| View basic business reports | Used sidebar `Reports` link to `/admin/analytics`; page displayed Conversations `3`, Conversation volume `3`, Delivered replies `1` (`33%`), Assistant requests `4`, WhatsApp `3`, customer stages Lead `2` / Qualified `1`, and one active daily row `2026-12-21` with `3` messages / `1` delivered | `1758ms` |

### Usability findings and improvements

1. **Website Chat status contradicted live-messaging safety.** With `CHICHI_WEB_CHAT_ENABLED=true` and `CHICHI_GO_LIVE=false`, Simple Mode showed Website Chat as connected/ready even though live visitor messaging was off; the WebChat API also accepted sessions. Fixed API fail-closed behavior and UI status now shows `Not live` with a clear explanation that a technical administrator must enable `CHICHI_GO_LIVE=true` and restart ChiChi.
2. **Reports daily table was noisy.** It previously rendered all 30 days including zero-activity rows. Fixed to show only days with conversation activity, with clearer heading “Days with conversation activity” and description. Re-verified on staging: only the active day row appeared.
3. **Terminology was generally plain-language:** statuses such as “Delivery needs verification”, “Waiting for team”, “Needs attention”, “Delivered”, and “Waiting to send” are business-friendly and avoid implying unsafe automatic retries.
4. **Minor observation:** the Website Chat handoff text still names the technical environment variable `CHICHI_GO_LIVE=true`, though it clearly attributes the action to a technical administrator. This is acceptable under the documented technical/business responsibility split but could be softened in future copy.
5. **Minor navigation observation:** Reports are reached through the sidebar link `/admin/analytics`; a direct `/admin?section=analytics` query is not a Reports route. Normal sidebar navigation worked without issue.

**Verdict:** Expert cognitive walkthrough **PASS**; real human usability **NOT TESTED**.

---

## 9. Reliability, failure recovery, and backlog handling

`TestPhase5ReliabilityDeliveryRecoveryAndBacklog` and the staging restart scenario verified:

1. **Failed outbound delivery becomes `delivery_unknown` and is never blindly retried**
   - Mock GOWA gateway returned `500` for outbound send.
   - Inbox processing recorded status `delivery_unknown`, no outgoing message ID, outbound calls `1`, provider calls `1`.
   - Reprocessing the same event and running `inbox.Recover` after backdating the row did not retry outbound or provider calls; status remained `delivery_unknown`.

2. **Provider interruption fails safely and next worker attempt succeeds without duplicate delivery**
   - First provider call returned `503`; inbox processing returned an error, row stayed `pending`, outbound calls `0`, provider calls `1`.
   - Second worker attempt after provider recovery succeeded: row `sent`, outgoing ID `p5-rel-ok-1`, outbound calls `1`, provider calls `2`.
   - No duplicate outbound message was delivered.

3. **Scheduled recovery dispatches pending backlog exactly once**
   - Seeded an aged `pending` message; `inbox.Recover` dispatched it through ADK and mock gateway to `sent` with outbound calls `1`.
   - A second `inbox.Recover` did not replay the sent message.

4. **Staging process restart recovery** — see Scenario G in section 6: timeout failed safely, process restart preserved session/history, no duplicate messages, usage/trace rows persisted.

### Reliability limitations

- Database outage/interruption during live traffic was not separately staged.
- In-flight workflow durable resume across an application-process restart was not separately staged in Phase 5; Phase 4 verified DB-store/feature behavior.
- No sustained load, soak, or failure-injection test under concurrent production-like traffic was run in Phase 5.
- Rate limiting is largely delegated to reverse proxy/MCP-specific controls; comprehensive application-level rate limiting was not verified.

**Verdict:** **PASS** for controlled delivery, provider-outage, backlog, and staging restart recovery; production-scale resilience remains partially unverified.

---

## 10. Observability, usage, and cost accounting

### Defect fixed: ADK runs did not write `chichi_ai_usage`

After the legacy executor was removed, ADK executions were not populating `chichi_ai_usage`, so Dashboard, Simple Reports, analytics, and finance/usage views could miss ADK provider usage.

`services/agent/metrics.go` now records one row per provider attempt from `RunDetailed`:

- successful attempt → HTTP status `200`;
- failure status mapping when no explicit status exists: timeout `504`, rate limited `429`, invalid credentials `401`, permission `403`, invalid request/tool args/validation `400`, cancelled `499`, default `503`;
- provider name defaults to `unknown` and is bounded to 20 characters;
- `reported_cost_microusd` is written only when the provider actually reported cost;
- estimated route cost remains attributed in execution traces rather than presented as a provider-reported invoice;
- writes use a 2-second timeout and are best-effort (`recover` guard) so telemetry cannot break an agent turn or package-level tests without an application context.

### Defect fixed: nested span double counting

`observability.UsageByModel` summed all trace rows, and agent `Breakdown` summed nested runtime/tool/model spans, producing inflated results (observed `5` calls / `20` input / `10` output / `40` micro-USD instead of `2` calls / `10` input / `5` output / `20` micro-USD).

Fix:

- `UsageByModel` filters to `kind='model_call'`.
- `Breakdown(dimension="agent")` filters to `kind='agent'` (and applies the same filter to duration samples).
- `tests/feature/observability_test.go` now uses a realistic nested trace fixture and corrected expectations.

### Phase 5 observability evidence

`TestPhase5ObservabilityAndUsageAccounting` observed:

- primary provider `429`, fallback provider `200`, one attempt each;
- `Outcome.Usage`: input `10`, output `5`, estimated cost `20` micro-USD, fallback used;
- `chichi_ai_usage`: 2 rows — failed `429` and successful `200` with `openai_compatible`, `test-model`, input `10`, output `5`, no reported cost;
- analytics usage report: calls `2`, errors `1`, input `10`, output `5`;
- Dashboard: `ai_calls_24h: 2`, `calls: 2`;
- Observability page: `estimated_cost_microusd: 20`, `total_calls: 2`;
- `UsageByModel`: total calls `2`, reported cost `0`, estimated cost `20`, total tokens `15`;
- agent breakdown: one row `support`, calls `1`, cost `20`;
- exactly one runtime trace despite provider fallback.

Staging Scenario G also showed `chichi_ai_usage` = 2 rows (1 success / 1 failure) and traces runtime `2` / agent `2` / model_call `2`.

### Observability limitation

No dedicated structured application log aggregation, retention, or alerting pipeline was found in the application. Audit events and execution traces are stored in the encrypted database and surfaced in admin views; process/framework logs remain process-level output. Production operations should add external log collection, retention, alerting, and dashboards rather than relying on database traces alone.

**Verdict:** **PASS** for usage/cost/trace accounting after fixes; external structured logging/alerting remains a production-readiness gap.

---

## 11. Security, privacy, and access-control verification

- **WebChat live-messaging fail-closed fix:** `handlers/webchat/webchat.go` now requires `Features.WebChatEnabled && LiveEnabled`. Regression test `TestPhase5WebChatRequiresLiveMessagingSwitch` verified:
  - `CHICHI_WEB_CHAT_ENABLED=true` + `CHICHI_GO_LIVE=false` → `POST /api/webchat/session` returns `404`;
  - `CHICHI_WEB_CHAT_ENABLED=true` + `CHICHI_GO_LIVE=true` → returns `200`.
- **Webhook integrity and idempotency:** signed GOWA webhook tests verified signature checks and duplicate confirmation handling; duplicate webhook returned `200` with no extra outbound message or request action.
- **Authorization boundaries:** Phase 4 tool authorization, read-only tools, document isolation, private customer lookup scoping, approval/idempotency, and workspace isolation tests remain in the passing full suite. Scenario E verified `0` tool actions and `0` payment links on escalation.
- **Encrypted session storage:** staging DB probe found `0` plaintext session matches; ADK sessions use encrypted snapshots.
- **Synthetic data only:** all staging records, credentials, customers, products, messages, and provider keys were synthetic temporary values; no secrets are reproduced in this report.
- **Existing security regression coverage:** authentication, CSRF, RBAC, encryption, secret redaction, prompt-injection boundaries, and webhook allowlists/signatures pass in the full suite.
- **Production security configuration still required:** staging ran on local HTTP; TLS termination, secure cookies (`SESSION_SECURE_COOKIE`, `SESSION_SAME_SITE`), reverse-proxy headers/firewall, and comprehensive rate limiting were not validated. No external penetration test or live OAuth/MCP security test was performed.

**Verdict:** **PASS** for local/controlled security regression and the WebChat live-switch fix; production TLS/proxy/rate-limiting configuration remains to be verified during deployment.

---

## 12. Database, workspace, backup, and restore validation

- **Fresh staging SQLite:** isolated database `sqlite:storage/chichi-phase5.sqlite` migrated cleanly with **41 migrations**; application started and served `/up`, `/api/version`, admin UI, and WebChat APIs.
- **Backup/restore:** `chichi:backup-create` produced a 45,902-byte archive; `chichi:backup-restore --confirm-restore RESTORE` restored `.env` and SQLite database to a temporary target and verified `quick_check`/checksums.
- **Backup limitation:** portable backup/restore is SQLite-only. MySQL/PostgreSQL deployments require native dump/restore and tested restore procedures.
- **Database compatibility baseline:** Phase 4 ran full migrations and feature suites on SQLite, MySQL 8.4.13, and PostgreSQL 16.16, plus a baseline-schema upgrade test. Phase 5 added no migrations and used SQLite staging; Phase 5 did not re-run MySQL/PostgreSQL suites.
- **Workspace isolation baseline:** Phase 4 verified provider/route, ADK session, trace, workflow, and workspace context isolation. Phase 5 staging and automated tests used the `default` workspace with workspace-scoped providers/routes.
- **Session/retention note:** ADK session history is bounded to 40 events; no automatic age-based pruning of `chichi_adk_sessions` was identified. Retention/cleanup policy should be defined for production.

**Verdict:** **PASS** for fresh SQLite migrations and SQLite backup/restore; MySQL/PostgreSQL restore procedures and production retention policy remain operational prerequisites.

---

## 13. Production-readiness checklist

| Item | Status | Evidence / remaining gap |
|---|---|---|
| Branch/working-tree preservation | **PASS** | `main`, original HEAD, no commits/pushes/resets; prior work preserved |
| Build, typecheck, vet, diff checks | **PASS** | `go test`, `go vet`, `npm run types:check`, `npm run build`, `git diff --check` pass |
| Full automated test suite | **PASS** | `go test -count=1 ./...` passes all 29 packages |
| Race detection | **NOT RUN** | `CGO_ENABLED=0`, no C compiler; must run in CGO-enabled CI/staging |
| ADK-only architecture | **PASS** | Phase 4 architecture and regression tests remain passing; no legacy runtime reintroduced |
| Live model providers | **NOT TESTED** | No authorized credentials; Ollama unreachable |
| Live messaging channels | **NOT TESTED** | No authorized sandbox accounts; local GOWA container not used |
| External payments/booking/speech/RAG/MCP/OAuth | **NOT TESTED** | No authorized external sandbox credentials/services |
| Controlled business scenarios A–G | **PASS** | Automated local provider/mock gateway plus real staging WebChat timeout/restart |
| Agent Studio administrative workflow | **PASS** | Provider/route/doc/assistant/Playground/revision/rollback/invalid-provider/audit tests pass |
| Simple Mode onboarding and operator tasks | **PASS** (expert walkthrough) | Onboarding 1–7 and tasks 4–9 completed; no console errors; human usability **NOT TESTED** |
| Observability usage/cost/traces | **PASS** with operational gap | ADK usage rows and non-double-counted metrics verified; external structured log aggregation/alerting not found |
| Reliability and recovery | **PASS** (controlled) | `delivery_unknown` no-retry, provider outage recovery, backlog exactly once, staging restart recovery pass; DB outage/workflow in-flight restart not separately staged |
| Security and access control | **PASS** (local/controlled) | WebChat fail-closed fix, signatures/idempotency, auth/RBAC/encryption/tool scoping pass; TLS/secure-cookie/reverse-proxy/rate-limit deployment config not verified |
| Backup and restore | **PASS** (SQLite) | 45,902-byte archive create + verified restore; MySQL/PostgreSQL need native tools |
| Database migrations/compatibility | **PASS** (baseline + staging) | 41 migrations on fresh SQLite; Phase 4 MySQL 8.4.13/PostgreSQL 16.16 baseline pass; not re-run in Phase 5 |
| Workspace isolation | **PASS** (Phase 4 baseline) | Workspace-scoped providers/routes/sessions/traces/workflows verified |
| Performance and scalability | **NOT TESTED** (Phase 5) | No load/soak test; Phase 4 synthetic local measurements only |
| Production deployment configuration | **NOT TESTED** | HTTPS/secure cookies, reverse proxy, firewall, external logs, native DB backups, monitoring/alerting, secret management, and production credentials not staged |
| Staging isolation and cleanup | **PASS** | `:18085`/`:18086` stopped, temp dirs/scripts/screenshots removed, `:8081` untouched, no production deployment |

---

## 14. Defects discovered and fixes implemented

| # | Defect | Fix | Regression evidence |
|---|---|---|---|
| 1 | ADK runs stopped writing `chichi_ai_usage` after legacy executor removal, hiding AI usage from Dashboard/Reports/analytics | Rewrote `services/agent/metrics.go` to record one row per provider attempt with failure status mapping and reported-cost handling; call from `RunDetailed` in `services/agent/runtime_exec.go` | `TestPhase5ObservabilityAndUsageAccounting`; staging Scenario G `chichi_ai_usage` rows = 2 (1 success / 1 failure); full suite passes |
| 2 | `UsageByModel` and agent `Breakdown` double-counted nested spans (observed 5 calls / 20 input / 10 output / 40 micro-USD instead of 2 / 10 / 5 / 20) | Filter `UsageByModel` to `kind='model_call'`; filter agent `Breakdown` (and duration samples) to `kind='agent'`; update realistic trace fixture | `TestPhase5ObservabilityAndUsageAccounting`; `TestObservabilityTracesAuditCostsAndPerformance`; full suite passes |
| 3 | WebChat API accepted visitor sessions with `CHICHI_WEB_CHAT_ENABLED=true` even when `CHICHI_GO_LIVE=false`; Simple Mode displayed Website Chat as connected despite live messaging off | Require `LiveEnabled` in `handlers/webchat/webchat.go`; show `Not live` and actionable handoff in `SimpleChannels.tsx`; update flag guidance, `.env.example`, docs, and existing WebChat test environments | `TestPhase5WebChatRequiresLiveMessagingSwitch`; updated WebChat/runtime/Phase 4 tests; staging smoke check after enabling live switch |
| 4 | Simple Reports showed all 30 reporting days including zero-activity rows, making the report noisy | Filter daily rows to `total > 0 || sent > 0`; rename/describe panel as “Days with conversation activity” | Staging Playwright walkthrough verified only active day row (`2026-12-21`, 3 messages, 1 delivered); frontend typecheck/build pass |
| 5 | Best-effort usage telemetry could panic package-level tests without an application context (`TestReviewBlocksDraftBeforeMutation`) | Added best-effort `recover` guard and bounded write context in `recordAttemptUsage` | `TestReviewBlocksDraftBeforeMutation`; full `go test -count=1 ./...` passes |

No assertions were weakened, no security control was relaxed, and no architecture redesign was made. The WebChat change tightened fail-closed behavior.

---

## 15. Outstanding limitations and NOT TESTED items

### Live external acceptance — NOT TESTED

- OpenAI, Gemini, OpenRouter, Ollama, and external OpenAI-compatible providers.
- WhatsApp/GOWA, Instagram/GramRift, Telegram, Email, and external Website Chat live sandbox deployments.
- External payments, booking, speech/TTS/STT, Voyage/Qdrant, website crawling, MCP, and OAuth services.
- External side-effect mutation/transactions: no real payment link, booking, refund, or external customer action was created.

### Human and performance validation

- **Human usability NOT TESTED:** 0 real business-operator participants; only an expert cognitive walkthrough with automated timings.
- **Load/soak/scalability NOT TESTED:** no sustained concurrent traffic, queue pressure, or long-running soak test in Phase 5.
- **Race detection NOT RUN:** `go test -race` requires CGO/compiler not available in this environment.

### Operational and deployment gaps

- No dedicated structured application log aggregation/alerting pipeline identified; audit/traces live in the encrypted database plus process/framework logs.
- SQLite backup/restore verified; MySQL/PostgreSQL native backup/restore procedures were not tested in Phase 5.
- HTTPS/TLS, secure cookies (`SESSION_SECURE_COOKIE`, `SESSION_SAME_SITE`), reverse-proxy configuration, firewall, and comprehensive rate limiting were not staged or verified.
- Database interruption and in-flight workflow durable resume across a process restart were not separately staged.
- Phase 5 did not re-run the full suite against MySQL/PostgreSQL; Phase 4 baseline compatibility remains the reference.
- ADK session rows have no identified automatic age-based pruning; production retention/cleanup policy is still required.
- Whole-repository `npm run check` was not claimed clean; changed frontend files passed targeted `npx vp check`, and final typecheck/build passed.
- No production deployment, production secret handling, or production cutover was performed.

---

## 16. Final readiness classification

# READY FOR LIMITED SANDBOX USE

**Basis:** ChiChi's current working tree passed controlled staging acceptance for ADK-only execution, business scenarios A–G, Agent Studio administrative workflows, Simple Mode expert walkthrough, reliability/recovery behavior, observability/usage accounting, WebChat fail-closed live switch, and SQLite backup/restore. Five genuine defects were fixed with regression tests, and all required automated checks pass.

**Why not production ready or ready for a controlled production pilot:** Live external model providers and messaging channels were **NOT TESTED** because no authorized sandbox credentials/accounts were available; real human usability was **NOT TESTED**; `go test -race` was not run; production TLS/secure-cookie/reverse-proxy/log-aggregation/rate-limiting configuration and MySQL/PostgreSQL native backup/restore were not validated; load/soak behavior and database/workflow interruption recovery were not staged.

**Required before production promotion:**

1. Validate at least one authorized live model provider and each intended live channel sandbox with real sandbox accounts, allowlists, and synthetic test messages.
2. Run operator usability testing with real business users and address observed comprehension/error-recovery issues.
3. Configure and verify HTTPS/TLS, secure cookies, reverse proxy, firewall, rate limiting, external structured log collection/alerting, monitoring, and backup automation.
4. Validate MySQL/PostgreSQL migrations, backup, and restore in a production-like staging environment.
5. Run `go test -race ./...` in a CGO-enabled environment and add load/soak and database/workflow interruption tests.
6. Complete authorized sandbox validation for any enabled external payments, booking, speech, RAG, MCP, or OAuth integrations.
