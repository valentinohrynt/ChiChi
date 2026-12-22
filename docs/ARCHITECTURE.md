# Architecture
ChiChi is one Laravel Go application with HTTP, chatbot queue, catalog queue and scheduler supervised by the same executable. React/Inertia pages and assets are built separately then embedded.

| Component | Source |
|---|---|
| Entrypoint, supervisor, workspace manager | main.go, runtime.go, workspaces.go, workspace_manager.go |
| Framework wiring, routes and migrations | bootstrap/app.go, routes/, database/migrations/ |
| Signed gateway contracts and delivery | services/gateways/, handlers/webhooks/ |
| Inbox, conversation lifecycle, memory and recovery | services/inbox/ |
| Agent tools, provider calls, RAG and orchestration | services/agent/ |
| Catalog, external data and vector search | services/catalog/, services/datasource/, services/vector/ |
| Integration tools, OAuth, MCP and plugins | services/integrations/ |
| CRM, ACL, automation, campaigns and analytics | services/crm/, services/operators/, services/automation/, services/campaigns/, services/analytics/ |
| Business requests and social review | services/requests/, services/social/ |
| Unified AI runtime, providers, context and orchestration | services/agent/runtime/, services/agent/providers/, services/agent/adk/, services/agent/context/, services/agent/structured/ |
| Workflow Studio, retrieval, visual search and observability | services/workflow/, services/workflowapp/, services/knowledge/, services/rag/, services/vector/, services/observability/, services/evaluation/ |
| Channels, speech, payments and booking | services/gateways/, services/webchat/, services/speech/, services/payments/, services/booking/ |
| Dashboard and frontend | handlers/admin/, resources/js/ |

Workspaces isolate data using independent processes, databases, keys and configuration. External mutation requires explicit approval and ambiguous execution is not blindly retried. See PLATFORM_STATUS.md for boundaries and LOCAL_TESTING.md for acceptance. The former PHP application is retained in Git history only.

## Phase 3 integration hardening

- Context construction: `services/agent/context` now bounds and trust-frames not only history/customer input but also every tool/retrieval/REST/MCP/database/delegation result, reviewer payload, CRM Copilot context and workflow LLM/classification/structured prompt. Embedded delimiter markers are escaped and truncation preserves complete blocks; raw document results cannot bypass synthesis via `finish`.
- Provider isolation: workspace-owned `chichi_provider_configs` and `chichi_model_routes` are accessed through workspace-scoped loaders; cross-workspace overwrites, references and admin writes fail closed. Admin console manages the default workspace.
- Booking and audio: provider-confirmed booking is wired into business request confirmation (`Prepare` availability -> explicit `CONFIRM` -> provider reservation) and workflow `booking_query`/`booking_reservation` nodes, with idempotency locking/recovery. Workflow `send_audio` is enabled only for explicit `outbound_audio`-capable gateways with valid TTS and live mode; unsupported gateways reject safely.
- Workflow/admin isolation: workflow execution/debug/approval/cancel require both Studio and durable flags; workflow writes/runs/approvals are workspace-checked; application-aware node status gates publication.
- Observability: central trace/audit redaction removes credential-shaped values while preserving correlation IDs across inbox, workflow, agent/model/tool/retrieval, booking confirmation and audio delivery.

See [PHASE3_VERIFICATION.md](PHASE3_VERIFICATION.md) for the full verification matrix, database results and remaining limitations.

## Phase 4 architecture decisions

Three mandatory decisions shape the current implementation; full details are
in [PHASE4_ARCHITECTURE_DECISIONS.md](PHASE4_ARCHITECTURE_DECISIONS.md).

1. **Google ADK is the sole agent runtime.** `services/agent/adk` builds a real
   ADK `llmagent` and executes it through `runner.Run`; ADK owns the
   model/tool loop. `ModelAdapter` connects the existing provider
   registry/router, native tools implement ADK tool interfaces backed by
   existing ChiChi services, encrypted `DBSessionService` persists sessions,
   and delegation/parallel advice use bounded ADK child runs. There is no
   legacy shared executor, runtime selector or fallback. Legacy runtime values
   normalize to Google ADK.
2. **Isolated deployments.** One installation per customer/workspace remains
   the deployment model: independent process/workers, DB, `APP_KEY`, storage,
   provider/gateway credentials, vector collection, cache/session namespace,
   deployment ID and backups. No shared-table multi-tenancy is used.
   Workspace creation rejects roots beneath a Go module so a parent `.env`
   cannot leak through framework root discovery.
3. **Tokenizer-aware context.** `services/agent/tokenizer` resolves
   provider/model policies, uses registered exact counters where supplied and
   otherwise applies explicit model-family heuristics or conservative
   fallback with safety margins, response/tool reserves and strict payload
   caps. Native, ADK and workflow model paths share `agentcontext.ForModel`
   and the same untrusted-data trust boundaries.

All agents execute through Google ADK; model providers remain configurable and
provider-neutral through ADK model adapters. Existing provider, inbox, CRM,
workflow, RAG, Voyage/Qdrant, gateway, booking, payment, audio and plugin
behavior remains backward-compatible. Live external acceptance remains
unverified without authorized sandbox credentials.
