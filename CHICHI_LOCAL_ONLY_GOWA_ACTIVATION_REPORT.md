# ChiChi — Local-Only GOWA Webhook Activation Report

Date: 2026-12-22
ChiChi repository: `D:\chatbot\ChiChi` (branch `main`, HEAD `34be867cf0f0644586fa02da9890e2abf1bcc09a`)
GOWA repository/workspace: `D:\chatbot\gowa\src` / `D:\chatbot\gowa` (branch `main`, HEAD `1135b75642bff0f1e597065c3660363282d39d50`)

## 1. Final Classification

**C. ACTIVATION BLOCKED BY OUTBOUND SAFETY REQUIREMENT**

ChiChi, its local webhook gate, and the encrypted local `gowa` gateway configuration are applied and running locally. Synthetic signed webhook delivery through the local route passes all HTTP/security checks. The GOWA device-specific webhook was **not activated**, because current ChiChi source requires `CHICHI_GO_LIVE=true` to accept/queue any non-test inbound event, and the queue processor then automatically generates and sends an outbound reply. The task explicitly prohibited enabling outbound sending or automatic replies, even temporarily to make inbound work.

## 2. Verified Communication Topology

```text
GOWA container (gowa-whatsapp_go-1, gowa_default, 172.18.0.2)
  -> intended callback URL: http://host.docker.internal:8082/api/webhooks/gowa
  -> Docker Desktop host proxy to Windows 127.0.0.1:8082
  -> ChiChi webhook:gate (supervised by chichi.exe start)
       - bind: 127.0.0.1:8082 only
       - accepts only Host host.docker.internal, exact POST /api/webhooks/gowa
       - 65,536-byte limit; raw body + HMAC/request headers preserved
       - no redirects, proxies, retries, caching, or request-body/header logging
  -> http://127.0.0.2:8081/api/webhooks/gowa
  -> ChiChi main application on Windows loopback alias 127.0.0.2:8081
       - HMAC verification and envelope handling remain in ChiChi
       - admin/health/version/MCP/device/send routes are not reachable through the gate
```

Verified runtime properties:

- GOWA reaches the gate through Docker Desktop `host.docker.internal`.
- Direct GOWA access to `http://host.docker.internal:8081/up` is refused, so ChiChi's main app route is not exposed to the container.
- The gate only exposes the exact GOWA webhook route; all other paths return 404, GET returns 405, forged Host returns 421, and oversized bodies return 413.
- GOWA remains on `127.0.0.1:3000:3000` only; the device webhook is currently unset, so no live callback is active yet.

## 3. Configuration Changes (Values and Secrets Redacted)

### ChiChi local `.env` (ignored local configuration, never printed in full)

Changed/added keys:

| Key | Final value | Notes |
| --- | --- | --- |
| `APP_URL` | `http://127.0.0.2:8081` | Loopback alias, local only |
| `SERVER_HOST` | `127.0.0.2` | Excludes main app from Docker host proxy |
| `SERVER_PORT` | `8081` | Unchanged |
| `CHICHI_GO_LIVE` | `false` | Unchanged; outbound safety setting preserved |
| `CHICHI_GATEWAYS_FILE` | empty | Gateway now loaded from encrypted DB settings, not a file |
| `CHICHI_WEBHOOK_GATE_LISTEN` | `127.0.0.1:8082` | Added; gate loopback listener |
| `CHICHI_WEBHOOK_GATE_UPSTREAM` | `http://127.0.0.2:8081` | Added; loopback app target |
| `CHICHI_WEBHOOK_GATE_HOST` | `host.docker.internal` | Added; exact accepted Host |

All other existing `.env` settings, including `APP_KEY`, database settings, provider settings, admin credentials, and existing session/queue/cache settings, were preserved. Final `.env` SHA-256 (for change tracking only): `13F090690ECA73F2AC51AB217255A34E800A70B192DC3E625D9B89501B0DDBCB`.

### ChiChi local gateway configuration

Saved through the existing supported admin gateway endpoint (`POST /admin/gateways`) into encrypted `chichi_settings` row `gateways` (ciphertext length 1480, revision present). The temporary plaintext gateway file used only to populate the settings was removed; `storage/app/private/gateways.json` no longer exists.

Effective local gateway settings (redacted):

