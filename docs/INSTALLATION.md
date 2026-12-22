# Installation and daily operation

All AI agents execute through Google ADK for Go. ADK is a mandatory core runtime, not an optional feature flag; obsolete `CHICHI_ADK_ENABLED` / `CHICHI_ADK_DEFAULT_RUNTIME` values are ignored safely.

ChiChi separates **technical installation** from **daily business operation**. A technical administrator prepares the deployment and external services once; a business operator can then run the assistant in Simple Mode without editing `.env`, using a CLI, running migrations, restarting services or reading server logs.

## Who does what

| Responsibility | Technical administrator | Business operator (Simple Mode) |
|---|---|---|
| Server/Go/Node runtime, database, APP_KEY | Yes | No |
| `.env` credentials, live-mode switch, backups, upgrades | Yes | No |
| Installing external gateways (GOWA, GramRift, email provider) | Yes | No — guided setup explains when this is required |
| Provider/model/feature flags, advanced routing, MCP, RAG | Yes (Advanced Mode) | No |
| Business profile, assistant personality, capabilities | Initial setup | Yes |
| Products/services, business knowledge, documents | Optional support | Yes |
| Messaging channel credentials and allowlists | Advanced editor available | Guided channel form |
| Conversations, customers, reports, automations, employees | Optional support | Yes |
| Enabling live customer messaging (`CHICHI_GO_LIVE`) | Yes | Handoff message explains what is required |

Simple Mode never exposes `.env` values or infrastructure secrets. When a task needs a technical administrator, the interface explains what is required instead of pretending the action was completed.

## Build and install

Build from the repository root. See [README](../README.md) for Windows commands and [manual acceptance](LOCAL_TESTING.md) for test steps. Go 1.27+ and a Node version permitted by package.json are required for source builds. No PHP, Composer, or separate Node server is needed at runtime.

On Linux/macOS:

1. `npm ci`
2. `npm run build`
3. `go build -o chichi .`
4. `./chichi init`
5. `./chichi key:generate` (new installations only — never regenerate an existing key)
6. Configure private `.env`
7. `./chichi migrate`
8. `./chichi start`

The default URL is `http://127.0.0.1:8081/admin`. Keep live flags off initially. For a disposable installation use SQLite; for production verify the selected database driver.

Docker from root: `docker compose build`; prepare a private `.env` with a unique `APP_KEY` and admin credentials; `docker compose run --rm chichi migrate`; `docker compose up -d`. The container runs in container mode, publishes the app on `127.0.0.1:8081` and the webhook gate on `127.0.0.1:8082`, and mounts `./storage` so Docker and native runs can share the same data directory (stop one mode before starting the other). Never regenerate existing keys. See [isolated workspaces](GO_WORKSPACES.md) for multiple instances.

## Installation readiness checks

Before handing ChiChi to a business operator, verify:

- `chichi:config-check` reports no fatal errors (and review any warnings); production startup also runs critical preflight checks.
- `/up` and `/api/health/live` respond (liveness); `/api/health/ready` responds ready (database reachability).
- `/api/version` responds (engine version).
- The database is reachable and `chichi migrate` completed.
- `APP_KEY` is set and backed up; the database is backed up using the native/SQLite procedure in [BACKUP_AND_DISASTER_RECOVERY.md](BACKUP_AND_DISASTER_RECOVERY.md).
- Administrator credentials are set (password 16+ characters, non-placeholder) and stored privately.
- TLS/reverse proxy, firewall, trusted proxies, structured JSON logs and monitoring alerts are configured per [PRODUCTION_DEPLOYMENT.md](PRODUCTION_DEPLOYMENT.md) and [OPERATIONS_AND_MONITORING.md](OPERATIONS_AND_MONITORING.md).
- Required external gateways are installed, paired and reachable separately from ChiChi:
  - WhatsApp: [GOWA setup](GOWA.md)
  - Instagram: [GramRift setup](GRAMRIFT.md)
  - Email: see [OPERATIONS_EVOLUTION.md](OPERATIONS_EVOLUTION.md#email-gateway)
  - Telegram: create a bot with BotFather; ChiChi uses the fixed official Bot API.
  - Website chat: set `CHICHI_WEB_CHAT_ENABLED=true`, `CHICHI_WEB_CHAT_ORIGINS` and (when ready for live visitors) `CHICHI_GO_LIVE=true` in `.env`, then restart.
- Optional document preparation (embedding) provider is configured if the business needs uploaded-document retrieval.
- `CHICHI_GO_LIVE` remains `false` until sandbox acceptance and sender allowlists are verified.

Application health (`/up`) does not prove AI provider availability, gateway reachability or channel verification. Simple Mode shows these separately: AI service connection, channel verification, assistant readiness and live-mode state.

## Daily operation

Open `/admin`. Simple Mode is the default experience. The business operator can:

- See whether the assistant is available and what needs attention.
- Connect supported channels through guided forms and run non-destructive connection tests where the gateway supports them.
- Manage the assistant, products/services, business knowledge, customers, inbox, automation templates and reports.
- Add employee accounts and assign roles.

Switching to Advanced Mode is available to administrators and preserves the complete technical control surface. Mode selection is a presentation preference only and never changes authorization.

## Backups and upgrades

Back up the database and `.env`/`APP_KEY` before upgrades. Stop workers, rebuild, run migrations and restart. Do not copy `.env` or gateway credentials between unrelated deployments. For controlled key rotation see [CONFIGURATION.md](CONFIGURATION.md).
