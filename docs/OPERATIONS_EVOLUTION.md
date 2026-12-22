# Operations, channels, security and rollout

## Feature flags

Every new capability flag defaults to `false` in `.env.example` and `services.FeatureFlags` (20 flags). Google ADK for Go is a mandatory core capability, not a feature flag:

- AI: `CHICHI_UNIFIED_PROVIDER_ENABLED`, `CHICHI_MODEL_FALLBACK_ENABLED`
- Workflow: `CHICHI_WORKFLOW_STUDIO_ENABLED`, `CHICHI_WORKFLOW_DURABLE_ENABLED`
- Retrieval/visual: `CHICHI_ADVANCED_RAG_ENABLED`, `CHICHI_WEBSITE_KNOWLEDGE_ENABLED`, `CHICHI_VISUAL_HASH_SEARCH_ENABLED`, `CHICHI_LOCAL_VECTOR_ENABLED`, `CHICHI_VISUAL_RERANKING_ENABLED`
- Channels: `CHICHI_TELEGRAM_ENABLED`, `CHICHI_WEB_CHAT_ENABLED`, `CHICHI_EMAIL_ENABLED`, `CHICHI_TTS_ENABLED`
- Business: `CHICHI_ADVANCED_CRM_ENABLED`, `CHICHI_AI_COPILOT_ENABLED`, `CHICHI_MCP_SERVER_ENABLED`, `CHICHI_PAYMENT_ENABLED`, `CHICHI_BOOKING_ENABLED`
- Observability/evaluation: `CHICHI_EVALUATION_ENABLED`, `CHICHI_OPENTELEMETRY_ENABLED`

Dependency ordering: workflow run/debug/approval/cancel require both
`CHICHI_WORKFLOW_STUDIO_ENABLED` and `CHICHI_WORKFLOW_DURABLE_ENABLED`; agent
execution always runs through Google ADK and requires a valid configured
model or provider/route;
advanced RAG requires compatible embedding configuration before `primary`
mode; visual search requires an embedder/store for vector candidates while
exact hashes remain local; `send_audio` requires valid TTS plus live mode and
an `outbound_audio`-capable gateway; booking nodes require a configured
workspace booking provider; email/TTS/payments require their respective
feature flags and credentials. A dependent flag enabled without prerequisites
fails closed or remains `requires_integration`.

Activation procedure: back up first, keep live messaging off, set only the required flags and related env keys, restart all processes, verify routes/migrations in a sandbox, then enable live gradually. Rollback: disable the flag(s) and restart; additive tables/configurations remain compatible with legacy paths.

## Isolated deployment and staging preparation

- Each customer deployment must have its own directory, `.env`, database,
  `APP_KEY`, storage volume, provider/gateway credentials, cache/session
  namespace, vector collection, worker group, logs/traces and backup
  destination. Do not point two deployments at the same database, storage
  root, `.env` or encryption key.
- Keep workspace roots outside the source/Go-module tree. `workspace create`
  rejects directories beneath any ancestor `go.mod` because the framework
  locates `.env` by walking upward for the module root. A built binary in a
  dedicated deployment directory or the OS user-config workspace root is the
  supported layout.
- `workspace create NAME --port PORT` generates a private `.env` with unique
  admin credentials, `CHICHI_DEPLOYMENT_ID`, `CACHE_PREFIX`,
  `SESSION_COOKIE` and `QDRANT_COLLECTION`, then runs `key:generate` and
  `migrate` in an isolated filtered child environment. Live messaging remains
  disabled. Review the generated `.env` and back it up privately before
  enabling any flag.
- Provisioning sequence: create deployment directory/volume and DB -> generate
  unique credentials/key -> configure `.env` and private gateway file ->
  `migrate` -> create admin/operators -> configure storage/backups/monitoring
  -> start server and workers -> verify health -> enable flags in dependency
  order in staging -> complete authorized sandbox acceptance -> owner
  authorization before production.
- Backups are deployment-specific. SQLite deployments can use
  `chichi:backup-create` (consistent snapshot plus `.env` and `storage/app`,
  checksummed manifest) and `chichi:backup-restore` into a new offline
  directory with explicit `RESTORE` confirmation. MySQL/PostgreSQL/SQL Server/
  Oracle deployments use native database backup/restore with their credentials
  and encryption-key backup. Never regenerate `APP_KEY` for an existing data
  set.
