# Phase 3 verification, integration completion and readiness

This document records the independent Phase 3 audit of the working tree at
branch `main`, commit `52db24a`, with all Phase 1/2/3 changes intentionally
left uncommitted. No commit, branch, push, merge, deployment, production
credential or live customer message/payment operation was performed.

**Readiness classification: READY FOR CONTROLLED STAGING ACCEPTANCE.**
Core application paths are integrated and verified with automated tests on
SQLite, MySQL 8.4 and PostgreSQL 17. Live provider, gateway, payment,
retrieval and speech acceptance was not possible without authorized sandbox
credentials, so this is not a claim of production readiness or a limited
production pilot approval.

> **Phase 4 supersedes the ADK limitation in this historical Phase 3 record.**
> Phase 4 replaced the ADK adapter around ChiChi's shared executor with
> genuine native Google ADK Go `llmagent`/`runner.Run` orchestration,
> native ADK tools, `ModelAdapter` provider routing, encrypted ADK session
> persistence and explicit mixed-runtime delegation rejection. See
> [PHASE4_ARCHITECTURE_DECISIONS.md](PHASE4_ARCHITECTURE_DECISIONS.md) and
> [PHASE4_VERIFICATION.md](PHASE4_VERIFICATION.md) for the current
> implementation, verification matrix and readiness classification.

## 1. Integration verification matrix

Status values: VERIFIED (execution path + automated tests), PARTIALLY VERIFIED
(some path/limitation documented), NOT TESTABLE (requires external
infrastructure or credentials), NOT INTEGRATED.

