# ChiChi — Inbound-Only Architecture Remediation Report

Date: 2026-12-22
ChiChi repository: `D:\chatbot\ChiChi` (branch `main`, HEAD `34be867cf0f0644586fa02da9890e2abf1bcc09a`)
GOWA repository/workspace: `D:\chatbot\gowa\src` / `D:\chatbot\gowa` (branch `main`, HEAD `1135b75642bff0f1e597065c3660363282d39d50`)

## 1. Final Classification

**A. INBOUND-ONLY MODE IMPLEMENTED AND VERIFIED**

ChiChi now accepts and durably stores authenticated real inbound webhook events while `CHICHI_GO_LIVE=false`. Inbound-only mode does not enqueue an executable AI job, does not invoke the ADK/runtime or provider APIs, does not execute inbound automation, and does not call GOWA outbound HTTP. A centralized outbound authorization boundary rejects all GOWA delivery attempts while live sending is disabled. The local running application is configured in inbound-only mode and GOWA's device-specific webhook remains unset.

## 2. Previous Execution Path and Coupling Analysis

The pre-remediation execution path was:

1. `POST /api/webhooks/{gateway}` -> `handlers/webhooks.Receive`.
2. Handler verified raw-body HMAC via `gateways.Verify`, decoded the envelope, and handled `webhook.test`.
3. Handler then required `s.LiveEnabled` (`CHICHI_GO_LIVE=true`) before any real event; otherwise returned `503 migration_not_ready`.
4. Non-test GOWA message events were normalized and passed to `inbox.Enqueue`:
   - `Enqueue` inserted `chichi_messages` with status `pending` and dispatched `inbox.Process` to the conversation queue.
5. `inbox.Process.Handle` checked `s.LiveEnabled`; when enabled it:
   - executed `crm.Ensure`, STOP consent handling, `automation.Execute` (incoming trigger), request commands/business request processing;
   - called `agent.LoadStudio` / `agent.RunDetailed` (ADK/native runtime and provider APIs);
   - called `withActivity` and `beginTyping` (GOWA read/typing/presence HTTP);
   - persisted an AI answer and called `deliverPrepared`, which transitioned the row to `sending` and called `c.SendText` -> GOWA `POST /send/message` (or Telegram/email/other gateway send).
6. `inbox.Recover` (scheduled every minute) re-dispatched old `pending`, `ready`, and `manual_ready` rows to `Process`, and marked abandoned `sending` rows `delivery_unknown`.
7. Acknowledgment/lifecycle events (`message.ack`, `message.read`, `.edited`, etc.) were also behind the global `s.LiveEnabled` check before reaching `inbox.Observe`.
8. Outbound delivery had no lowest-boundary authorization check: `Connection.SendText`, `SendAudio`, `SendMedia`, `Activity`, `OperatorAction`, and `SendSocial` issued HTTP regardless of caller. Other callers included inbox operator commands, campaigns, social actions, and workflow communication/audio nodes.

**Identified coupling:** a single `s.LiveEnabled` value controlled both acceptance of inbound events and permission to run the full AI/auto-reply/outbound pipeline. No independent inbound or auto-reply control existed.

## 3. New Configuration Controls and Effective Runtime State

New independent settings implemented in `services/controls.go` and `services/services.go`:

| Variable | Meaning | Default when unset |
| --- | --- | --- |
| `CHICHI_INBOUND_ENABLED` | Accept authenticated real inbound webhook events and persist/observe them | Legacy fallback to `CHICHI_GO_LIVE` to preserve existing behavior |
| `CHICHI_AUTO_REPLY_ENABLED` | Permit automatic AI reply generation/execution for inbound messages | Legacy fallback to `CHICHI_GO_LIVE` to preserve existing behavior |
| `CHICHI_GO_LIVE` (existing) | Hard global authorization for live outbound gateway delivery; also required for automatic replies | `false` |

Effective rules:

- `AutomaticRepliesEnabled()` is true only when `InboundEnabled && AutoReplyEnabled && LiveEnabled && !GatewayConfigInvalid`.
- Inbound persistence uses only `InboundEnabled`; it works with `LiveEnabled=false` and `AutoReplyEnabled=false`.
- `AutoReplyEnabled=true` with `LiveEnabled=false` never invokes AI; configuration validation reports error `config.auto_reply.live_disabled` and runtime fails closed.
- `AutoReplyEnabled=true` with `InboundEnabled=false` never implicitly enables ingestion; validation reports warning `config.auto_reply.inbound_disabled`.
- Inbound-only configuration (`InboundEnabled=true`, `AutoReplyEnabled=false`, `LiveEnabled=false`) is valid; no error/warning was added for that mode.
- No combination allows outbound delivery while `LiveEnabled=false`.

