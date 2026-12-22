# Phase 4 — Independent ADK Architecture Acceptance, Live Integration Validation & Staging Readiness

**Repository:** `D:\chatbot\ChiChi`
**Acceptance date:** 2026-12-21
**Branch:** `main`
**Source revision:** `34be867cf0f0644586fa02da9890e2abf1bcc09a` (`34be867 Redesign dashboard UI, add dark mode, feature flags and built-in agents`)
**Working tree:** dirty/uncommitted, as expected and preserved

---

## 1. Executive summary

ChiChi's current uncommitted working tree was independently audited and tested using:

- source inspection of all active agent, provider, workflow, messaging, session and tool paths;
- deterministic controlled model/provider servers and a disposable staging copy;
- a real staging application process on an isolated port and database;
- a real process stop/restart session-recovery test;
- isolated MySQL 8.4.13 and PostgreSQL 16.16 instances;
- an isolated baseline-schema database upgraded through all pending migrations;
- synthetic local performance measurements.

The core acceptance conclusion is:

- **Google ADK for Go is the sole active agent runtime.** Every genuine agent path reaches `services/agent/adk.Native.Run` → `llmagent.New` + `runner.New(...).Run(...)`. No legacy executor, runtime selector, runtime fallback, mixed-runtime dispatch or ADK feature flag remains active.
- **The default commerce assistant, Agent Studio profiles, Playground, Website Chat, GOWA/WhatsApp, GramRift/Instagram, Email, delegated agents, parallel advisors, workflow agent/supervisor nodes and evaluations all execute through ADK.**
- **Standalone model operations remain intentionally outside the agent lifecycle** and use the shared provider adapter/router: CRM Copilot, workflow classification/summarization/structured/LLM nodes, knowledge query rewriting, response/intent review and connectivity probing.
- **Three genuine product defects were found and fixed**, with regression tests:
  1. ADK cost attribution was dropped from `Outcome.Usage` and agent traces.
  2. Gemini tool-call IDs collided across multiple tool steps in one ADK turn.
  3. Document retrieval had no valid terminal path when a search returned no evidence, and rejected grounded answers after a non-document tool result.
- **Two test-fixture portability defects** were fixed for MySQL/PostgreSQL compatibility (not product runtime defects).
- All required build, typecheck, vet, migration and automated test checks pass.
- Live external provider and external messaging/payment/booking/speech/RAG credentials were not available; those integrations remain **NOT TESTED against live sandbox infrastructure**.

**Final readiness classification: READY FOR CONTROLLED STAGING ACCEPTANCE** — see section 22.

---

## 2. Exact source revision and Git branch

| Item | Observed value |
|---|---|
| Branch | `main` |
| HEAD commit | `34be867cf0f0644586fa02da9890e2abf1bcc09a` |
| Commit subject | `34be867 Redesign dashboard UI, add dark mode, feature flags and built-in agents` |
| Working tree | Dirty; includes prior Phase 1–3 UX work, ADK-only migration work, and this acceptance work |
| Commits created | None |
| Pushes performed | None |
| Branches created/switched | None |
| Reset/clean/revert performed | None |

The repository was **not** assumed to match the GitHub remote. The actual dirty working tree was copied into an isolated staging directory and tested directly.

---

## 3. Working-tree preservation status

### Pre-existing unrelated changes preserved

| File | Status |
|---|---|
| `go.mod` | Modified pre-existing; preserved untouched (last write timestamp unchanged from before this acceptance run) |
| `go.sum` | Modified pre-existing; preserved untouched |
| `chichi-fullscreen.patch` | Untracked pre-existing; preserved untouched |

### Existing uncommitted implementation work preserved

The prior Phase 1–3 UX work, Simple Mode pages/components, official channel SVG assets, ADK-only migration changes and existing untracked tests/assets were preserved. No `git checkout`, reset, clean, branch switch or overwrite of existing implementation work was performed.

### Files added/modified by this acceptance phase

**Added:**

- `tests/feature/phase4_independent_adk_acceptance_test.go`
- `services/agent/adk/phase4_provider_matrix_test.go`
- `PHASE_4_INDEPENDENT_ADK_ACCEPTANCE_REPORT.md` (this report)

**Modified production files (defect fixes):**

- `services/agent/runtime_exec.go`
- `services/agent/adk_tools.go`
- `services/agent/providers/gemini.go`

**Modified test files (defect/test portability fixes):**

- `tests/feature/adk_only_architecture_test.go` — MySQL-compatible timestamp fixture
- `tests/feature/channels_inbox_test.go` — PostgreSQL-compatible inserted ID lookup

### Current Git status summary

- Tracked modifications: 69 files reported by `git diff --stat` at the end of the audit (including pre-existing uncommitted changes).
- Deleted tracked files from the prior ADK migration remain:
  - `services/agent/runtime/native/native.go`
  - `services/agent/runtime/runtime_test.go`
- New untracked implementation/assets from prior phases remain present (including `public/brand/channels/*.svg`, Simple Mode components/pages, handlers/services/tests).
- No commit or push was made.

---

## 4. Independent architecture audit

### 4.1 Runtime exclusivity — independently verified

**Active production path:**

- `services/agent/runtime_exec.go:246-385` (`RunDetailed`) is the single application entry point for agent execution.
- It normalizes Studio runtime fields via `NormalizeStudioRuntime`, resolves workspace-scoped provider/routes, constructs:
  - `adk.NewNative(newADKSessionService(), builder.buildPlan)`
  - where `newADKSessionService` always returns `adk.NewDBSessionService()` in production.
- It invokes `runtimeImpl.Run(...)` and normalizes the result.
- `services/agent/runtime/runtime.go` defines only `RuntimeADK = "google_adk"`.
- `services/agent/adk/runtime.go` creates an actual ADK `llmagent.New(...)` and executes it with `runner.New(...).Run(...)`, processing ADK events and returning the application result.
- There is no runtime branch, fallback dispatch, native executor package, runtime registry or selectable runtime.

**Search results:**

- No active `runCore`, `runAgent`, `RuntimeNative`, `effectiveRuntime`, `consultParallel` or `services/agent/runtime/native` code remains.
- References found are limited to:
  - historical documentation under `docs/`;
  - obsolete environment flag documentation/tests;
  - a test helper name `runAgentAdvancedRetrieval` in `tests/feature/knowledge_integration_test.go` (test naming only).
- `services/agent/agent.go` retains shared configuration, tool definitions and helpers, but no model/tool loop.

