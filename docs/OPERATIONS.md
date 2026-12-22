# Operations

Run the root-built binary with `chichi start` (HTTP, chatbot/catalog queue workers and scheduler). Use a process supervisor or service manager and one deployment per gateway account; do not run duplicate deployments. For isolated workspaces see [GO_WORKSPACES.md](GO_WORKSPACES.md). Bind to loopback/private interfaces, terminate HTTPS at a reverse proxy, and protect gateway/admin ports, database and `APP_KEY`.

- **Liveness:** `GET /up` or `GET /api/health/live` (process alive).
- **Readiness:** `GET /api/health/ready` performs a bounded database check (`200` ready / `503` not ready).
- **Version:** `GET /api/version` identifies the engine and actual live-messaging switch; it is not gateway/provider health.
- **Preflight:** run `chichi:config-check` before starting/upgrading; production server/worker startup fails on critical configuration errors.
- **Deployment:** [PRODUCTION_DEPLOYMENT.md](PRODUCTION_DEPLOYMENT.md) covers TLS/reverse proxy, firewall, process supervision, upgrades and rollback.
- **Logging/monitoring:** [OPERATIONS_AND_MONITORING.md](OPERATIONS_AND_MONITORING.md) covers structured JSON logs, health probes, monitoring and alerting.
- **Backup/recovery:** [BACKUP_AND_DISASTER_RECOVERY.md](BACKUP_AND_DISASTER_RECOVERY.md) covers SQLite, native MySQL/PostgreSQL restore procedures, retention and drills.
- **Controlled pilot:** [CONTROLLED_PILOT_RUNBOOK.md](CONTROLLED_PILOT_RUNBOOK.md) defines bounded activation, supervision, rollback and stop conditions. Live credentials remain required before any live activation.

## Commands
Run `chichi list` for framework and registered commands. Application commands include:
- `chichi:config-check [--skip-database]` (validates production configuration, dependencies and migration state without printing secrets)
- `chichi:import --file examples/business.json`
- `chichi:catalog-image --sku EXACT_SKU --file image.jpg`
- `chichi:vector-index --limit 100`
- `chichi:operator --username NAME --role support`
- `chichi:database-relocate --file relocated.sqlite --offline-confirmed` (all processes stopped)
- `chichi:import-legacy --file ARCHIVE --key-file KEY` (validation only; see migration)
- `chichi:agent-smoke` and `chichi:platform-smoke` with `--confirm-disposable-db` (fresh test databases ONLY)
- `chichi:backup-create [--output DIR]` (SQLite consistent snapshot + private storage + optional `.env`; archive is confidential)
- `chichi:backup-restore --archive FILE --target NEW_EMPTY_DIR --confirm-restore RESTORE` (offline only; verifies checksums and SQLite quick_check)

For upgrade: backup `.env`, `APP_KEY`, database and private storage; stop processes, build updated binary, migrate, verify readiness, restart. Unknown delivery must be reconciled externally, not blindly retried. CI/CD is paused; run [LOCAL_TESTING.md](LOCAL_TESTING.md) manually.

Optional queue isolation, AI review/repair and bounded queue-worker restart: see [CORE_PARITY.md](CORE_PARITY.md). All are opt-in; use isolated staging before enabling.

New opt-in platform capabilities, flags and rollback steps: see [OPERATIONS_EVOLUTION.md](OPERATIONS_EVOLUTION.md), [PLATFORM_AUDIT.md](PLATFORM_AUDIT.md), [PHASE4_ARCHITECTURE_DECISIONS.md](PHASE4_ARCHITECTURE_DECISIONS.md) and [PHASE4_VERIFICATION.md](PHASE4_VERIFICATION.md).
