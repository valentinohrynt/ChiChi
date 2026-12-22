# AI runtime, Google ADK, providers and context

ChiChi has exactly one agent orchestration runtime: **Google ADK for Go** (`google.golang.org/adk`, currently `v1.11.0`). There is no legacy native agent executor, no per-agent runtime selector, no runtime fallback, and no feature flag that enables or disables ADK.

Model providers remain independent of the runtime. ADK orchestrates reasoning, tool calls, delegation and sessions; ChiChi's provider adapters communicate with the configured model API.

## Execution architecture

```text
Customer message / Playground / Workflow agent / Evaluation / Inbox / Webchat
  -> ChiChi application services
  -> agent.RunDetailed (single central entry point)
  -> adkTurnBuilder (profile, provider route, context budget, authorized tools)
  -> Google ADK llmagent.New + runner.New(...).Run(...)
  -> ADK ModelAdapter -> configured provider / model route
  -> ADK tool calls -> authorized ChiChi business services
  -> normalized Outcome + encrypted ADK session + traces
```

Every agent execution path calls `agent.RunDetailed` (or `agent.Run`, which wraps it):

- Inbox / WhatsApp / Instagram / Telegram / Email / Website Chat processing
- Agent Studio profiles and the default commerce assistant
- Agent Playground (`/admin/agents/playground`)
- Delegated specialist agents and parallel advisory agents
- Workflow `agent`, `specialist_agent` and `supervisor` nodes
- Evaluation subjects
- CRM Copilot / workflow LLM nodes / knowledge query rewriting use the shared provider adapter for standalone, single-call, non-agent model operations (see below)

The runtime is always `google_adk`. Traces and metadata record `adk_orchestrator="google.golang.org/adk/runner"` and `runtime="google_adk"`.

## Google ADK lifecycle

For each turn `adkTurnBuilder.buildPlan` constructs a native ADK plan:

1. Resolve the workspace-scoped agent profile (or the default assistant when no Studio profile applies).
2. Resolve the provider/model or unified provider route for the profile.
3. Build bounded context through the shared tokenizer-aware context builder.
4. Build authorized ADK tools and the dynamic toolset for the profile's permissions.
5. Create an ADK `llmagent.New` agent with the trusted instruction, model adapter and tools.
6. Open or resume the encrypted ADK session via `DBSessionService`.
7. Execute `runner.New(...).Run(...)`; ADK owns the model/tool loop, tool calls, event stream and session updates.
8. Process ADK events, token usage, tool results and terminal output.
9. Persist the session and record normalized traces/usage.
10. Return the normalized application `Outcome` to existing delivery/confirmation services.

`services/agent/adk/runtime.go` enforces bounded model calls, tool calls, tool timeout, request size, token/context budget, duplicate tool-call prevention and terminal output requirements. ADK's `BeforeModelCallbacks` revalidates every model request against the shared context budget.

## Model providers and routing

`services/agent/adk/model.go` implements ADK's `model.LLM` interface. `ModelAdapter` converts:

- ADK system instructions and contents to provider messages
- ADK tool declarations and tool choice
- Provider text/tool calls/usage/finish reasons back to ADK responses
- Provider errors, timeouts and unsupported capabilities explicitly

Supported provider adapters in `services/agent/providers`:

- OpenAI
- Google Gemini
- OpenRouter
- Ollama (OpenAI-compatible endpoint)
- OpenAI-compatible/self-hosted gateways

Legacy global AI settings support OpenRouter, OpenAI and Gemini. Workspace-scoped providers and model routes (Advanced Mode → Providers & routing) support all adapter types, encrypted credentials, capability checks and deterministic fallback routes. Provider fallback only changes the model adapter used by ADK; it never changes the agent runtime. Retryable provider failures may fall back according to the existing router policy; non-retryable business, authorization, invalid-tool and uncertain-side-effect failures do not.

### Selected model: OpenRouter Free Models Router

The selected deployment model is `openrouter/free` via provider `openrouter` and the workspace-scoped unified route `default` → provider `openrouter-free` (type `openrouter`). Because legacy validation rejects `openrouter/` model IDs, configure `CHICHI_UNIFIED_PROVIDER_ENABLED=true` and keep `CHICHI_MODEL_FALLBACK_ENABLED=false` with route fallback providers empty; the selected route is free-only and must not add paid fallback providers or model substitution. OpenRouter's endpoint is built in (`https://openrouter.ai/api/v1`); `AI_BASE_URL` is not supported. The router may select different free upstream models per request; usage and traces keep the requested model separate from each actual returned model. Provider-reported cost is recorded only when present, with estimated cost tracked separately. Upstream rate limits such as HTTP 429 are classified provider failures and must not be retried in uncontrolled loops. Fixed-model Gemma 26B/31B tests remain in historical reports only and are not part of the selected configuration.

