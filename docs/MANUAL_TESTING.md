# Manual acceptance on Windows (CI paused)

Use the feature/agent-studio branch. No GitHub Actions are needed. New code since the last verified workflow is untested. Back up .env, database, storage and APP_KEY first if migrating an existing test installation. Prefer a fresh clone and disposable SQLite DB. Do not copy a PHP database directly.

## Build and initialize

```powershell
git clone --branch feature/agent-studio --single-branch https://github.com/valentinohrynt/ChiChi.git ChiChi-test
cd ChiChi-test\go-app
go mod tidy
npm ci
npm run build
go build -o chichi.exe .
.\chichi.exe init
# Fresh installation ONLY:
.\chichi.exe key:generate
.\chichi.exe migrate
```

Set CHICHI_ADMIN_USERNAME and CHICHI_ADMIN_PASSWORD (16+ characters) in go-app/.env. Keep CHICHI_GO_LIVE=false, CHICHI_CAMPAIGNS_ENABLED=false, CHICHI_CONTACT_ACL=false initially. Do not use production API keys or gateway accounts for the first run.

```powershell
.\chichi.exe start
```

Default dashboard: http://127.0.0.1:8081/admin. If a build fails, capture its exact command and output; do not enable live delivery.

## Optional local automated checks (no GitHub quota)

```powershell
go test ./...
go vet ./...
npm run types:check
```

Run the following only in a newly provisioned disposable database with live disabled: `chichi:agent-smoke --confirm-disposable-db` and `chichi:platform-smoke --confirm-disposable-db`. Use separate fresh workspaces for each if necessary; commands insert synthetic rows and must never run on real data.

## Manual checklist

1. Fresh SQLite migrations: all migrations through finance and campaigns. Re-run migrate and verify no duplicate work. Test backup/restore; test an existing Go database copy separately.
2. Legacy engine: no selected agent, automation disabled, campaigns disabled. Verify original reply, history, media, pause/resume and queue behavior.
3. Agent Studio: create two profiles, change provider/model, rotate API key, assign docs/tools, save/reload, rollback, playground. Test secret redaction and stale revision rejection. For parallel mode use non-commerce supervisor + two non-commerce delegates, 6–8 call budget, verify traces and no mutations.
4. RAG: TXT, MD, DOCX, text PDF, then local scanned PDF with Poppler/Tesseract on PATH, CHICHI_DOCUMENT_OCR=true and installed eng/ind language data. Verify oversized or corrupt files rejected, scoped documents cannot leak, deleted doc blocked when assigned, incremental lexical/semantic/hybrid retrieval, live Voyage only after explicit authorization.
5. Tools: configure safe authorized HTTPS GET, verify output allowlist and strict schema, nested JSON arguments, rejected private/redirected endpoint, POST approval with duplicate protection. MCP discovery and handshake/stateless HTTP/SSE; authorization-code PKCE and client credentials, refresh, stale revision, disabled tool. For stdio use CHICHI_MCP_STDIO_FILE pointing to a private host-approved JSON registry, fixed executable and protocol 2025-11-25; no untrusted executable.
6. CRM: verify contacts, labels, notes, pipeline, agent assignment, linked identities, CSAT one-time expiry, team creation and membership. Set CHICHI_CONTACT_ACL=true and restart: use two support/viewer users; test unauthorized direct message URL, attachment, control, CRM writes and feedback issuance. Scoped users must not see unassigned contacts or global analytics. Admin retains full access. Only share consented facts with both linked identities opted in and memory enabled; unlink/erase and verify facts no longer appear.
7. Automation: sequential and graph canvas, branches, invalid cycle, unreachable nodes, incoming/delivered/daily/cron trigger, one-time actions and failed operator assignments, external mutation draft review. Test paused/restarted scheduler and no duplicate execution. Use synthetic data.
8. Billing: import CSV using provider,reference,period_start,period_end,amount_microusd; same invoice idempotent, overlapping period rejected. Verify missing provider costs show incomplete. Record actual payment/refund reference for confirmed business request, correct currency and minor units; no unverified transactions.
9. Campaigns: keep disabled for dry-run; create a consented test contact and draft, check invalid/nonconsented targets rejected, STOP revokes. Only in authorized sandbox enable CHICHI_CAMPAIGNS_ENABLED and live mode. Approve a single test recipient, verify one send, no duplicate after restart, rate/recency/allowlist/paused checks, unknown outcome manual review. Never test against unsolicited recipients.
10. Workspaces: use `.\chichi.exe workspace create shop-a --port 8101` and a second workspace on 8102; distinct passwords, APP_KEY, DB and data. Run `.\chichi.exe workspace manager --port 8090`, login using printed one-process credentials; test create/start/stop. Verify manager loopback-only. SSO proxy: separate hostnames and unique secrets, authenticated reverse proxy strips incoming headers, disabled user and direct port access denied. No shared-table tenancy.
11. Plugins: preview built-in example/curated manifest, import as disabled tool, check no credentials or executable installation accepted, duplicate ID rejected, configure and enable only after explicit review.
12. Authorized live WhatsApp and Instagram: separate sandbox accounts, signed webhooks, explicit allowed sender, delivery/receipts, quote/history, media, model failures and recovery. Do not enable AllowAll; do not automatically replay unknown sends/actions. Test production database driver and backup before any deployment.

## CI restoration

Workflow files were removed to respect the monthly limit. Do not restore them until the maintainer chooses to resume GitHub Actions. Restore from repository history and review triggers before enabling. No build/test claims are made for the newest source.