**Legacy configuration compatibility:**

- `services/agent/studio.go`:
  - `normalizeRuntimeSelection` accepts empty, `adk`, `native`, and `google_adk` as historical values and normalizes them to Google ADK;
  - unknown values return `unsupported agent runtime`;
  - `normalizeStudioConfig` clears legacy runtime fields and is applied in `LoadStudio`, `ReadStudioRevision`, `SaveStudio`, `Public`, `Validate`, and `NormalizeStudioRuntime`.
- `services/agent/unified.go` validates Studio integrations after normalization.
- `services/workflowapp/handlers.go` normalizes legacy workflow agent-node `runtime` overrides (`native`, `adk`, `google_adk`) and rejects unknown overrides.
- Rollback snapshots are normalized; a legacy runtime cannot be restored.

**Feature flags:**

- `services/features.go` and `services/services.go` contain 20 optional feature flags; neither `CHICHI_ADK_ENABLED` nor `CHICHI_ADK_DEFAULT_RUNTIME` is registered.
- `.env.example` and workspace templates do not expose them.
- Staging startup with obsolete `CHICHI_ADK_ENABLED=false` and `CHICHI_ADK_DEFAULT_RUNTIME=native` in `.env` succeeded and ADK executed normally.
- `SaveFeatures` rejects obsolete ADK keys as unknown feature flags.

### 4.2 Standalone model operations — distinguished and preserved

The following use the shared provider adapter/router directly and are **not** agent runtimes:

- CRM Copilot structured draft — `services/crm/copilot.go`
- Workflow `llm`, `structured_output`, `classification`, `summarization` nodes — `services/workflowapp/handlers.go`
- Knowledge query rewriter — `services/knowledge/rewriter.go`
- Intent/response review and repair — `services/agent/review.go` (single-shot model calls with no tool execution loop)
- Connectivity probe — `services/agent/probe.go`

`services/agent/unified.go:completeViaProviders` is used only by the standalone reviewer path. No second autonomous agent/tool loop exists.

### 4.3 Session store and provider adapter audit

- `services/agent/adk/session_store.go` implements ADK `session.Service` over `chichi_adk_sessions`:
  - encrypted snapshots using `crypt.EncryptString/DecryptString`;
  - optimistic revision check + cache lock on append;
  - `maxPersistedEvents = 40`;
  - temporary state keys stripped from persisted snapshots/events;
  - unique `(app_name, user_id, session_id)` scope;
  - workspace-scoped `user_id` and hashed conversation session IDs.
- `services/agent/adk/model.go` implements ADK `model.LLM` over existing provider adapters/router:
  - system instructions, contents, function declarations, tool choice, structured response schema, usage metadata, finish reasons;
  - streaming is explicitly rejected with `unsupported_capability` rather than simulated;
  - request byte/token budget enforcement before provider calls;
  - route result callback preserves attempt traces/cost.
- `services/agent/providers/router.go`:
  - deterministic primary/fallbacks;
  - capability checks;
  - retries/fallbacks only for retryable provider failures (`timeout`, `unavailable`, `rate_limited`, `server_error`);
  - non-retryable failures stop immediately;
  - deadline/cost budget handling.
- Provider fallback changes only the provider/model adapter behind ADK. It never changes the agent runtime.

---

## 5. Complete agent execution-path inventory

| Entry point | Expected execution | Evidence | Verdict |
|---|---|---|---|
| Default commerce assistant (no Studio profile) | ADK | `TestPhase4DefaultAssistantRunsActualADKLifecycle/direct_default_assistant`; webchat default subtest; GOWA default-assistant subtest | **Independently verified** |
| Agent Studio profiles | ADK | `TestAgentADKNativeOrchestratorToolsContextAndObservability`, `TestAgentADKDelegationAndLegacyRuntimeNormalization`, `TestPhase4ToolSecurityAndDocumentIsolation`, `TestPhase4ADKCustomerLookupAndBusinessRequestTools` | **Independently verified** |
| Agent Playground | ADK | `TestADKRuntimeSelectionAcrossApplicationPaths/playground`; full suite | **Independently verified** |
| WhatsApp / GOWA | ADK | `TestPhase4MockChannelInboundADKOutbound/WhatsApp_GOWA_default_assistant_and_history`; staging fresh install + restart via WebChat/ADK | **Verified with mock infrastructure** |
| Instagram / GramRift | ADK | `TestPhase4MockChannelInboundADKOutbound/Instagram_GramRift` | **Verified with mock infrastructure** |
| Telegram | ADK | Inbound webhook signature/allowlist/dedupe: `TestTelegramWebhookVerifiesSecretAllowlistAndDeduplicates`; outbound adapter: `TestTelegramSendAndDownloadContract`; shared inbox ADK path verified via GOWA/GramRift/Email/Generic. Live combined Telegram sandbox not run. | **Partially verified with mock infrastructure; live NOT TESTED** |
| Email | ADK | `TestPhase4MockChannelInboundADKOutbound/Email_signed_webhook_and_reply` | **Verified with mock infrastructure** |
| Website Chat | ADK | `TestPhase4DefaultAssistantRunsActualADKLifecycle/webchat_default_assistant_without_studio_profile`, `TestADKRuntimeSelectionAcrossApplicationPaths/webchat`, staging process restart | **Independently verified** |
| Delegated agents | ADK child runs | `TestAgentADKDelegationAndLegacyRuntimeNormalization` (ADK parent/child + legacy normalization), `TestPhase4MultiAgentLimitsAndWorkflowSupervisor/nested_delegation_beyond_configured_depth_is_blocked` | **Independently verified** |
| Parallel advisory agents | ADK child runs | `TestAgentADKParallelAdvisoryExecution` (bounded two-advisor ADK runs) | **Independently verified** |
| Workflow `agent` / `specialist_agent` nodes | ADK | `TestADKRuntimeSelectionAcrossApplicationPaths/workflow_agent_node`, `TestWorkflowAgentAndRetrievalNodesWithAutomaticTraces` | **Independently verified** |
| Workflow `supervisor` node | ADK child runs | `TestPhase4MultiAgentLimitsAndWorkflowSupervisor/workflow_supervisor_fans_out_ADK_child_runs` | **Independently verified** |
| Agent-based evaluations | ADK | `TestADKRuntimeSelectionAcrossApplicationPaths/evaluation_subject` | **Independently verified** |
| CRM Copilot drafts | Standalone shared provider adapter | `TestCRMCopilotDraftOnlyWithVerifiedProducts`, `TestPhase4StandaloneModelOperationsDoNotEnterADK` | **Independently verified** |
| Workflow classification / summarization / structured / LLM nodes | Standalone shared provider adapter | `TestPhase4StandaloneModelOperationsDoNotEnterADK`, `TestWorkflowModelMessagesBoundedAndTrustSeparated` | **Independently verified** |
| Knowledge query rewriting | Standalone shared provider adapter | `TestProviderQueryRewriterSeparatesTrustedInstructionsAndBoundsInput`, `TestPhase4StandaloneModelOperationsDoNotEnterADK` | **Independently verified** |
| Intent/response review & repair | Standalone shared provider adapter | `TestReviewBlocksDraftBeforeMutation`, `TestReviewerBudgetAndInvalidTool`, `TestResponseRepairMustBeReviewedAgain`, `TestReviewDecisionUsesUnifiedProviderContext` | **Independently verified** |
| Connectivity probe | Standalone shared provider adapter | Source audit (`services/agent/probe.go`); no dedicated live endpoint test | **Implemented; live endpoint NOT TESTED** |