- Gateway ID: `gowa`; type: `gowa`; enabled: `true`
- Outbound REST base URL: `http://127.0.0.1:3000`
- Account/device: actual GOWA device ID (`***001` redacted)
- Auth: `basic`, reusing existing local GOWA Basic Auth credentials (not printed)
- `allow_all: false`; `blocked: []`
- `allowed`: explicit synthetic placeholder from the prior verification report (`<redacted-synthetic-sender>`); no real sender allowlist was broadened
- `auto_read`, `auto_typing`, `active_presence`, `inbound_media`, `inbound_audio`, `inbound_video`, `outbound_audio`, operator actions/media/preview, observe changes, and experimental media: all `false`
- `observe_receipts: true`
- Webhook HMAC secret: unique 64-character random hex secret generated for this integration, stored only inside the encrypted gateway setting, never displayed or written to the final report. No provider API key was generated.

### GOWA configuration

No GOWA configuration was changed. Global `WHATSAPP_WEBHOOK` remains empty (length 0), `WHATSAPP_WEBHOOK_SECRET` remains empty (length 0), `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`, and the device webhook remains unset (URL/secret/headers/events all unset). No companion `.env` or compose changes were made by this task.

## 4. Database Backup and Migration Evidence

### Database target

- `DATABASE_URL` driver: `sqlite`; local file `D:\chatbot\ChiChi\storage\chichi-go.sqlite` (not remote/production/shared).
- Pre-migration `PRAGMA quick_check`: `ok`.
- Pre-migration state: `41` applied migrations, `0` messages, `1` setting row (`onboarding`), backup archive contains `.env` and database snapshot for rollback.
- No `CHICHI_TEST_DATABASE_URL`, remote database, or shared service was targeted.

### Backup

- Command: `.\chichi.exe chichi:backup-create --output <restricted local backup directory>`.
- Method: ChiChi's built-in verified backup uses SQLite `VACUUM INTO` for a transactionally consistent snapshot, runs `PRAGMA quick_check` on the snapshot, builds a manifest with per-file SHA-256, and verifies the written archive checksum.
- Archive: `<local-protected-temp-dir>`
- Size: `32,570` bytes; archive exists and is non-empty.
- SHA-256: `bab06eac43353856c867a21b87fea07dac2667d2ac2ae5a9670432c8e18b2007` (observed file hash matched command-reported hash).
- Backup directory is ACL-restricted to the current Windows user and `NT AUTHORITY\SYSTEM`. The archive contains `.env` secrets and is stored privately outside the repository; it was not printed.

### Migration inspection and application

Only one pending migration existed:

- `2026_12_22_300001_create_acceptance_budget`
- Source: `database/migrations/acceptance_budget.go`
- Operation: `schema.Create` for `chichi_acceptance_model_budgets` and `chichi_acceptance_model_requests`; creates new inert ledger tables only. No drop, truncate, destructive alter, seed deletion, or existing data mutation. Inert unless `CHICHI_ACCEPTANCE_BUDGET_ID` is configured.

Command and result:

```text
.\chichi.exe migrate --force
Migrating `2026_12_22_300001_create_acceptance_budget`...
1 migration ran.
```

Post-migration verification:

- `PRAGMA quick_check`: `ok`
- Applied migrations: `42`; latest row: `2026_12_22_300001_create_acceptance_budget` (id 42, batch 2)
- `chichi_acceptance_model_budgets`: table exists, `0` rows
- `chichi_acceptance_model_requests`: table exists, `0` rows
- `chichi_messages`: `0`; `jobs`: `0`; `failed_jobs`: `0`
- `chichi_settings`: `onboarding` plus encrypted `gateways` rows
- No `migrate:fresh`, reset, truncation, destructive seeder, or schema recreation was run.

## 5. ChiChi and Webhook Gateway Startup Evidence

- Built local binary from the current working tree at `D:\chatbot\ChiChi\chichi.exe` (ignored by Git via existing `.gitignore` entry `/chichi.exe`).
- Started through the existing supported supervisor: `.\chichi.exe start`.
- Final active supervisor and child processes:
  - `chichi.exe start` (supervisor)
  - `chichi.exe` (server)
  - `chichi.exe queue:work --queue=catalog`
  - `chichi.exe schedule:work`
  - `chichi.exe webhook:gate`
  - `chichi.exe queue:work --queue=chatbot`
- Listeners verified:
  - `127.0.0.2:8081` — ChiChi server
  - `127.0.0.1:8082` — webhook gate
  - `127.0.0.1:3000` — GOWA only