### Local application `.env` final operating settings (secrets not shown)

- `CHICHI_INBOUND_ENABLED=true`
- `CHICHI_AUTO_REPLY_ENABLED=false`
- `CHICHI_GO_LIVE=false` (unchanged)
- Existing local-only settings preserved: `SERVER_HOST=127.0.0.2`, `SERVER_PORT=8081`, `APP_URL=http://127.0.0.2:8081`, `CHICHI_WEBHOOK_GATE_LISTEN=127.0.0.1:8082`, `CHICHI_WEBHOOK_GATE_UPSTREAM=http://127.0.0.2:8081`, `CHICHI_WEBHOOK_GATE_HOST=host.docker.internal`, `CHICHI_GATEWAYS_FILE=` empty (encrypted gateway row remains in `chichi_settings`).
- Final `.env` SHA-256 for change tracking: `9E48147C9E8F55237CF53732C2876B3F21E705F16067181CC51AD98C8524F2EF`.

### Running diagnostic from `/api/version`

The running application reports:

```json
{
  "application": "ChiChi",
  "live_messaging": false,
  "inbound_enabled": true,
  "auto_reply_enabled": false,
  "automatic_replies_active": false,
  "outbound_sending_enabled": false,
  "operating_mode": "inbound_only"
}
```

## 4. Inbound Persistence Architecture and Idempotency

- `Receive` keeps raw-body HMAC verification (`X-Hub-Signature-256`) before trusting the payload, preserves the 65,536-byte body limit, decodes/validates the envelope, and retains `webhook.test` (`200 verified`).
- Real events require `s.InboundEnabled`; otherwise the handler returns `503 {"status":"inbound_disabled"}` without persistence.
- Gateway allowlist/policy validation remains in place (`allow_all=false`; explicit allowed list required); no sender access was broadened.
- Inbound-only messages are normalized by existing `gateways.NormalizeText` and persisted with `inbox.StoreInbound`:
  - uses a per-conversation cache lock and database transaction;
  - preserves existing `event_key`, legacy-key duplicate checks, encrypted payload storage, route hash, and `chat_key`;
  - stores row with new explicit status `stored` (`inbox.StatusStored`) instead of `pending`;
  - does **not** call `queue.Dispatch` or create any job row;
  - returns `202 {"status":"stored"}` on new persistence, `200 {"status":"duplicate"}` on duplicate delivery, and `503 {"status":"storage_unavailable"}` when persistence fails.
- Duplicate delivery is idempotent: exactly one durable row is created; duplicate does not create jobs or external calls.
- Acknowledgment/lifecycle events (`message.ack`, `message.read`, edited/deleted/revoked) are processed by `inbox.Observe` when inbound is enabled, independent of live/auto-reply flags. Receipt metadata updates existing `sent` rows without invoking AI, queueing, or sending.
- Existing schema already supports the `stored` status in `chichi_messages.status`; no migration was required.
- A stored row never transitions into `pending`/`ready` automatically and is excluded from all executable processing.

## 5. Queue and Replay Safety

- Inbound-only `StoreInbound` creates zero rows in `jobs`; no executable auto-reply job is created.
- `inbox.Process.Handle` now:
  - returns immediately with safe log reason `live_messaging_disabled` when `LiveEnabled=false`;
  - returns immediately for `GatewayConfigInvalid`;
  - explicitly returns immediately for `StatusStored` rows;
  - allows `pending`/`ready` work only when `AutomaticRepliesEnabled()` is true;
  - requires `LiveEnabled=true` for `manual_ready` delivery;
  - re-checks the guard inside the conversation lock.
- Existing queued jobs from an old deployment therefore cannot invoke AI or send while live/auto-reply is disabled; retries repeat the same guard.
- `inbox.Recover`:
  - never selects `stored` rows;
  - still marks abandoned `sending` rows `delivery_unknown` without sending;
  - skips `pending`/`ready` dispatch unless live and automatic replies are permitted;
  - skips manual delivery unless live is enabled.