Additional genuine entry points found: none outside the table above. `inbox.Process` and `handlers/webchat` both call `agent.RunDetailed`; all channel webhooks enqueue into the shared inbox worker or WebChat handler.

---

## 6. Actual ADK runner evidence

### 6.1 Controlled application run through real ADK lifecycle

`TestPhase4DefaultAssistantRunsActualADKLifecycle/direct_default_assistant`:

- configured no Studio profile, only a workspace-scoped default route to a local controlled OpenAI-compatible HTTP server;
- provider received **two actual HTTP model requests**;
- first request contained ADK tool declarations (`search_offerings`, `finish`, etc.) and `tool_choice: required`;
- controlled provider returned a real function call (`search_offerings`);
- second request contained the ADK tool result as a `tool` message framed with `UNTRUSTED_DATA`;
- provider returned `finish` with `result_1`;
- final output contained the seeded catalog row (`P4 ADK Widget`);
- runtime metadata observed:
  - `adk_orchestrator = google.golang.org/adk/runner`
  - `adk_agent = chichi_agent`
  - `adk_model = test-model`
  - `adk_model_calls = 2`
  - `adk_tool_calls = 2`
  - `adk_session_id` = hashed session reference (did not contain raw conversation ID)
- persisted session:
  - `chichi_adk_sessions` contained one encrypted row;
  - ciphertext did not contain plaintext prompt/product/secret strings;
  - `DBSessionService.Get` returned ≥4 persisted ADK events;
- execution traces contained `runtime=google_adk`, `agent`, ≥2 `model_call` spans, and `search_offerings`/`finish` spans.

### 6.2 Staging process and real restart evidence

Fresh isolated staging application:

- separate copy of working tree, excluding `.git`, production `.env`, production storage and customer data;
- fresh `APP_KEY`, separate SQLite database, cache/session/deployment namespaces, separate port `18081`;
- obsolete `CHICHI_ADK_ENABLED=false` and `CHICHI_ADK_DEFAULT_RUNTIME=native` present in staging `.env`;
- fresh `go run . migrate` applied 41 migrations.

First WebChat turn:

- response contained `staging-adk-reply-1-users-1-tools-0`;
- mock provider recorded 1 call, `userCount=1`, `toolCount=0`, and verified the request included the ADK `respond` tool declaration.

Process was stopped and restarted on the same isolated database; second turn used the same WebChat token:

- response contained `staging-adk-reply-2-users-2-tools-1`;
- mock provider recorded 2 total calls and `sawAdkHistory=true` (`userCount=2`, `toolCount=1`), proving the ADK session resumed with prior turn state;
- WebChat conversation contained exactly 4 messages (visitor/agent × 2), no duplicated replies;
- direct staging database probe:
  - `chichi_adk_sessions` rows = 1
  - `chichi_webchat_messages` rows = 4
  - `chichi_execution_traces` kind `runtime` = 2
  - `chichi_execution_traces` kind `agent` = 2
  - `chichi_execution_traces` kind `model_call` = 2
  - plaintext session snapshot matches = 0

### 6.3 Legacy executor regression protection

The legacy native executor is deleted from the tree, so it cannot be invoked. The acceptance tests require ADK-specific evidence:

- provider request shape/tool loop;
- persisted ADK session events;
- `google.golang.org/adk/runner` metadata;
- `google_adk` runtime traces;
- obsolete runtime flags rejected/ignored.

If execution bypassed ADK (for example, a direct legacy model call), these tests fail because the ADK session, metadata, tool-loop and trace assertions are absent. `TestADKOnlyRuntimeArchitectureAndConfigurationNormalization` additionally fails if obsolete ADK flags become registered or legacy runtime selections persist.

---

## 7. Provider compatibility matrix

`TestPhase4ProviderMatrixThroughADKModelAdapter` runs **all five provider adapters through the real ADK `Native` runner and `ModelAdapter`**, using deterministic local mock HTTP transports. Each case verifies system instructions, user content, tool declarations, a non-terminal tool call, tool result returned to the model, terminal response, usage metadata and two model calls.

| Provider | Adapter/config path | Local mock acceptance result | Live sandbox |
|---|---|---|---|
| OpenAI | `providers/openai.go`, default `/v1/chat/completions`, Bearer auth | **PASS** — ADK lookup tool + respond tool, 12 input / 5 output tokens | **NOT TESTED** |
| Gemini | `providers/gemini.go`, `/v1beta/models/<model>:generateContent`, `x-goog-api-key` | **PASS after fix** — multi-step ADK tool loop; discovered and fixed duplicate tool-call ID collision | **NOT TESTED** |
| OpenRouter | `providers/openai.go`, `/api/v1/chat/completions`, Bearer auth, `vendor/model:free` | **PASS** | **NOT TESTED** |
| Ollama | `providers/openai.go`, default OpenAI-compatible `/v1/chat/completions`, no auth key | **PASS** with deterministic local mock | **NOT TESTED** |
| OpenAI-compatible | `providers/openai.go`, custom `https://compat.example/v1/chat/completions`, Bearer auth | **PASS** | **NOT TESTED** |

Additional adapter verification:

- **Structured output:** `TestOpenAIStructuredOutputRejectsInvalidJSON`, `TestOpenAICompatibleCompleteAndStructuredOutput`, workflow structured/classification tests, CRM Copilot test.
- **Finish reasons/usage:** provider matrix test and `TestAgentADKNativeOrchestratorToolsContextAndObservability` / `TestAgentProviderFallbackAndObservabilityIntegration`.
- **Provider errors:** `TestOpenAIErrorClassification`, `TestGeminiCompleteAndRefusal`, router non-retryable tests.
- **Timeout/deadline/cancellation:** `TestRouterTimeoutAndBudget`, `TestCancellationIsClassifiedNonRetryableAndDoesNotFallback`, `TestModelAdapterCancellationPropagation`, `TestPhase4SessionIsolationConcurrencyAndFailureRecovery/provider_timeout_is_classified_and_conversation_recovers`.
- **Context limits:** `TestModelAdapterConvertsRequestsResponsesAndBudget`, `TestNativeRunnerBudgetsBinaryAttachmentsSeparately`, context/tokenizer tests.
- **Streaming:** explicitly unsupported and rejected with `unsupported_capability`; verified by `TestModelAdapterConvertsRequestsResponsesAndBudget`.

### Provider fallback acceptance

`TestPhase4ProviderFallbackCostAndFailureBoundaries`:

- retryable primary 429 → configured fallback provider → ADK completes → `FallbackUsed=true`, provider ID fallback, runtime remains `google_adk`, attempts primary=1/fallback=1;
- invalid provider tool arguments → no fallback;
- business validation failure (`finish` with unknown result ID) → no fallback;
- invalid credentials (existing test) → no fallback;
- cost/token attribution verified after fix: fallback usage 10 input / 5 output tokens and estimated cost 20 micro-USD on `Outcome.Usage`, fallback model_call span and agent span;
- provider unit tests cover timeout, budget, retry limits and cancellation.

---

## 8. Tool execution and authorization results

| Area | Evidence | Result |
|---|---|---|
| Catalog search/details/finish/respond | `TestPhase4DefaultAssistantRunsActualADKLifecycle`, `TestAgentADKNativeOrchestratorToolsContextAndObservability` | **PASS** |
| Unpublished catalog isolation | `TestPhase4ToolSecurityAndDocumentIsolation/unpublished_catalog_entries_are_not_readable` — unpublished SKU omitted from output and provider context | **PASS** |
| Profile tool restrictions | `TestADKTurnBuilderProducesPlanAndFiltersTools`, `TestAgentADKNativeOrchestratorToolsContextAndObservability` | **PASS** |
| Document assignment scope | `TestPhase4ToolSecurityAndDocumentIsolation` — assigned doc answer included; unassigned doc secret absent from output and all ADK requests | **PASS** |
| Document deletion guard | Same test — deleting an assigned document failed; deleting an unassigned document succeeded | **PASS** |
| Document no-match / mixed tool evidence | Same test + mixed commerce/document subtest — fixed; no-match returns safe terminal answer; mixed results can synthesize grounded answer from document result ID | **PASS after fix** |
| Document prompt-injection delimiters | Same test — document content containing injected close marker was escaped in untrusted block | **PASS** |
| Custom approved tool | `custom_approved_tool_executes_through_ADK_only_when_assigned` — `catalog_query` custom tool executed through ADK only for assigned profile; unassigned profile request did not include declaration | **PASS** |
| Business request preparation | `TestPhase4ADKCustomerLookupAndBusinessRequestTools` — review-only draft via real `requests.Config.Prepare`, no payment links created, duplicate turn kept one draft row | **PASS** |
| Private customer status lookup | Same test — scoped lookup executed through ADK terminal tool and returned exact result | **PASS** |
| Read-only / side-effect guards | `TestNativeRunnerEnforcesAuthorizationLimitsAndBudget`, workflow/playground `ReadOnly` paths | **PASS** |
| Duplicate side effects / interrupted tool replay | `TestNativeRunnerHandoffRecoveryAndDuplicateSideEffects` — duplicate side-effect call executed once; orphaned interrupted tool call not replayed | **PASS** |
| External mutation approvals | Existing `TestWorkflowApprovalGatedEmailNodeIdempotency`, `TestBookingRequestConfirmationFlow`, `TestConcurrentBookingCreationIsIdempotent`; source audit of `integrations.Execute/Review` | **PASS locally/mock; live external mutation NOT TESTED** |

---

## 9. Persistent session and restart recovery results

| Requirement | Evidence | Result |
|---|---|---|
| Encrypted DB persistence | `TestADKSessionPersistsEventsAndStripsTemporaryState`; staging DB ciphertext probe | **PASS** |
| Actual process restart continuity | Staging stop/restart + same WebChat token; provider saw prior history; DB probe session/messages/traces | **PASS** |
| No duplicate responses | Staging conversation exactly 4 messages across 2 turns; inbox duplicate processing did not resend | **PASS** |
| Historical legacy conversations | `TestPhase4MockChannelInboundADKOutbound/WhatsApp...` seeded pre-ADK sent message; old payload/answer remained readable and was passed as bounded ADK context; new turn created ADK session | **PASS** |
| No historical tool replay | Orphaned tool-call test in `services/agent/adk/adk_test.go`; historical message had no ADK state | **PASS** |
| Concurrency | `TestPhase4SessionIsolationConcurrencyAndFailureRecovery/concurrent_turns_on_one_conversation_do_not_corrupt_session_state` — overlapping requests failed closed or succeeded; session remained decryptable and usable for follow-up | **PASS** |
| Failure recovery | Provider timeout classified as `timeout`; same conversation recovered on next turn; duplicate side-effect and approval tests prevent blind replay | **PASS** |
| Workspace isolation | `workspace_and_session_isolation` — same conversation ID in `ws-a`/`ws-b` produced distinct encrypted sessions; cross-workspace session Get and provider reference failed | **PASS** |
| Event bound | `maxPersistedEvents = 40`; temporary state stripped | **PASS** |

---

## 10. Multi-agent orchestration results

