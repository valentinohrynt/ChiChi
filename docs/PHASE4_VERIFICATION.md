# Phase 4 verification - native ADK, isolated deployment and tokenizer-aware context

> **Historical record — superseded by the ADK-only migration.** The dual-runtime
> selection and ADK opt-in flags described below no longer exist. Google ADK
> for Go is the sole agent runtime; see [AI_RUNTIME.md](AI_RUNTIME.md).

This document records the Phase 4 audit and verification of the working tree
on branch `main`, commit `52db24a`. All Phase 1, 2, 3 and 4 changes were
intentionally left uncommitted. No commit, branch, push, merge, deployment,
production configuration change or live external-service call was performed.

**Readiness classification: READY FOR CONTROLLED STAGING ACCEPTANCE.**

Native ADK orchestration, isolated deployment configuration, tokenizer-aware
context management, SQLite/MySQL/PostgreSQL migration compatibility and the
core local execution paths were implemented and verified. Live provider,
gateway, payment, booking, speech, OCR, Voyage/Qdrant and authorized sandbox
acceptance was not performed because credentials and external infrastructure
were not supplied. This classification is not a limited production pilot
approval.

## 1. Baseline inspected

- Branch `main`, commit `52db24a`, intentionally dirty working tree containing
  the Phase 1-4 changes.
- Go `1.27.4` on Windows; `google.golang.org/adk v1.11.0` (not upgraded);
  `google.golang.org/genai v1.57.0`; `go.laravel.com v0.3.0`.
- Frontend: Inertia/React 19, TypeScript 5.9, Vite Plus 8.3.8001.
- Database drivers: `modernc.org/sqlite v1.62.0`,
  `github.com/go-sql-driver/mysql v1.10.1`, `github.com/jackc/pgx/v5 v5.12.0`.
- All 22 existing feature flags remain present and default `false`; native
  runtime remains the default.
- `CGO_ENABLED=0` and no C compiler were available, so the Go race detector
  could not run.

The verification matrix distinguishes local implementation/automated evidence
from authorized live external acceptance.

## 2. Mandatory architecture decisions

| Decision | Implementation evidence | Verification boundary |
|---|---|---|
| Native Google ADK Go orchestration | `services/agent/adk/runtime.go` builds a real `llmagent.Agent` and executes through `runner.Run`; `services/agent/adk/model.go` implements ADK `model.LLM`; `services/agent/adk_tools.go` and `services/agent/adk_runtime.go` provide native ADK tools backed by existing ChiChi services; `services/agent/adk/session_store.go` provides encrypted DB-backed ADK sessions | Verified with deterministic fake models and local HTTP provider servers. Real provider sandbox acceptance is NOT VERIFIED. ADK streaming is unsupported and rejected. |
| Google ADK-only runtime (supersedes original native default) | `services/agent/runtime_exec.go` always executes through `services/agent/adk`; `services/agent/runtime/native`, legacy `runCore`/`runAgent`, runtime selector and `CHICHI_ADK_*` flags are removed; legacy runtime values normalize to ADK | ADK tests, inbox/webchat/workflow/playground/evaluation paths, obsolete-flag/legacy-snapshot normalization tests and unknown-runtime rejection pass. |
| Isolated deployment per customer/workspace | `workspaces.go` generates unique deployment IDs, `APP_KEY` (via `key:generate`), admin credentials, cache prefixes, session cookies and Qdrant collections; rejects workspace roots beneath a Go module; runs child processes with filtered environment; `services/services.go` and observability attach deployment identity | Verified by configuration tests and a two-process local provisioning exercise. Production provisioning/backup/restore remains an operator procedure. |
| Tokenizer-aware context management | `services/agent/tokenizer` resolves provider/model profiles, supports registered exact counters, and otherwise uses labelled heuristic/conservative estimation with safety margins and a 32,000-token unknown-model cap; `agentcontext.ForModel` and `Build` enforce shared response/tool reserves, bounded items and untrusted-data boundaries | Verified with unit tests and native/ADK path tests. No exact third-party tokenizer vocabulary is bundled; default provider profiles are heuristic/conservative. |
| Conservative fallback and payload limits | `BudgetJSON` separates binary/base64 attachment allowance; runtime and ADK enforce token and 10 MiB serialized-request ceilings; ADK `BeforeModelCallback` trims complete older conversation groups or fails closed | Verified by tokenizer, context, provider request and ADK attachment/budget tests. |
| Opt-in feature flags and production authorization | `.env.example` and `services/services.go` keep all 20 optional flags false by default; Google ADK is mandatory core capability, not a flag; no production environment or CI/CD workflow was changed | Verified by flag tests and workspace configuration generation. Owner authorization is still required before production activation. |

## 3. Integration verification matrix

Status meanings: **VERIFIED** = implementation and actual local/test execution
path verified; **PARTIALLY VERIFIED** = local path verified with an external
or operational limitation; **NOT TESTABLE** = requires authorized external
infrastructure/credentials; **NOT INTEGRATED** = implementation is not
connected to a real execution path.