| Subsystem | Actual entry point | Implementation | Real execution path | Authorization / workspace | Feature flag | Persistence | Automated tests | Status |
|---|---|---|---|---|---|---|---|---|
| Native runtime | Inbox/webchat/workflow/playground/evaluation via `agent.RunDetailed` | `services/agent/runtime/native`, `services/agent/agent.go` | Shared `runCore` executor | Agent tool allowlist; workspace-scoped retrieval/providers | `CHICHI_ADK_ENABLED` not required; native default | Encrypted message/session metadata | `services/agent/*`, `tests/feature/agent_integration_test.go` | VERIFIED |
| Google ADK runtime | Per-agent runtime `adk` through `agent.RunDetailed` | `services/agent/adk` | ADK runner owns session/events; injected executor runs shared ChiChi loop | Same permissions/tool registry; hashed workspace session IDs | `CHICHI_ADK_ENABLED`; optional `CHICHI_ADK_DEFAULT_RUNTIME` | Encrypted `chichi_adk_sessions` (capped 40 events) | `services/agent/adk/adk_test.go`, `TestAgentADKRuntimeSessionAndRestart` | PARTIALLY VERIFIED |
| Unified providers / router | `completeViaProviders`, workflow model nodes, copilot, rewriter | `services/agent/providers`, `services/agent/unified.go` | Real HTTP adapter with local fake HTTP servers; deterministic primary/fallback | Workspace-scoped registry/routes; encrypted keys redacted | `CHICHI_UNIFIED_PROVIDER_ENABLED`, `CHICHI_MODEL_FALLBACK_ENABLED` | `chichi_provider_configs`, `chichi_model_routes` | `services/agent/providers/provider_test.go`, feature fallback/isolation tests | VERIFIED locally; live providers NOT TESTABLE |
| Context builder | Native/ADK prompt, review, copilot, workflow AI nodes | `services/agent/context`, `prompt_context.go`, `review.go`, `crm/copilot.go`, `workflowapp` | Tool/retrieval/MCP/REST/DB outputs framed as untrusted with cumulative token budget | Trusted instructions separated from untrusted user/tool roles; delimiter escaping | No flag; `CHICHI_CONTEXT_BUDGET_TOKENS` optional | Bounded per turn, dropped counts in metadata | `context_test.go`, `prompt_context_test.go`, `workflowapp/handlers_test.go` | VERIFIED |
| Workflow Studio | `/admin/workflows`, save/publish/run/debug/approve/export/import | `services/workflow`, `services/workflowapp`, `handlers/admin/workflows.go` | 53 node types; typed handlers; approvals/checkpoints/idempotency | Admin only; default workspace enforced; cross-workspace definitions/runs denied | `CHICHI_WORKFLOW_STUDIO_ENABLED`; execution requires `CHICHI_WORKFLOW_DURABLE_ENABLED` | Encrypted runs/checkpoints/events/approvals/versions | `services/workflow/workflow_test.go`, `workflow_test.go`, `workflow_integration_test.go`, `workflow_isolation_test.go` | VERIFIED with fake/local integrations; live integrations NOT TESTABLE |
| Booking | Requests `Prepare`/`Apply`, workflow `booking_query`/`booking_reservation`, `/admin/booking` | `services/booking`, `services/requests`, `services/workflowapp/booking.go` | Provider availability -> explicit customer `CONFIRM` -> provider reservation; provider-confirmed status; recovery reconciles local reservation without provider call | Workspace-owned providers/reservations; scope and idempotency keys | `CHICHI_BOOKING_ENABLED`; optional `CHICHI_BOOKING_PROVIDER_ID` | Encrypted providers/reservations; encrypted request details | `services/booking/booking_test.go`, `booking_test.go`, `booking_request_flow_test.go` | VERIFIED with local HTTP provider; live provider NOT TESTABLE |
| Audio reply | Workflow `send_audio`; `/admin/audio` TTS/STT | `services/speech`, `services/gateways/outbound_audio.go`, `services/workflowapp/audio.go` | TTS synthesis -> MIME/size validation -> capability-gated gateway audio delivery; in-memory temp handling | Explicit `outbound_audio` gateway capability + live mode + approval permission | `CHICHI_TTS_ENABLED`; gateway `outbound_audio` config | Provider config encrypted; no audio persisted | `services/speech/speech_test.go`, `services/gateways/outbound_audio_test.go`, `audio_workflow_test.go` | VERIFIED with local TTS/GOWA HTTP + Telegram mock transport; live services NOT TESTABLE |
| Email gateway | Signed webhook + workflow `send_email` | `services/gateways/email.go`, `workflowapp.sendEmailNode` | Signature verification, allowlists, outbound JSON POST with derived idempotency key | Workspace-scoped gateway config; approval permission | `CHICHI_EMAIL_ENABLED`, `CHICHI_GO_LIVE` | Encrypted settings/messages | `services/gateways/email_test.go`, `email_test.go`, workflow email test | VERIFIED locally; live provider NOT TESTABLE |
| Telegram / WhatsApp / Instagram gateways | Signed webhooks, inbox queue, workflow outgoing nodes | `services/gateways` | Normalized inbound messages, allowlists, delivery state classification | Explicit allowlists; no `AllowAll` in live sandbox | `CHICHI_TELEGRAM_ENABLED`; GOWA/GramRift existing config | Encrypted inbox/gateway settings | Gateway tests + feature tests | VERIFIED locally; live gateways NOT TESTABLE |
| Website live chat | `/api/webchat/*`, widget | `services/webchat`, `handlers/webchat` | Origin allowlist, hashed tokens, encrypted messages, agent runtime replies, SSE | Origin/host-signed identity; workspace-scoped session | `CHICHI_WEB_CHAT_ENABLED` | `chichi_webchat_*` | `webchat_test.go` | VERIFIED locally |
| Advanced RAG / website knowledge | `/admin/retrieval`, agent retrieval, workflow retrieval nodes | `services/rag`, `services/knowledge`, `services/agent/advanced_rag.go` | Chunking, ACL/workspace filter, lexical/semantic/RRF hybrid, guarded rewrite, optional rerank, SSRF-safe crawl | Workspace + document ACL before scoring; website host allowlist | `CHICHI_ADVANCED_RAG_ENABLED`, `CHICHI_WEBSITE_KNOWLEDGE_ENABLED`, `CHICHI_RAG_*` | Encrypted `chichi_rag_*`, `chichi_website_*` | `services/rag/rag_test.go`, `knowledge_integration_test.go` | VERIFIED locally; live Voyage/crawler NOT TESTABLE |
| Visual search | Agent `find_similar_offerings`, workflow `product_image_search`, `/admin/retrieval` | `services/vector` | Preprocess/hashes -> exact/perceptual -> optional vector -> SQL-authoritative published verification; cache keys include workspace | Workspace/collection scoped local store; published SQL rows authoritative | `CHICHI_VISUAL_HASH_SEARCH_ENABLED`, `CHICHI_LOCAL_VECTOR_ENABLED`, `CHICHI_VISUAL_RERANKING_ENABLED` | Encrypted local vectors/cache, Qdrant adapter | `services/vector/vector_test.go`, `visual_search_test.go` | VERIFIED locally; live Voyage/Qdrant NOT TESTABLE; model benchmarks not executed |
| CRM / intelligence / Copilot | `/admin/crm`, `/admin/crm/advanced`, `/admin/crm/copilot` | `services/crm/*`, `handlers/admin/crm_intelligence.go`, `CRMAdvanced.tsx` | Typed fields, scoring/history/override, segments, pipelines, summaries, preferences, timeline, draft-only Copilot | Admin/support scope checks; workspace-scoped rows; Copilot draft never sends/mutates | `CHICHI_ADVANCED_CRM_ENABLED`, `CHICHI_AI_COPILOT_ENABLED` | Encrypted `chichi_crm_*`, `chichi_lead_scores` | `services/crm/advanced_test.go`, CRM feature tests | VERIFIED locally; live Copilot provider NOT TESTABLE |
| Payments | `/admin/payments`, Stripe webhook | `services/payments`, `handlers/payments` | Signature/clock skew/replay, amount/currency checks, idempotent link/refund | Workspace-scoped listing; explicit refund confirmation | `CHICHI_PAYMENT_ENABLED` | Encrypted payment/refund records | `services/payments/payments_test.go`, payments feature tests | VERIFIED locally; live Stripe NOT TESTABLE |
| MCP server / client tools | `POST /api/mcp`, `/admin/mcp`, agent/workflow tools | `services/mcpserver`, `services/integrations` | Hashed tokens, allowlisted read-only tools, JSON-RPC validation; custom tools schema/approval | Workspace-scoped tokens; approval gate for mutations | `CHICHI_MCP_SERVER_ENABLED` | Encrypted tool/action records | `mcp_server_test.go`, integrations tests | VERIFIED locally |
| Plugins | `/admin/plugins` | `services/integrations/plugins.go`, `handlers/admin/plugins.go` | Curated manifest preview/import, installation lifecycle, uninstall guards | Workspace-scoped installations; admin only; draft tools disabled | Existing plugin catalog path only | `chichi_plugin_installations` | `services/integrations/plugins_test.go`, `plugins_lifecycle_test.go` | VERIFIED locally |
| Observability / audit / evaluation | `/admin/observability`, `/admin/evaluations` | `services/observability`, agent/inbox/webchat/workflow instrumentation, `services/evaluation` | Automatic spans, encrypted details, redacted error/attributes, audit log, synthetic evaluations | Workspace-scoped queries; admin/support review checks | `CHICHI_OPENTELEMETRY_ENABLED`, `CHICHI_EVALUATION_ENABLED` | Encrypted traces/details/audits | `observability_test.go`, `automatic_observability_test.go`, `evaluation_test.go` | VERIFIED locally; live OTEL backend / model comparison NOT TESTABLE |
| Backup / restore | CLI `chichi:backup-*` | `services/backup`, `commands/backup.go` | SQLite `VACUUM INTO` archive, checksum/quick_check, restore to empty target | Explicit `RESTORE` confirmation; no overwrite | Existing CLI | SQLite archive | `services/backup/*` tests | VERIFIED locally for SQLite; non-SQLite uses native tools |