- **ADK delegation:** `TestAgentADKDelegationAndLegacyRuntimeNormalization` — parent delegates to specialist child; both execute through ADK; only one persistent parent session created; legacy parent/child runtime values normalize to ADK and still execute through ADK.
- **Parallel advisory:** `TestAgentADKParallelAdvisoryExecution` — bounded two-advisor parallel execution; both advisors execute through ADK; parent receives both advisory outputs and finishes; advisor child profiles clear delegates/custom tools/human handoff/commerce flags, preventing external mutations.
- **Workflow supervisor:** `TestPhase4MultiAgentLimitsAndWorkflowSupervisor/workflow_supervisor_fans_out_ADK_child_runs` — supervisor fans out two child agents through ADK; both complete with `runtime=google_adk`; two ADK sessions persisted.
- **Nested delegation depth:** `nested_delegation_beyond_configured_depth_is_blocked` — `MaxDepth=1`; grandchild was never called; turn failed safely.
- **Call budget exhaustion:** `shared_call_budget_exhaustion_fails_safely` — `MaxCalls=2`; parent + child model calls exhausted budget; turn failed with classified `limit` error.
- **Sticky routing:** `TestPhase4MockChannelInboundADKOutbound/sticky_routing_retains_prior_agent_within_same_revision` — prior agent `b` retained over default agent `a` within the same Studio revision and 30-minute window.
- **Repeated agent/recursion prevention:** visited map and depth check in `adk_tools.go`; validated by depth test; cycle validation allows configuration cycles but never traverses them in one turn.
- **Workspace boundaries:** tool context carries workspace; workspace mismatch denied; workspace tests passed.

---

## 11. Messaging channel validation

All external channel tests below used **mock infrastructure only**. No live sandbox accounts were available, so no live external messaging was performed.

| Channel | Inbound validation | ADK execution | Outbound delivery | Live sandbox |
|---|---|---|---|---|
| WhatsApp / GOWA | Signed webhook, allowlist, dedupe verified (`TestPhase4MockChannelInboundADKOutbound/WhatsApp...`) | Default assistant (no Studio profile) executed ADK search+finish; session persisted | Mock `/send/message` received Basic auth, phone, reply payload; status sent with remote ID | **NOT TESTED** |
| Instagram / GramRift | Signed webhook, profile/account validation, dedupe | ADK search+finish | Mock `/send/message` received Bearer auth, chat/thread ID, message; remote ID persisted | **NOT TESTED** |
| Telegram | Secret header, allowlist, dedupe verified (`TestTelegramWebhookVerifiesSecretAllowlistAndDeduplicates`); normalization tests | Shared inbox path verified via other channel tests; full Telegram webhook→worker→outbound combined path not run | Mock transport contract verified (`TestTelegramSendAndDownloadContract`) | **NOT TESTED** |
| Email | HMAC signature, allowlist, normalization, dedupe verified | ADK search+finish | Mock `/send` received Bearer auth, idempotency key, reply thread/subject/to/text; remote ID persisted | **NOT TESTED** |
| Website Chat | Origin, signed identity, session/message auth verified (`TestWebChatSessionOriginIdentityMessagesAndHandoffState`) | Real staging app default assistant through ADK; restart resumed session | Response persisted; no duplicate messages; handoff state tested | **NOT TESTED externally** |

---

## 12. Workflow and CRM integration results

### Workflow

- Agent node execution through ADK: `TestADKRuntimeSelectionAcrossApplicationPaths/workflow_agent_node`, `TestWorkflowAgentAndRetrievalNodesWithAutomaticTraces` — runtime `google_adk`, ADK session persisted, automatic traces include workflow/node/checkpoint/agent/runtime/model_call/tool_call.
- Legacy workflow node `runtime: "native"` normalized to ADK; unknown override rejected.
- Supervisor node fan-out verified through ADK (section 10).
- Workflow approval/resume and idempotent email send: `TestWorkflowApprovalGatedEmailNodeIdempotency` passed; live email provider not tested.
- Workflow standalone model nodes (classification/summarization/etc.) verified as provider-adapter operations with no ADK session creation.

### CRM

- CRM Copilot structured draft: `TestCRMCopilotDraftOnlyWithVerifiedProducts`, `TestPhase4StandaloneModelOperationsDoNotEnterADK` — uses shared provider adapter/router, bounded untrusted context, does not mutate contact or create ADK session.
- Customer status lookup through ADK: `TestPhase4ADKCustomerLookupAndBusinessRequestTools/private_customer_status_lookup_is_scoped_and_returned_through_ADK`.
- CRM consent/ACL/customer isolation and data-source private lookup tests remain passing in the full suite; no live external CRM integration exists/required for local acceptance.

---

## 13. Standalone model-operation distinction

`TestPhase4StandaloneModelOperationsDoNotEnterADK` independently verified:

1. Workflow `classification` node produced `billing` through a single-shot structured provider call.
2. Workflow `summarization` node produced summary text through a single-shot provider call.
3. CRM Copilot produced a structured draft for an existing conversation.
4. Knowledge query rewriter produced a rewritten query through the default route.
5. `chichi_adk_sessions` count remained **0** after all four operations.
6. Provider call count increased as expected (4 calls) through the shared adapter/router.

These operations are **not** represented as ADK agent executions. They do not implement a second agent loop and do not bypass ADK when actual agent/tool orchestration is needed.

---

## 14. Database compatibility

All database tests used disposable databases, never production data.

| Database | Version | Migration suite | Feature suite | Notes |
|---|---|---|---|---|
| SQLite | embedded (in-memory + isolated staging file) | **PASS** | **PASS** | Full `go test -count=1 ./...` passed; staging file app and upgrade DB passed |
| MySQL | **8.4.13** (disposable container, isolated port/name) | **PASS** | **PASS** | Full `./database/migrations` and `./tests/feature` passed; final Phase4 tests including sticky routing also passed |
| PostgreSQL | **16.16** (disposable `postgres:16.16-alpine`, isolated port/name) | **PASS** | **PASS** | Full `./database/migrations` and `./tests/feature` passed; final Phase4 tests including sticky routing also passed |

Notes:

- Baseline-to-upgrade migration test verified legacy rows/tables preserved and additive migration replay idempotent on all three database engines.
- MySQL failure initially exposed a test fixture timestamp string; fixed to `time.Time`.
- PostgreSQL initially exposed `LastInsertId()` usage in a test fixture; replaced with event-key lookup.
- PostgreSQL version tested was **16.16**, not 17.12 referenced in older docs; report uses the actual observed version.
- Containers and staging databases were removed after validation.

---

## 15. Workspace isolation

Verified by tests:

