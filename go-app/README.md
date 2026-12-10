# ChiChi — Laravel Go

Development/sandbox edition. PHP remains the feature reference. Official Laravel Go v0.3.0, Go 1.27+, React/Inertia/TypeScript/Tailwind. SQLite default; PostgreSQL/MySQL drivers included (TiDB and live backend compatibility still require verification).

## Source development (Windows PowerShell)

```powershell
cd go-app
go mod tidy
npm ci
npm run build
go build -o chichi.exe .
.\chichi.exe init
.\chichi.exe key:generate
.\chichi.exe migrate
.\chichi.exe start
```

Open http://127.0.0.1:8081 and /admin (set CHICHI_ADMIN_USERNAME and a password of at least 16 characters in .env). Do not regenerate APP_KEY for an existing database. The compiled build embeds production frontend assets; startup installs them into public/ alongside private storage. The start command supervises HTTP, queue:work and schedule:work subprocesses of the same binary. Running without arguments starts HTTP only. On Windows, forced shutdown may leave in-flight external operations uncertain; recovery never replays sending rows.

## Docker

Build with docker compose build. Set a unique APP_KEY, admin credentials, and provider credentials in .env (or protected environment); generate a key using the built executable's key:generate --show. Run docker compose run --rm chichi migrate --force, then docker compose up -d. Keep live messaging disabled until sandbox checks. Mount private gateway file separately if configured. Never point this installation at a PHP database.

## Catalog/vector retrieval

- chichi:import --file approved.json
- chichi:catalog-image --sku EXACT_SKU --file image.jpg
- chichi:vector-index --limit 100 (optional --force)

Set CHICHI_VECTOR_ENABLED=true, Voyage credentials and a dedicated Qdrant collection prefix. Versioned 1024-dimensional cosine collection. Only published, currently matching indexed entries are returned. Indexing sends approved catalog text or images to Voyage.

## Operators and social

Root administrator from .env; create named operators using chichi:operator --username NAME --role support (password prompted). Roles: viewer, support, catalog, publisher. Use --disable to revoke. /admin/social handles signed comment intake and manual draft approval via explicit generic gateway social configuration (comments, publish_path, reply_path). No native Instagram publishing is inferred.

## Legacy migration

Stop PHP workers and webhook delivery and disable messaging. Back up the original database and APP_KEY. Use tools/export-legacy.php from the PHP root, with a private 64-hex-character transfer key file. See docs/LARAVEL_GO_MIGRATION.md. Import using chichi:import-legacy --file ARCHIVE --key-file KEY (validation only); add --apply to import into a fresh isolated Go database with live messaging disabled. Archives with unresolved work are rejected. History is read-only, legacy event keys are retained, and catalog/knowledge are imported. Old requests/social actions, settings, operators and image files are not automatically restored; retain the source database.

## Sandbox messaging

Configure CHICHI_GATEWAYS_FILE with explicit test sender allowlists, AI_API_KEY, AI_MODEL and AI_PROVIDER. CHICHI_GO_LIVE=false is default. Do not redirect production webhooks until parity and live acceptance. Synthetic webhook.test is supported. With sandbox mode enabled, only explicitly allowed senders are accepted.

## Conversation activity

GOWA connection flags `auto_read`, `auto_typing`, and `active_presence` default to false. Read is sent only when an accepted turn is being processed. Typing starts immediately before actual AI generation and stops after it; activity failures never substitute for message delivery confirmation. Optional device-global presence follows actual processing and requires a pinned device. It can affect push notifications and linked clients; use only a dedicated bot device, disable conflicting GOWA presence pulse configuration, and keep global presence off on shared personal accounts. Crash cleanup is best effort; do not infer actual online visibility. No simulated human pauses, random activity or background online pulses.

GramRift scoped send keys do not permit /chat/read or /chat/iris-action on main c1980b3 or develop/gramrift-next 81bc549. If needed, enable GramRift's own profile-specific server auto-read via its admin UI. Do not give ChiChi an administrator key. GramRift typing needs subscribed Iris and explicit authorized access; own online/last-active mutation is not established. The development presence snapshot concerns the other participant, not the bot account.

## Agent Studio

After migration, visit /admin/agents. Configure multiple agents, channel assignments, bounded semantic handoffs, and assigned document knowledge. Existing commerce behavior remains the default until a profile is assigned. See [Agent Studio](../docs/AGENT_STUDIO.md) for limits, PDF prerequisites, and acceptance checks.

## Platform modules (02–07)
See [Platform](../docs/PLATFORM.md), [Workspace provisioning](../docs/GO_WORKSPACES.md), [Gateway and tool SDK](../docs/PLUGIN_SDK.md). Keep live delivery disabled during setup.

## Manual acceptance (GitHub Actions paused)
Use [Manual testing](../docs/MANUAL_TESTING.md) and [Platform status](../docs/PLATFORM_STATUS.md). No new CI runs are required. Do not enable live mode until local testing passes.
