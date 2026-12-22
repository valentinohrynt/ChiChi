# ChiChi platform modules
## 02 — Dynamic tools
/admin/tools defines fixed public HTTPS GET with typed scalar arguments and explicit public response allowlist; approved catalog lookup by exact SKU; POST and stateless MCP actions requiring administrator approval. Assign tools in /admin/agents. Credentials are encrypted and not sent to the model. No arbitrary SQL, URL or code. Never configure GET with side effects or private data. POST/MCP drafts require original message delivery, current revision, agent grant, current gateway authorization and a delivered reply containing the draft reference. Unknown results are never replayed; HTTP success is not proof of business outcome. MCP supports explicit administrator discovery (tools/list), schema-checked draft creation, 2026-07-28 stateless or 2025-11-25 handshake HTTP with bounded JSON/SSE responses. External actions still require approval. Explicit OAuth PKCE/client credentials and refresh are supported; host-allowlisted stdio is optional. See PLATFORM_STATUS.md. n8n integration uses approved HTTPS webhook.

## 03 — CRM
/admin/crm lists conversation scopes, names, encrypted notes, labels, pipeline stage, operator and agent assignment. Verified links are manual; explicitly consented facts may be shared, not raw history or permissions. Agent assignment takes precedence over sticky routing. Optional contact ACL and team assignment are available. Viewer read-only; agent override is administrator-only. Erasure clears CRM metadata and requires unresolved tool actions to be reviewed.

## 04 — Automation
/admin/automation has sequential editor or draggable acyclic graph canvas with yes/no conditions; the outer trigger filters are ANDed. Incoming, confirmed-delivery and UTC daily sweep; conditions gateway, media (incoming only), stage, label. Actions set/remove labels, stage, assign operator/agent, or hold incoming messages. Idempotent ledger and existing scheduler; no arbitrary code or unreviewed external mutation; bounded branching, cron and approval drafts are supported. Consent-based campaigns are separate and disabled by default. A disabled operator assignment marks the automation run failed without applying its actions; repair or disable the rule.

## 05 — Analytics
/admin/analytics reports 7/30/90-day messages, confirmed delivery, distinct conversations, provider tokens and latency, agent/channel counts, requests, tool execution, automation and current pipeline. Enter known token rates for local USD estimate, not invoice. CSAT is calculated from one-time customer rating links issued after delivered replies; no AI-generated ratings. Pipeline history records actual local stage transitions, including distinct contacts entering Customer by gateway. This is CRM-stage attribution, not verified revenue or causal marketing attribution.

## 06 — Workspaces
Independent process groups sharing a binary, separate database/storage/APP_KEY/credentials. See GO_WORKSPACES.md. An administrator workspace directory links isolated dashboards (independent login). Local GUI provisioning is available; not shared-database tenancy or central remote provisioning.

## 07 — Ecosystem
See PLUGIN_SDK.md, examples, contributor guide and security policy. Root license is a release gate for the owner, see LICENSE_DECISION.md. Do not advertise formal open-source licensing until selected.

## Acceptance
Run CI and database smoke tests, verify separate workspace credentials and data. Live GOWA/GramRift, provider, Voyage, tool endpoints and production DB contracts require authorized sandbox testing. Never migrate PHP database directly or rekey existing data.

CI provisions two independent workspaces and runs chichi:platform-smoke against each fresh database. Never execute the smoke command on a real installation.

## Extended main
See [PLATFORM_STATUS.md](PLATFORM_STATUS.md) for current implementation boundaries and [MANUAL_TESTING.md](MANUAL_TESTING.md) for Windows acceptance. CI remains paused; local tests, build, vet and frontend checks pass, and feature/migration suites were verified on disposable SQLite, MySQL and PostgreSQL. Additional integrated modules include per-agent native/ADK runtime and unified providers, context budgeting, Workflow Studio handlers, advanced RAG/website knowledge and visual search rollout, CRM intelligence/Copilot, email/Telegram/webchat channels, voice TTS/STT, payments and booking administration, plugin lifecycle, and automatic observability/evaluation. Existing isolated-instance architecture remains unchanged.

## Phase 3 production acceptance
See [PHASE3_VERIFICATION.md](PHASE3_VERIFICATION.md) for the independent audit, integration matrix, feature-flag matrix, database results and readiness classification (READY FOR CONTROLLED STAGING ACCEPTANCE, pending authorized live-provider/gateway acceptance). Context tool-output boundaries, workspace-scoped providers, provider-confirmed booking in requests/workflows, capability-gated workflow audio replies, durable-flag enforcement, workspace-isolated workflow admin and redacted observability were completed in Phase 3.

## Phase 4 ADK runtime, isolated deployment and tokenizer-aware context
See [PHASE4_ARCHITECTURE_DECISIONS.md](PHASE4_ARCHITECTURE_DECISIONS.md) and [PHASE4_VERIFICATION.md](PHASE4_VERIFICATION.md). Google ADK for Go `llmagent`/`runner.Run` orchestration and native ADK tools backed by existing ChiChi services are now the sole agent runtime; there is no legacy shared executor, runtime selector or runtime fallback. Legacy `runtime` values normalize to Google ADK and obsolete `CHICHI_ADK_ENABLED`/`CHICHI_ADK_DEFAULT_RUNTIME` flags are ignored. Isolated per-customer/workspace deployments use independent processes, databases, keys, storage, credentials, namespaces, workers and backups, and workspace roots beneath a Go module are rejected. Context construction resolves provider/model tokenizer policies with conservative fallback, safety margins, response/tool reserves and strict payload ceilings shared by ADK, workflow and Copilot paths. Feature flags remain opt-in for optional modules; Google ADK is always on. Local automated verification passes on SQLite, isolated MySQL 8.4.13 and PostgreSQL 17.12; live external-provider/gateway/payment/booking/speech acceptance remains NOT VERIFIED without authorized sandbox credentials.