## 2. Phase 3 defects fixed

1. **Retrieved/tool/MCP/REST/database/delegation context was unbounded and
   unframed.** Tool results were appended raw to native dialogue messages;
   review and Copilot payloads used raw JSON/binary byte truncation. They now
   pass through the shared `agentcontext` builder with cumulative token
   budgeting, delimiter escaping and explicit placeholder preservation;
   workflow LLM/classification/structured-output prompts use the same policy.
   `answer_documents` is required to synthesize document evidence (`finish`
   cannot emit raw document text).
2. **Provider persistence was cross-workspace.** Added
   `ListStoredForWorkspace`, `LoadRegistryForWorkspace`,
   `ListRoutesForWorkspace`, `DeleteStoredForWorkspace`, and
   `DeleteRouteForWorkspace`; cross-workspace overwrite/route references now
   fail; application callers and admin provider/agent pages use the default
   workspace explicitly; runtime additionally rejects foreign providers/routes.
3. **Booking was standalone.** Requests now check provider availability before
   creating a confirmation draft, submit only after explicit customer
   `CONFIRM`, persist only provider-confirmed/pending responses, classify
   provider failures, recover persisted reservations without provider replay,
   and expose workflow `booking_query`/`booking_reservation` nodes with
   approval gating. Concurrent duplicate creation waits on the idempotency
   lock and returns the existing reservation.
