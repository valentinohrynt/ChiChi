# Manual acceptance on Windows (CI paused)

> **ADK-only note:** All agents always execute through Google ADK for Go. Ignore
> the historical runtime-selection steps below that mention
> `CHICHI_ADK_ENABLED`, `CHICHI_ADK_DEFAULT_RUNTIME`, native runtime selection
> or mixed-runtime behavior; obsolete flags are ignored safely and legacy
> runtime values normalize to ADK. See [AI_RUNTIME.md](AI_RUNTIME.md).

Use the main branch. No GitHub Actions are needed. New code since the last verified workflow is untested. Back up .env, database, storage and APP_KEY first if migrating an existing test installation. Prefer a fresh clone and disposable SQLite DB. Do not copy a PHP database directly.

## Build and initialize

```powershell
git clone --branch main --single-branch https://github.com/valentinohrynt/ChiChi.git ChiChi-test
cd ChiChi-test
go mod tidy
npm ci
npm run build
go build -o chichi.exe .
.\chichi.exe init
# Fresh installation ONLY:
.\chichi.exe key:generate
.\chichi.exe migrate
```

Set CHICHI_ADMIN_USERNAME and CHICHI_ADMIN_PASSWORD (16+ characters) in .env. Keep CHICHI_GO_LIVE=false, CHICHI_CAMPAIGNS_ENABLED=false, CHICHI_CONTACT_ACL=false initially. Do not use production API keys or gateway accounts for the first run.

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

Optional disposable MySQL/PostgreSQL validation (never point at production):