- No existing jobs or messages were deleted, truncated, or silently rewritten. Stored rows are intentionally inert even if the process is later switched to `AutoReplyEnabled=true` and `LiveEnabled=true`; changing modes requires explicit configuration changes and old stored rows are never auto-replayed.
- Scheduled automation/campaign/social workers preserve live checks; inbound-only ingestion does not enqueue or execute incoming-trigger automation.

## 6. Centralized Outbound Safety Enforcement

Added `services/gateways/outbound.go`:

- Context carried authorization via `WithOutboundAuthorization(ctx, bool)` / `OutboundAuthorized(ctx)`.
- Default is **deny** when no explicit true authorization is attached.
- `Services.OutboundAuthorizedContext(ctx)` attaches `LiveEnabled && !GatewayConfigInvalid`; only permitted application callers attach this context.
- Lowest-level guards reject before any HTTP request when unauthorized:
  - `Connection.SendText` (all gateway types: GOWA, Telegram, email, GramRift, generic)
  - `Connection.SendAudio`
  - `Connection.SendMedia`
  - `Connection.Activity` (read/typing/presence)
  - `Connection.OperatorAction` (read/reaction/typing)
  - `Connection.SendSocial`
- Denied calls return the existing rejected state (`delivery_rejected`/rejected/false) and log only `outbound_delivery_blocked` with operation and reason; no message content, phone numbers, URLs, credentials, or headers are logged.
- All application paths attach the central policy only after their existing live checks:
  - `inbox.Process` (AI/auto-reply and manual delivery)
  - `inbox.SendMedia` and `inbox.Action`
  - `campaigns.Schedule`
  - `social.Execute`
  - `workflowapp` communication and audio nodes
- Direct calls without an authorized context, queue workers, retries, and any future or unknown tool call fail closed at the gateway boundary before network I/O.

## 7. Test Coverage and Results

New/changed tests:

- `services/controls_test.go`: default legacy fallback, explicit control combinations, effective auto-reply decision, operating mode, and outbound authorization policy.
- `services/gateways/outbound_test.go`: missing/denied context blocks `SendText`, `SendMedia`, `SendAudio`, `Activity`, `OperatorAction`, `SendSocial` with zero HTTP calls; authorized context still sends to test server.
- Updated existing gateway contract tests (`telegram_test.go`, `email_test.go`, `outbound_audio_test.go`, `activity_test.go`) to use explicit authorized test contexts.
- `tests/feature/inbound_only_test.go`:
  - full 6-row configuration matrix:
    - inbound=false/auto=false/live=false -> `503 inbound_disabled`, 0 rows/jobs/AI/outbound;
    - inbound=true/auto=false/live=false -> `202 stored`, 1 stored row, 0 jobs/AI/outbound;
    - inbound=true/auto=true/live=false -> `202 stored`, 1 stored row, 0 jobs/AI/outbound;
    - inbound=false/auto=true/live=false -> `503 inbound_disabled`, 0 rows/jobs/AI/outbound;
    - inbound=true/auto=false/live=true -> `202 stored`, 1 stored row, 0 jobs/AI/outbound (persist only);
    - inbound=true/auto=true/live=true -> isolated mocked provider + mocked gateway verifies existing automated path can run (sent row, exactly one gateway request, mocked provider request); no real provider/GOWA network used.
  - persistence/idempotency: exactly one stored row, duplicate `200 duplicate` keeps one row, 0 jobs, 0 AI usage, 0 ADK sessions, 0 business requests, 0 automation runs; stray `Process` on stored row no-op; `Recover` no dispatch.
  - acknowledgment: seeded `sent` row updated to `receipt=delivered`; 0 jobs/AI/outbound.
  - invalid signature `401`, malformed signed `400`, oversized 65,537 bytes `413`; no rows/jobs/AI/outbound; simulated database failure (`chichi_messages` unavailable) returns `503 storage_unavailable`, not false success.
  - outbound guard tests: contradictory auto=true/live=false pending row processed three times (worker/retry) and `Recover` -> 0 jobs/AI/gateway; direct gateway call with app context and explicit denied service context -> rejected with 0 HTTP; old `pending` row under live=true/auto=false -> unchanged/no AI/outbound; `stored` row under fully enabled live+auto -> remains stored/no AI/outbound; workflow `send_whatsapp` approval path under live=false fails with 0 gateway/provider calls.
  - configuration diagnostics: valid inbound-only config succeeds; auto=true/live=false fails config-check with `config.auto_reply.live_disabled`; auto=true/live=false/inbound=false warning path.
