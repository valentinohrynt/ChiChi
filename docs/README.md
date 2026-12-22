# ChiChi documentation

**Connect conversations. Simplify workflows.**

ChiChi is a self-hosted messaging integration platform that connects conversations and simplifies workflows through secure APIs and webhooks.

All current installation and runtime instructions target the root Laravel Go application. Historical PHP behavior is in Git history, not an active runtime.

| Guide | Topic |
|---|---|
| [Brand identity](../assets/branding/README.md) | Logo variants, palette tokens, typography and usage |
| [Installation](INSTALLATION.md) | Build, Docker, upgrade |
| [Configuration](CONFIGURATION.md) | Environment, provider, credentials |
| [Architecture](ARCHITECTURE.md) | Go runtime and modules |
| [Agent Studio](AGENT_STUDIO.md) | Multi-agent and RAG |
| [Platform](PLATFORM.md) | CRM, tools, automation and analytics |
| [Gateways](GATEWAYS.md) | GOWA, GramRift and generic |
| [GOWA](GOWA.md) / [GramRift](GRAMRIFT.md) | Setup |
| [Business](BUSINESS.md) / [Catalog](CATALOG.md) / [Requests](REQUESTS.md) | Commerce |
| [Database connections](DATABASE_CONNECTIONS.md) | Internal and external DB |
| [Workspaces](GO_WORKSPACES.md) / [Plugin SDK](PLUGIN_SDK.md) | Extension and isolation |
| [Operations](OPERATIONS.md) / [Troubleshooting](TROUBLESHOOTING.md) | Runtime support |
| [Production deployment](PRODUCTION_DEPLOYMENT.md) | TLS/reverse proxy, supervision, upgrades and rollback |
| [Backup and disaster recovery](BACKUP_AND_DISASTER_RECOVERY.md) | SQLite/native MySQL/PostgreSQL backup, restore, retention |
| [Operations and monitoring](OPERATIONS_AND_MONITORING.md) | Structured logs, health/readiness, monitoring and alerting |
| [Controlled pilot runbook](CONTROLLED_PILOT_RUNBOOK.md) | Bounded pilot scope, prerequisites, rollback, stop conditions |
| [Migration](LARAVEL_GO_MIGRATION.md) | Existing installations |
| [Local testing](LOCAL_TESTING.md) / [Status](PLATFORM_STATUS.md) | Acceptance and remaining limits |
| [Platform audit](PLATFORM_AUDIT.md) | Baseline inventory, feature classifications and remaining work |
| [AI runtime](AI_RUNTIME.md) | Sole Google ADK Go runtime, providers/fallback, context and structured output |
| [Workflow Studio](WORKFLOWS.md) | Schema, nodes, validation, durable engine, templates and admin UI |
| [Advanced RAG & visual search](ADVANCED_RAG_VISUAL.md) | Chunking, hybrid retrieval, website sources, image hashes/cache/vector stores |
| [Operations evolution](OPERATIONS_EVOLUTION.md) | Feature flags, Telegram, web chat, MCP server, payments, booking, audio, observability/evaluation, backup |
| [Phase 3 verification](PHASE3_VERIFICATION.md) | Independent audit, integration matrix, feature-flag matrix, database results, readiness and rollback |
| [Phase 4 architecture decisions](PHASE4_ARCHITECTURE_DECISIONS.md) | Native ADK orchestration, isolated deployment, tokenizer-aware context and opt-in flags |
| [Phase 4 verification](PHASE4_VERIFICATION.md) | Current audit matrix, native ADK evidence, deployment isolation, staging profiles, tests and readiness limits |

See also [messaging](MESSAGING.md), [memory](MEMORY.md), [social](SOCIAL.md), [capabilities](CAPABILITIES.md) and [workspace operations](WORKSPACE.md). GitHub Actions remain paused.