- Staging profiles: **A** core ChiChi with SQLite/dedicated DB + inbox/CRM/
  RAG/workflows with local fakes and deterministic ADK provider adapters;
  **B** Google ADK integration profile with real ADK runner, deterministic
  fake model, native tools/session persistence and provider routing; **C**
  integration staging with dedicated MySQL/PostgreSQL and authorized sandbox
  provider/gateway/booking/payment/TTS/RAG credentials. Do not claim profile C
  accepted without external evidence.

## Unified providers, ADK runtime and context

- Set `CHICHI_UNIFIED_PROVIDER_ENABLED=true` and configure providers/routes at `/admin/providers` (OpenAI, Gemini, OpenRouter, Ollama, custom OpenAI-compatible). Credentials are encrypted at rest and never returned; blank keys are retained only when type and base URL are unchanged.
- Provider capabilities advertise only implemented features: streaming and
  audio input are unsupported; API modes are type-specific and validated.
  Fallback attempts occur only for retryable failures (timeout, unavailable,
  429, 5xx); cancellation, invalid credentials/request, permission, refusal,
  invalid output/tool arguments and business/validation errors never fall
  back.
- Google ADK for Go is the sole agent runtime. Every agent executes through
  native ADK `llmagent` + `runner.Run`: ADK owns the model/tool loop, native
  ADK tools call existing ChiChi services, `ModelAdapter` uses the workspace
  provider/router, and encrypted `chichi_adk_sessions` persists events.
  Obsolete `CHICHI_ADK_ENABLED` / `CHICHI_ADK_DEFAULT_RUNTIME` values are
  ignored safely. Legacy `runtime` / `default_runtime` values normalize to ADK;
  unknown values fail validation. There is no native executor, runtime selector
  or runtime fallback.
- Inbox processing, webchat, workflow agent/supervisor nodes, playground,
  evaluations and parallel advice use `agent.RunDetailed`, honoring unified
  provider/route selection, read-only mode, fallback policy and automatic
  traces. CRM Copilot, workflow LLM/classification/structured-output nodes and
  knowledge query rewriting are single-shot non-agent model operations through
  the shared provider adapter; they do not create another agent runtime.
- `CHICHI_CONTEXT_BUDGET_TOKENS` (1000–200000, default 12000) sets the
  configured budget. `services/agent/tokenizer` resolves a provider/model
  tokenizer policy: built-in options are labelled heuristic/conservative,
  exact counters can be registered with verified limits, and unknown models
  use a conservative 32,000 effective cap with a 20% margin. Response tokens,
  tool-call tokens and safety margin are reserved; per-item/tool/retrieved/
  binary payloads are bounded. ADK, workflow model nodes, reviewers, CRM
  Copilot, provider query rewriting and workflow prompts use the shared
  context builder with untrusted-data isolation; raw document results cannot
  be emitted via `finish`.
- Provider configs and model routes are workspace-owned. Cross-workspace provider overwrites, route references and admin writes are rejected; runtime resolves only the caller workspace's providers/routes.
- New installations set `CHICHI_DEPLOYMENT_ID`, `CACHE_PREFIX` and
  `SESSION_COOKIE` per deployment. These are isolation identifiers, not feature
  flags, and are never inherited by workspace child processes.

## Telegram

- Configure in `/admin` -> Gateway connections (or private gateway JSON) with type `telegram`, bot account label, Bot API token, 32+ character webhook secret token and explicit numeric user-ID allowlist. Keep `CHICHI_GO_LIVE=false` until sandbox acceptance.
- Set Telegram webhook to `https://<host>/api/webhooks/<connection-id>` with `secret_token` equal to the configured secret. The handler validates `X-Telegram-Bot-Api-Secret-Token` in constant time, accepts private direct user messages only, ignores bots/groups/channels/unsupported media, downloads image/PDF/audio via Bot API with bounded size and path checks, and enqueues into the existing inbox.
- Outbound `sendMessage` confirms only `ok:true` with a positive `message_id`; 429 maps to `delivery_deferred`, 4xx to `delivery_rejected`, transport/5xx/ambiguous results to `delivery_unknown`. Oversized >4096-rune messages are rejected rather than truncated.

## Email gateway

- Flag: `CHICHI_EMAIL_ENABLED=true`. Configure an `email` connection in Gateway connections with the provider inbox address (`account`), provider API URL, bearer token or `none`, 32+ character webhook secret and explicit email allowlist.
- Signed provider webhooks go to `POST /api/webhooks/<connection-id>` with `X-Hub-Signature-256` HMAC-SHA256 over the raw body. Sender/recipient are normalized and checked against the allowlist before enqueueing into the existing inbox; duplicates are deduplicated. Subject/body are mapped into the conversation and reject oversized payloads.
- Outbound replies POST normalized JSON to the provider send path with bearer auth where configured, an idempotency key derived from the inbound message ID, and honest delivery states (`sent`, `delivery_rejected`, `delivery_deferred`, `delivery_unknown`). Attachments are intentionally rejected by the current email gateway contract.

