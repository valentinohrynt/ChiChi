# Platform audit and implementation status (December 2026)

> **ADK-only note:** Google ADK for Go is now the sole agent runtime. Historical
> references below to native/ADK runtime selection, `CHICHI_ADK_*` flags or
> mixed-runtime behavior are superseded. See [AI_RUNTIME.md](AI_RUNTIME.md).

This document records the Phase 0 repository audit and the integration status after the production-wiring phase. The source tree, not prior documentation, was treated as the source of truth.

## Phase 3 addendum (current working tree)

The Phase 3 independent audit is recorded in
[PHASE3_VERIFICATION.md](PHASE3_VERIFICATION.md). It was performed against the
current dirty working tree (Phase 1/2/3 changes remain uncommitted on `main` at
`52db24a`), not the clean Phase 0 baseline below. Phase 3 verified the core
paths, fixed the remaining cumulative context-budget/trust, provider
workspace-isolation, booking/request/workflow, audio capability, redaction,
workflow durable-flag and workspace-isolation gaps, and re-ran the full test
suite on SQLite, MySQL 8.4.13 and PostgreSQL 17. Live external providers,
gateways, payments, speech and retrieval vendors remain NOT VERIFIED without
authorized sandbox credentials.

## Phase 4 addendum (current working tree)

Phase 4 is recorded in
[PHASE4_ARCHITECTURE_DECISIONS.md](PHASE4_ARCHITECTURE_DECISIONS.md) and
[PHASE4_VERIFICATION.md](PHASE4_VERIFICATION.md). It supersedes the Phase 3
ADK-execution limitation: ADK-selected agents now execute through Google ADK
Go `v1.11.0` native `llmagent`/`runner.Run` orchestration, an ADK `model.LLM`
adapter backed by the unified provider registry/router, native ADK tool
interfaces backed by existing ChiChi services, bounded native ADK delegation
and parallel advisory runs, encrypted `chichi_adk_sessions` persistence and
the shared tokenizer-aware context builder. The legacy shared executor remains
the native default and is not used for ADK-selected agents.

Phase 4 also extended the isolated-deployment model with deployment-specific
configuration (`CHICHI_DEPLOYMENT_ID`, cache/session namespace, Qdrant
collection, database/key/storage isolation) and a guard rejecting workspace
roots beneath a Go module so framework `.env` discovery cannot load a parent
installation's secrets. Automated verification covered SQLite, disposable
MySQL 8.4.13 and PostgreSQL 17.12, plus a two-process workspace provisioning
exercise. Live provider, gateway, payment, booking, speech, OCR, Voyage and
Qdrant acceptance remains NOT VERIFIED without authorized sandbox
credentials/infrastructure. The `npm run check` formatting warning and lack
of a CGO compiler for `go test -race` remain documented environment limits.

## Baseline inspected

- Branch/commit at Phase 0 audit start: `main`, `52db24a` ("Add opt-in bounded independent queue worker restart"), clean working tree at that time. The current Phase 3 working tree intentionally contains uncommitted Phase 1/2/3 changes.
- Runtime: single Go binary (`main.go`, `bootstrap/app.go`) using Go 1.27 and `go.laravel.com v0.3.0`; Inertia v3 + React 19 + TypeScript + Tailwind v4 built by Vite Plus.
- State: one isolated workspace per installation/database/storage/APP_KEY. Services are wired in `services/services.go`; migrations are additive in `database/migrations/migrations.go`.
- Existing boundaries preserved: WhatsApp via GOWA, Instagram via GramRift, generic gateways, SQLite/MySQL/PostgreSQL/other database connectors, encrypted settings, Agent Studio revisions, document RAG (lexical/semantic/hybrid), Voyage/Qdrant visual catalog search, CRM, automation graph, campaigns, analytics/finance, plugins, loopback workspace manager, trusted-proxy SSO.
- Baseline verification before changes: `npm ci`, `npm run types:check` passed; `go.sum` needed missing SQL driver entries and `services/integrations/discovery_test.go` expected scalar enum constraints to remain scalar (fixed in the prior implementation phase).

## Feature inventory after integration

Classifications: **EXISTING** (unchanged/reused), **EXTENSION** (existing subsystem extended), **NEW** (new implementation), **INTEGRATED** (connected to production execution paths behind a default-off flag).

