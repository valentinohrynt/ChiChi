# Manual local acceptance — Windows

CI/CD is paused. Work on feature/agent-studio, not main. Back up existing databases and APP_KEY before migrations. Use an isolated disposable workspace for synthetic tests.

## Build
```powershell
git fetch origin
git switch feature/agent-studio
git pull --ff-only origin feature/agent-studio
cd go-app
go mod tidy
npm ci
npm run types:check
npm run build
go test ./...
go vet ./...
go build -o chichi.exe .
```
If the local branch does not exist, use git switch --track origin/feature/agent-studio instead. Go 1.27+ and the Node version compatible with package.json are required. Check each command's exit code before continuing.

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
- [ ] With explicit authorized test accounts: GOWA and GramRift inbound/outbound, attachment, dedupe, offline gateway and uncertain send. Consent campaigns only in an allowlisted test environment; STOP revokes consent. Never enable production accounts for smoke tests.
- [ ] Backup/restore and upgrade migration on a copy, resource usage under concurrent work, restart recovery.

The chichi:platform-smoke and chichi:agent-smoke commands require --confirm-disposable-db. Run only on isolated fresh test databases; do not run on real customer databases. For workspace provisioning use chichi workspace manager --port 8090. Restore archived GitHub workflows only when the owner requests reactivation.