## Website live chat

- Flag: `CHICHI_WEB_CHAT_ENABLED=true`; configure `CHICHI_WEB_CHAT_ORIGINS` (comma-separated exact HTTPS origins, localhost HTTP allowed for development) and optional `CHICHI_WEB_CHAT_IDENTITY_SECRET` (32+ chars for host-signed authenticated visitors).
- Widget: `<script src="https://<host>/widget/chichi-webchat.js" data-api="https://<host>" data-title="Chat with us" defer></script>`.
- API: `POST /api/webchat/session`, `POST|GET /api/webchat/messages`, `GET /api/webchat/stream` (bounded SSE via fetch streaming). All require an exact allowlisted `Origin`; bearer session tokens are hashed at rest and stored by the widget for reconnection.
- Authenticated visitors: host backend computes `HMAC-SHA256(secret, subject+"|"+visitor_id)` base64url and supplies `data-subject`/`data-signature`. Messages/attachments are encrypted and validated; operator handoff sets `human_pending`. Replies run through the selected agent runtime and emit gateway/agent traces when observability is enabled.

## Voice and audio

- Flag: `CHICHI_TTS_ENABLED=true` enables `/admin/audio` and its endpoints:
  - `GET /admin/audio` - operator page showing TTS/STT readiness/config errors.
  - `POST /admin/audio/tts` - syntheses text via configured TTS (base64 audio returned only to the operator page, not stored).
  - `POST /admin/audio/transcribe` - multipart audio file up to 10 MiB through configured STT.
- Configuration: `CHICHI_TTS_API_KEY`, `CHICHI_TTS_BASE_URL`, `CHICHI_TTS_MODEL`, `CHICHI_TTS_VOICE`, `CHICHI_TTS_FORMAT`, `CHICHI_TTS_LOCAL`; `CHICHI_STT_API_KEY` (or legacy `CHICHI_TRANSCRIPTION_API_KEY`), `CHICHI_STT_BASE_URL`, `CHICHI_STT_MODEL`, `CHICHI_STT_LOCAL`. Local endpoints may omit an API key when `*_LOCAL=true`.
- Text-only messaging is unaffected. Automated workflow audio replies (`send_audio`) are executed only when `CHICHI_TTS_ENABLED=true`, `CHICHI_GO_LIVE=true`, TTS configuration is valid, and a configured gateway explicitly declares `outbound_audio: true` (GOWA, Telegram, or GramRift with `allow_experimental_media`). Unsupported gateways (email, generic, live chat) fail safely and are marked `requires_integration`; generated audio is validated for MIME/size, delivered in bounded memory, not logged/persisted, and audited without content.

## MCP server

- Flag: `CHICHI_MCP_SERVER_ENABLED=true`; endpoint `POST /api/mcp` (JSON-RPC 2.0, protocol 2025-11-25 or 2026-07-28). Admin token page `/admin/mcp`.
- Tokens are `chichi_mcp_...`, stored as SHA-256 only, shown once, optionally expiring, tool-allowlisted, default 60 req/min/token. Only read-only tools `catalog_search`, `knowledge_search`, `workflow_run_status` exist; no administrative/mutation tools.
- Clients authenticate with `Authorization: Bearer <token>`; initialize -> `notifications/initialized` -> `tools/list` -> `tools/call`. Tool arguments validate against JSON Schema before execution and audit events are written for calls/denials/rate limits.

## Payments administration

- Flag: `CHICHI_PAYMENT_ENABLED=true`; configure `CHICHI_STRIPE_API_KEY` (or `CHICHI_PAYMENT_API_KEY`), optional `CHICHI_STRIPE_BASE_URL`, and `CHICHI_STRIPE_WEBHOOK_SECRET` (16+ chars).
- Webhook route: `POST /api/payments/stripe/webhook`. Signature (`t=...,v1=...`) verified against raw bytes with bounded clock skew before parsing; replay-protected by unique event ID; checkout is marked paid only when provider status/payment status and amount/currency match the recorded link. Browser redirect URLs are never treated as proof of payment.
- Admin page `/admin/payments`: creates provider links idempotently, syncs provider-reported state, lists workspace links/refunds, and performs refunds only with explicit `REFUND` confirmation and provider-verified paid state. Refund/link/state actions are audit logged.

## Booking providers