4. **`send_audio` was permanently unavailable.** Added explicit
   `outbound_audio` gateway capability, WAV/MP3/Ogg validation and size
   limits, GOWA/GramRift payload reuse, Telegram `sendAudio`/`sendVoice`
   multipart delivery, provider TTS configuration reuse, approval/live-mode
   enforcement, publication readiness validation, redacted audit/traces and
   bounded in-memory audio handling.
5. **Observability could store secret-shaped values.** Added central
   `observability.RedactString`/`RedactValue` applied to trace errors,
   attributes and audit details; workflow error masking uses the same
   redactor. Trace context is propagated into request/booking calls via the
   observability context helper.
6. **Workflow administrative isolation and durable flag enforcement.** Admin
   workflow writes force/default the default workspace, foreign definitions
   and runs return 404/403, approvals are workspace-filtered, and workflow
   run/debug/approval/cancel require `CHICHI_WORKFLOW_DURABLE_ENABLED` in
   addition to Studio flag. The UI communicates the durable gate instead of
   showing dead controls.
7. **Visual embedding cache lacked workspace identity.** Cache keys now
   include workspace (optional for legacy callers, set by pipeline/search).

## 3. Feature flag matrix (all 22 default false)

| Feature flag | Default | Backend protection | Frontend protection | Execution protection / prerequisites | Rollback |
|---|---|---|---|---|---|
| `CHICHI_ADK_ENABLED` | false | `effectiveRuntime`, `ValidateStudioIntegrations`, ADK tests | Runtime selector hidden when off | Selecting `adk` fails closed; requires provider/route config | Revert agent runtime to native/empty; sessions remain encrypted |
| `CHICHI_ADK_DEFAULT_RUNTIME` | false | `effectiveRuntime` | Agent Studio description | Effective only when ADK enabled | Set false/restart; existing explicit agents unchanged |
| `CHICHI_UNIFIED_PROVIDER_ENABLED` | false | Provider store callers, runtime load, workflow/copilot/retrieval | `/admin/providers` disabled panel | Provider/route references rejected when off | Disable; legacy Agent Studio AI settings remain |
| `CHICHI_MODEL_FALLBACK_ENABLED` | false | Router route normalization in agent/workflow/copilot/rewriter | Provider route note | Fallbacks stripped unless enabled | Disable; primary route still used |
| `CHICHI_WORKFLOW_STUDIO_ENABLED` | false | Admin routes/UI, execution validation | Workflows disabled panel | No save/run/import/export when off | Disable; definitions/runs retained encrypted |
| `CHICHI_WORKFLOW_DURABLE_ENABLED` | false | Admin run/debug/approval/cancel + UI controls | Durable execution notice; run/debug/approval panels hidden | Run/resume/approval require both Studio + Durable flags | Disable; persisted runs remain readable in DB |
| `CHICHI_ADVANCED_RAG_ENABLED` | false | Agent retrieval, knowledge sync, workflow retrieval, admin API | Retrieval page shows rollout config | Shadow default; primary only explicit; legacy stays source | Disable; legacy index and files untouched |
| `CHICHI_WEBSITE_KNOWLEDGE_ENABLED` | false | Crawl/sync/schedule, workflow website node, admin API | Retrieval page source controls gated | Requires Advanced RAG for ingest/query | Disable; existing source rows remain |
| `CHICHI_VISUAL_HASH_SEARCH_ENABLED` | false | Agent/workflow visual search, catalog attach/index, admin | Retrieval visual controls | Requires image embedder/store for vector path; exact hashes local | Disable; legacy Voyage/Qdrant untouched |
| `CHICHI_LOCAL_VECTOR_ENABLED` | false | `NewConfiguredVisualPipeline`, admin index | Visual indexing readiness | Optional local encrypted vector store; Qdrant remains alternative | Disable; local vectors retained |
| `CHICHI_VISUAL_RERANKING_ENABLED` | false | Visual pipeline rerank flag | Retrieval config display | Only affects visual candidate reranking | Disable; deterministic order restored |
| `CHICHI_TELEGRAM_ENABLED` | false | Webhook handler, gateway save, workflow status | Telegram config/save blocked when off | Requires explicit allowlist, secret, live mode | Disable; webhook returns 404 |
| `CHICHI_WEB_CHAT_ENABLED` | false | Webchat handlers, workflow live-chat node/status | Webchat page/status | Requires exact origin allowlist; host identity optional | Disable; existing conversations retained encrypted |
| `CHICHI_EMAIL_ENABLED` | false | Webhook, gateway save, workflow email/status | Email config blocked when off | Requires gateway, allowlist, live mode; attachments rejected | Disable; settings retained encrypted |
| `CHICHI_TTS_ENABLED` | false | Admin audio, workflow `send_audio`/status | Audio disabled panel/hint | Requires configured TTS + live mode + outbound_audio gateway | Disable; audio endpoint returns 404 |
| `CHICHI_ADVANCED_CRM_ENABLED` | false | CRM advanced handler/service/UI props | CRM advanced controls hidden | Admin config/support contact actions; scope checks | Disable; typed data retained encrypted |
| `CHICHI_AI_COPILOT_ENABLED` | false | CRM Copilot endpoint/service | Copilot panel hidden | Requires Advanced CRM + configured provider; draft only | Disable; no customer sends/mutations occur |
| `CHICHI_MCP_SERVER_ENABLED` | false | `/api/mcp`, `/admin/mcp` | MCP disabled page | Token/allowlist read-only tools only | Disable; endpoint 404; tokens hashed retained |
| `CHICHI_PAYMENT_ENABLED` | false | Admin payments + Stripe webhook | Payments disabled page | Requires Stripe secret/webhook secret; explicit refund confirmation | Disable; stored payment records retained |
| `CHICHI_BOOKING_ENABLED` | false | Admin booking, requests, workflow booking nodes | Booking disabled page | Requires configured enabled booking provider; request flow fails without provider | Disable; reservations/providers retained encrypted |
| `CHICHI_EVALUATION_ENABLED` | false | Evaluations admin/service | Evaluations disabled page | Real runs require explicit `RUN` confirmation and Agent Studio agent | Disable; datasets/runs retained |
| `CHICHI_OPENTELEMETRY_ENABLED` | false | Agent/inbox/webchat/workflow/requests trace emission | Observability page disabled | Trace failure never breaks core execution | Disable; encrypted trace history retained |

