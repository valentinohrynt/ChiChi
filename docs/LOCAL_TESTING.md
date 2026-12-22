# Manual local acceptance - Windows

> **ADK-only note:** All agents always execute through Google ADK for Go. Ignore
> historical references to `CHICHI_ADK_ENABLED` or runtime selection; obsolete
> flags are ignored safely. See [AI_RUNTIME.md](AI_RUNTIME.md).

CI/CD is paused. Work on main. Back up existing databases and APP_KEY before migrations. Use an isolated disposable workspace for synthetic tests.

## Build
```powershell
git fetch origin
git switch main
git pull --ff-only origin main
go mod tidy
npm ci
npm run types:check
npm run build
go test ./...
go vet ./...
go test -count=1 ./...
npm run types:check
npm run build
git diff --check
go build -o chichi.exe .
```
Go 1.27+ and the Node version compatible with package.json are required. Check each command's exit code before continuing. `go test -race` requires CGO and a local C compiler; if unavailable, document that limitation and rely on targeted concurrency tests. `npm run check` is a repository-wide formatter/linter check; distinguish pre-existing formatting drift from files changed by your work and do not broad-format unrelated files.

### Optional real database validation

The default feature and migration tests use in-memory SQLite. To run them against disposable MySQL/PostgreSQL instances, set a test-only override URL pointing at throwaway databases (test copies are created beside the named database):

```powershell
$env:CHICHI_TEST_DATABASE_URL = 'mysql://root@127.0.0.1:3306/chichi'
go test ./tests/feature ./database/migrations -count=1

$env:CHICHI_TEST_DATABASE_URL = 'postgres://postgres@127.0.0.1:5432/chichi?sslmode=disable'
go test ./tests/feature ./database/migrations -count=1
```

Remove the environment variable to return to SQLite. Fresh/upgrade migration checks run automatically in `database/migrations` for the selected engine.

Phase 3 and Phase 4 verified both the migration and full feature suites against disposable MySQL 8.4.13 and PostgreSQL 17.12. Use isolated containers only; never point `CHICHI_TEST_DATABASE_URL` at a production or shared developer database, and remove test containers after use.

### Phase 4 targeted native ADK, tokenizer and deployment checks

```powershell
go test -count=1 ./services/agent/adk/...
go test -count=1 ./services/agent/...
go test -count=1 -run 'Test(AgentADK|ADKRuntimeSelection)' ./tests/feature
go test -count=1 -run 'TestWorkspace' .
```

Provision two disposable local deployments to confirm isolated configuration
and databases (use an empty directory outside the source/Go-module tree and
remove it after the test):

```powershell
go build -o chichi.exe .
$env:CHICHI_WORKSPACE_ROOT = 'C:\ChiChi-Staging-Workspaces'
.\chichi.exe workspace create shop-a --port 18111
.\chichi.exe workspace create shop-b --port 18112
```

Verify each generated `.env` has a different `APP_KEY`, admin password,
`CHICHI_DEPLOYMENT_ID`, `CACHE_PREFIX`, `SESSION_COOKIE` and
`QDRANT_COLLECTION`; each child database has the additive schema; all 20
optional feature flags and `CHICHI_GO_LIVE` remain `false` and obsolete ADK
runtime toggles are absent. Creating a workspace beneath a directory containing
`go.mod` must be rejected.

Phase 4 local results: `go test -count=1 ./...`, `go vet ./...`,
`npm run types:check`, `npm run build` and `git diff --check` passed. ADK
`runner.Run` execution, model adapter, tool/permission enforcement, session
persistence/resume, fallback policy, legacy runtime normalization and
webchat/playground/workflow/evaluation execution through ADK plus
tokenizer-aware context tests passed. Two isolated local
workspaces migrated separately and retained distinct keys/deployment IDs/databases.
`npm run check` still reports formatting issues in existing/current files
and configs; `go test -race` was NOT RUN because `CGO_ENABLED=0` and no C
compiler is available.

## Start
```powershell
.\chichi.exe init
# ONLY for a new database without APP_KEY:
.\chichi.exe key:generate
# Configure .env before migration.
.\chichi.exe migrate
.\chichi.exe start
```
Use http://127.0.0.1:8081/admin. Configure admin username and password (at least 16 characters). Keep CHICHI_GO_LIVE=false and CHICHI_CAMPAIGNS_ENABLED=false initially. Never regenerate a key for an existing installation.

## Acceptance matrix
- [ ] Multi-agent creation, handoff, parallel non-commerce advice, tool permissions and traces.
- [ ] Text/Office/PDF import; OCR with Poppler and Tesseract, source IDs, document isolation; vector/hybrid with approved credentials.
- [ ] REST read and reviewed mutation, MCP schema validation, OAuth redirect/state/replay/refresh, stdio host allowlist, ledger and uncertain-result handling.
- [ ] CRM team/contact isolation: support and viewer accounts cannot access another team's contact by direct URL/API. Test verified identity consent, unlink, and revocation.
- [ ] DAG branches, repeated events, cron slots, external action approval, disabled workflows.
- [ ] CSAT, pipeline history, invoice import/reconciliation, duplicate prevention, confirmed request payment/refund attribution.
- [ ] Workspace manager: create/start/stop two isolated workspaces; confirm separate DB, APP_KEY and credentials. SSO requires a trusted proxy; reject untrusted identity headers.
- [ ] Plugin manifest preview, reject credentials/non-HTTPS endpoints, import disabled draft and explicitly review before enable.
- [ ] Plugin lifecycle: enable/disable an installed tool, verify uninstall requires a disabled unassigned tool, and confirm audit events.
- [ ] Feature-flagged channels/business modules in a sandbox: email webhook/signature/outbound reply, website live chat handoff, Telegram, voice TTS/STT page, payment admin controls and booking availability/reserve/cancel/reschedule with idempotency.
- [ ] Retrieval rollout: `/admin/retrieval` website sources/backfill/visual indexing, shadow-vs-primary traces, ACL isolation and legacy rollback with flags disabled.
- [ ] Context/observability: verify bounded agent prompts, runtime/provider selection per agent, automatic trace kinds (gateway/agent/runtime/model/tool/retrieval/workflow/checkpoint) and audit log redaction.
- [ ] With explicit authorized test accounts: GOWA and GramRift inbound/outbound, attachment, dedupe, offline gateway and uncertain send. Consent campaigns only in an allowlisted test environment; STOP revokes consent. Never enable production accounts for smoke tests.
- [ ] Backup/restore and upgrade migration on a copy, resource usage under concurrent work, restart recovery.

The chichi:platform-smoke and chichi:agent-smoke commands require --confirm-disposable-db. Run only on isolated fresh test databases; do not run on real customer databases. For workspace provisioning use chichi workspace manager --port 8090. Restore archived GitHub workflows only when the owner requests reactivation.