| Area | Classification | Source / entry point | Notes and compatibility |
|---|---|---|---|
| Workspace isolation, auth, RBAC, settings, inbox, gateways | EXISTING | `bootstrap/`, `handlers/`, `services/gateways`, `services/inbox`, `services/operators` | Preserved; new tables carry `workspace` and encrypted payloads. New admin routes enforce role checks. |
| Agent Studio and runtime selection | EXTENSION / INTEGRATED | `services/agent/studio*.go`, `services/agent/runtime_exec.go`, `handlers/admin/agents.go`, `resources/js/pages/Agents.tsx` | Per-agent `runtime`, `provider_id` and `route_id` validated before save/publish. Native remains default; ADK requires its flag. Inbox, webchat, workflow and playground/evaluation calls go through `agent.RunDetailed`. |
| Feature flags | NEW | `services/services.go`, `.env.example` | 22 flags default false including `CHICHI_BOOKING_ENABLED`; read through `config.Env` and enforced in handlers/services. |
| Shared runtime contract | NEW / INTEGRATED | `services/agent/runtime/`, `services/agent/runtime/native/` | `Runtime` interface, statuses, run/trace IDs, limits, deadline/cancel/budget handling used by native and ADK adapters. |
| Google ADK for Go `v1.11.0` | NEW / INTEGRATED | `services/agent/adk/`, `services/agent/adk_runtime.go`, `services/agent/adk_tools.go` | Native `llmagent.New` + `runner.Run` owns the model/tool loop; `ModelAdapter` implements ADK `model.LLM` over the unified provider registry/router; native ADK tools call existing ChiChi services with policy checks; `DBSessionService` persists encrypted workspace-scoped sessions (40-event bound). Selected per agent or via explicit default flag; mixed-runtime delegation is rejected. |
| Unified model providers and routing | NEW / INTEGRATED | `services/agent/providers/`, `services/agent/unified.go`, `handlers/admin/providers.go`, `resources/js/pages/Providers.tsx` | OpenAI, Gemini, OpenRouter, Ollama and custom OpenAI-compatible endpoints; capability metadata; encrypted/redacted config; bounded retries/fallback for retryable failures only; budget/cost tracking; used by agent runtime, workflows, context/copilot and provider tests. |
| Context engineering | NEW / INTEGRATED | `services/agent/context/`, `services/agent/tokenizer/`, `services/agent/prompt_context.go` | Provider/model-aware tokenizer registry with exact-counter registration and conservative Unicode/JSON-aware fallback; shared `ForModel` response/tool/safety-margin reserves, bounded history/retrieval/tool/binary payloads, priority/dedupe/compression and untrusted-data boundaries; used by native, ADK, review, workflow and Copilot paths. |
| Structured output | NEW / INTEGRATED | `services/agent/structured/` | Bounded JSON Schema validator (required/properties/items/enum/combinators/local refs/constraints); used by workflow LLM/classification/structured nodes, provider adapters and CRM copilot. |
| Workflow Studio | NEW / INTEGRATED | `services/workflow/`, `services/workflowapp/`, `handlers/admin/workflows.go`, `resources/js/pages/Workflows.tsx` | Versioned `chichi.workflow/v1`, 53 typed node specs, validation, bounded execution, durable checkpoints/approvals, versioning/rollback, templates, import/export, debugger. `workflowapp.Register` wires AI/retrieval/integration/communication nodes; `ExecutionStatus`/`ValidateExecutable` gate publish. `send_email` approval-gated; `send_audio` requires integration. |
| Advanced RAG and website knowledge | NEW / INTEGRATED | `services/rag/`, `services/knowledge/`, `services/agent/advanced_rag.go`, `handlers/admin/retrieval.go`, `resources/js/pages/Retrieval.tsx` | Structure-aware chunking, metadata/ACL filtering, BM25+semantic RRF hybrid, guarded rewrite, conditional reranking, embedding registry, encrypted chunks, bounded SSRF-safe website crawler with incremental sync/removal and scheduler. Legacy path default; `shadow`/`primary` rollout with comparison traces and `/admin/retrieval` management. |
| Visual search evolution | NEW / INTEGRATED | `services/vector/visual.go`, `pipeline.go`, `runtime.go`, `store.go`, `cache.go`, `qdrant_store.go`, `services/vector/vector.go` | Preprocessing/EXIF, SHA-256/normalized SHA/pHash/dHash, embedding cache, local encrypted store + Qdrant adapter, Voyage multimodal embedder, SQL-authoritative verification, shadow/primary rollout for agent/workflow image retrieval and CLI/admin indexing. Legacy Voyage/Qdrant remains default while flag off. |
| CRM and customer intelligence | EXTENSION / NEW / INTEGRATED | `services/crm/advanced.go`, `store_advanced.go`, `intelligence.go`, `copilot.go`, `handlers/admin/crm_intelligence.go`, `resources/js/components/CRMAdvanced.tsx`, `Platform.tsx` | Typed custom fields/values, deterministic lead scoring/history/override, saved segments, configurable pipelines/transitions, source-linked summaries with staleness, consent-gated preferences, customer timeline, draft-only AI Copilot. All wired into the existing CRM UI/API behind flags. |
| Telegram channel | EXTENSION / INTEGRATED | `services/gateways/telegram.go`, `handlers/webhooks`, `resources/js/components/GatewayEditor.tsx` | Signed webhook secret verification, allowlisted numeric IDs, media validation/download, normalization into existing inbox, outbound delivery states. |
| Email channel | NEW / INTEGRATED | `services/gateways/email.go`, `handlers/webhooks/webhooks.go`, `GatewayEditor.tsx` | HMAC-signed normalized email webhook, sender/recipient allowlists, thread/quote mapping, dedupe into existing inbox, outbound provider POST with bearer auth/idempotency and delivery-state classification. Text-only attachments explicitly rejected. |
| Website live chat | NEW / INTEGRATED | `services/webchat/`, `handlers/webchat/`, `routes/webhooks.go` | Origin allowlist, hashed resumable tokens, anonymous/host-signed identity, encrypted messages/attachments, handoff state, polling + bounded SSE, embeddable widget. Webchat replies use the agent runtime and record automatic gateway/agent spans. |
| Speech STT/TTS | NEW / INTEGRATED | `services/speech/`, `handlers/admin/audio.go`, `resources/js/pages/Audio.tsx` | Provider-neutral STT/TTS contracts with OpenAI-compatible/local HTTP adapters; operator-triggered synthesis and bounded multipart transcription behind `CHICHI_TTS_ENABLED`; typed upload binding, validation, audit. |
| Booking providers | NEW / INTEGRATED | `services/booking/`, `handlers/admin/booking.go`, `resources/js/pages/Booking.tsx`, `database/migrations/booking.go` | Provider-neutral availability/reserve/cancel/reschedule contract, bounded HTTPS/local HTTP adapter, encrypted provider registry with optimistic revisions, idempotent provider-confirmed reservations, admin API/UI and audit. Feature-flagged. |
| Payments | NEW / INTEGRATED | `services/payments/`, `handlers/payments/`, `handlers/admin/payments.go`, `resources/js/pages/Payments.tsx` | Idempotent links/state/refunds, Stripe adapter, verified signed webhook with replay/amount/currency checks, workspace-scoped listing, admin actions requiring explicit refund confirmation and audit. Redirects never mark paid. |
| MCP server and client tools | NEW / INTEGRATED | `services/mcpserver/`, `handlers/mcp/`, `handlers/admin/mcp.go`, `services/integrations/` | Token-hashed workspace-scoped allowlisted read-only MCP server (`/api/mcp`, admin UI). Existing MCP client supports discovery, schema-checked draft actions, stateless/handshake HTTP + SSE and host-allowlisted stdio. |
| Plugins | EXTENSION / INTEGRATED | `services/integrations/plugins.go`, `handlers/admin/plugins.go`, `resources/js/pages/Plugins.tsx`, `database/migrations/plugin_installations.go` | Declarative catalog/manifest preview/import (disabled draft), installation records with manifest hash/version, enable/disable/uninstall lifecycle, agent-assignment and pending-action guards, workspace isolation, audit events. No executable/remote installation. |
| Observability and audit | NEW / INTEGRATED | `services/observability/`, `services/agent/observability.go`, `services/inbox/observability.go`, `services/workflowapp/observer.go`, `handlers/admin/observability.go`, `resources/js/pages/Observability.tsx` | Automatic workspace-scoped spans for inbox, webchat, workflow/node/checkpoint/retry/resume/approval, runtime, agent, model, tool, delegation and retrieval paths; encrypted details, reported-vs-estimated cost, percentiles, resources, allowlisted breakdowns, audited admin mutations. |
| Evaluation | NEW / INTEGRATED | `services/evaluation/`, `handlers/admin/evaluations.go`, `resources/js/pages/Evaluations.tsx` | Versioned datasets, deterministic scoring/regression, synthetic built-ins, real Agent Studio runs behind confirmation, operator quality reviews; no automatic training. |
| Backup and restore | NEW | `services/backup/`, `commands/backup.go` | SQLite `VACUUM INTO` archive with manifest/SHA-256, checksum+quick_check restore to new/empty directory. Non-SQLite uses native DB backup tools. |
| REST tools, database connectors, social/campaigns/analytics/finance | EXISTING / EXTENSION | `services/integrations/`, `services/datasource/`, `services/social/`, `services/campaigns/`, `services/analytics/` | Preserved; REST/MCP approvals, OAuth, MySQL/MariaDB/TiDB/PostgreSQL/SQLite/REST/Oracle/SQL Server connectors, campaigns, analytics and finance remain available. Oracle/SQL Server live server validation still pending. |