- No listener exists on `0.0.0.0`, LAN interfaces, port `80`, or port `443`.
- Startup/health verification:
  - `GET http://127.0.0.2:8081/up` -> `200`
  - `GET http://127.0.0.2:8081/api/health/ready` -> `200 {"status":"ready","checks":{"database":"ok"}}`
  - `GET http://127.0.0.2:8081/api/version` -> `200`, includes `"live_messaging":false`
  - `GET http://127.0.0.2:8081/admin` without auth -> `401` (auth remains enforced)
  - Gate `GET http://127.0.0.1:8082/api/webhooks/gowa` with `Host: host.docker.internal:8082` -> `405` `method_not_allowed`
  - `chichi:config-check` -> `Configuration is valid with 1 warning(s).` (warning is existing legacy AI provider configuration; exit 0)
- Active logs are in ignored local `storage\logs\local-activation-20261222-restart.out.log` and `storage\logs\local-activation-20261222-restart.err.log`. Request logs contain only method, route pattern, status, duration, outcome, and request ID; no request bodies, signatures, authorization headers, or secrets were logged.
- No permanent Windows service was installed.

## 6. GOWA Device-Specific Webhook Activation and Read-Back Evidence

**Activation was stopped before Phase 6 because of the outbound safety blocker in Section 8.** No `PATCH /devices/{device_id}/webhook` call was made; no webhook was configured.

Read-only API/source inspection confirmed the installed GOWA v10.8.0 contract:

- Device-specific route: `PATCH /devices/:device_id/webhook`
- Read-back route: `GET /devices/:device_id/webhook`
- Supported JSON patch fields: `webhook_url`, `webhook_secret`, `webhook_events`, `webhook_insecure_skip_verify`, `webhook_headers`
- GOWA validates HTTP/HTTPS URLs and reserves system headers such as `X-Hub-Signature-256`
- GOWA signs the exact JSON body with `X-Hub-Signature-256: sha256=<HMAC-SHA256 hex>`; ChiChi's `gateways.Verify` is compatible.

Current read-back after all tests:

- Device: `***001`, state `logged_in`, `connected=true`, `logged_in=true`
- Device webhook URL present: `false`
- Device webhook secret set: `false`
- Device webhook headers set: `false`
- Device webhook events: empty
- Global `WHATSAPP_WEBHOOK`: length `0`; global secret length `0`; merge-global `false`
- Active GOWA environment contains no `webhook.site` URL

The intended future callback, if separately authorized after the safety blocker is resolved, is `http://host.docker.internal:8082/api/webhooks/gowa` with the shared device HMAC secret and minimal events `message,message.ack`. It is not active.

## 7. Synthetic Verification Results

### Host tests against live local ChiChi + gate (final DB-backed config)

| Test | Result |
| --- | --- |
| App `/up` | `200` |
| Readiness `/api/health/ready` | `200`, database `ok` |
| Version `/api/version` | `200`, `live_messaging:false` |
| Admin without auth | `401` |
| Valid signed `webhook.test` through gate | `200 {"status":"verified"}` |
| Invalid signature | `401 {"status":"invalid_signature"}` |
| Correct signature over malformed JSON | `400 {"status":"invalid_envelope"}` |
| Valid signed message event while live disabled | `503 {"status":"migration_not_ready"}` |
| Oversized 65,537-byte body | `413 {"status":"payload_too_large"}` |
| GET webhook route | `405 {"status":"method_not_allowed"}` |
| `/admin` through gate | `404 {"status":"not_found"}` |
| Forged Host | `421 {"status":"misdirected_request"}` |
| Loopback Host to gate | `421 {"status":"misdirected_request"}` |

### GOWA-container tests via existing BusyBox `wget` only

No tools were installed into the container and no GOWA config was modified.

| Test from GOWA container to gate | Observed status |
| --- | --- |
| Resolve `host.docker.internal` | Succeeded |
| Valid signed `webhook.test` | `200` (`{"status":"verified"}`) |
| Invalid signature | `401` |
| Malformed signed JSON | `400` |
| Message event while live disabled | `503` |
| Oversized 65,537-byte body | `413` |
| GET `/api/webhooks/gowa` | `405` |
| GET `/up` | `404` |
| GET `/api/health/ready` | `404` |
| GET `/api/version` | `404` |
| GET `/admin` | `404` |
| GET `/devices` | `404` |
| POST `/send/message` | `404` |
| POST `/api/mcp` | `404` |
| POST `/api/webhooks/other` | `404` |
| Forged Host `evil.invalid` | `421` |
| Direct `host.docker.internal:8081/up` | Connection refused (exit 1) |

BusyBox `wget` does not print error response bodies on HTTP error status, so JSON error bodies were verified from the host side through the same live gate; container tests verified the actual GOWA-to-Windows path and HTTP statuses.

### Application boundary and database/log results

