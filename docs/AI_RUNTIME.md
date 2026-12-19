# AI runtime, native Google ADK, providers and context

All evolution features in this layer are opt-in. The existing native ChiChi
runtime and Agent Studio remain the default. No live provider calls are made
by tests; provider acceptance requires authorized sandbox credentials.

## Runtime contract and selection

`services/agent/runtime` defines the shared contract:

- `Runtime.Run(ctx, RunInput) (RunResult, error)`
- statuses: `pending`, `running`, `waiting_approval`, `paused`, `completed`,
  `failed`, `cancelled`, `expired`
- run/trace IDs, limits (timeout, tool calls, delegations, token budget, cost
  budget), `ReadOnly`, step summaries, usage and structured `RunError` classes.

`agent.RunDetailed` in `services/agent/runtime_exec.go` is the single
application entry point used by inbox processing, webchat, workflow agent and
supervisor nodes, Agent Studio playground, evaluations and parallel advisory
calls. Legacy `agent.Run` delegates to it.

- Native runtime is the default.
- ADK is opt-in via `CHICHI_ADK_ENABLED=true` and an explicit agent/Studio
  runtime selection (`runtime: "adk"` or `default_runtime`). The global
  `CHICHI_ADK_DEFAULT_RUNTIME` is effective only when ADK is enabled.
- Invalid runtime selections fail closed. Unknown or disabled runtimes never
  silently fall back to native.
- Agent Studio validates runtime, provider and route references before save
  and again on execution.

## Native ChiChi runtime

`services/agent/runtime/native` adapts the existing `runCore`/`runAgent` loop
without changing legacy agent configuration. It:

- enforces one model/tool loop with bounded model calls and tool outputs;
- uses the shared context builder and provider router when configured;
- enforces Studio tool allowlists, document evidence rules, response/intent
  review gates, human handoff, read-only mode and delegation depth;
- refuses to delegate from native to an explicitly ADK agent (and vice versa)
  rather than silently executing in the wrong orchestration engine.

## Native Google ADK for Go runtime

Dependency: `google.golang.org/adk v1.11.0` (Google ADK for Go). The runtime
is implemented in `services/agent/adk` and composed by
`services/agent/adk_runtime.go` / `services/agent/adk_tools.go`.

### Native lifecycle

For an ADK-selected agent, one turn follows:

1. Load Studio/profile configuration and validate ownership/workspace.
2. Resolve the provider or workspace model route through the existing unified
   provider registry/router.
3. Build the tokenizer-aware, trust-separated prompt context using the same
   context builder as native.
4. Create a native ADK `llmagent.New` agent with the ChiChi instruction, a
   resolved ADK `model.LLM` adapter and authorized ADK tools/toolset.
5. Open or resume the ADK session through `DBSessionService`.
6. Execute `runner.New(...).Run(...)`; ADK owns request assembly, model
   invocation, function-call dispatch, tool responses, transfer/delegation
   flow and session event persistence.
7. Apply ChiChi policy callbacks before each model call and around each tool;
   collect usage, terminal output or classified error.
8. Normalize the result into the shared `RunResult` and emit automatic
   observability traces.

The legacy shared executor is **not** used for an ADK-selected agent. A test
asserts `adk_orchestrator="google.golang.org/adk/runner"` on real
application execution and unit tests exercise the native ADK runner/tool loop.

### Model adapters

`adk.ModelAdapter` implements `google.golang.org/adk/model.LLM`:

- direct provider mode wraps any existing `providers.Provider`;
- route mode wraps the existing workspace `providers.Router` and
  `providers.Route`, preserving ordered primary/fallback policy;
- maps ADK system instructions, contents, tool declarations, tool choice,
  response schemas, temperature and max output tokens to the provider request;
- maps provider text/tool calls/usage/finish reasons to ADK `LLMResponse`;
- enforces tokenizer-aware input and transport-size budgets before the
  provider call;