## Architecture map

- **Communication**: gateways (GOWA, GramRift, generic, Telegram, email), web chat and the inbox share the existing conversation/gateway contracts; no second inbox was created.
- **AI runtime**: `services/agent/runtime.Runtime` is the shared contract. Native and ADK adapters share run metadata, limits and traces; `agent.RunDetailed` is used by inbox, webchat, workflow agent/supervisor nodes, playground and evaluations. Unified providers sit beneath both; context builder constructs bounded prompts.
- **Workflow**: definitions compile to a validated graph; the engine persists runs/checkpoints/events/approvals through `Store` (`MemoryStore` for tests, `DBStore` encrypted at rest). `workflowapp` injects real application handlers and an observability observer; missing handlers fail explicitly.
- **Retrieval/visual**: RAG, website crawler, visual pipeline and embedding cache are independent adapters over SQL/vector/cache interfaces; legacy document/Qdrant paths remain available and DB product rows remain authoritative.
- **Business intelligence**: CRM, payments, booking, speech and Copilot reuse existing services and add additive encrypted tables, with workspace scoping and RBAC throughout.
- **Persistence**: additive tables are grouped by migration (`platform_v2`, `workflow`, `visual_search`, `crm_advanced`, `observability`, `evaluation`, `webchat`, `mcp_server`, `payments`, `advanced_rag`, `crm_intelligence`, `booking`, `plugin_installations`). Sensitive payloads use `crypt.EncryptString` (APP_KEY) and secrets are redacted from views.