- `tests/tests.go` now blanks `CHICHI_INBOUND_ENABLED` and `CHICHI_AUTO_REPLY_ENABLED` in the base test environment so existing tests are isolated from the active local `.env`; tests explicitly opt into controls via `laraveltest.Env`.

Execution results:

- `go test -count=1 ./...` in ChiChi: **passed** all packages (final run after all changes and local `.env` activation).
- `go vet ./...` in ChiChi: **passed** (exit 0).
- GOWA `docker compose config --quiet`: **passed** (exit 0).
- ChiChi `git diff --check`: **passed** (exit 0).
- GOWA `git diff --check`: **passed** (exit 0).
- No frontend files were modified; no frontend check was required.
- No real provider API requests were made.

## 8. Evidence That AI and ADK Were Not Invoked in Inbound-Only Tests

- Provider spy HTTP servers counted `0` requests in every inbound-only/disabled/contradictory test case.
- ADK session and AI usage tables had `0` rows after inbound-only tests; `chichi_requests`, `chichi_automation_runs` remained `0`; no jobs were created.
- `inbox.Process` early-returns before `crm.Ensure`, `automation.Execute`, media download/transcription, request application, studio/agent loading, `agent.RunDetailed`, provider calls, activity calls, or `deliverPrepared` when live/auto-reply is disabled or status is `stored`.
- Even for a simulated old `pending` row with `AutoReplyEnabled=false` and `LiveEnabled=true`, three worker attempts and `Recover` produced zero provider and zero gateway calls; the row remained pending.
- Only the fully enabled isolated integration test used a mocked provider; no real provider endpoint or credential was invoked.

## 9. Evidence That No GOWA Outbound HTTP Request Occurred

- Gateway spy servers counted `0` HTTP requests in all inbound-only persistence, audit, acknowledgment, validation, worker/retry, direct-call, and workflow-blocked tests.
- Direct gateway boundary tests proved zero HTTP requests for missing/denied context across text, media, audio, activity, operator action, and social methods.
- Live local runtime probe logs contain no outbound gateway calls; `chichi_messages`/`jobs` counts are `0`.
- GOWA send-message API was never invoked; no WhatsApp messages were sent. The only GOWA-container network activity was synthetic `wget` POSTs to ChiChi's local webhook gate for verification.

## 10. Database and Migration Changes

- **No migration was added or required.** The existing `chichi_messages.status` string column safely represents the new `stored` lifecycle state; all other columns/indexes are existing.
- No destructive database operation was performed; no `migrate:fresh`, reset, truncation, or table recreation.
- Local database `D:\chatbot\ChiChi\storage\chichi-go.sqlite`:
  - `PRAGMA quick_check`: `ok`
  - applied migrations: `42` (unchanged from prior accepted state)
  - `chichi_messages`: `0` rows after cleanup
  - `jobs`: `0`; `failed_jobs`: `0`
  - `chichi_settings`: `onboarding` + encrypted `gateways` (unchanged)
  - Live synthetic verification did create one `stored` row to prove real runtime persistence, and a duplicate delivery returned `duplicate`; that single synthetic probe row was removed afterward (exact synthetic event key only), returning the table to `0` rows without touching any pre-existing record.
- Existing private backup archive from the prior activation remains available at `<local-protected-temp-dir>` (not modified).
- Local configuration/runtime files changed (all ignored by Git): `.env`, `chichi.exe` rebuilt, active runtime logs under `storage\logs\`, SQLite WAL/SHM state; encrypted gateway config unchanged.

## 11. Local Application and Webhook Gateway Runtime Status

- Final launch: `D:\chatbot\ChiChi\chichi.exe start` using the supported supervisor.
- Active supervisor: PID `36448`; child processes:
  - server `chichi.exe` PID `25124`
  - catalog queue worker PID `31452`
  - scheduler PID `3424`
  - webhook gate PID `21748`
  - chatbot queue worker PID `35260`
- Listeners verified:
  - `127.0.0.2:8081` — ChiChi server (loopback Windows alias, not reachable from GOWA via `host.docker.internal`)
  - `127.0.0.1:8082` — webhook gate
  - `127.0.0.1:3000` — GOWA only
- Health:
  - `GET http://127.0.0.2:8081/up` -> `200`
  - `GET http://127.0.0.2:8081/api/health/ready` -> `200 {"status":"ready","checks":{"database":"ok"}}`
  - `GET http://127.0.0.2:8081/api/version` -> `200` with `operating_mode:"inbound_only"`, `inbound_enabled:true`, `auto_reply_enabled:false`, `automatic_replies_active:false`, `live_messaging:false`, `outbound_sending_enabled:false`
  - `chichi:config-check` -> valid with 1 pre-existing legacy AI configuration warning