- `TestProviderAndRouteWorkspaceIsolation` — workspace-scoped provider listing/loading, cross-workspace overwrite/delete/route reference rejection, runtime rejection of another workspace's route/provider.
- `TestPhase4SessionIsolationConcurrencyAndFailureRecovery/workspace_and_session_isolation` — same conversation ID in two workspaces produced separate encrypted ADK sessions; cross-workspace session lookup failed; cross-workspace provider configuration rejected at runtime.
- `TestWorkflowAdminWorkspaceIsolation` — workflow admin isolation.
- Existing trace/audit workspace isolation tests in `TestObservabilityTracesAuditCostsAndPerformance`.
- Staging deployment used independent database, `APP_KEY`, deployment ID, cache prefix, session cookie, Qdrant collection, storage and port.
- Workspace tool execution checks `call.Workspace == s.workspace` and plan `UserID`; workspace mismatch fails closed.

---

## 16. Security verification

| Security requirement | Evidence | Result |
|---|---|---|
| Authentication / direct endpoint access | Existing admin auth tests; staging admin GET without auth → 401; admin POST without CSRF token → 403; with Basic auth + CSRF token + session cookie → 302 saved | **PASS** |
| Backend RBAC | `TestFeatureFlagsCanDisableEnvDefaultAndRespectLockAndRBAC`, `TestCRMAdvancedAdminHTTPAuthorizationAndActions`, `TestOnboardingExistingInstallationAndRBAC`, full feature suite | **PASS** |
| Workspace isolation | Section 15 | **PASS** |
| Encrypted provider credentials | `TestProviderStoreRedactionRotationAndRouteChecks`; provider store encrypts config, returns redacted `Public()`, preserves key only for same type/base URL | **PASS** |
| Encrypted ADK sessions | Staging DB ciphertext probe (no plaintext matches); `TestADKSessionPersistsEventsAndStripsTemporaryState`; session encryption via `crypt.EncryptString` | **PASS** |
| Tool-level authorization | Profile allowlists, read-only denial, custom tool assignment, workspace checks, tests in section 8 | **PASS** |
| Document access restrictions | Assigned/unassigned/deleted/no-match tests in section 8 | **PASS** |
| Customer identity isolation / consent | `services/datasource/private_test.go` (cross-owner status hidden, ambiguous/missing refs hidden), CRM consent/ACL tests in full suite | **PASS** |
| Prompt-injection defenses | Context tests (`TestRetrievedDocumentInjectionCannotDisplaceTrustedInstructions`), document delimiter escaping test, review/rewriter trust-boundary tests | **PASS** |
| Approval gates | Workflow approval-gated email test, booking request confirmation tests, custom mutation code path requires live event + human approval | **PASS locally/mock** |
| Idempotency | Duplicate side-effect tool call test, orphaned tool call non-replay, duplicate webhook/inbox processing, idempotent business request draft, concurrent booking idempotency | **PASS** |
| Audit logging | Existing observability/audit tests; feature flag, provider, workflow, plugin audit tests pass | **PASS** |
| Secret redaction | `TestTraceAndAuditRedaction`, `TestObservabilityTracesAuditCostsAndPerformance`, tool error redaction test, staging ciphertext probe | **PASS** |
| CSRF protection | Staging admin POST without `X-XSRF-TOKEN` returned 403; with CSRF token succeeded; existing endpoint tests use client/test flow | **PASS** |
| Live messaging restrictions | Webhook signature/allowlist/live-mode checks in GOWA/GramRift/Email/Telegram tests; `CHICHI_GO_LIVE=false` default; duplicate webhook handling; no live external sends performed | **PASS locally/mock** |
| External mutation live testing | Not performed; no authorized sandbox external mutation endpoints/credentials | **NOT TESTED** |

---

## 17. Performance measurements

Measured with the gated test `TestPhase4PerformanceMeasurement` using a controlled local provider, synthetic catalog data, 30 turns with a search+finish tool loop, 30 direct encrypted session appends, and 10 delegated parent→child ADK runs.

### SQLite (working-tree run)

Command: `CHICHI_PHASE4_PERF=1 CHICHI_PHASE4_PERF_RUNS=30 go test -count=1 ./tests/feature -run TestPhase4PerformanceMeasurement -v`

Observed log:

```text
PHASE4_PERF runs=30 successes=30 failures=0 provider_calls=60
median_ms=16.61 p95_ms=20.40
tool_samples=60 tool_median_ms=0.00 tool_p95_ms=1.00
session_create_ms=0.00 session_samples=30 session_median_ms=0.00 session_p95_ms=1.29
delegation_runs=10 delegation_calls=20 delegation_median_ms=3.35 delegation_p95_ms=5.96
input_tokens=600 output_tokens=300 estimated_cost_microusd=1200
```

### PostgreSQL 16.16 (staging run)

Observed log:

```text
PHASE4_PERF runs=30 successes=30 failures=0 provider_calls=60
median_ms=55.20 p95_ms=61.27
tool_samples=60 tool_median_ms=1.00 tool_p95_ms=2.00
session_create_ms=2.65 session_samples=30 session_median_ms=3.68 session_p95_ms=4.93
delegation_runs=10 delegation_calls=20 delegation_median_ms=28.26 delegation_p95_ms=34.00
input_tokens=600 output_tokens=300 estimated_cost_microusd=1200
```

Interpretation and limits:

- 30/30 successful executions; no failed/retry loops; 1 persisted session reused across all 30 turns (no unnecessary session recreation).
- Cost attribution matched configured route rates (30 turns × 2 calls × 20 micro-USD = 1200 micro-USD estimated).
- Tool/session durations are millisecond-resolution local measurements; sub-millisecond SQLite values round to `0.00`.
- No legacy runtime baseline exists (legacy executor removed); no production/live-provider latency comparison is claimed.
- Results are synthetic local staging measurements, not production capacity benchmarks.

---

## 18. Exact test commands and outputs

### Working tree — required checks

```text
go test -count=1 ./...
```
Result: **PASS** — all 29 packages `ok`; final feature suite `ok app/tests/feature 11.204s` (after sticky-routing test addition).

```text
go vet ./...
```
Result: **PASS** — exit code 0, no output.

```text
npm run types:check
```
Result: **PASS** — `tsc --noEmit` exit code 0.

```text
npm run build
```
Result: **PASS** — built in 544ms; final assets include `public/build/assets/app-BZ_jAXLU.js` (361.23 kB / gzip 112.68 kB).

```text
git diff --check
```
Result: **PASS** — exit code 0, no output.

```text
npx vp check <25 changed frontend files>
```
Result: **PASS** — `All 25 files are correctly formatted`; `Found no warnings, lint errors, or type errors in 24 files`.

### Staging — SQLite full suite

In the disposable staging copy (with obsolete ADK env flags present):

```text
go test -count=1 ./...
```
Result: **PASS** — all packages `ok`, including the new Phase 4 acceptance tests and the staging-only baseline-upgrade test.