| Subsystem | Actual entry point | Implementation | Real execution path | Authorization / workspace | Feature flag | Persistence | Automated tests | Status |
|---|---|---|---|---|---|---|---|---|
| Native agent runtime | Inbox, webchat, workflow agent nodes, playground, evaluations via `agent.RunDetailed` | `services/agent/runtime/native`, `services/agent/agent.go` | Existing `runAgent`/`runCore` loop with shared context builder and unified provider routing | Profile tool allowlists, read-only mode, review gates, workspace scope | Default; no ADK flag required | Existing conversation/session storage | `services/agent/*`, `tests/feature/agent_integration_test.go` | VERIFIED |
| Native Google ADK runtime | Per-agent `runtime: "adk"` through `agent.RunDetailed` | `services/agent/adk`, `services/agent/adk_runtime.go`, `services/agent/adk_tools.go` | ADK `llmagent.New` + `runner.Run` owns model/tool loop and events; native ADK tools call existing ChiChi services; no shared-executor wrapper | Profile allowlist, read-only, workspace/deployment checks, tool authorization, bounded delegation | `CHICHI_ADK_ENABLED=true`; explicit runtime selection | Encrypted `chichi_adk_sessions` (40 events bound), revision/locking | `services/agent/adk/adk_test.go`, `services/agent/adk_runtime_test.go`, `tests/feature/agent_adk_native_test.go`, `tests/feature/automatic_observability_test.go`, `tests/feature/runtime_selection_paths_test.go` | VERIFIED locally; live provider NOT TESTABLE |
| Unified providers and router | Native/ADK model calls, workflow AI nodes, CRM Copilot | `services/agent/providers`, `services/agent/unified.go` | Local HTTP adapters for OpenAI, Gemini, OpenRouter, Ollama and OpenAI-compatible; deterministic retry/fallback | Encrypted workspace-owned configs/routes; cross-workspace references rejected | `CHICHI_UNIFIED_PROVIDER_ENABLED`, `CHICHI_MODEL_FALLBACK_ENABLED` | `chichi_provider_configs`, `chichi_model_routes` | `services/agent/providers/*_test.go`, `tests/feature/agent_*`, `provider_isolation_test.go` | VERIFIED locally; live providers NOT TESTABLE |
| Tokenizer registry and context builder | Native prompts, ADK plans/requests, reviewers, workflow LLM nodes, CRM Copilot | `services/agent/tokenizer`, `services/agent/context`, `services/agent/prompt_context.go` | Provider/model profile resolution, exact-counter registration hook, conservative fallback, shared allocation/trust boundaries | Trusted instructions separated from customer/retrieval/tool/MCP/REST/DB/delegation data | Context feature is always active; budget setting optional | Bounded per-turn/dropped accounting in metadata, no raw prompt logging | `tokenizer/tokenizer_test.go`, `context/*_test.go`, `prompt_context_test.go`, workflow/ADK tests | VERIFIED locally; exact tokenizers require operator registration |
| Workflow Studio | `/admin/workflows`, save/publish/run/debug/approve/import/export | `services/workflow`, `services/workflowapp`, `handlers/admin/workflows.go` | 53 typed nodes, validation, bounded execution, durable checkpoints/approvals, retry/idempotency, auto traces | Admin-only; workspace-scoped definitions/runs/approvals | `CHICHI_WORKFLOW_STUDIO_ENABLED`; run/debug/approval/cancel also require `CHICHI_WORKFLOW_DURABLE_ENABLED` | Encrypted `chichi_workflow_*` tables | `services/workflow/*_test.go`, `tests/feature/workflow*_test.go` | VERIFIED locally; live node integrations NOT TESTABLE |
| Booking and requests | Business request `Prepare`/`Apply`, workflow `booking_query`/`booking_reservation`, `/admin/booking` | `services/booking`, `services/requests`, `services/workflowapp` | Availability lookup, explicit customer `CONFIRM`, provider reservation, provider-confirmed status, idempotent duplicate suppression and recovery | Workspace-owned providers/reservations; approval gating; explicit confirmation | `CHICHI_BOOKING_ENABLED`; optional provider ID | Encrypted providers/reservations/request details | `services/booking/*_test.go`, `tests/feature/booking*_test.go` | VERIFIED with local fake HTTP provider; live provider NOT TESTABLE |
| Audio replies | Workflow `send_audio`, `/admin/audio` TTS/STT | `services/speech`, `services/gateways/outbound_audio.go`, workflow audio handler | TTS -> MIME/size validation -> capability-gated gateway delivery; no audio persistence; cleanup/avoidance of raw audio logs | Explicit `outbound_audio` capability, live mode, approval permission, workspace scope | `CHICHI_TTS_ENABLED` | Provider config encrypted; generated audio not persisted | `services/speech/*_test.go`, `services/gateways/outbound_audio_test.go`, `tests/feature/audio_workflow_test.go` | VERIFIED locally; live TTS/gateway NOT TESTABLE |
| Email and messaging gateways | Signed webhooks, workflow outgoing nodes, inbox | `services/gateways`, `handlers/webhooks`, `handlers/webchat`, `services/webchat` | Signature/allowlist/dedupe/normalization, idempotent outbound sends, webchat origin/token/session boundaries | Explicit allowlists; live mode gate; workspace-scoped configs | `CHICHI_EMAIL_ENABLED`, `CHICHI_TELEGRAM_ENABLED`, `CHICHI_WEB_CHAT_ENABLED`; existing GOWA/GramRift flags | Encrypted settings/messages/webchat tables | `gateways/*_test.go`, `tests/feature/email_test.go`, `telegram_test.go`, `webchat_test.go` | VERIFIED locally; live gateways NOT TESTABLE |
| Advanced RAG and website knowledge | `/admin/retrieval`, agent retrieval, workflow retrieval nodes | `services/rag`, `services/knowledge`, `services/agent/advanced_rag.go` | Chunking, ACL/workspace filters, lexical/semantic/hybrid RRF, guarded rewrite/rerank, SSRF-safe website crawl | Workspace/ACL enforced before retrieval; host allowlist; provider query rewrite separates trusted instructions from bounded untrusted history/query | `CHICHI_ADVANCED_RAG_ENABLED`, `CHICHI_WEBSITE_KNOWLEDGE_ENABLED` | Encrypted `chichi_rag_*` and website tables | `services/rag/*_test.go`, `services/knowledge/rewriter_test.go`, `knowledge_integration_test.go` | VERIFIED locally; live embeddings/crawler NOT TESTABLE |
| Visual product search | Agent `find_similar_offerings`, workflow `product_image_search`, `/admin/retrieval` | `services/vector` | Preprocess/hashes -> exact/perceptual/vector candidates -> SQL-authoritative published verification; workspace-scoped cache/store | Workspace/collection isolation; SQL published rows authoritative | `CHICHI_VISUAL_HASH_SEARCH_ENABLED`, `CHICHI_LOCAL_VECTOR_ENABLED`, `CHICHI_VISUAL_RERANKING_ENABLED` | Encrypted local vectors/cache, optional Qdrant adapter | `services/vector/*_test.go`, `tests/feature/visual_search_test.go` | VERIFIED locally; live Voyage/Qdrant NOT TESTABLE |
| CRM and Copilot | `/admin/crm`, advanced CRM APIs, `/admin/crm/copilot` | `services/crm`, `handlers/admin/crm_intelligence.go`, `CRMAdvanced.tsx` | Typed fields, scoring/history/override, segments, pipelines, summaries, consent preferences, timeline, draft-only Copilot | Role/workspace checks; Copilot cannot send/mutate | `CHICHI_ADVANCED_CRM_ENABLED`, `CHICHI_AI_COPILOT_ENABLED` | Encrypted `chichi_crm_*` tables | `services/crm/*_test.go`, `crm_admin_test.go`, `crm_intelligence_test.go` | VERIFIED locally; live Copilot provider NOT TESTABLE |
| Payments | `/admin/payments`, Stripe webhook | `services/payments`, `handlers/payments` | Signed webhook verification, replay/clock/amount/currency checks, idempotent links/refunds | Workspace-scoped records; explicit refund confirmation | `CHICHI_PAYMENT_ENABLED` | Encrypted payment/refund records/events | `services/payments/*_test.go`, `tests/feature/payments_test.go`, `audio_payments_admin_test.go` | VERIFIED locally; live Stripe NOT TESTABLE |
| MCP and plugins | `/api/mcp`, `/admin/mcp`, `/admin/plugins`, agent tools | `services/mcpserver`, `services/integrations` | Hashed tokens, allowlisted read-only MCP tools, schema/approval checks, curated manifest import and installation lifecycle guards | Workspace tokens/installations; admin-only lifecycle; no arbitrary executable install | `CHICHI_MCP_SERVER_ENABLED`; plugin admin path | Encrypted tools/actions/installations | `mcp_server_test.go`, `plugins_lifecycle_test.go`, integration tests | VERIFIED locally |
| Observability and evaluation | `/admin/observability`, `/admin/evaluations`, automatic spans | `services/observability`, `services/evaluation`, agent/inbox/workflow observers | Automatic spans for gateway/agent/runtime/model/tool/retrieval/workflow/checkpoint/booking/audio; redaction; evaluation runs | Workspace-scoped trace queries and admin RBAC; deployment ID attribute | `CHICHI_OPENTELEMETRY_ENABLED`, `CHICHI_EVALUATION_ENABLED` | Encrypted traces/audits/evaluation rows | `observability_test.go`, `automatic_observability_test.go`, `evaluation_test.go` | VERIFIED locally; live telemetry backend NOT TESTABLE |
| Backup and restore | `chichi:backup-create`, `chichi:backup-restore` | `services/backup`, `commands/backup.go` | SQLite consistent archive + checksum/quick_check; restore to empty target only | Explicit `RESTORE` confirmation; no overwrite | Existing CLI path | Deployment-scoped archive | `services/backup/*_test.go` | VERIFIED SQLite locally; non-SQLite uses native DB tools, live restore NOT TESTED |
| Isolated deployment | `workspace create`, `workspace start`, `workspace list`, `workspace manager` | `workspaces.go`, `workspace_manager.go`, `services/services.go` | Unique `.env`/key/DB/storage/deployment/namespace configuration; filtered child environment; migration and key generation | Rejects workspace roots beneath Go module/source tree; admin manager loopback-only | Deployment settings, not feature flags | Independent DB/storage/session/vector namespace | `workspaces_test.go`, two-process provisioning exercise | VERIFIED locally; production provisioning remains manual/operator-controlled |

