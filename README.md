# ChiChi

<p align="center">
  <img src="assets/branding/chichi-horizontal.svg" alt="ChiChi" width="300">
</p>

<p align="center"><strong>Connect conversations. Simplify workflows.</strong></p>

ChiChi is a self-hosted messaging integration platform that connects conversations and simplifies workflows through secure APIs and webhooks.

ChiChi uses Laravel for Go, React, TypeScript and Inertia. All AI agents execute through Google ADK for Go; model providers remain configurable through ADK model adapters. GOWA (WhatsApp), GramRift (Instagram) and generic gateway connections run separately. The repository root is the Go application; there is no PHP runtime or Composer requirement. SQLite is the default internal database; MySQL and PostgreSQL drivers are available, with live database compatibility subject to acceptance testing.

## Quick start (Windows PowerShell)

Requirements: Go 1.27+, Git, Node 22.18+ (22.x) or 24.11+ (24.x) or 26+, npm.

```powershell
git clone https://github.com/valentinohrynt/ChiChi.git
cd ChiChi
go mod tidy
npm ci
npm run types:check
npm run build
go build -o chichi.exe .
.\chichi.exe init
# Fresh installation only:
.\chichi.exe key:generate
# Edit .env: set administrator username/password (16+ characters).
.\chichi.exe migrate
.\chichi.exe start
```

Open http://127.0.0.1:8081/admin. On Linux/macOS build with `go build -o chichi .` and run `./chichi` instead. Node is needed for frontend builds, not for the packaged production runtime. The start command supervises the web server, chatbot/catalog workers and scheduler.

Keep CHICHI_GO_LIVE=false and CHICHI_CAMPAIGNS_ENABLED=false until sandbox acceptance. Never generate a new APP_KEY for existing encrypted data.

## Features and documentation

- [Brand identity, palette and logo usage](assets/branding/README.md)
- [AI runtime: Google ADK for Go](docs/AI_RUNTIME.md)
- [Agent Studio and document RAG](docs/AGENT_STUDIO.md)
- [Platform modules: tools, CRM, automation, analytics and campaigns](docs/PLATFORM.md)
- [Gateway integration](docs/GATEWAYS.md), [GOWA](docs/GOWA.md), [GramRift](docs/GRAMRIFT.md)
- [Database connections](docs/DATABASE_CONNECTIONS.md), [workspaces](docs/GO_WORKSPACES.md), [plugin SDK](docs/PLUGIN_SDK.md)
- [Installation](docs/INSTALLATION.md), [configuration](docs/CONFIGURATION.md), [operations](docs/OPERATIONS.md)
- [Manual acceptance checklist](docs/LOCAL_TESTING.md), [implementation status and limitations](docs/PLATFORM_STATUS.md)

## Existing installations

The old Go application directory has moved to the repository root. Back up the existing Go .env, database, APP_KEY and storage before pulling. Either run the newly built executable with APP_BASE_PATH pointing to the original Go data directory (absolute path), or copy the backed-up Go runtime data into a clean root installation. Do not overwrite a PHP .env or database with Go runtime data; do not merge their storage trees blindly. See [migration](docs/LARAVEL_GO_MIGRATION.md).

CI/CD remains paused. The latest implementation and root move require local build and integration verification. See [archived workflow policy](docs/ci-disabled/README.md).

GOWA and GramRift are independent, unofficial gateway projects. Use authorized accounts and respect provider rules. Laravel Holdings Inc. MIT notice is preserved in THIRD_PARTY_NOTICES.md; a project-wide license is pending maintainer decision.