- Flag: `CHICHI_BOOKING_ENABLED=true`; admin page `/admin/booking` and `POST /admin/booking` actions. Provider configurations (HTTPS base URL, optional API key, timeout, enabled) are encrypted and redacted. Optimistic revisions prevent concurrent overwrites.
- Actions: `provider_save`, `availability`, `reserve`, `cancel`, `reschedule`. Reservation requests require an idempotency key and are persisted encrypted; status is `pending` or `confirmed` only from the external provider response, never from local optimism. Duplicate keys with identical parameters return the stored reservation without a second provider call; different parameters are rejected.
- Business request flow: when booking integration is enabled, `Prepare` checks provider availability before creating a confirmation review (presenting actual returned slots; unavailable requests create no draft). Customer `CONFIRM <code>` submits the reservation only after explicit confirmation; provider `confirmed` is required to report confirmed, `pending` reports pending confirmation, provider rejection reports rejected, and ambiguous outcomes are `unknown` for staff reconciliation. Interrupted requests with a persisted reservation are reconciled from local state without replaying the provider call. Set optional `CHICHI_BOOKING_PROVIDER_ID` when multiple providers exist.
- Workflow nodes: `booking_query` (`availability`/`get`) and approval-gated `booking_reservation` (`create`/`cancel`/`reschedule`) reuse the same provider service. Publication requires booking enabled and a configured workspace provider; unknown mutation outcomes are non-retryable, while transient availability errors may retry.
- Workspace isolation is enforced on providers and reservations; lifecycle mutations are audit logged.

## Advanced RAG, website knowledge and visual search

- Enable `CHICHI_ADVANCED_RAG_ENABLED=true` and choose `CHICHI_ADVANCED_RAG_MODE=shadow` (default; compare with legacy and keep legacy results) or `primary` (use validated advanced results with legacy fallback). Configure embeddings with `CHICHI_EMBEDDING_PROVIDER_ID`/`CHICHI_EMBEDDING_MODEL`/`CHICHI_EMBEDDING_DIMENSIONS`/`CHICHI_EMBEDDING_REVISION` or legacy `VOYAGE_API_KEY`/`CHICHI_EMBEDDING_MODEL`; optional `CHICHI_RAG_RERANK_ENABLED`, `CHICHI_RAG_REWRITE_ENABLED`.
- `/admin/retrieval` (admin/catalog roles) mirrors legacy documents into the advanced index (`backfill`), manages allowlisted HTTPS website sources (save/sync/delete), and displays embedding/rollout configuration. The scheduler entry `chichi-knowledge-websites` runs at most one due crawl per tick when website knowledge is enabled.
- Visual search: enable `CHICHI_VISUAL_HASH_SEARCH_ENABLED=true`, optionally `CHICHI_LOCAL_VECTOR_ENABLED=true` and/or existing Voyage/Qdrant configuration (`CHICHI_VECTOR_ENABLED`, `VOYAGE_API_KEY`, `QDRANT_URL`), and `CHICHI_VISUAL_RERANKING_ENABLED=true`. `CHICHI_VISUAL_MODE=shadow` (default) compares while keeping legacy results; `primary` selects validated visual results with legacy fallback. `/admin/retrieval` can trigger bounded visual catalog indexing.
- Legacy document tables, encrypted vectors and Qdrant collections are never deleted by rollout. Disable flags for rollback.

## CRM intelligence and copilot

- Enable `CHICHI_ADVANCED_CRM_ENABLED=true` for custom field definitions/values, lead scoring rules/history/manual override, saved segments, configurable pipelines/transitions, source-linked conversation summaries, consent-gated preferences and customer timeline in the existing CRM screen and `/admin/crm/advanced` API.
- Enable `CHICHI_AI_COPILOT_ENABLED=true` (with unified providers/route configured) for `/admin/crm/copilot`. The Copilot returns a draft reply, intent, suggested actions, verified published product references and knowledge sources. It never sends messages or mutates contact data automatically.
- Preferences require explicit consent and optional source message validation; summaries track source message IDs and become stale when newer messages arrive.

## Plugins

- `/admin/plugins` lists the curated catalog, previews strict JSON manifests, and imports reviewed tools as disabled local drafts. Manifests reject credentials, enabled tools, catalog queries and stdio endpoints.
- Imported plugin tools are recorded in `chichi_plugin_installations` with plugin version/manifest hash. Operators enable/disable them through `/admin/plugins/action`; uninstall requires explicit `UNINSTALL` confirmation, a disabled tool, no pending/executing tool actions and no Agent Studio assignment. All lifecycle mutations are audit logged. No plugin binaries or arbitrary scripts run in the process.

## Observability and evaluation