## 4. Native Google ADK implementation

### 4.1 Genuine native orchestration

An ADK-selected agent does **not** run through ChiChi's shared executor. The
execution flow is:

1. `agent.RunDetailed` validates workspace, runtime, agent profile, provider
   and route configuration.
2. `adkTurnBuilder.buildPlan` builds a shared tokenizer-aware context and
   resolves the configured model adapter (direct provider or workspace route).
3. `adk.Native.Run` creates a native ADK `llmagent.New` agent with the
   ChiChi instruction, resolved ADK model and dynamic authorized ADK tools.
4. `runner.New(...).Run(...)` executes the ADK runner. ADK assembles model
   requests, delivers tool declarations, processes function calls, feeds tool
   responses back, and persists session events.
5. `BeforeModelCallback` enforces model-call limits, response reserves,
   token/byte budgets, timeout/cancellation and older-history trimming.
6. Tool handlers validate arguments, re-check workspace/read-only/allowlist
   policy, enforce timeouts and bounded output, frame results as untrusted
   data, and record observability.
7. The result is normalized to `agentruntime.RunResult` with metadata
   `adk_orchestrator="google.golang.org/adk/runner"`.

Tests assert the orchestrator metadata and the real ADK request/response/tool
sequence. `TestAgentADKNativeOrchestratorToolsContextAndObservability`
verifies that an ADK agent calls a local HTTP provider, invokes a native ADK
`search_offerings` tool, receives bounded untrusted evidence, finishes through
a terminal tool, persists an encrypted session and emits traces. Unit tests in
`services/agent/adk/adk_test.go` verify `llmagent`/`runner` execution,
provider requests, session resume and tool authorization without the legacy
loop.