- rejects unsupported streaming requests explicitly;
- reports every provider attempt (success/failure/fallback/usage/cost) through
  the observer used for traces.

### Native tools and permissions

`nativeTool` implements ADK's function-tool contract (name, description,
declaration, request processing and `Run`) using only public ADK interfaces.
Per step, a dynamic ADK `tool.Toolset` returns only tools currently permitted:

- core catalog/knowledge/response/finish tools filtered by the Studio profile;
- `search_documents` / `answer_documents` when configured;
- assigned custom REST/MCP tools (mutation kinds only with approval-capable
  live scope);
- `lookup_customer_status` and `find_similar_offerings` when configured and
  permitted;
- `delegate_agent`, `consult_agents` and `escalate_human` when permitted.

Every tool invocation validates arguments with the existing strict decoder,
checks the profile allowlist/workspace/read-only policy, enforces timeout and
tool-call limits, bounds output through the shared tool context budget, and
records traces. Tool results are framed as untrusted data before returning to
the model. Tool errors/policy denials terminate the invocation rather than
looping or silently succeeding. A per-run idempotency cache prevents duplicate
side-effecting calls with identical arguments in one invocation; existing
persistent idempotency guards in integrations/requests remain authoritative.

### Delegation and parallel advisors

- ADK delegation creates a bounded child ADK agent/plan and executes it via a
  nested native ADK runner; the child output is returned as a terminal result.
  Parent/child identities, delegate allowlists, cycle prevention via visited
  agents, depth limits, shared model-call budget and workspace are enforced.
- Parallel advisory consultation runs two non-commerce advisor profiles as
  independent native ADK runs, bounded to two model calls each; only their
  bounded advisory answers are stored as untrusted evidence.
- Explicit mixed-runtime delegation is rejected in both directions. Child
  agents without an explicit runtime inherit the calling runtime unless an
  explicit Studio default selects a different runtime.

### Sessions, recovery and side effects

`services/agent/adk/session_store.go` implements `session.Service` on
`chichi_adk_sessions` using the application DB abstraction and encrypted
snapshots:

- keys are scoped by app name, workspace (`user_id`) and hashed conversation
  session identifier; raw customer identifiers are not stored in session keys;
- persisted events are bounded to 40; `temp:` state is stripped;
- session revisions prevent lost concurrent updates;
- a restart resumes the persisted ADK session; ADK drops orphaned function
  calls with no response and does not replay them.

ADK session persistence is not a replacement for workflow durable checkpoints.
An uncertain external side effect is never automatically replayed because a
session resumes or an ADK callback runs again; operators reconcile ambiguous
operations through existing business services.

## Unified providers and routing

`services/agent/providers` supports OpenAI, Gemini, OpenRouter, Ollama and
custom OpenAI-compatible endpoints:

- provider configs and routes are encrypted at rest and redacted in responses;
- persistence is workspace-owned and rejects cross-workspace overwrite,
  deletion or route references;
- provider capabilities explicitly declare what the adapter actually
  implements. Streaming and audio input are advertised as unsupported; API
  modes are validated per provider type rather than silently ignored
  (`generate_content` for Gemini; `chat_completions`/`ollama_chat` for Ollama;
  `chat_completions` for OpenAI/OpenRouter/compatible adapters);
- `Router.Complete` applies deterministic primary/fallback order with bounded
  attempts/timeouts/cost budget;
- fallback occurs only for retryable provider failures (timeout, unavailable,
  429, 5xx). Invalid credentials/request, permission errors, cancellation,
  model refusals, invalid model output/tool arguments, validation/business
  failures and unsupported capabilities do not trigger fallback;
- attempts record provider/model/status/usage/cost so traces distinguish
  reported and estimated cost.

## Tokenizer-aware context management

`services/agent/tokenizer` is the shared registry. It resolves by provider and
model identity (including OpenRouter-style routed model names):

- built-in profiles are explicitly labelled `heuristic` or `conservative`;
- exact tokenizers can be registered with verified context-window/output
  limits when an operator supplies them;