### Staging — MySQL 8.4.13

```text
CHICHI_TEST_DATABASE_URL='mysql://root:<redacted>@127.0.0.1:53306/chichi'
go test -count=1 ./database/migrations ./tests/feature
```
Result: **PASS**

```text
ok  app/database/migrations  10.504s
ok  app/tests/feature        25.817s
```

After the final sticky-routing subtest was added:

```text
go test -count=1 ./tests/feature -run TestPhase4
ok  app/tests/feature  9.708s
```

### Staging — PostgreSQL 16.16

```text
CHICHI_TEST_DATABASE_URL='postgres://postgres:<redacted>@127.0.0.1:55432/chichi?sslmode=disable'
go test -count=1 ./database/migrations ./tests/feature
```
Result: **PASS**

```text
ok  app/database/migrations  1.680s
ok  app/tests/feature        18.874s
```

After the final sticky-routing subtest was added:

```text
go test -count=1 ./tests/feature -run TestPhase4
ok  app/tests/feature  4.876s
```

### Targeted architecture/provider/ADK tests

```text
go test -count=1 ./services/agent/adk -run TestPhase4ProviderMatrixThroughADKModelAdapter -v
```
Result: **PASS** — all five provider subtests passed after Gemini fix.

```text
go test -count=1 ./tests/feature -run 'TestPhase4' -v
```
Result: **PASS** — all Phase 4 acceptance tests passed.

### Staging fresh install / restart

```text
go run . init
go run . key:generate
go run . migrate
```
Result: fresh staging `.env` and database created; **41 migrations ran**.

Observed staging WebChat/provider/database evidence:

```text
first turn:  staging-adk-reply-1-users-1-tools-0
restart app process
second turn: staging-adk-reply-2-users-2-tools-1
provider stats: count=2, last.sawAdkHistory=true, userCount=2, toolCount=1
webchat messages: 4 total (2 visitor, 2 agent)
DB: sessions=1, webchat_messages=4, traces(runtime)=2, traces(agent)=2, traces(model_call)=2, plaintext_session_matches=0
```

### Staging baseline upgrade test

Staging-only test `TestPhase4StagingUpgradeFromBaseline`:

```text
go test -count=1 ./tests/feature -run TestPhase4StagingUpgradeFromBaseline -v
--- PASS: TestPhase4StagingUpgradeFromBaseline (0.12s)
```

Verified:

- baseline migrations (pre-`2026_12_17_`) applied;
- legacy encrypted Studio config (`default_runtime: native`, agent `runtime: native`, legacy provider/key/instructions/tools), legacy encrypted AI settings and legacy sent message inserted;
- pending migrations applied (`applied > 0`), replay idempotent (`0`);
- legacy Studio loaded with runtime fields cleared, instructions/key/tools preserved;
- legacy AI settings and message payload/answer remained decryptable;
- default assistant executed through ADK on upgraded database with one ADK session.

### Race detection

```text
go test -race ./...
```
**NOT RUN** — environment reports `CGO_ENABLED=0` and no C compiler (`gcc`/`clang`) available. This is documented as a limitation, not reported as passing.

---

## 19. Defects discovered

### Product defects

1. **ADK cost attribution lost when ADK token events were present**
   - Reproduced by `TestPhase4ProviderFallbackCostAndFailureBoundaries/retryable_provider_fallback_preserves_ADK_and_attributes_cost`.
   - Before fix: fallback returned 10 input / 5 output tokens but `Outcome.Usage.EstimatedCostUSD` was `0`; model_call attempts carried cost, agent span/outcome did not.
   - Root cause: `RunDetailed` only copied `runMetrics` usage when `result.Usage.TotalTokens() == 0`; ADK result had tokens, so router-computed cost was discarded.

2. **Gemini multi-tool-call collision in one ADK turn**
   - Reproduced by `TestPhase4ProviderMatrixThroughADKModelAdapter/gemini`.
   - Before fix: Gemini first call ID `gemini_call_1` was reused for the second tool call, causing ADK duplicate-call protection to fail with `duplicate ADK tool call`.
   - Root cause: `parseGeminiResponse` generated call IDs from a per-response counter (`len(out.ToolCalls)+1`), while Gemini provides no call IDs.

3. **Document tool dead-ends on no-match and mixed evidence**
   - Reproduced by `TestPhase4ToolSecurityAndDocumentIsolation/document_assignment,_no-match,_deletion_and_injection_boundaries`.
   - Before fix: no-match document search stored a document result with empty sources; `finish` rejected all document result IDs and `answer_documents` required a non-empty source citation, so the turn failed instead of reporting no evidence.
   - Also found: `answer_documents` required every stored result to be a document result (`len(docs) == len(results)`), blocking grounded answers when the agent had previously used a commerce tool in the same turn.
   - Root cause: overly strict terminal/document-evidence checks in `services/agent/adk_tools.go`.

### Test-harness portability defects (not production runtime)

4. **MySQL timestamp fixture**
   - `tests/feature/adk_only_architecture_test.go` inserted RFC3339 string into a datetime column; MySQL rejected with `Incorrect datetime value`. Fixed fixture to use `time.Time`.

5. **PostgreSQL inserted-ID fixture**
   - `tests/feature/channels_inbox_test.go` used `LastInsertId()`, unsupported by PostgreSQL driver, producing id `0` and 404 in the test. Fixed fixture to query the inserted row by `event_key`.

---

## 20. Fixes implemented

| File | Fix | Regression test |
|---|---|---|
| `services/agent/runtime_exec.go` | Preserve ADK token totals and merge router-computed estimated/reported cost fields into `Outcome.Usage` when ADK provides token usage | `TestPhase4ProviderFallbackCostAndFailureBoundaries/retryable_provider_fallback_preserves_ADK_and_attributes_cost` |
| `services/agent/adk_tools.go` | Allow `finish` for document results with no sources; allow `answer_documents` to cite document result IDs even when non-document results exist; expose `answer_documents` only when at least one document result has sources | `TestPhase4ToolSecurityAndDocumentIsolation` no-match and mixed-evidence subtests |
| `services/agent/providers/gemini.go` | Use process-unique atomic sequence for synthetic Gemini tool-call IDs | `TestPhase4ProviderMatrixThroughADKModelAdapter/gemini` |
| `tests/feature/adk_only_architecture_test.go` | Use `time.Time` for MySQL-compatible legacy timestamp fixtures | Full feature suite on MySQL 8.4.13 |
| `tests/feature/channels_inbox_test.go` | Query inserted message ID by event key instead of `LastInsertId()` | Full feature suite on PostgreSQL 16.16 |