### 4.2 Model adapters

`services/agent/adk/model.go` implements `google.golang.org/adk/model.LLM`.
`ModelAdapter` supports:

- a direct `providers.Provider`;
- a workspace `providers.Router` + `providers.Route` (ordered
  primary/fallback);
- conversion of ADK system instructions, contents, tool declarations, tool
  choice, temperature, response schemas and max output tokens to the existing
  ChiChi provider request;
- conversion of provider text, tool calls, usage and finish reason back to ADK
  responses;
- tokenizer-aware input checks and the 10 MiB serialized request ceiling;
- explicit rejection of streaming (`stream=true`) as unsupported;
- provider attempt/usage/cost callback reporting for traces.

Fallback is limited to retryable transport/provider failures. Invalid
credentials, cancellation, unsupported capabilities, invalid tool arguments,
model refusal, permission errors and business/validation failures do not
trigger fallback. Tests cover both retryable fallback and non-retryable
credential failure.

### 4.3 Native ADK tools and delegation

`adk.ToolSpec` implements the public ADK function-tool contract and calls the
existing ChiChi services through `services/agent/adk_tools.go`. Tools include:

- catalog/search and knowledge/document tools;
- private customer lookup with explicit request rules;
- business request preparation;
- assigned custom REST/MCP tools with profile/approval enforcement;
- visual product search;
- concise human escalation;
- `finish` and `respond` terminal tools;
- bounded `delegate_agent` and two-advisor `consult_agents`.

Every tool invocation is checked against the Studio profile allowlist,
read-only mode, workspace scope, custom-tool approval scope and call/time
budgets. Side-effecting calls use a per-run call cache; uncertain external
side effects are not automatically replayed on resume or retry.

Delegation creates a bounded native ADK child run with visited-agent cycle
prevention, depth/call limits and shared parent workspace/budget. Explicit
mixed-runtime delegation (`native -> adk` or `adk -> native`) is rejected
before executing the child; there is no silent runtime substitution.

### 4.4 Session persistence and recovery

`services/agent/adk/session_store.go` implements ADK `session.Service` over
`chichi_adk_sessions` using the application DB abstraction and encrypted
snapshots. Session keys are scoped by application/workspace and hashed
session identifiers; persisted events are capped at 40; `temp:` state is
stripped; revisions and cache locks reject lost concurrent updates. Session
restart/resume is tested.

This is ADK session persistence, not a distributed workflow checkpoint
engine. Resuming a session does not replay an uncertain external side effect;
operator reconciliation is required for ambiguous external outcomes.

### 4.5 ADK observability and cancellation

