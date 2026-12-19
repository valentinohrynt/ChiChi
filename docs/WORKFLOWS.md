# Workflow Studio

Workflow Studio extends ChiChi with versioned, bounded AI workflows without changing the legacy CRM automation engine. It is gated by `CHICHI_WORKFLOW_STUDIO_ENABLED=true` (default false). The admin run/debug/approval/cancel paths additionally require `CHICHI_WORKFLOW_DURABLE_ENABLED=true`; publishing, versioning, rollback, import and export remain available with only the Studio flag. Durable run records use the existing database abstraction and APP_KEY encryption.

## Definition schema (`chichi.workflow/v1`)

```json
{
  "schema_version": "chichi.workflow/v1",
  "id": "approval-flow",
  "workspace": "default",
  "name": "Approval Flow",
  "trigger": {"type": "incoming_message"},
  "nodes": [
    {"id": "start", "type": "incoming_message"},
    {"id": "approve", "type": "human_approval", "config": {"prompt": "Send email?"}},
    {"id": "send", "type": "send_email", "config": {"message": "Hello", "gateway_id": "email-main", "target": "customer@example.com"}},
    {"id": "end", "type": "end"}
  ],
  "edges": [
    {"from": "start", "to": "approve"},
    {"from": "approve", "from_port": "approved", "to": "send"},
    {"from": "send", "to": "end"}
  ],
  "limits": {"max_steps": 100, "max_parallel": 4, "max_duration_ms": 60000, "max_loop_iterations": 20},
  "permissions": {"allow_external_mutations": true, "require_approval": true, "allow_tools": ["crm_lookup"]},
  "retry_policy": {"max_retries": 2, "backoff_ms": 200}
}
```

- Definitions have one enabled trigger node matching `trigger.type`.
- Nodes are under 128; edges under 512; cycle validation requires every cycle to contain exactly one `loop` node with bounded `max_iterations` and both `body` and `done` ports.
- Literal secrets are rejected recursively (`api_key`, `token`, `secret`, `password`, credentials, etc.). References like `{{secret.name}}`, `secret:name`, or `env:NAME` are allowed.
- Side-effect nodes require `permissions.allow_external_mutations=true`; `require_approval=true` also requires a `human_approval` node. Referenced tool IDs must be in `allow_tools`.
- Node configs are validated against typed schemas using the shared structured-output validator.

## Node registry (53 types)

- Trigger: incoming message/image/document, new customer, stage changed, scheduled, webhook, manual, external event.
- AI: agent, LLM, supervisor, specialist agent, structured output, text transform, classification, summarization.
- Logic: condition, switch, loop, parallel, join, delay, retry, transform, variable assignment, end.
- Retrieval: document RAG, knowledge search, website search, product search, product image search, hybrid retrieval, rerank.
- Integration: HTTP request, MCP tool, REST API tool, database query template, webhook, n8n, booking query (availability/status), booking reservation (create/cancel/reschedule).
- Human: human approval, operator assignment, customer confirmation, human handoff, manual input.
- Communication: send WhatsApp, Instagram, Telegram, email, live chat, audio.

The engine provides deterministic built-ins for triggers, condition/switch, bounded loop control, delay, template transforms/variable assignment, parallel/join pass-through, end, approval pauses and handoff metadata. `services/workflowapp.Register` attaches the application handlers used by the admin workflow engine: Agent Studio agent/specialist/supervisor nodes (including selected native/ADK runtime, unified provider routing, run/trace IDs and selected runtime metadata), LLM/structured output/classification/summarization (prompts go through the shared context builder and untrusted-data boundaries), document/knowledge/website/product/product-image/hybrid retrieval/re-ranking, HTTP requests, REST/MCP tools, approved read-only database query templates, webhooks/n8n, WhatsApp/Instagram/Telegram/live-chat/email communication, capability-gated audio replies, and provider-confirmed booking query/reservation nodes.

`workflowapp.ExecutionStatus` (context-free, conservative) and `ExecutionStatusContext` (application-aware) report each of the 53 registry types as `executable`, `requires_integration` or `unsupported`; the admin Workflows UI uses the application-aware status and displays it. `ValidateExecutableContext` rejects publishing or importing workflows containing a non-executable enabled node, while `ValidateExecutable` remains available for callers without an application context. `send_email` executes through an enabled email gateway with explicit external-mutation and approval permissions and an idempotency-derived message ID. `send_audio` is executable only when `CHICHI_TTS_ENABLED=true`, live mode is on, TTS configuration is valid and a gateway explicitly declares `outbound_audio` (GOWA, Telegram, or GramRift with `allow_experimental_media`); otherwise it is `requires_integration` and rejected at publication. `booking_query`/`booking_reservation` require `CHICHI_BOOKING_ENABLED=true` and an enabled workspace booking provider. Nodes without a handler fail explicitly; there is no fake success path.

