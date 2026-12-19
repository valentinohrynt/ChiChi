# Phase 4 architecture decisions

This document records the mandatory Phase 4 architecture decisions and how
each decision is reflected in the current working tree.

- Baseline: branch `main`, commit `52db24a`, with prior Phase 1/2/3 changes and
  Phase 4 changes intentionally uncommitted.
- No commit, branch, push, merge, deployment, production configuration change,
  or live external-service call was performed.
- Final classification and test evidence are recorded in
  [PHASE4_VERIFICATION.md](PHASE4_VERIFICATION.md).

## Decision 1 — Native Google ADK Go orchestration

**Decision:** ChiChi uses Google ADK for Go `v1.11.0` as a genuine native
orchestration runtime, not as a wrapper around ChiChi's legacy shared executor.

**Implementation:**

- `services/agent/adk/runtime.go` builds an actual `llmagent.Agent` with
  `llmagent.New` and executes it with `runner.New` / `runner.Run`.
- ADK owns the model/tool loop: session event loading, request assembly,
  function-call dispatch, tool-response events, transfers and event
  persistence.
- `services/agent/adk/model.go` exposes ChiChi's unified provider or workspace
  model route as an ADK `model.LLM` (`ModelAdapter`). It calls the existing
  provider registry/router rather than creating a second provider system.
- ChiChi tools are exposed as native ADK tools through
  `nativeTool` (`Name`, `Description`, `IsLongRunning`, `Declaration`,
  `ProcessRequest`, `Run`) and a dynamic `tool.Toolset` rebuilt before each
  model step. Tool permissions, budget remaining, document evidence and
  delegation limits determine which tools are offered at each step.
- `services/agent/adk_runtime.go` and `services/agent/adk_tools.go` bridge
  existing ChiChi services (catalog, documents, private lookup, business
  request preparation, custom REST/MCP tools, visual search, delegation and
  parallel advisors) into the native ADK tool registry. Business logic is
  reused; it is not reimplemented in ADK handlers.
- `services/agent/adk/session_store.go` remains the encrypted database-backed
  ADK `session.Service` (`chichi_adk_sessions`), workspace-scoped and capped
  at 40 persisted events. Temporary state is stripped before encryption.
- `services/agent/runtime_exec.go` registers a native `adk.Native` runtime
  alongside the native runtime and routes ADK-selected agents to it. The
  legacy shared executor is only used when the native runtime is selected.
- ADK results carry `adk_orchestrator="google.golang.org/adk/runner"` metadata
  in addition to normal runtime metadata. Tests assert this value on real
  application execution paths.

**Non-goals / limitations:**

- The pinned provider adapters implement non-streaming chat completions and
  Gemini `generateContent`. `ModelAdapter` rejects streaming requests rather
  than pretending streaming is supported.
- Built-in provider adapters are tested against deterministic local HTTP
  servers only; live provider sandbox acceptance is **NOT VERIFIED**.
- ADK execution has native session persistence but is not a workflow-level
  durable checkpoint engine. If a turn is interrupted after an uncertain
  external side effect, the platform does not replay that side effect
  automatically.

## Decision 2 — Native runtime remains the default and backward-compatible

**Decision:** The established native ChiChi runtime remains the default and
keeps its existing behavior and configuration contract.

**Implementation:**

- `effectiveRuntime` in `services/agent/runtime_exec.go` defaults to
  `native`. `adk` is selected only by an explicit agent runtime, an explicit
  Studio default runtime, or the opt-in global default flag.
- `services/agent/runtime/native` and `runAgent`/`runCore` remain in use for
  native agents. Existing provider/model/agent/key configuration and API
  contracts are preserved.
- Agent Studio, inbox, webchat, workflow agent/supervisor nodes, playground,
  evaluations and parallel advisory calls continue to use `agent.RunDetailed`;
  invalid runtime selections fail closed and never silently fall back.
- Mixed-runtime delegation (ADK parent to explicit native child, or native
  parent to explicit ADK child) is rejected with a clear error in both
  runtimes. A delegate with no explicit runtime inherits the calling runtime
  unless an explicit Studio default selects a different runtime.
- Existing native runtime tool behavior, review gates, document evidence
  rules and booking/request confirmation flow are unchanged.

## Decision 3 — Isolated deployment per customer/workspace

**Decision:** The target deployment model is an isolated installation per
customer/workspace. Shared-table multi-tenancy is not the target architecture.

Each customer deployment owns:

- application process/supervisor and worker group;
- `.env` configuration and unique `APP_KEY` (and `APP_PREVIOUS_KEYS` during
  controlled rotation);
- database and credentials;
- storage root (`APP_BASE_PATH/storage`);
- provider credentials and routes;
- gateway credentials and allowlists;
- vector store namespace/collection (or dedicated vector service);
- cache/session namespace (`CACHE_PREFIX`, `SESSION_COOKIE`);
- `CHICHI_DEPLOYMENT_ID` identity used in observability;
- backup destination and restore target;
- logs, traces, audit records and operational monitoring.

**Implementation:**

- `workspaces.go` creates a private directory with `.env` (mode `0600`),
  unique admin password, unique deployment ID, unique Qdrant collection,
  unique cache prefix and session cookie. It runs `key:generate` and `migrate`
  inside the child working directory with a filtered environment that strips
  inherited application secrets.
- `configIsolationCheck` rejects workspace directories beneath a Go module or
  source tree. This prevents the framework's Go-module root discovery from
  loading a parent installation's `.env` into an isolated workspace process.
- `workspace_manager.go` starts/stops only processes launched by that manager
  and uses the same isolated child environment.