- Valid signed `webhook.test` reaches ChiChi handler and returns `verified` without enabling live messaging.
- Valid signed synthetic `message` is rejected with `503 migration_not_ready` at the documented live-processing gate before queueing/processing; it does not reach the application processing boundary or create a row.
- Post-test database: `chichi_messages=0`, `jobs=0`, `failed_jobs=0`, acceptance tables `0`, settings rows intact; no real sender or message data created.
- Staging/active logs contain no HMAC secret, GOWA password, app secret, signature material, or synthetic message body.
- No outbound send API was invoked by the test procedure; no AI/OpenRouter request was made.

## 8. Outbound Sending Remains Disabled and Exact Blocker

- `CHICHI_GO_LIVE=false` is unchanged in `.env`.
- `/api/version` reports `"live_messaging":false` from the running application.
- `handlers/webhooks/webhooks.go` (line 47) returns `503 migration_not_ready` for any non-`webhook.test` event when `s.LiveEnabled` is false. `LiveEnabled` is derived only from `CHICHI_GO_LIVE == "true"` in `services/services.go`.
- `services/inbox/process.go` returns immediately when `!s.LiveEnabled`; when live is enabled, normal message processing runs the AI agent and calls `deliverPrepared`, which invokes `c.SendText` automatically.
- No inbound-only/auto-reply-disable environment switch exists in the current code: search found only `CHICHI_GO_LIVE` as the live/inbound/outbound safety gate.
- Therefore actual inbound message ingestion cannot be activated independently of outbound-capable live processing without a code change. Per the authorization, no change was made to bypass or weaken the gate, and the GOWA device webhook was not configured.
- Pre-existing GOWA note: GOWA's local `.env` contains a non-empty `WHATSAPP_AUTO_REPLY` value (`Auto reply message`), which is unrelated to ChiChi's current code path and was not modified or triggered by this task. Review it before any future real WhatsApp traffic.

### Smallest safe remediation proposal (not implemented)

Add an explicit inbound-only mode separate from outbound/AI generation, for example:

1. Allow webhook signature verification, normalization, storage, and observability while live auto-replies are disabled.
2. Gate queue dispatch/AI processing/outbound send behind a different explicit setting or ensure ingress writes only to a quarantine/inbox table with no outbound dispatch.
3. Add tests proving inbound synthetic events can be stored/observed with outbound send disabled, and that no `SendText` call can occur while the outbound switch is off.

Until that is designed, reviewed, and authorized, keep `CHICHI_GO_LIVE=false` and leave the GOWA device webhook unset.

## 9. Confirmation That No Real WhatsApp Message Was Sent

- No GOWA `/send/*` or device-webhook mutation endpoint was called.
- No real WhatsApp event was generated; only synthetic signed HTTP payloads were sent to the local gate.
- No real business transaction, AI provider request, or outbound message was triggered.
- GOWA device webhook remains unset; `chichi_messages` count remains `0`; `jobs` count remains `0`.

## 10. Confirmation That No Public Exposure Was Created

- No Cloudflare tunnel/Quick Tunnel/Named Tunnel process or `cloudflared` CLI exists; no user `.cloudflared` directory or tunnel config/certificate files were found.
- No `ngrok` process or CLI exists.
- No public hostname, DNS record, nameserver, Cloudflare zone, reverse proxy, or public listener was created.
- No listener exists on ports `80` or `443`.
- GOWA port remains `127.0.0.1:3000:3000`; ChiChi listens only on `127.0.0.2:8081` and gate only on `127.0.0.1:8082`.
- Windows Firewall profiles remain enabled with unchanged default inbound actions; no firewall rule was weakened or added.
- No production deployment or permanent Windows service was performed.

## 11. GOWA Session/Device Preservation

| Check | Before | After |
| --- | --- | --- |
| Container ID | `413766c8d34f87009c307973b93675c9ce070c9873c06e7e14d82d8d7268073c` | Same |
| Container started | `2026-12-22T06:48:25.843756904Z` | Same |
| Image ID | `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc` | Same |
| Version / health | `v10.8.0` / `200` | Same |
| Device | `***001`, connected, `logged_in` | Same; `is_connected=true`, `is_logged_in=true` |
| Network / port | `gowa_default` `172.18.0.2`, `127.0.0.1:3000:3000` | Same |
| Global webhook / secret / merge | empty / empty / `false` | Same |
| Device webhook URL/secret/headers/events | unset / unset / unset / empty | Same |
| GOWA compose hash | `14C2CF45B86472747BCED9DFA16FF3F5D0D13A390D3C1CD0BCD847EAC7E5C860` | Same |
| GOWA `.env` hash | `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8` | Same |