ADK execution emits automatic runtime/model/tool/delegation spans with
runtime, provider, model, session/run/trace correlation and deployment
identity. Error strings and attributes pass through central redaction.
Context cancellation and deadlines propagate through `runner.Run`, the model
adapter and tool handlers; a cancelled/timed-out run returns a classified
failure rather than a successful reply.

## 5. Isolated deployment verification

The intended deployment model is one isolated ChiChi installation per
customer/workspace, not shared-table multi-tenancy.

- **Process and configuration:** each deployment owns its process group and
  private `.env`; `workspaceChild` strips inherited application secrets using
  an allowlist, runs `key:generate` and `migrate` inside the deployment
  directory, and rejects roots beneath a Go module/source tree to prevent
  framework `.env` discovery from loading a parent installation's key or
  database credentials.
- **Database and encryption:** each deployment has its own database
  credentials/database and independent `APP_KEY`; provider/gateway/session
  records are encrypted with that key. Losing a deployment key makes its
  encrypted records unrecoverable by design; restore requires the matching
  backed-up key.
- **Storage and vector namespace:** storage roots, cache prefix, session cookie
  and Qdrant collection are deployment-scoped; uploads, audio, documents,
  embeddings and backups stay with that deployment.
- **Credentials and workers:** provider and gateway credentials are
  deployment-scoped, workers use the deployment database/queue namespace and
  no shared-table worker namespace is designed.
- **Backup and recovery:** `chichi:backup-create` snapshots a SQLite deployment
  (database, `.env`, private storage) with manifest/checksums; restore requires
  a new/empty target and explicit confirmation. MySQL/PostgreSQL/Oracle/SQL
  Server deployments use their native backup/restore tools plus key backup.
- **Provisioning verification:** a disposable two-workspace exercise (`shop-a`
  port 18111, `shop-b` port 18112) generated distinct admin passwords,
  `APP_KEY` values, deployment IDs, cache prefixes, session cookies, Qdrant
  collections and separate SQLite databases; each ran all 41 migrations and
  kept live mode and feature flags disabled. The disposable artifacts were
  removed after the test.

Operational provisioning, upgrade and rollback steps are documented in
[GO_WORKSPACES.md](GO_WORKSPACES.md) and
[OPERATIONS_EVOLUTION.md](OPERATIONS_EVOLUTION.md). Provisioning is
intentionally a manual/operator procedure, not a billing/orchestration
platform.

## 6. Tokenizer-aware context verification

`services/agent/tokenizer` is a thread-safe registry keyed by provider and
model:

- Built-in profiles identify OpenAI, Gemini, OpenRouter-routed models, Ollama
  and custom OpenAI-compatible families using explicitly labelled
  `heuristic` or `conservative` counters and family safety margins.
- An operator can register exact counters and verified context/output limits
  through the registry API; built-in profiles never guess model context
  windows.
- Unknown models use a conservative Unicode/word/digit/punctuation-aware
  estimator with a 20% safety margin and a hard 32,000-token effective cap.
- `agentcontext.ForModel` reserves model response tokens, optional tool-call
  tokens and estimator safety margin before allocating a bounded per-item and
  total context.
- `agentcontext.Build` prioritizes trusted system/agent/channel instructions
  and pinned customer input, bounds/deduplicates older history, summaries,
  retrieved chunks, attachments and tool/MCP/REST/database/delegation results,
  escapes delimiter markers and returns `ErrContextOverflow` for mandatory
  overflow rather than silently dropping trusted instructions.
- `BudgetJSON` computes a conservative attachment allowance and enforces a
  10 MiB serialized request ceiling in addition to token budgets.

Native prompts, ADK plans/requests, review payloads, workflow model nodes and
CRM Copilot and provider query rewriting use the shared context builder/policy.
Tests cover provider/model
resolution, unknown-model fallback, Unicode/JSON/code/Indonesian text,
oversized history and tool output, binary attachment separation, ADK model
request budget, context overflow and untrusted-data boundary behavior.

**Remaining limitation:** exact token counting depends on registering a
verified tokenizer for the selected model. The default repository state uses
labelled heuristic/conservative profiles, not exact provider tokenizers. For a
multi-provider model route, the tokenizer/budget policy is resolved from the
route's primary provider/model; fallback providers share that effective request
budget and must be verified as compatible before staging activation.

## 7. Staging profiles and scenario results

### 7.1 Profiles

| Profile | Configuration | Local result | External acceptance |
|---|---|---|---|
| A - Core platform | Native runtime default, local fake provider, inbox, CRM, legacy RAG, existing workflows, SQLite or dedicated staging DB | Automated local tests pass | Live provider/gateway acceptance NOT VERIFIED |
| B - Native ADK | `CHICHI_ADK_ENABLED=true`, unified provider/route, deterministic local fake model, real ADK `runner.Run`, native ADK tools, encrypted session and tokenizer-aware context | Automated ADK unit/feature tests pass | Live provider/ADK sandbox acceptance NOT VERIFIED |
| C - Integration staging | Dedicated MySQL/PostgreSQL plus authorized sandbox provider/gateway/booking/payment/TTS/RAG/vector infrastructure | Database migration/feature tests pass on disposable MySQL/PostgreSQL | Requires authorized sandbox credentials/infrastructure; NOT VERIFIED |