- `services/services.go` reads `CHICHI_DEPLOYMENT_ID` from the installation
  environment; `services/observability` attaches it to trace attributes, and
  `agent.RunDetailed` attaches it to runtime metadata.
- `services/backup` snapshots a single SQLite deployment (database, `.env`,
  and storage regular files) into a checksummed archive and restores only into
  a new/empty offline directory. Non-SQLite deployments use native database
  backup tools.
- Provider and gateway credentials remain encrypted with the deployment's
  `APP_KEY`; no cross-deployment credential reuse is designed into the code.

**Operational rule:** Workspace roots must be outside the source/Go-module
tree (for example the OS user config directory or a dedicated volume). A
built binary with its `.env` in its own deployment directory is the supported
production pattern. See [GO_WORKSPACES.md](GO_WORKSPACES.md).

## Decision 4 — Tokenizer-aware context management

**Decision:** Context allocation is provider/model-aware and uses tokenizer
support where available, with conservative bounded estimation when exact
tokenization is unavailable.

**Implementation:**

- `services/agent/tokenizer` provides a thread-safe `Registry` resolving a
  profile by provider and model. Profiles carry a counter, confidence
  (`exact`, `heuristic`, `conservative`), safety margin, optional verified
  context-window/output limits and limit source.
- Built-in resolvers recognize OpenAI, Gemini, OpenRouter-routed model
  families, Ollama/local models and custom OpenAI-compatible endpoints. They
  are explicitly labelled heuristic or conservative; they do not claim exact
  tokenization and never guess model context windows.
- A caller with a verified tokenizer can register an exact counter with
  `tokenizer.Register` (or `Registry.Register`) and verified limits. No new
  third-party tokenizer dependency is bundled because no tokenizer vocabulary
  was already present in the module.
- `agentcontext.ForModel` applies the shared allocation policy: effective
  context window, response reserve, optional tool-call reserve, estimator
  safety margin, per-item cap and overflow error.
- `services/agent/context` uses the supplied counter for system instructions,
  history, retrieved documents, tool/MCP/REST/database/delegation results and
  all truncation/delimiter calculations. `EstimateTokens` remains only as a
  legacy helper; model-aware callers pass the resolved counter.
- Native runtime context construction (`buildPromptContextForModel`), ADK plan
  construction (`adkTurnBuilder.buildPlan`) and workflow model nodes
  (`workflowModelMessagesForModel`) all use the same `ForModel` policy and
  `BudgetJSON` transport ceiling.
- The context builder denies untrusted content the ability to become system
  instructions, escapes embedded trust delimiters, preserves complete
  delimiters when truncating, prioritizes pinned instructions/current input
  and reports dropped items and tokenizer confidence without logging prompt
  contents.

## Decision 5 — Conservative fallback and strict payload limits

**Decision:** When exact tokenizer support is unavailable, ChiChi uses
model-aware conservative estimates, safety margins and hard payload ceilings,
not a single four-runes-per-token assumption.

**Implementation:**

- Unknown models use a conservative Unicode/symbol/JSON-aware estimator with
  a 20% margin and a hard effective context cap of 32,000 tokens.
- Known model-family heuristics use family-tuned word/digit/non-ASCII/punctuation
  costs and 10–18% safety margins.
- One provider request is bounded by both token budget and a 10 MiB transport
  ceiling (allowing bounded image/document attachments).
- `agentcontext.BudgetJSON` replaces base64/binary attachment fields with a
  bounded placeholder and adds a conservative attachment allowance instead of
  counting megabytes of base64 as text tokens.
- If mandatory instructions/user input cannot fit, context construction
  returns `ErrContextOverflow`; the model call is not sent.
- ADK's `BeforeModelCallback` rechecks the actual ADK request against the same
  policy, drops only complete older conversation groups when within budget,
  and fails closed if the current turn still does not fit.

## Decision 6 — Feature flags remain opt-in

All 22 existing feature flags remain present in `.env.example` and
`services.FeatureFlags` with default `false` / disabled. ADK, unified
providers, model fallback, workflow Studio/durable execution, advanced RAG,
website knowledge, visual/local vector/reranking, Telegram, webchat, email,
TTS, advanced CRM, AI Copilot, MCP server, payments, booking, evaluation and
OpenTelemetry remain opt-in. `CHICHI_DEPLOYMENT_ID`, `CACHE_PREFIX` and
`SESSION_COOKIE` are deployment configuration settings, not feature flags.

Rollout dependencies:

- ADK requires `CHICHI_ADK_ENABLED=true` plus valid model/provider/route
  configuration; ADK default runtime additionally requires the discovery flag
  and is ineffective without ADK enabled.
- Unified providers/routes require `CHICHI_UNIFIED_PROVIDER_ENABLED=true`;
  fallbacks require `CHICHI_MODEL_FALLBACK_ENABLED=true`.
- Workflow execution/debug/approval/cancel requires both
  `CHICHI_WORKFLOW_STUDIO_ENABLED=true` and
  `CHICHI_WORKFLOW_DURABLE_ENABLED=true`.
- `send_audio` requires TTS flag, live mode, valid TTS configuration and an
  `outbound_audio`-capable gateway.
- Booking workflow nodes and request confirmation require booking flag and an
  enabled workspace booking provider.
- Advanced RAG/website knowledge and visual search require compatible
  embedding/vector configuration before switching from shadow to primary.

## Decision 7 — Production deployment requires owner authorization

No production flag was enabled, no live provider/gateway/payment/speech call
was made, no real customer message or reservation was created, and no CI/CD
workflow was restored. Staging acceptance must use isolated databases,
synthetic data, local fakes, and explicitly authorized sandbox credentials.
The final readiness classification is constrained accordingly.