No GOWA logout, restart, re-pair, device replacement, webhook PATCH, or session mutation occurred.

## 12. Regression Test Results

Executed after the final configuration:

- `go test -count=1 ./...` in ChiChi: **passed** for all packages, including `app/services/webhookgate` and `app/tests/feature`.
- `go vet ./...` in ChiChi: **passed** (exit 0).
- GOWA `docker compose config --quiet`: **passed** (exit 0).
- `git diff --check` in ChiChi: **passed** (exit 0).
- `git diff --check` in GOWA: **passed** (exit 0).
- `chichi:config-check`: valid with 1 pre-existing legacy AI configuration warning.

Note: an initial raw test run while the gateway was referenced through a relative `CHICHI_GATEWAYS_FILE` failed two feature tests because the test working directory could not resolve the relative local file. The configuration was moved to the supported encrypted `chichi_settings` gateway storage, `CHICHI_GATEWAYS_FILE` was returned to empty, and the final raw regression suite above passed without modifying tests or unrelated files.

## 13. Git Status, HEAD, and Changed-File Inventory

### ChiChi

- Branch: `main`
- HEAD: `34be867cf0f0644586fa02da9890e2abf1bcc09a`
- Pre-existing dirty entries were preserved: at start of task `109` modified tracked entries and `71` untracked entries (`180` lines total). After adding this report, Git status has one additional untracked report; no existing changes were discarded, staged, committed, or reverted.
- Task-added report: `CHICHI_LOCAL_ONLY_GOWA_ACTIVATION_REPORT.md`.
- No tracked source code changes were made by this task. The prior task's local-ingress source files remain present and unchanged (`services/webhookgate/gate.go`, `services/webhookgate/gate_test.go`, `webhook_gate.go`, `webhook_gate_test.go`, `main.go`, `runtime.go`).
- Local ignored configuration/runtime files changed by this authorized task:
  - `.env` — local bind/gate settings and `CHICHI_GATEWAYS_FILE=` empty; secrets redacted/unchanged.
  - `storage\chichi-go.sqlite` — applied migration `2026_12_22_300001_create_acceptance_budget` and saved encrypted `gateways` setting; SQLite WAL/SHM runtime files.
  - `storage\logs\local-activation-20261222*.log` — local runtime/startup/test logs (no secrets).
  - `chichi.exe` — local ignored binary built from current working tree; process currently running through it.
- Temporary plaintext `storage\app\private\gateways.json` was removed and is not present. Backup archive is outside the repository in the ACL-restricted path listed in Section 4.

### GOWA

- Branch: `main`
- HEAD: `1135b75642bff0f1e597065c3660363282d39d50`
- `git status --porcelain`: only pre-existing `M docker-compose.yml` (loopback port binding).
- No GOWA source, `.env`, compose, container, session, device, webhook, or network change was made by this task.

## 14. Remaining Limitations and Recommended Next Step

- **Activation blocker:** actual inbound message handling remains disabled because `CHICHI_GO_LIVE=false`; the device-specific GOWA webhook is unset. Do not activate it until inbound processing can be separated from outbound automatic replies.
- **Local operator impact:** ChiChi admin is now reachable at `http://127.0.0.2:8081` (not `127.0.0.1:8081`); update local bookmarks/instructions accordingly. The webhook gate is `http://127.0.0.1:8082` on the host and `http://host.docker.internal:8082` from Docker containers.
- **Allowlist:** the configured ChiChi gateway uses the synthetic placeholder allowlist from the prior verification report. An actual authorized sender allowlist has not been supplied and must not be broadened without owner approval.
- **Running process:** ChiChi and gate remain running locally under `chichi.exe start` with `CHICHI_GO_LIVE=false`. No Windows service or reboot persistence was installed; start manually with `.\chichi.exe start` after reboot.
- **Pre-existing GOWA auto-reply:** `WHATSAPP_AUTO_REPLY` is non-empty in GOWA `.env` (`Auto reply message`) and was left unchanged; review/disable it before any real inbound traffic authorization if it is not intended.
- **Recommended next step:** obtain owner approval for the smallest safe inbound-only remediation, implement and test it so inbound ingestion can run with outbound/AI send explicitly disabled, then re-run pre-activation checks. Only after that should the device-specific GOWA webhook be configured to `http://host.docker.internal:8082/api/webhooks/gowa` with the shared secret and `message,message.ack`, followed by synthetic verification and explicit review before any real WhatsApp round trip.