### 7.2 Acceptance scenarios

All scenarios use synthetic data and local fakes only. No real customer
message, payment, refund, reservation, email, audio delivery or production
credential was used.

`TestADKRuntimeSelectionAcrossApplicationPaths` additionally exercises the
same per-agent ADK selection through the webchat HTTP endpoint, Agent Studio
playground, workflow agent node and evaluation subject paths; the inbox
worker path is covered by `TestInboxWorkerADKRuntimeSessionAndAutomaticTracing`.

| # | Scenario | Initial conditions / test evidence | Actual result | Status |
|---|---|---|---|---|
| 1 | Customer message enters inbox | Inbox worker test with local provider and synthetic message | Inbox persisted/processed; reply traced and ADK session persisted where selected | VERIFIED locally |
| 2 | Native runtime selects provider | Native integration/fallback tests | Selected workspace provider/route; fallback only on retryable failure | VERIFIED locally |
| 3 | Native runtime invokes tool | Native integration tests with `respond` tool and local HTTP provider | Tool allowlist/argument handling and trace emitted | VERIFIED locally |
| 4 | ADK executes through native Runner | `TestAgentADKNativeOrchestratorToolsContextAndObservability`; ADK runner unit tests | `llmagent` + `runner.Run` executed; `adk_orchestrator` metadata present; shared executor not called | VERIFIED locally |
| 5 | ADK invokes ChiChi tool | ADK feature test `search_offerings` + `finish` | Tool authorization applied; result framed as untrusted evidence; trace persisted | VERIFIED locally |
| 6 | ADK session persists and resumes | `TestNativeRunnerExecutesThroughADKAndPersistsSession`; `TestAgentADKRuntimeSessionAndRestart` | Encrypted session persisted and resumed after restart; no uncertain side-effect replay | VERIFIED locally |
| 7 | Context builder enforces token budget | Tokenizer/context/ADK budget tests | Reserves response/tool/safety tokens; bounds items; returns overflow for mandatory excess | VERIFIED locally |
| 8 | Retrieved data remains untrusted | Context/prompt-injection tests and ADK tool-response assertion | Data kept in untrusted blocks/roles; cannot become system/developer instructions | VERIFIED locally |
| 9 | Booking requires customer confirmation | Request flow and booking feature tests | Availability preflight; no reservation before explicit `CONFIRM` | VERIFIED locally with fake provider |
| 10 | Provider-confirmed booking persisted | Booking lifecycle/workflow tests with local HTTP provider | Persists provider-confirmed/pending/rejected/unknown states; duplicate creation idempotent | VERIFIED locally; live provider NOT VERIFIED |
| 11 | Workflow executes and checkpoints | Workflow tests (validation, branching, retry, exceptions, durable approval) | Encrypted checkpoint/event/run rows persisted; observability emitted | VERIFIED locally |
| 12 | Workflow resumes safely | Workflow resume/crash and approval tests | Persisted run resumes without replaying uncertain side effects | VERIFIED locally |
| 13 | Audio only through supported gateway | `audio_workflow_test.go`, gateway audio tests | Validates TTS/MIME/size; rejects unsupported gateway/missing config; no audio content logged/persisted | VERIFIED locally; live TTS NOT VERIFIED |
| 14 | RAG respects document ACL | RAG/knowledge integration tests | Workspace + ACL filters applied before retrieval; legacy path preserved | VERIFIED locally |
| 15 | Visual search verifies products through SQL | Visual pipeline/rollout tests | SQL published rows authoritative; unpublished/invalid records filtered | VERIFIED locally; live Voyage/Qdrant NOT VERIFIED |
| 16 | CRM permissions enforced | CRM admin/advanced/Copilot tests | Admin/support/viewer boundaries and workspace scope enforced; draft-only Copilot | VERIFIED locally |
| 17 | Payment webhook replay rejected | Payment service/feature tests | Signature, replay, amount/currency and workspace checks reject invalid events | VERIFIED locally; live Stripe NOT VERIFIED |
| 18 | Trace correlation spans execution | Automatic observability tests | Gateway/agent/runtime/model/tool/retrieval/workflow/booking/audio spans share correlation and deployment identity; secrets redacted | VERIFIED locally |
| 19 | Disabled feature flags reject execution | Flag/runtime/workflow/audio/booking tests | Disabled features fail closed; no silent runtime fallback | VERIFIED locally |
| 20 | Rollback restores legacy behavior | Flag-off regression tests and documented rollback procedure | Native/legacy branches remain available when flags are disabled; additive tables retained | VERIFIED locally (automated flag-off); live staging rollback NOT VERIFIED |

## 8. Security audit summary

Verified local controls:

- Server-side workspace/deployment checks on agents, providers, routes,
  workflows, booking, payments, CRM, RAG, vector caches, webchat, MCP and
  tokens; cross-workspace provider/route rejection.
- Administrator/RBAC checks on admin routes and explicit confirmation for
  destructive or external actions (uninstall, refund, restore, external
  mutations).