```powershell
$env:CHICHI_TEST_DATABASE_URL = 'mysql://root@127.0.0.1:3306/chichi'
go test ./tests/feature ./database/migrations -count=1
$env:CHICHI_TEST_DATABASE_URL = 'postgres://postgres@127.0.0.1:5432/chichi?sslmode=disable'
go test ./tests/feature ./database/migrations -count=1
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
13. Runtime integration: set `CHICHI_UNIFIED_PROVIDER_ENABLED=true`, configure a provider/route and an Agent Studio profile; verify inbox/webchat/workflow/playground/evaluations all execute through Google ADK `llmagent`/`runner.Run` with native ADK tools and persisted sessions (there is no runtime selector or native executor). Verify legacy `runtime: "native"` normalizes to ADK, obsolete `CHICHI_ADK_*` env values are ignored, unknown runtime values fail validation, fallback occurs only on retryable provider failures, and traces include `google_adk` runtime/provider/model/token/cost/deployment ID.
14. Advanced retrieval/visual rollout: enable advanced RAG in `shadow` then `primary`, manage website sources and backfill at `/admin/retrieval`, compare latency/sources; enable visual hash search with local/Qdrant store and verify exact/perceptual/image-vector results stay SQL-authoritative and reversible.
15. Channels/business: test email webhook signature/allowlist/dedupe/outbound states, voice page TTS/STT, `/admin/payments` explicit-refund confirmation and provider-verified state, `/admin/booking` availability/reserve/cancel/reschedule with idempotency/provider confirmation, and CRM custom fields/scoring/segments/pipelines/summaries/preferences/Copilot draft-only behavior.
16. Plugin lifecycle: verify installed plugin tools start disabled, enable/disable/uninstall guards, audit events, and that secrets never appear in lists/traces.

## Phase 3/4 staging acceptance checklist

Complete in a staging copy with synthetic data before any production rollout:

- [ ] Back up database, APP_KEY, `.env`, gateway configuration and storage; verify restore on a disposable copy (SQLite portable archive or native MySQL/PostgreSQL backup).
- [ ] Migrate a copy of the existing database and a fresh database on the production engine; confirm additive tables, preserved legacy rows and idempotent migration replay.
- [ ] Keep all 20 optional feature flags false and `CHICHI_GO_LIVE=false`; verify Google ADK is always available without any ADK flag, and Agent Studio, inbox, CRM automation, legacy RAG and Voyage/Qdrant behavior unchanged.
- [ ] Enable unified providers with a sandbox route; verify provider/model/fallback behavior, redacted key listings, cross-workspace provider/route rejection and estimated-vs-reported cost traces.
- [ ] With one sandbox agent, verify ADK `runner.Run` execution, native ADK tool permission enforcement/read-only guards, session persistence and resume across restart, bounded event/context storage, no replay of uncertain external side effects, and legacy runtime normalization to ADK.
- [ ] Enable `CHICHI_WORKFLOW_STUDIO_ENABLED=true`; confirm publishing works while `CHICHI_WORKFLOW_DURABLE_ENABLED=false` blocks run/debug/approval/cancel with a clear message; enable durable execution and verify approval pause/resume after restart, duplicate idempotency replay, workspace isolation and redacted debugger.
- [ ] Configure a sandbox booking provider; verify request preflight availability (no draft when unavailable), explicit `CONFIRM`, pending vs confirmed vs rejected vs unknown states, duplicate confirmation suppression, recovery after interruption and workflow `booking_query`/`booking_reservation` approval gating.
- [ ] Configure sandbox TTS and a gateway with `outbound_audio: true`; verify approval-gated `send_audio` success, invalid/oversized output rejection before gateway delivery, unsupported gateway rejection at publish/execution, timeout handling and no customer message/audio content in traces/logs/audit.
- [ ] Verify context boundaries: inject prompt-injection text into a customer message, retrieved document, tool output and Copilot/evidence payload; confirm it remains inside untrusted framing and cannot override system instructions, and oversized history/tool output stays within the configured token budget.
- [ ] Verify observability spans (`gateway`, `agent`, `runtime`, `model_call`, `tool_call`, `retrieval`, `workflow`, `node`, `retry`, `resume`, `human_approval`, booking request) and that secret-shaped trace/audit values are redacted.
- [ ] Verify no live external side effects occur in tests; use sandbox allowlists only and never enable production credentials during acceptance.
- [ ] Record exact commands, results, unresolved warnings and rollback steps; retain the classification boundary: live-provider acceptance is required before limited production pilot.

## Phase 4 staging profiles and acceptance

Prepare three isolated staging profiles; never point staging at production
databases, keys, storage, gateway accounts or customer data.

- **Profile A - core platform:** Google ADK for Go with one local/fake
  provider adapter, inbox, CRM, legacy RAG, existing workflows, SQLite or a
  dedicated staging database. Keep optional feature flags false initially.
- **Profile B - ADK integration:** isolated deployment with unified
  providers/routes configured for the test agent, genuine ADK `runner.Run`,
  deterministic local fake model, native ADK tools, encrypted
  `chichi_adk_sessions`, tokenizer-aware context and automatic traces. Confirm
  result metadata identifies `google.golang.org/adk/runner` and no legacy
  executor path exists.
- **Profile C — integration staging:** dedicated MySQL or PostgreSQL, plus
  authorized sandbox provider, gateway, booking, payment, TTS/STT, RAG/vector
  credentials. Mark any unconfigured external integration **NOT VERIFIED**
  rather than simulating success.

Phase 4 acceptance checks:

- [ ] Create two isolated deployments with separate `.env`, `APP_KEY`,
      databases, storage roots, provider/gateway credentials, cache/session
      namespaces, Qdrant collections, deployment IDs, workers and backup
      destinations; confirm a workspace beneath a Go module is rejected.
- [ ] Confirm all 20 optional feature flags and `CHICHI_GO_LIVE` remain false by
      default; Google ADK is always on and obsolete `CHICHI_ADK_*` env values do
      not disable it or restore a native runtime. Enabling optional
      workflow/audio/booking without prerequisites fails closed with an
      actionable, secret-free error.
- [ ] Exercise agent execution through inbox, webchat, workflow agent nodes,
      Agent Studio playground and evaluations; confirm every trace uses
      `google_adk`, legacy runtime values normalize, unknown runtime values
      fail, and no native fallback exists when ADK/provider execution fails.
- [ ] Verify ADK tool authorization: prompt-injected agent/tool text cannot
      bypass profile allowlists, read-only mode, workspace/deployment scope or
      approval requirements; confirmed duplicate side effects are suppressed.
- [ ] Verify tokenizer-aware context: model/provider resolution, safety margin
      and response/tool reserves, bounded history, retrieved documents, tool,
      MCP, REST, database, delegation and binary payloads; unknown models use
      the conservative 32,000-token cap and serialized requests stay under
      10 MiB.
- [ ] Exercise dialogue scenarios with synthetic data: customer message enters
      inbox; native provider/tool call; native ADK runner/tool call; ADK
      session persist/resume; untrusted retrieved content; booking preflight
      and `CONFIRM`; provider-confirmed booking persistence; workflow
      checkpoint/resume; capability-gated audio; RAG ACL; visual SQL
      verification; CRM permission boundary; payment webhook replay rejection;
      trace correlation; and disabled-flag rejection.
- [ ] Verify rollback by disabling the affected flag(s), restarting all
      processes and confirming native/legacy inbox, Agent Studio, CRM,
      workflows, RAG and Voyage/Qdrant behavior remains usable with additive
      tables and data intact.
- [ ] Record exact commands/results and unresolved limitations. A local-only
      run, without authorized external sandbox evidence, is not a limited
      production pilot approval.

## CI restoration

Workflow files were removed to respect the monthly limit. Do not restore them until the maintainer chooses to resume GitHub Actions. Restore from repository history and review triggers before enabling. No build/test claims are made for the newest source.