No assertions were weakened and no architecture changes were made beyond these minimal fixes.

---

## 21. Outstanding limitations

### Not tested / blocked by unavailable external infrastructure

- **Live external model providers** (OpenAI, Gemini, OpenRouter, Ollama, OpenAI-compatible endpoints) were **NOT TESTED**; no authorized live provider credentials were present. Provider acceptance used deterministic local mock HTTP servers/transports.
- **Live messaging sandboxes** (GOWA/WhatsApp, GramRift/Instagram, Telegram, Email, external Website Chat deployment) were **NOT TESTED**; channel flows were tested with signed webhook/mock gateway servers only. Telegram combined inbound→ADK→outbound flow was not run against a live Telegram bot; inbound/dedupe and outbound adapter contract were tested separately with mocks.
- **Live external payments, booking, speech/TTS/STT, Voyage/Qdrant, website crawling, OAuth/MCP remote services** were **NOT TESTED**. Local mock/unit/feature tests passed.
- **External side-effect mutation** was not performed; approval/idempotency behavior was verified with mock/local infrastructure.
- **`go test -race`** was not run because CGO and a C compiler are unavailable (`CGO_ENABLED=0`).
- **Whole-repository `npm run check`** was not clean before this phase due pre-existing formatting issues in untouched files; changed frontend files pass targeted `npx vp check`.

### Scope/measurement limitations

- Performance measurements are synthetic local staging measurements; no production workload or legacy-runtime baseline comparison is claimed.
- PostgreSQL was tested on **16.16** (not 17.12 mentioned in historical docs); MySQL tested on **8.4.13**.
- Workflow durable resume was verified through DB-store/feature tests; a separate application-process restart during an in-flight workflow run was not exercised in staging. ADK session process-restart recovery was exercised directly in staging.
- Session event history is bounded to 40 events; no automatic age-based pruning of `chichi_adk_sessions` rows was identified or tested. Session deletion exists via the ADK session service.
- Human usability testing was not part of this acceptance phase.

---

## 22. Final readiness classification

### Acceptance matrix

| Area | Required verdict | Evidence summary |
|---|---|---|
| ADK-only architecture | **PASS** | Single `RunDetailed` → `adk.NewNative` → ADK `llmagent`/`runner.Run` path; legacy executor/selectors/flags removed; obsolete flags ignored; legacy runtime values normalize to ADK |
| Default commerce assistant | **PASS** | Direct default assistant and webchat/inbox default assistant executed through ADK with tool call and persisted session |
| Agent Studio | **PASS** | Profile save/load/validation/revisions/rollback, tool/doc/provider assignments, legacy normalization, ADK execution; browser visual UI not re-tested this phase |
| Agent Playground | **PASS** | `TestADKRuntimeSelectionAcrossApplicationPaths/playground`; read-only ADK execution, session and trace |
| Model adapters | **PASS** | All 5 provider adapters executed through ADK model adapter with deterministic local mocks; streaming explicitly unsupported; live provider NOT TESTED |
| Provider routing | **PASS** | Workspace-scoped registry/routes, capability checks, route validation, isolation tests |
| Provider fallback | **PASS** | Retryable failover through ADK; non-retryable/invalid-tool/business-validation no-fallback; usage/cost fixed and verified; no runtime switch |
| Native ADK tools | **PASS** | Catalog/search/details/finish/respond/docs/custom/business request/private lookup/delegation/parallel tools executed through ADK |
| Tool authorization | **PASS** | Profile allowlists, read-only, workspace checks, document scope, published-only catalog, custom tool assignment, approval/idempotency tests |
| Persistent sessions | **PASS** | Encrypted DB sessions, bounded events, temp-state stripping, legacy history, concurrency and failure recovery |
| Restart recovery | **PASS** | Real staging process restart resumed same ADK session with prior history and no duplicate replies |
| Multi-agent delegation | **PASS** | ADK parent→child, legacy normalization, nested depth blocked, shared call budget enforced |
| Parallel advisory | **PASS** | Bounded two-advisor ADK execution; no external tools; existing feature test passes |
| Workflow agent nodes | **PASS** | Agent node, supervisor fan-out, approval/resume/idempotency and traces through ADK; workflow process-level restart not separately staged |
| CRM AI operations | **PASS** | Copilot standalone adapter draft verified; ADK customer lookup and business request review-only tool verified locally |
| Messaging integrations | **PARTIAL** | GOWA/Instagram/Email inbound→ADK→outbound verified with mocks; WebChat real staging path verified; Telegram inbound/dedupe + outbound adapter separately mocked; **live sandbox NOT TESTED** |
| Database compatibility | **PASS** | Full migrations + feature suites on SQLite, MySQL 8.4.13, PostgreSQL 16.16; baseline upgrade test passed |
| Workspace isolation | **PASS** | Providers/routes, ADK sessions, traces, workflows and workspace context isolation verified |
| Security regression | **PASS** | Auth/CSRF/RBAC, encryption, secret redaction, tool/doc/customer isolation, prompt-injection boundaries, approvals/idempotency, webhook signatures verified locally |
| Fresh installation | **PASS** | Fresh staging init/key/migrate/provider/route/WebChat ADK turn and restart recovery passed |
| Existing installation upgrade | **PASS** | Baseline DB with legacy encrypted Studio/AI/message upgraded; legacy config preserved/normalized; ADK execution on upgraded DB passed |
| Performance validation | **PARTIAL** | Synthetic local measurements captured (30/30 successes; median/P95; tool/session/delegation latency; token/cost); no live provider or legacy baseline |
| Build and automated tests | **PASS** | `go test -count=1 ./...`, `go vet ./...`, `npm run types:check`, `npm run build`, `git diff --check`, changed-file `vp check` all pass; race NOT RUN (CGO unavailable) |

### Classification

# READY FOR CONTROLLED STAGING ACCEPTANCE

**Basis:** All critical architecture, runtime exclusivity, persistence, restart recovery, authorization, security, database compatibility and local/mock integration requirements pass, with no unresolved critical defect. The only remaining acceptance items are explicitly identified live external provider/channel/payment/booking/speech/RAG sandbox tests and race detection, which could not be executed in this environment.

This is **not** a production-readiness declaration. Live external integrations must be validated in authorized staging sandboxes before production cutover.