## 4. Database verification

Disposable isolated containers were used only for tests; production databases
were never contacted.

| Engine | Version | Fresh migration | Upgrade migration | Feature suite | Command result |
|---|---|---|---|---|---|
| SQLite | embedded Go driver | passed | passed | passed | `go test -count=1 ./...` succeeded |
| MySQL | 8.4.13 | passed | passed (baseline + staged pending batches + idempotent replay + legacy row preservation) | passed | `CHICHI_TEST_DATABASE_URL='mysql://root@127.0.0.1:13306/chichi' go test -count=1 ./database/migrations` and `./tests/feature` both succeeded |
| PostgreSQL | 17.12 (pgvector/pgvector:pg17) | passed | passed | passed | `CHICHI_TEST_DATABASE_URL='postgres://postgres:***@127.0.0.1:15432/chichi?sslmode=disable' go test -count=1 ./database/migrations` and `./tests/feature` both succeeded |
| Oracle | n/a | not run | not run | not run | NOT VERIFIED — no Oracle infrastructure |
| SQL Server | n/a | not run | not run | not run | NOT VERIFIED — no SQL Server infrastructure |

All new schema changes are additive migrations registered in
`database/migrations/migrations.go`; no historical migration was rewritten.

## 5. Test and build results

| Test / check | Command | Result | Notes |
|---|---|---|---|
| Go full suite (SQLite) | `go test -count=1 ./...` | PASS | Includes new context, booking, audio, workspace isolation, concurrency, redaction tests |
| Go vet | `go vet ./...` | PASS | No output |
| Go race | `go test -race ...` | NOT RUN | Environment has no C/C++ compiler (`gcc` missing, `CGO_ENABLED=0`); documented limitation |
| MySQL migrations | `$env:CHICHI_TEST_DATABASE_URL='mysql://...'; go test -count=1 ./database/migrations` | PASS | Fresh + upgrade + replay |
| MySQL feature suite | same URL, `go test -count=1 ./tests/feature` | PASS | Full feature package |
| PostgreSQL migrations | `$env:CHICHI_TEST_DATABASE_URL='postgres://...'; go test -count=1 ./database/migrations` | PASS | Fresh + upgrade + replay |
| PostgreSQL feature suite | same URL, `go test -count=1 ./tests/feature` | PASS | Full feature package |
| Frontend typecheck | `npm run types:check` | PASS | `tsc --noEmit` |
| Frontend build | `npm run build` | PASS | Vite Plus build succeeded |
| Frontend check | `npm run check` | FAIL (pre-existing formatting) | 32 files reported by Vite Plus formatter, including existing Phase 1/2 pages/components and configs; not auto-formatted to avoid unrelated broad diffs |
| Diff whitespace | `git diff --check` | PASS | No whitespace errors |