## Execution semantics

- Runs have IDs, optional idempotency keys, workspace/workflow/version, encrypted input/output/state, timestamps and expiry.
- Each node execution is persisted to an event log (`chichi_workflow_events`), a checkpoint (`chichi_workflow_checkpoints`) and run state. Events store redacted input/output by default.
- `parallel` fans out all `out` edges; `join` waits until every incoming edge is activated or skipped and merges upstream outputs.
- Only cycles through one `loop` node are supported; body nodes are reset each iteration. Limits (`max_steps`, `max_parallel`, `max_duration_ms`, `max_loop_iterations`, token/cost budgets where applicable) stop runaway execution.
- `human_approval`, `manual_input` and `customer_confirmation` return `waiting_approval`, persist an approval (`chichi_workflow_approvals`, expiring), and resume only with explicit approved/rejected decision by an authenticated actor. Expired approvals move to `expired`.
- Handler errors are retried only when classified retryable and within retry policy. Durable resume after a crash marks a persisted running node as failed/uncertain rather than replaying potential side effects. Side-effect handlers use the supplied idempotency key. Booking creation waits on the idempotency lock so concurrent retries return the same persisted reservation, and mutating provider outcomes that cannot be confirmed are non-retryable/unknown. Booking query/reservation nodes require explicit provider responses; availability does not reserve inventory, and a booking is never marked confirmed until the provider responds `confirmed`.
- When observability is enabled, the engine emits workspace-scoped spans for workflow, node, checkpoint, retry, resume and human-approval transitions, and node handlers reuse the same run/trace identifiers for nested agent, model and retrieval spans.

## Versioning, import/export and templates

- Publishing creates an immutable row in `chichi_workflow_versions` (encrypted definition + SHA-256 checksum, author, changelog) and activates it. Rollback switches `active_version` to an existing immutable version.
- `services/workflow.Export` emits deterministic `chichi.workflow.bundle/v1` JSON for 1-64 workflows, validates definitions and strips sensitive metadata. `Import` / `PreviewImport` validate schema, node registry, edges, secrets, duplicate IDs and executable status.
- 14 built-in templates (support, sales, lead qualification, product recommendation, booking, FAQ, follow-up, order status, retail, restaurant, hotel, clinic, education, professional services) use the exact same schema and validate on start.

## Admin/UI

- `/admin/workflows` (admin only, default workspace): list, template instantiation, JSON editor, node execution status, publish with expected version, immutable history, activate prior version, test run (dry-run option), pending approvals, recent runs, debugger (run status/checkpoint/redacted events), bundle import/export. When durable execution is disabled, the UI explains the limitation and hides run/debug/approval controls; cross-workspace workflow writes and foreign runs/approvals are rejected.
- Routes: `GET /admin/workflows`, `/detail`, `/run`, `/export`; `POST /admin/workflows`, `/run`, `/approvals`.
- Feature disabled: GET renders a disabled notice with no data; mutations return 404.

## Limits and remaining integration

- Communication nodes enforce `allow_external_mutations` and `require_approval` (plus a `human_approval` node for side-effect definitions); dry runs never send, and ambiguous/deferred delivery states are reported without automatic duplicate sends. HTTP/webhook nodes block non-public/SSRF targets and require HTTPS. Audio replies are generated in memory, size/MIME validated, delivered only through `outbound_audio`-capable gateways, and never log or persist audio content; provider timeout/generation errors before delivery may retry safely, while unknown delivery outcomes are non-retryable. No arbitrary code or SQL is accepted.
- Existing `/admin/automation` CRM rules and runs are unchanged and use a separate execution policy.
- Tests: `services/workflow/workflow_test.go` (validation, branching, parallel/join, retry, approval/expiry/rejection, loops/step limits, pause/resume, templates/import/export), `services/workflowapp/handlers_test.go` (bounded/trust-separated model prompts), `tests/feature/workflow_test.go` (migrations, immutable versions/rollback, restart durability, idempotency, encrypted checkpoints), `tests/feature/workflow_integration_test.go` (node execution status/validation, durable flag gate, Agent Studio/ADK provider execution, advanced retrieval, approval-gated idempotent email, automatic workflow/agent/retrieval traces), `tests/feature/workflow_isolation_test.go` (admin workspace isolation) and `tests/feature/booking_request_flow_test.go` (booking query/reservation lifecycle with approval and provider confirmation). Additional coverage: `tests/feature/audio_workflow_test.go` and `services/gateways/outbound_audio_test.go`.