- no model context window is guessed;
- unknown models use a conservative Unicode/punctuation/JSON-aware estimator
  with a 20% margin and a 32,000-token effective cap;
- known family heuristics use 10–18% safety margins.

`agentcontext.ForModel` allocates:

- total effective context budget;
- reserved response tokens;
- reserved tool-call tokens;
- estimator safety margin;
- per-item token cap (at most half the remaining available input budget);
- bounded item count.

`services/agent/context.Build` prioritizes trusted system/agent/channel
instructions and pinned current customer input, bounds history, summaries,
retrieved documents, attachments and tool/MCP/REST/database/delegation results,
deduplicates content and escapes trust delimiters. Untrusted data is emitted
inside `<<<UNTRUSTED_DATA ...>>>` blocks and can never enter the system
instruction channel. Oversized optional items are truncated or dropped with
accounting; mandatory overflow returns `ErrContextOverflow`.

Native agent prompts, ADK prompts/requests, independent review payloads,
workflow LLM/classification/structured/summarization prompts and CRM Copilot
use the shared context builder. ADK's before-model callback revalidates the
actual request and drops complete older conversation groups when necessary.
`agentcontext.BudgetJSON` replaces base64 attachment fields with a bounded
placeholder and separate attachment allowance before applying token and
transport ceilings (10 MiB maximum serialized request).

When exact token counting is unavailable, built-in profiles use conservative
estimates; exact tokenizers require explicit registration. For a
multi-provider route, the policy is resolved from the primary provider/model;
fallback providers share that effective request budget and must be verified as
compatible during staging activation.

## Structured output

`services/agent/structured` remains the bounded JSON Schema validator used by
workflow structured/classification nodes, provider adapters and CRM Copilot.
Provider adapters reject syntactically invalid structured output as
`invalid_model_output` rather than passing it to business services.

## Observability

Automatic traces cover inbox/webchat gateways, agent/runtime execution, ADK
and native model calls, tool calls, delegation, retrieval, workflow
node/checkpoint/retry/resume/approval, booking and audio delivery. Traces carry
runtime/provider/model/session identifiers, durations, statuses, error
classifications, token usage, reported-vs-estimated cost and, when configured,
`deployment_id`. Central redaction removes secret-shaped values from errors,
attributes and audit details. Prompts, raw customer messages, audio contents
and credentials are not stored in trace attributes.

## Tests and verification boundary

Local automated coverage includes:

- `services/agent/adk`: native ADK `llmagent`/`runner` execution, session
  persistence/resume, native tool invocation, authorization/limit failures,
  tokenizer/request budget, binary attachment budgeting, model adapter
  conversion/cancellation/streaming rejection, handoff, duplicate side-effect
  suppression, interrupted call non-replay and error redaction;
- `services/agent/tokenizer`: provider/model resolution, exact registration,
  verified limit clamping, unknown-model conservative fallback, Unicode/
  Indonesian/JSON/code determinism;
- `services/agent/context`: trust separation, model-aware budgets, safety/tool/
  response reserves, bounded untrusted blocks, deterministic allocation and
  binary payload sanitization;
- `services/agent`: shared context integration, native/ADK plan budget parity,
  tool permission filtering, unified provider review calls, mixed-runtime
  delegation rejection and downstream feature integration;
- `tests/feature`: real inbox/webchat/workflow/playground/evaluation runtime
  selection (`runtime_selection_paths_test.go`), ADK native tool/finish
  execution against a local HTTP provider, ADK delegation, parallel advisors,
  fallback/non-retryable policy, session persistence/restart, automatic
  observability and deployment identity.

Live OpenAI/Gemini/OpenRouter/Ollama/custom endpoints, real gateways, booking/
payment providers, speech providers, Voyage/Qdrant and OCR tooling are
**NOT VERIFIED** without authorized sandbox infrastructure. Race detection
could not run in this Windows environment because CGO/gcc is unavailable.