## Native ADK tools and business services

`services/agent/adk_tools.go` exposes ChiChi services as native ADK function tools and a dynamic ADK toolset:

- Catalog: `catalog_overview`, `welcome_customer`, `search_offerings`, `get_knowledge`, `get_offering_details`, `filter_offerings`, `count_offerings`, `find_similar_offerings`
- Commerce: `prepare_business_request` (review-only; never submits)
- CRM/private lookup: `lookup_customer_status`
- Documents: `search_documents`, `answer_documents`
- Custom approved integrations: `custom_<id>` through `integrations.Execute`
- Multi-agent: `delegate_agent`, `consult_agents`, `escalate_human`
- Terminal tools: `respond`, `finish`, `answer_documents`, `prepare_business_request`

Tool schemas are validated; arguments are bounded; outputs are framed as untrusted data and budgeted; workspace, read-only, profile tool permission and external-approval checks remain enforced immediately before execution. Side-effecting tools use idempotency keys and duplicate call detection. ADK never receives arbitrary SQL, filesystem or code execution access.

## Multi-agent orchestration

All agents use ADK. Studio configuration supports:

- Multiple profiles and per-agent provider/model/route settings
- Per-agent instructions, tools, documents and custom tools
- Channel routing (`gateways`) and default agent
- Delegation (`delegate_agent`) with configured max depth and call budget
- Bounded parallel advisory agents (`consult_agents`) through independent ADK child runs
- Sticky routing, per-agent permissions, traces and human handoff

Legacy `runtime` / `default_runtime` values (`native`, `adk`, `google_adk`) are accepted only for configuration compatibility and normalize to Google ADK at load/read/save time. Unknown runtime values fail validation. Runtime selection is not exposed in Simple Mode or Advanced Mode. Rollback snapshots are normalized and can never restore a native executor.

## Sessions and durability

`services/agent/adk/session_store.go` implements ADK's `session.Service` on `chichi_adk_sessions` using encrypted snapshots, optimistic revision checks, session locks, bounded event history and workspace/user scoping. Sessions survive process restarts and resume through the same ADK runner. Conversation identifiers are hashed before use as ADK session IDs. Existing ChiChi conversation history remains readable and is supplied as bounded context to new ADK sessions; legacy session state is never treated as valid ADK state and historical tool executions are never replayed.

## Failure and recovery behavior

If ADK initialization, plan construction, session access, model execution or a tool fails, execution returns an explicit failure with a classified, redacted error (`configuration`, `timeout`, `permission`, `limit`, `validation`, `human_approval`, etc.). There is no native fallback. Conversation state is preserved and existing delivery/confirmation services avoid duplicate delivery and blind replay of uncertain external actions.

Application health (`/up`) is separate from agent readiness: it does not prove provider reachability, model availability or channel connectivity.

## Standalone non-agent model operations

The following are single-shot model calls without an agent/tool loop and use the shared provider adapter/router directly rather than entering an agent runtime:

- CRM Copilot structured draft (`services/crm/copilot.go`)
- Workflow `llm`, `structured_output`, `classification` and `summarization` nodes (`services/workflowapp/handlers.go`)
- Knowledge query rewriting (`services/knowledge/rewriter.go`)
- Intent/response review and connectivity probes inside agent execution (`services/agent/review.go`, `services/agent/probe.go`)

They use the same provider configuration, credential encryption, routing, capability checks, budgets and secret redaction. They do not orchestrate agents or tools and do not create a second agent execution runtime.

## Configuration compatibility

- `CHICHI_ADK_ENABLED` and `CHICHI_ADK_DEFAULT_RUNTIME` are obsolete. Old `.env` values and stored feature overrides are ignored safely and never re-enable a native runtime.
- Feature flag UI/registry no longer exposes ADK runtime toggles.
- Existing agent profiles, instructions, credentials, model selections, tools, documents, channel routing and encrypted settings are preserved.
- Runtime fields in historical Studio JSON and rollback snapshots are normalized to Google ADK; unrelated settings are preserved.

## Tests

- `services/agent/adk/*_test.go`: native ADK runner, session service, model adapter, tool authorization/limits/budget/handoff/idempotency
- `tests/feature/agent_adk_native_test.go`: actual ADK runner execution, tools/context/observability, delegation, parallel advice, provider fallback
- `tests/feature/runtime_selection_paths_test.go`: webchat, playground, workflow agent node and evaluation through ADK
- `tests/feature/agent_integration_test.go`: unified provider integration, session persistence/resume, obsolete flag and legacy runtime normalization
- `tests/feature/adk_only_architecture_test.go`: runtime exclusivity, feature flag removal, legacy snapshot/rollback normalization and default commerce assistant execution
- `tests/feature/automatic_observability_test.go`: inbox/webchat automatic ADK tracing