- Active logs: `storage\logs\local-inbound-only-final-20261222.out.log` and `.err.log` (ignored). Log hygiene check: no 64-hex `sha256=` signature pattern, no synthetic message body, no auth/password/secret header content; request logs contain only method/route/status/duration/outcome/request ID.
- Webhook gate live verification (final binary, host and GOWA container via `host.docker.internal:8082`):
  - valid signed `webhook.test` -> `200 {"status":"verified"}` on host and container
  - invalid signature -> `401` on host and container
  - malformed signed body -> `400` on host and container
  - oversized 65,537-byte body -> `413` on host and container
  - forged Host `evil.invalid` -> `421` on host and container
  - GET `/api/webhooks/gowa` -> `405` on host and container
  - unrelated `/up`, `/admin`, `/api/health/ready`, `/api/version`, `/devices`, `/send/message`, `/api/mcp`, `/api/webhooks/other` -> `404` on host/container as applicable
  - direct app route from GOWA container `http://host.docker.internal:8081/up` -> connection refused (exit 1)
  - valid signed real-format synthetic message event -> `202 {"status":"stored"}` on host; duplicate -> `200 {"status":"duplicate"}` on host and container; live DB showed one `stored` row and `0` jobs before synthetic cleanup
- No public listener exists on ports `80`/`443`; no firewall changes; no Cloudflare/ngrok process or CLI; no tunnel config or hostname/DNS changes; no permanent Windows service.

## 12. Confirmation `CHICHI_GO_LIVE=false`

- Local `.env` contains `CHICHI_GO_LIVE=false`.
- Running `/api/version` reports `"live_messaging":false` and `"outbound_sending_enabled":false`.
- No code path sets live flag based on inbound/auto-reply options; `AutomaticRepliesEnabled()` always requires live.
- All outbound gateway boundary tests under `LiveEnabled=false` rejected before HTTP; GOWA send endpoint remained unreachable/uncalled.

## 13. Confirmation Automatic Replies Are Disabled

- Local `.env` contains `CHICHI_AUTO_REPLY_ENABLED=false`.
- Running `/api/version` reports `"auto_reply_enabled":false`, `"automatic_replies_active":false`, `"operating_mode":"inbound_only"`.
- Inbound-only messages return `202 stored` and never create queue jobs or AI usage.
- Worker `Process.Handle` skips auto-reply processing when disabled and logs only a safe reason.
- No automation trigger, AI provider call, outbound message, or delayed reply occurred.

## 14. Confirmation GOWA Device-Specific Webhook Remains Unset

Read-back from GOWA v10.8.0 after all tests:

- Container ID unchanged: `413766c8d34f87009c307973b93675c9ce070c9873c06e7e14d82d8d7268073c`
- Container started unchanged: `2026-12-22T06:48:25.843756904Z`
- Image ID unchanged: `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc`
- Device `***001`: `logged_in`, `connected=true`, `logged_in=true`
- Port mapping unchanged: `3000/tcp -> 127.0.0.1:3000`, network `gowa_default` (`172.18.0.2`)
- Global `WHATSAPP_WEBHOOK`: length `0`; global secret length `0`; merge-global `false`; no `webhook.site` in active env/compose
- Device-specific webhook URL present: `false`; secret set: `false`; headers set: `false`; events: empty
- No `PATCH /devices/{id}/webhook`, logout, restart, re-pair, or device replacement occurred
- GOWA `docker-compose.yml` SHA-256 unchanged: `14C2CF45B86472747BCED9DFA16FF3F5D0D13A390D3C1CD0BCD847EAC7E5C860`
- GOWA `src/.env` SHA-256 unchanged: `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8`
- GOWA Git status remains only pre-existing `M docker-compose.yml`

Pre-existing GOWA `WHATSAPP_AUTO_REPLY` remains unchanged in GOWA `.env`; it was not triggered or modified by ChiChi's tests.

## 15. Confirmation No Real WhatsApp Messages Were Sent