- Tool permission enforcement in both native and native ADK paths; read-only
  mode blocks side-effecting tools; unknown/missing tools fail closed.
- Untrusted customer, document, website, retrieval, tool, MCP, REST, database
  and delegation content is framed as data and cannot become system/developer
  instructions.
- Secrets and sensitive error values pass through central redaction before
  trace/audit storage; credentials are encrypted at rest and omitted from
  admin list responses.
- Provider/webhook validation, replay protection, SSRF-safe URL/website
  handling, bounded request/response/tool/context sizes and idempotency guards
  are covered by local tests.
- Isolated workspace roots reject parent Go module discovery to prevent
  accidental `APP_KEY`/database credential leakage.

Unresolved security/verification risks:

- Live provider, gateway, payment, booking, speech, website and vector
  integrations have not been exercised with authorized sandbox credentials.
- `npm run check` reports formatting issues; no automatic formatter was run
  across unrelated files.
- The race detector could not run in this environment (`CGO_ENABLED=0`, no C
  compiler); targeted concurrency tests passed but are not a substitute for
  `-race`.
- Default tokenizers are heuristic/conservative; exact model tokenizers must
  be registered by an operator with verified limits.
- Oracle and SQL Server connectors are not covered by the tested isolated
  database matrix.
- Workflow/ADK recovery does not claim exactly-once external side effects when
  a provider cannot guarantee idempotency; ambiguous outcomes require
  reconciliation.

## 9. Database and migration results

No production database was contacted. All real-engine checks used disposable
isolated containers/databases and were removed after use.

| Engine | Version | Fresh migration | Upgrade/replay migration | Feature suite | Result / limitation |
|---|---|---|---|---|---|
| SQLite | `modernc.org/sqlite v1.62.0` (in-memory/file) | PASS via `go test -count=1 ./...` and migration tests | PASS (`database/migrations` fresh/upgrade partition test) | PASS | Default local engine; portable backup tested locally |
| MySQL | 8.4.13 (disposable container) | PASS (`go test -count=1 ./database/migrations`) | PASS (fresh + upgrade batches + replay) | PASS (`go test -count=1 ./tests/feature`) | Tested with `CHICHI_TEST_DATABASE_URL`; isolated container removed |
| PostgreSQL | 17.12 (disposable `pgvector/pgvector:pg17`) | PASS (`go test -count=1 ./database/migrations`) | PASS (fresh + upgrade batches + replay) | PASS (`go test -count=1 ./tests/feature`) | Tested with `CHICHI_TEST_DATABASE_URL`; isolated container removed |
| Oracle / SQL Server | Not available | NOT VERIFIED | NOT VERIFIED | NOT VERIFIED | Business connectors remain existing functionality; no live infrastructure used |

Historical migrations were not rewritten. New schema changes are additive
and covered by the fresh/upgrade/replay test.

## 10. Exact test and validation results

| Test / check | Command | Result | Notes |
|---|---|---|---|
| Go full suite | `go test -count=1 ./...` | PASS | SQLite default; includes ADK, context, tokenizer, workflow, booking, audio, CRM, RAG, visual, webchat, gateway, observability and workspace tests |
| Go vet | `go vet ./...` | PASS | No output |
| ADK package | `go test -count=1 ./services/agent/adk -v` | PASS | Native ADK runner/model/session/tools/authorization/cancellation/budget |
| Agent packages | `go test -count=1 ./services/agent/...` | PASS | Runtime selection, context, tokenizer, providers, ADK builder |
| Targeted ADK feature tests | `go test -count=1 -run 'TestAgentADK' ./tests/feature` | PASS | Native runner, tool context/observability, delegation/mixed-runtime rejection, parallel advisors, fallback policy |
| Runtime selection entry points | `go test -count=1 -run 'TestADKRuntimeSelectionAcrossApplicationPaths' ./tests/feature` | PASS | Webchat, playground, workflow agent node and evaluation subject all selected and persisted ADK sessions |
| Knowledge query rewriter | `go test -count=1 ./services/knowledge` | PASS | Trusted instructions separated from bounded untrusted history/query; embedded delimiters escaped |
| CRM Copilot tokenizer path | `go test -count=1 -run TestCRMCopilotDraftOnlyWithVerifiedProducts ./tests/feature` | PASS | Copilot context carries tokenizer/budget metadata and untrusted-data framing; draft remains non-mutating |
| Workspace tests | `go test -count=1 -run 'TestWorkspace' .` | PASS | Distinct deployment configuration, parent module guard, inherited-env stripping |
| MySQL migrations | isolated URL + `go test -count=1 ./database/migrations` | PASS | Fresh/upgrade/replay on MySQL 8.4.13 |
| MySQL feature suite | isolated URL + `go test -count=1 ./tests/feature` | PASS | Disposable database only |
| PostgreSQL migrations | isolated URL + `go test -count=1 ./database/migrations` | PASS | Fresh/upgrade/replay on PostgreSQL 17.12 |
| PostgreSQL feature suite | isolated URL + `go test -count=1 ./tests/feature` | PASS | Disposable database only |
| Two-workspace provisioning | `chichi workspace create shop-a --port 18111`; `shop-b --port 18112` in disposable root | PASS | Distinct keys/databases/deployment IDs/cache/session/Qdrant collections; 41 migrations each; artifacts removed |
| Frontend typecheck | `npm run types:check` | PASS | `tsc --noEmit` |
| Frontend build | `npm run build` | PASS | Vite Plus build |
| Frontend formatter/lint | `npm run check` | FAIL (pre-existing/current formatting drift) | 32 files reported; not broad-formatted to avoid unrelated diffs |
| Go race detector | `go test -race ./...` | NOT RUN | Requires `CGO_ENABLED=1` and a C compiler; environment has `CGO_ENABLED=0` and no `gcc` |
| Diff whitespace | `git diff --check` | PASS | No whitespace errors |