## 6. Live-service verification boundary

No live external calls were made. The following require authorized sandbox
acceptance and are **NOT VERIFIED** with live services:

- OpenAI/Gemini/OpenRouter/Ollama/custom production providers and model fallback.
- GOWA WhatsApp, GramRift Instagram, Telegram Bot API, email provider, and
  website live-chat production origins.
- Voyage text/image embeddings, Qdrant production collection, website crawl
  targets, and any SigLIP/DINOv3/Marqo or other model benchmarks.
- Stripe payment links/webhooks/refunds and booking provider APIs.
- Google ADK live-provider end-to-end runs and speech TTS/STT vendors.

## 7. Known limitations and remaining work

1. **ADK execution depth**: the ADK adapter owns the ADK runner, event stream
   and encrypted DB session lifecycle, while the injected executor runs
   ChiChi's shared model/tool loop. `ModelAdapter` exists and is unit-tested,
   but the top-level `runAgent` loop is not yet reimplemented as an
   ADK `LlmAgent` with native ADK tool callbacks. Mixed-runtime delegation
   (parent and delegate explicitly selecting different runtimes) executes the
   delegate inside the parent runtime adapter; no silent runtime substitution
   occurs for top-level, workflow, inbox or webchat selections. ADK session
   storage caps persisted events at 40 and striped `temp:` state; it is not a
   replacement for workflow-level durable checkpoints.
2. **Audio scope**: `send_audio` works only on gateways with explicit
   `outbound_audio` support (GOWA, Telegram, or GramRift with
   `allow_experimental_media`). Email, generic and website live-chat gateways
   reject audio rather than faking success. Free-form agent replies do not
   automatically synthesize audio; audio replies are executed by workflow
   nodes (and operator `/admin/audio`).
3. **External delivery semantics**: workflow and booking operations use local
   idempotency guards/keys and send provider idempotency headers where
   supported. External systems that ignore idempotency keys cannot be
   guaranteed exactly-once; ambiguous mutation outcomes are treated as
   non-retryable/unknown for staff reconciliation.
4. **Race detector unavailable**: `go test -race` requires CGO and a local C
   compiler, neither available in this environment. Targeted concurrency
   tests (booking duplicate creation, workflow parallel/loop limits, parallel
   advisory budget) ran normally.
5. **Oracle and SQL Server** database connectors remain untested live; only
   SQLite/MySQL/PostgreSQL internal storage was validated.
6. **Formatting check**: `npm run check` reports pre-existing formatting drift
   across 32 Phase 1/2 files and configuration files. Phase 3 did not
   broad-format unrelated files. Run `vp check --fix` only in an authorized
   formatting-only change.
7. **Operational choices for owner**: root license selection
   (`docs/LICENSE_DECISION.md`), CI/CD restoration (still paused), live
   credentials/sandbox accounts, and any production rollout approval remain
   with the owner.

## 8. Staging rollout, acceptance and rollback

1. Back up database, APP_KEY, `.env`, gateway configuration and storage;
   verify restore on a disposable copy.
2. Deploy the binary/source with all new flags false and
   `CHICHI_GO_LIVE=false`. Run `migrate`; confirm additive tables and existing
   data. Run `go test`, `go vet`, `npm run types:check`, `npm run build`.
3. Enable in order: unified providers and a test route
   (`CHICHI_UNIFIED_PROVIDER_ENABLED=true`) -> native runtime validation ->
   optional ADK for one test agent (`CHICHI_ADK_ENABLED=true`) -> webchat/email/
   Telegram/booking/payments/speech in isolated allowlisted sandboxes ->
   workflow Studio + durable execution on test definitions ->
   advanced RAG in `shadow` then `primary` -> visual hash search in `shadow`
   then `primary` -> observability/evaluations -> CRM/Copilot -> plugins.
4. Keep all allowlists explicit and `AllowAll=false`; use disposable databases
   and fake/local endpoints for first acceptance.
5. Rollback by disabling the relevant flag(s), restarting all processes, and
   leaving additive tables/encrypted records in place; legacy Agent Studio,
   requests, CRM automation, inbox, Voyage/Qdrant and RAG paths remain
   available. For data emergencies restore from backup to a new empty target
   and audit before pointing production at it.