- Enable `CHICHI_OPENTELEMETRY_ENABLED=true` for `/admin/observability`: encrypted execution traces, reported-vs-estimated cost, P50/P95/P99, throughput, allowlisted breakdowns, lightweight process resources and append-only audit logs.
- Automatic spans are emitted from inbox processing, webchat, workflow engine/node/checkpoint/retry/resume/approval, agent runtime, model calls, tool calls, delegation, retrieval comparisons and booking request confirmation. Sensitive error values and sensitive-key attributes are redacted centrally (`observability.RedactString`/`RedactValue`); raw credentials and unrestricted customer data are not stored in trace attributes or audit details.
- Enable `CHICHI_EVALUATION_ENABLED=true` for `/admin/evaluations`: synthetic built-in and custom persisted datasets, real Agent Studio runs with explicit confirmation, deterministic scoring/regression reports and operator quality reviews. No automatic training/fine-tuning occurs.

## Backup and restore

```powershell
.\chichi.exe chichi:backup-create
.\chichi.exe chichi:backup-create --output D:\backups\chichi
# Stop all processes, set CHICHI_GO_LIVE=false, then:
.\chichi.exe chichi:backup-restore --archive D:\backups\chichi\chichi-backup-YYYYMMDD-HHMMSS.tar.gz --target D:\restore\new-workspace --confirm-restore RESTORE
```

- Archives contain `database/chichi.sqlite` (consistent `VACUUM INTO` snapshot for SQLite), optional `.env` (contains secrets including APP_KEY), and `storage/app` regular files (symlinks ignored), plus a SHA-256 manifest. Files are mode 0600. Store archives as confidential secrets.
- Restore never overwrites an existing installation: target must be new/empty, every entry is path/size/symlink checked, SHA-256 and gzip CRC verified, SQLite `quick_check` must pass, explicit `RESTORE` confirmation is required. Point `APP_BASE_PATH` at the verified directory after review; never regenerate APP_KEY for restored data.
- Non-SQLite installations must use database-native backup/restore; the portable command rejects other drivers by design.

## Database validation and operations

- Additive migrations were validated on fresh and staged-upgrade databases for SQLite, MySQL 8.4.13 and PostgreSQL 17 (pgvector image) using the `tests/feature` and `database/migrations` suites. The migration test applies baseline migrations, inserts representative legacy rows, applies the new migrations in batches, verifies legacy data preservation/new tables and confirms idempotent replay. The full feature suite also passed against both MySQL 8.4.13 and PostgreSQL 17 in isolated disposable containers. `go test -race` could not run because the environment lacks CGO/gcc; targeted concurrency tests ran without the race detector.
- Use `CHICHI_TEST_DATABASE_URL` with a disposable server to run the same suites against MySQL/PostgreSQL, e.g. `mysql://root@127.0.0.1:3306/chichi` or `postgres://postgres@127.0.0.1:5432/chichi?sslmode=disable`. Never point tests at production databases.
- Oracle and SQL Server business connectors and the portable backup command were not live-validated in this environment; verify against disposable servers before production use.

## Security and deployment notes

- New tables are additive and store sensitive JSON with `crypt.EncryptString` (APP_KEY). Secrets are redacted from list responses and debug events.
- Keep `CHICHI_GO_LIVE=false`, flags off, and a private `.env` with `APP_KEY` during upgrades. Do not expose `/api/mcp`, webchat, payment/email webhooks or admin routes without HTTPS/reverse proxy protections and rate limits. See [PRODUCTION_DEPLOYMENT.md](PRODUCTION_DEPLOYMENT.md), [BACKUP_AND_DISASTER_RECOVERY.md](BACKUP_AND_DISASTER_RECOVERY.md), [OPERATIONS_AND_MONITORING.md](OPERATIONS_AND_MONITORING.md) and [CONTROLLED_PILOT_RUNBOOK.md](CONTROLLED_PILOT_RUNBOOK.md) for the production baseline, native MySQL/PostgreSQL backup procedures, structured logging/readiness contract, bounded session retention and pilot prerequisites.
- Application-level rate limits cover admin authentication failures, admin routes, WebChat session/message/stream endpoints, and MCP HTTP requests via the shared cache store; webhook providers are protected by signature verification, allowlists/deduplication and proxy-level policies that preserve legitimate retry windows. Production requires a shared cache/session/queue store (`database` or equivalent), not memory/sync.
- CI/CD remains paused. Run `go test -count=1 ./...`, `go vet ./...`, `npm run types:check`, `npm run build`, `git diff --check`, migration tests on disposable engines, and authorized sandbox credential checks before release.