## 11. Remaining limitations

### Not implemented / not supported by current adapters

- Streaming responses in the configured provider adapters and ADK model
  adapter are unsupported and explicitly rejected.
- ADK execution is not a distributed workflow checkpoint engine; uncertain
  external side effects are not automatically replayed on resume.
- Free-form agent replies do not auto-synthesize audio; workflow/operator
  audio paths remain explicit and capability-gated.
- Full plugin marketplace/hosted distribution, paid orchestration/billing
  provisioning and non-SQLite portable archive backup are outside Phase 4.

### Implemented and integrated, locally tested, but not live-verified

- Native and ADK agent execution, provider routing/fallback, context/tokenizer
  budgeting, workflow Studio, booking confirmation flow, audio capability
  gating, email/Telegram/webchat/GOWA/GramRift, advanced RAG/website crawl,
  visual search, CRM intelligence/Copilot, payments, MCP/plugins,
  observability/evaluation and SQLite backup/restore.

### Requires external credentials or infrastructure

- OpenAI, Gemini, OpenRouter, Ollama and OpenAI-compatible live providers;
  live ADK provider runs; live GOWA/GramRift/Telegram/email/gateway delivery;
  Stripe/payment webhooks; booking provider; TTS/STT; Voyage/embedding
  provider; Qdrant; website crawl targets; Oracle/SQL Server; production
  telemetry backend.

### Requires owner decision or operational action

- Production/staging credentials and sandbox accounts.
- Production activation order and authorization (all feature flags remain
  false until explicitly enabled).
- Root license selection (`docs/LICENSE_DECISION.md`).
- CI/CD restoration remains paused; no workflow file was restored.
- Exact tokenizer registration for any model where exact accounting is
  required.
- Real database backup/restore verification and staging rollback rehearsal.

## 12. Rollout, rollback and staging checklist

Operational details are in [OPERATIONS_EVOLUTION.md](OPERATIONS_EVOLUTION.md),
[CONFIGURATION.md](CONFIGURATION.md), [GO_WORKSPACES.md](GO_WORKSPACES.md) and
[MANUAL_TESTING.md](MANUAL_TESTING.md). Summary:

Existing operational surfaces include `/up` liveness, the admin internal
database probe (`/admin/databases`), audio TTS/STT readiness, Agent Studio
embedding/index readiness and provider/route configuration validation.
Process-local resource snapshots are exposed through observability. No
external monitoring backend or production credential was configured or
invented in this phase.

1. Provision a separate deployment directory outside the source/Go-module
   tree, with its own database, credentials, storage volume, `APP_KEY`,
   cache/session namespace, vector collection and worker group.
2. Back up the database, `APP_KEY`/`.env`, gateway configuration and storage;
   verify restore on a disposable copy.
3. Keep all 20 optional feature flags false and `CHICHI_GO_LIVE=false`; migrate and
   verify native inbox, Agent Studio, CRM, legacy RAG, Voyage/Qdrant and
   workflows remain compatible.
4. In staging, enable prerequisites and flags in dependency order: unified
   providers/route -> native runtime -> optional ADK for one test agent ->
   workflow Studio/durable execution -> booking/audio/email/gateways ->
   advanced RAG/visual -> CRM/observability/evaluation. Enable live delivery
   last, only with authorized sandbox allowlists.
5. Verify native and ADK traces, deployment identity, tokenizer budgets,
   untrusted-data boundaries, permission checks and idempotency using synthetic
   data. Keep Profile C external integrations marked NOT VERIFIED until real
   sandbox evidence exists.
6. Roll back by disabling the affected flags, restarting all processes and
   leaving additive tables/encrypted records intact; for data emergencies,
   restore from a verified backup into a new empty target and audit before
   switching traffic. Never regenerate an existing `APP_KEY`.

## 13. Final Git state

- Branch: `main`.
- Current commit: `52db24a`.
- Working tree: intentionally dirty with existing Phase 1-4 changes; no
  commit, branch, push, merge, deployment, reset, clean or production
  configuration change occurred.
- Phase 4 verification artifacts created outside the repository during the
  provisioning exercise were removed before completion.