- No GOWA `/send/*` or device-webhook mutation API was called.
- No real WhatsApp event was generated; only signed synthetic HTTP requests were sent to ChiChi's loopback gate.
- No real provider API, booking/payment provider, or outbound WhatsApp delivery was invoked.
- The synthetic live probe's stored database row was removed after verification; local `chichi_messages` and `jobs` counts are `0`.

## 16. Confirmation No Public Exposure Was Introduced

- No `cloudflared` process/CLI, no `.cloudflared` config, no tunnel/certificate files.
- No `ngrok` process/CLI.
- No public hostname, DNS record, nameserver, Cloudflare zone, reverse proxy, or public listener exists.
- Only loopback listeners `127.0.0.2:8081` (ChiChi), `127.0.0.1:8082` (gate), and `127.0.0.1:3000` (GOWA) are active.
- Windows Firewall profiles remain enabled with unchanged default inbound actions; no firewall rules weakened or added.
- No production deployment or permanent Windows service was created.

## 17. Git Branches, HEADs, Working-Tree Changes, and File Inventory

### ChiChi

- Branch: `main`; HEAD: `34be867cf0f0644586fa02da9890e2abf1bcc09a`.
- No commit, push, branch switch, reset, stash, clean, or revert performed.
- Pre-existing dirty/untracked entries (including prior reports and unrelated user changes) were preserved.
- New files added by this task:
  - `services/controls.go`
  - `services/controls_test.go`
  - `services/gateways/outbound.go`
  - `services/gateways/outbound_test.go`
  - `tests/feature/inbound_only_test.go`
  - `CHICHI_INBOUND_ONLY_REMEDIATION_REPORT.md` (this report)
- Existing files modified by this task:
  - `handlers/webhooks/webhooks.go`
  - `routes/api.go`
  - `services/configcheck/configcheck.go` (existing untracked `services/configcheck/` directory)
  - `services/services.go`
  - `services/inbox/store.go`
  - `services/inbox/process.go`
  - `services/inbox/operator_media.go`
  - `services/gateways/delivery.go`
  - `services/gateways/outbound_audio.go`
  - `services/gateways/operator.go`
  - `services/gateways/activity.go`
  - `services/gateways/social.go`
  - `services/gateways/activity_test.go`
  - `services/gateways/email_test.go`
  - `services/gateways/telegram_test.go`
  - `services/gateways/outbound_audio_test.go`
  - `services/campaigns/campaigns.go`
  - `services/social/social.go`
  - `services/workflowapp/handlers.go`
  - `services/workflowapp/audio.go`
  - `tests/tests.go`
- Final `git diff --check` passed; final working-tree status includes all prior entries plus the task files above.
- Ignored local runtime/config files changed (not Git-tracked): `.env`, `chichi.exe`, `storage\logs\local-inbound-only*.log`, SQLite WAL/SHM state. No temp probe directory or plaintext gateway file remains.

### GOWA

- Branch: `main`; HEAD: `1135b75642bff0f1e597065c3660363282d39d50`.
- Working-tree status: only pre-existing `M docker-compose.yml`.
- No GOWA source, `.env`, compose, container, network, webhook, session, or device changes were made by this task.

## 18. Remaining Limitations and Recommended Next Step

- GOWA device-specific webhook is intentionally still unset. After owner review, the next separate authorization step is to configure only device `***001` at `http://host.docker.internal:8082/api/webhooks/gowa` with the same existing gateway HMAC secret, events `message,message.ack`, global webhook empty, merge-global false, and verify read-back. Do not activate until explicitly approved.
- The local ChiChi gateway currently uses the documented synthetic placeholder sender allowlist; an owner-approved real sender allowlist must be supplied before real inbound traffic.
- Review the pre-existing GOWA `WHATSAPP_AUTO_REPLY` setting before connecting real inbound WhatsApp traffic; it was untouched by this task.
- Inbound-only messages persist as `stored` and are not automatically processed into replies. Moving to automated replies later requires a deliberate configuration change (`CHICHI_AUTO_REPLY_ENABLED=true` and `CHICHI_GO_LIVE=true` after review); old stored rows remain inert and would require an explicit separate re-processing design.
- ChiChi is running manually via `chichi.exe start`; no reboot persistence/service was installed. Admin URL remains local-only `http://127.0.0.2:8081` and gate `http://127.0.0.1:8082`.
- Permanent production HTTPS/domain/TLS, external monitoring, off-host backup, and pilot authorization remain separate unresolved items and were not addressed here.