## Verification and remaining risks

1. Phase 4 local verification: `go test -count=1 ./...`, `go vet ./...`, `npm run types:check`, `npm run build`, `git diff --check` passed. The full feature suite and fresh/upgrade migration tests also passed against disposable MySQL 8.4.13 and PostgreSQL 17.12 containers via `CHICHI_TEST_DATABASE_URL`; isolated workspace provisioning passed for two deployments. `npm run check` reports formatting drift in 32 files; `go test -race` could not run because CGO/gcc is unavailable.
2. Live provider, gateway, email, Voyage/Qdrant, Stripe, booking, website crawl and voice flows require authorized sandbox credentials; tests use local fakes/mock transports. No live credentials were invented or exercised.
3. Oracle and SQL Server business connectors and non-SQLite portable backup remain outside the tested matrix; verify against real servers before use. Internal application storage supports SQLite, MySQL/MariaDB and PostgreSQL.
4. Phase 4 replaced the shared-executor ADK wrapper with native ADK `llmagent`/`runner.Run` orchestration, native ADK tools and model routing; explicit mixed-runtime delegation is rejected. ADK streaming is unsupported by the configured provider adapters and is rejected rather than simulated. ADK session persistence is not a workflow-level checkpoint engine; uncertain external side effects are not automatically replayed on resume. `send_audio` remains capability-gated to GOWA/Telegram/GramRift-with-experimental-media workflows; free-form agent auto-audio is not implemented and email/generic/live-chat audio is rejected.
5. Remaining product decisions: root license selection (`LICENSE_DECISION.md`), full plugin marketplace/hosted distribution, optional model benchmarks (SigLIP/DINOv3/Marqo) and live sandbox credentials require owner approval or external infrastructure.
6. CI/CD remains paused per repository policy; run the documented build/test commands and manual acceptance before release.
