# Operations
Run the root-built binary with chichi start (HTTP, chatbot/catalog queue workers and scheduler). Use a process supervisor or service manager and one deployment per gateway account; do not run duplicate deployments. For isolated workspaces see GO_WORKSPACES.md. Bind to loopback/private interfaces, use HTTPS reverse proxy and protect gateway/admin ports, database and APP_KEY. /up checks liveness; /api/version identifies the engine, not live gateway health.

## Commands
Run chichi list for framework and registered commands. Application commands include:
- chichi:import --file examples/business.json
- chichi:catalog-image --sku EXACT_SKU --file image.jpg
- chichi:vector-index --limit 100
- chichi:operator --username NAME --role support
- chichi:database-relocate --file relocated.sqlite --offline-confirmed (all processes stopped)
- chichi:import-legacy --file ARCHIVE --key-file KEY (validation only; see migration)
- chichi:agent-smoke and chichi:platform-smoke with --confirm-disposable-db (fresh test databases ONLY).
- chichi:backup-create [--output DIR] (SQLite consistent snapshot + private storage + optional .env; archive is confidential)
- chichi:backup-restore --archive FILE --target NEW_EMPTY_DIR --confirm-restore RESTORE (offline only; verifies checksums and SQLite quick_check)

For upgrade: backup .env, APP_KEY, database and private storage; stop processes, build updated binary, migrate, restart. Monitor dashboard message states, queue and provider usage. Unknown delivery must be reconciled externally, not blindly retried. CI/CD is paused; run LOCAL_TESTING.md manually.

Optional queue isolation, AI review/repair and bounded queue-worker restart: see [CORE_PARITY.md](CORE_PARITY.md). All are opt-in; use isolated staging before enabling.

New opt-in platform capabilities, flags and rollback steps: see [OPERATIONS_EVOLUTION.md](OPERATIONS_EVOLUTION.md), [PLATFORM_AUDIT.md](PLATFORM_AUDIT.md), [PHASE4_ARCHITECTURE_DECISIONS.md](PHASE4_ARCHITECTURE_DECISIONS.md) and [PHASE4_VERIFICATION.md](PHASE4_VERIFICATION.md).
