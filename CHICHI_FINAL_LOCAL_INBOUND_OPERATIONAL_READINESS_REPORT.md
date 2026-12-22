# ChiChi — Final Local Inbound Operational Readiness Report

Date: 2026-12-22
ChiChi repository: `D:\chatbot\ChiChi` (branch `main`, HEAD `34be867cf0f0644586fa02da9890e2abf1bcc09a`)
GOWA repository: `D:\chatbot\gowa` / `D:\chatbot\gowa\src` (branch `main`, HEAD `1135b75642bff0f1e597065c3660363282d39d50`)
Governing report read: `D:\chatbot\ChiChi\CHICHI_FINAL_INBOUND_SAFETY_READINESS_REPORT.md`

## Final Classification

**A. LOCAL INBOUND INTEGRATION FULLY OPERATIONAL**

GOWA automatic replies are disabled in the actual recreated process, the existing WhatsApp device session was preserved and is connected/logged in, ChiChi's device-specific webhook is active with the existing HMAC secret, ChiChi now accepts all individual private WhatsApp senders without a per-sender allowlist, group and broadcast messages remain excluded, and all synthetic persistence/deduplication/security checks passed without AI, ADK, job, or outbound activity.

## 1. GOWA Maintenance Operations Performed

1. Verified the running GOWA service/container before maintenance: Compose service `whatsapp_go`, project `gowa`, container `gowa-whatsapp_go-1`, image `gowa-whatsapp_go:latest`, version `v10.8.0`.
2. Verified `WHATSAPP_AUTO_REPLY` came only from `D:\chatbot\gowa\src\.env` line 97, with no Docker Compose interpolation/override, no `--autoreply` entrypoint/command argument, and a non-empty effective container value of length 18.
3. Gracefully stopped only the `whatsapp_go` service with `docker compose stop whatsapp_go` (no `docker compose down`, no volume removal).
4. Created and verified a protected local backup at `D:\chatbot\backups\gowa-pre-maintenance-20261222`.
5. Cleared only `WHATSAPP_AUTO_REPLY` on line 97 of `src\.env` (new value length `0`), leaving all other lines unchanged.
6. Verified Compose planned configuration: `WHATSAPP_AUTO_REPLY` length `0`, no `--autoreply` argument, loopback port `127.0.0.1:3000:3000`.
7. Recreated only the existing `whatsapp_go` service using `docker compose up -d --force-recreate --no-deps --no-build --pull never whatsapp_go`; no image pull/build, no volume deletion, no network change.
8. Verified the recreated container, device reconnection, device webhook, global webhook emptiness, environment key parity, mounts, ports, and network.
9. Rebuilt and restarted the local ChiChi runtime so the updated sender-policy source code and encrypted gateway configuration became effective.

## 2. GOWA Before/After Image ID and Version

| Item | Before maintenance | After recreation |
| --- | --- | --- |
| Service | `whatsapp_go` | `whatsapp_go` |
| Image reference/tag | `gowa-whatsapp_go:latest` | `gowa-whatsapp_go:latest` |
| Image ID | `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc` | `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc` (exact same) |
| GOWA version | `v10.8.0` (`/app/info` HTTP 200) | `v10.8.0` (`/app/info` HTTP 200) |
| Container ID | `413766c8d34f87009c307973b93675c9ce070c9873c06e7e14d82d8d7268073c` | `a66b8a2c6db5fd18bf65fbfbf6e2bb194880c846ab24933dd53cd46d403c4d02` |
| Container start time | `2026-12-22T06:48:25.843756904Z` | `2026-12-22T09:50:39.853975858Z` |
| Entrypoint / command | `/entrypoint.sh` / `rest` | `/entrypoint.sh` / `rest` |
| `--autoreply` argument present | No | No |

No image pull, image build, image change, or GOWA source change occurred.

## 3. Container Recreation Evidence

- Container ID changed from `413766c8d34f87009c307973b93675c9ce070c9873c06e7e14d82d8d7268073c` to `a66b8a2c6db5fd18bf65fbfbf6e2bb194880c846ab24933dd53cd46d403c4d02`, confirming recreation.
- Image ID remained identical to the pre-maintenance image.
- Environment key set remained identical (`97` keys before and after; key diff count `0`), with only the `WHATSAPP_AUTO_REPLY` value cleared.
- Bind mounts remained:
  - `D:\chatbot\gowa\storages` → `/app/storages`
  - `D:\chatbot\gowa\statics` → `/app/statics`
- Network remained `gowa_default`; published port remained `3000/tcp -> 127.0.0.1:3000`.
- `src\.env` changed only at line 97: old value length `20` → new value length `0`, all other lines unchanged; SHA-256 changed from `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8` to `1FFA85BF39B8030BB459A426B2E6266965006C236BE9E14560E1E2F616D3AD2F`.
- `docker-compose.yml` was not modified by this task; SHA-256 remained `14C2CF45B86472747BCED9DFA16FF3F5D0D13A390D3C1CD0BCD847EAC7E5C860`.

## 4. Persistent Storage and Session Backup Evidence

- Backup location: `D:\chatbot\backups\gowa-pre-maintenance-20261222` (local Windows machine only, not uploaded).
- Backup contents include `storages` (WhatsApp session DB `whatsapp.db`, chat/device DB `chatstorage.db`, WAL/SHM files, UI cache), empty `statics` directory, and config snapshots (`config\src.env` from before the edit, `config\docker-compose.yml`, `config\golang.Dockerfile`, `config\image-metadata.txt`).
- Backup created after graceful stop for quiescent SQLite files; all copied storage/config files were hash-compared against source before any configuration edit.
- Final backup manifest: `13` files, `6,273,965` bytes; `12` manifest entries verified with `0` mismatches (manifest hashes all backed-up files except itself).
- Backup SQLite integrity verification:
  - `storages/whatsapp.db`: `integrity=ok`, `whatsmeow_device=1`
  - `storages/chatstorage.db`: `integrity=ok`, `devices=1`
- Windows ACL restricted to principals only: `<local-user>`, `NT AUTHORITY\SYSTEM`, `BUILTIN\Administrators` (inheritance removed; no broad Users/Everyone access).
- Original session data was never deleted or replaced; the live GOWA storage path remained mounted throughout.

## 5. Effective `WHATSAPP_AUTO_REPLY` Status

- Effective recreated container environment: `WHATSAPP_AUTO_REPLY` key present with length `0` (empty).
- No `--autoreply` startup argument exists in container args/command or Compose configuration.
- Compose effective configuration after edit also reports `WHATSAPP_AUTO_REPLY` length `0`.
- Previous non-empty value (`18` characters in the original container) is gone from the running process.

## 6. Evidence That GOWA Automatic Replies Are Disabled

- GOWA v10.8.0 source behavior:
  - `config/settings.go:62`: `WhatsappAutoReplyMessage` defaults to the empty Go string.
  - `cmd/root.go:282-286`: `envString` only applies the environment value when it is non-empty; an empty `WHATSAPP_AUTO_REPLY` leaves the default empty value.
  - `cmd/root.go:352` and `561-565`: environment/flag wiring for `WhatsappAutoReplyMessage`.
  - `infrastructure/whatsapp/auto_reply.go:30-34`: `handleAutoReply` returns immediately when configured text is empty (`text == ""`).
  - `infrastructure/whatsapp/auto_reply.go:19-28` and `46-77`: only a non-empty configured value reaches `client.SendMessage`.
- Effective running process therefore has auto-reply disabled; no `--autoreply` or non-empty environment override can enable it.
- GOWA logs since recreation showed `0` send/auto-reply matches, `0` webhook-forward matches, and `0` error lines.

## 7. WhatsApp Device Connection State

- Device count: `1`; device `***001`.
- State: `logged_in`.
- Status API: `is_connected=true`, `is_logged_in=true`.
- Existing session data preserved: live `storages/whatsapp.db` reports `whatsmeow_device=1`; live `storages/chatstorage.db` reports `devices=1`.
- No logout, re-pair, new device registration, session deletion, or account replacement occurred.

## 8. Device-Specific Webhook Read-Back

| Field | Verified value |
| --- | --- |
| Target device | `***001` |
| Device count | `1` |
| Callback URL | `http://host.docker.internal:8082/api/webhooks/gowa` |
| Events | `message,message.ack` |
| Secret set | `true` (existing ChiChi HMAC secret preserved; not displayed) |
| Custom headers set | `false` |
| TLS verification skipped | `false` |
| Webhook restored during maintenance | `false` (survived recreation intact) |

## 9. Global Webhook State

- `WHATSAPP_WEBHOOK`: empty (length `0`).
- `WHATSAPP_WEBHOOK_SECRET`: empty (length `0`).
- `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`.
- No `webhook.site` environment value present.
- Device-specific webhook remains the only configured GOWA webhook.

## 10. Effective ChiChi Inbound-Only Settings

Effective runtime `/api/version`:

```json
{
  "application": "ChiChi",
  "framework": "0.3.0",
  "engine": "laravel-go",
  "inbound_enabled": true,
  "auto_reply_enabled": false,
  "automatic_replies_active": false,
  "live_messaging": false,
  "outbound_sending_enabled": false,
  "operating_mode": "inbound_only"
}
```

- `/api/health/ready`: `{"status":"ready","checks":{"database":"ok"}}`
- `/up`: HTTP `200`
- `chichi:config-check`: configuration valid with the one pre-existing legacy AI-provider warning.
- Local `.env` effective flags:
  - `CHICHI_INBOUND_ENABLED=true`
  - `CHICHI_AUTO_REPLY_ENABLED=false`
  - `CHICHI_GO_LIVE=false`
  - `CHICHI_WEBHOOK_GATE_LISTEN=127.0.0.1:8082`
  - `SERVER_HOST=127.0.0.2`, `SERVER_PORT=8081`
  - `CHICHI_GATEWAYS_FILE=` (empty)
- `.env` SHA-256 unchanged: `9E48147C9E8F55237CF53732C2876B3F21E705F16067181CC51AD98C8524F2EF`.
- Runtime processes: supervisor PID `21356` with server PID `12488`, catalog worker PID `13268`, scheduler PID `14304`, gate PID `38592`, chatbot worker PID `38072`.
- Local-only listeners verified:
  - `127.0.0.2:8081` — ChiChi application
  - `127.0.0.1:8082` — webhook gate
  - `127.0.0.1:3000` — GOWA loopback port
- Centralized outbound authorization guard remains in place (`services/gateways/outbound.go`, `services/controls.go`): with `LiveEnabled=false`, all gateway delivery/activity/social/operator methods fail closed, and worker/retry/stored-row paths remain blocked. Relevant outbound-guard and inbound-only tests passed; no application outbound configuration was enabled.

## 11. Effective All-Individual-Sender Policy

ChiChi's encrypted gateway configuration (`chichi_settings.gateways`) read back from the running application:

- Gateway enabled: `true`
- Type: `gowa`
- `allow_all`: `true`
- Allowed sender entries: `0` (previous synthetic placeholder removed; no per-number allowlist required)
- Blocked sender entries: `0`
- `observe_receipts`: `true`
- Existing HMAC secret retained (length `64`, not displayed; no new credentials generated)
- Account matches the connected GOWA device (redacted, ends `***001`)
- `CHICHI_GATEWAYS_FILE` empty; encrypted DB remains authoritative; no plaintext gateway file created.

ChiChi source policy change is narrowly scoped:

- `services/gateways/contracts.go`: added `InboundSenderPolicyConfigured()`; only `gowa` permits `allow_all=true` without an explicit allowlist, while other gateway types retain explicit-allowlist requirements.
- `handlers/webhooks/webhooks.go`: inbound endpoints use the policy helper; GOWA `allow_all` now passes the gateway ingress policy check while HMAC verification, payload validation, body limit, host gate, persistence, and deduplication remain unchanged.
- `services/gateway_settings.go`: encrypted gateway save allows GOWA `allow_all=true` with an empty allowlist; non-GOWA `allow_all` and enabled gateways with no sender policy remain rejected.
- No contact, operator, or request records were created (`chichi_contacts=0`, `chichi_operators=0`, `chichi_requests=0`), and the old synthetic placeholder is no longer in `allowed`.

## 12. Group and Broadcast Exclusion Verification

- GOWA source behavior:
  - `infrastructure/whatsapp/event_message.go:250-264` emits `chat_id`/`from` as resolved direct JIDs.
  - `infrastructure/whatsapp/event_message_handler.go:248-255` explicitly skips webhook forwarding for broadcast/status events.
- ChiChi normalization (`services/gateways/contracts.go:272-316`):
  - Rejects `is_from_me=true`, `is_group=true`, recovered/history-recovery, view-once, ephemeral, invalid text, and non-direct chats.
  - Requires direct WhatsApp JID format matching `@s.whatsapp.net` or numeric `@lid`, and requires `chat_id == from`.
  - `allows()` checks `Blocked` before `AllowAll`; no blocked entries exist.
- Unit tests (`TestInboundAllowAllDirectSenders`) passed for direct phone, direct LID, group chat, group metadata, status broadcast, newsletter, from-me, and blocked sender.
- Live synthetic tests from host and GOWA container:
  - Group message (`@g.us` chat) → `200 {"status":"ignored"}`, no row created.
  - Status broadcast event (`status@broadcast`) → `200 {"status":"ignored"}`, no row created.

## 13. Synthetic Integration Test Results

All synthetic events were signed with the existing HMAC secret and sent only through the local webhook gate. No real WhatsApp message was sent and no synthetic event was injected into the WhatsApp session.

### Windows host path (`127.0.0.1:8082`, Host `host.docker.internal:8082`)

| Test | Result |
| --- | --- |
| Valid signed `webhook.test` | `200 {"status":"verified"}` |
| Valid signed direct sender A | `202 {"status":"stored"}` |
| Second distinct valid signed direct sender B | `202 {"status":"stored"}` |
| Duplicate sender A event | `200 {"status":"duplicate"}` |
| Synthetic `message.ack` against seeded `sent` row | `200 {"status":"observed"}`; receipt metadata updated to `delivered` |
| Group message | `200 {"status":"ignored"}` |
| Status/broadcast event | `200 {"status":"ignored"}` |
| Invalid HMAC | `401 {"status":"invalid_signature"}` |
| Malformed envelope | `400 {"status":"invalid_envelope"}` |
| Oversized 65,537-byte request | `413 {"status":"payload_too_large"}` |
| Forged Host | `421 {"status":"misdirected_request"}` |
| GET `/api/webhooks/gowa` | `405 {"status":"method_not_allowed"}` |
| Unrelated `/up`, `/admin`, `/api/webhooks/other`, `/send/message` via gate | `404 {"status":"not_found"}` |

### GOWA container path (`http://host.docker.internal:8082`)

| Test | Result |
| --- | --- |
| DNS resolution `host.docker.internal` | succeeded |
| Valid signed direct sender C (`@lid`) | `202 {"status":"stored"}` |
| Duplicate sender C | `200 {"status":"duplicate"}` |
| Group message | `200 {"status":"ignored"}` |
| Status/broadcast event | `200 {"status":"ignored"}` |
| Invalid HMAC | `401` |
| Malformed envelope | `400` |
| Oversized request | `413` |
| Forged Host | `421` |
| GET `/api/webhooks/gowa` | `405` |
| Unrelated `/up`, `/admin`, `/api/webhooks/other`, `/send/message` | `404` |
| Direct app-port access `http://host.docker.internal:8081/up` | connection refused |

### Persistence, deduplication, and cleanup

- Synthetic stored rows found exactly once for senders A, B, and C; duplicate events created no extra rows.
- Synthetic acknowledgment updated the seeded `sent` row receipt from `null` to `delivered`.
- Total synthetic rows before cleanup: `4` (3 stored direct messages + 1 synthetic sent ack row); no natural or other rows existed.
- Cleanup deleted exactly `3` synthetic stored rows and `1` synthetic ack row by exact event keys/outgoing ID/status; final `chichi_messages=0`.
- Database side-effect tables all remained `0`: `jobs`, `failed_jobs`, `chichi_ai_usage`, `chichi_adk_sessions`, `chichi_acceptance_model_requests`, `chichi_acceptance_model_budgets`, `chichi_provider_configs`, `chichi_contacts`, `chichi_operators`, `chichi_requests`, `chichi_automation_runs`.
- Runtime log hygiene checks: no secret, signature pattern, synthetic body, or auth-header content found. No outbound-blocked event was logged because no outbound attempt was made.

## 14. Evidence of Zero AI/ADK Execution

- Runtime ChiChi database counts: `chichi_ai_usage=0`, `chichi_adk_sessions=0`, `chichi_acceptance_model_requests=0`, `chichi_acceptance_model_budgets=0`, `chichi_provider_configs=0`.
- New feature test `TestInboundAllowAllDirectSendersPolicy` used provider and gateway spies and verified `0` provider hits, `0` gateway hits, `0` jobs, and `0` AI/ADK/request rows for stored direct senders, duplicate, group/broadcast exclusions, and invalid signature.
- Inbound-only worker guard tests passed (`TestInboundOnlyConfigurationMatrix`, `TestInboundOnlyPersistenceIdempotencyAndRuntimeDiagnostics`, `TestInboundOnlyAcknowledgmentUpdatesReceiptWithoutAI`, `TestOutboundGuardBlocksInboxWorkerRetryAndDirectPaths`).
- `operating_mode=inbound_only`, `automatic_replies_active=false`, `auto_reply_enabled=false`.

## 15. Evidence of Zero Outbound GOWA HTTP Requests

- This task called GOWA only through read-only administrative `GET` endpoints (`/app/info`, `/devices`, device status, device webhook read-back) after maintenance; no GOWA `/send/*`, media, audio, status, or social endpoint was called.
- The only path tests to `/send/message` were sent to ChiChi's local gate and returned `404` locally without reaching GOWA.
- ChiChi's centralized outbound guard tests passed: `TestOutboundDeliveryFailsClosedWithoutAuthorization`, `TestOutboundGuardBlocksInboxWorkerRetryAndDirectPaths`, `TestWorkflowOutboundApprovalCannotSendWhileLiveDisabled`.
- GOWA logs since recreation: `0` send/auto-reply matches, `0` webhook-forward matches, `0` error lines.
- GOWA chat storage `messages` count remained `11` before and after synthetic testing; `scheduled_sends=0`, `blasts=0`.
- No outbound WhatsApp message was sent.

## 16. Database Integrity and Persistence Evidence

- ChiChi `storage/chichi-go.sqlite`:
  - `PRAGMA quick_check=ok`
  - `42` migrations applied (unchanged)
  - `chichi_messages=0`, `jobs=0`, `failed_jobs=0` after synthetic cleanup
  - Encrypted `chichi_settings` rows: `gateways` (`1448` ciphertext chars, 32-char revision) and `onboarding` (`256` ciphertext chars); no plaintext gateway file exists.
- GOWA live databases:
  - `storages/whatsapp.db`: `integrity=ok`, `whatsmeow_device=1`
  - `storages/chatstorage.db`: `integrity=ok`, `devices=1`, `messages=11`, `scheduled_sends=0`, `blasts=0`
- Protected backup databases verified separately with `integrity=ok` and preserved device rows.
- Runtime persistence verified through signed synthetic direct messages from two Windows senders and one GOWA-container `@lid` sender, duplicate dedup, acknowledgment receipt update, and exact synthetic cleanup.

## 17. Network and Public-Exposure Audit

- ChiChi binds only `127.0.0.2:8081`; webhook gate binds only `127.0.0.1:8082`; GOWA publishes only `127.0.0.1:3000:3000`.
- No listener on `0.0.0.0`, port `80`, or port `443`.
- No `cloudflared` or `ngrok` processes or CLIs exist; no user `.cloudflared` directory; no Cloudflare tunnel/certificate files in `C:\ProgramData\Cloudflare`.
- Windows Firewall profiles remain enabled with default inbound action `NotConfigured`; no firewall rules or DNS records were created or changed.
- GOWA continues reaching ChiChi only through `http://host.docker.internal:8082/api/webhooks/gowa`; direct access from the GOWA container to `host.docker.internal:8081` was refused.

## 18. Git Branch, HEAD, and Changed-File Inventory

### ChiChi

- Branch `main`; HEAD `34be867cf0f0644586fa02da9890e2abf1bcc09a` (unchanged; no commit/push/branch/stash/reset/clean).
- Pre-existing dirty work preserved.
- Working tree before this task: `204` status entries (`124` modified, `80` untracked). Before adding this report: `206` entries (`126` modified, `80` untracked). After adding this report: `207` entries (`126` modified, `81` untracked).
- Files changed by this task:
  - `handlers/webhooks/webhooks.go` — use shared inbound sender-policy helper.
  - `services/gateway_settings.go` — allow GOWA `allow_all` with no per-sender list; preserve other gateway restrictions.
  - `services/gateways/contracts.go` — added `InboundSenderPolicyConfigured()`.
  - `services/gateways/contracts_test.go` — direct/allow_all policy and group/broadcast/blocked tests.
  - `tests/feature/inbound_only_test.go` *(untracked pre-existing test file)* — encrypted save policy test and allow_all inbound persistence/security test.
  - `storage/chichi-go.sqlite` *(ignored runtime DB)* — encrypted gateway setting updated to `allow_all=true`, empty sender allowlist.
  - `chichi.exe` *(ignored runtime binary)* — rebuilt from modified source; runtime restarted.
  - `CHICHI_FINAL_LOCAL_INBOUND_OPERATIONAL_READINESS_REPORT.md` — this report.
- `git diff --check`: passed.

### GOWA

- Branch `main`; HEAD `1135b75642bff0f1e597065c3660363282d39d50` (unchanged).
- `git status --porcelain`: only pre-existing `M docker-compose.yml`; no source edits by this task.
- `src\.env` *(ignored local config)* changed only line 97 to `WHATSAPP_AUTO_REPLY=`; hash updated as recorded above.
- GOWA persistent storage files changed by normal restart/session operation under ignored `storages\`; no volume removal.
- `docker compose config --quiet`: passed.
- `git diff --check`: passed.
- Protected local backup created outside repositories at `D:\chatbot\backups\gowa-pre-maintenance-20261222`.

### Regression commands

- ChiChi `go test -count=1 ./...`: passed all packages.
- ChiChi `go vet ./...`: passed (exit 0).
- ChiChi `git diff --check`: passed.
- GOWA `docker compose config --quiet`: passed.
- GOWA `git diff --check`: passed.

## 19. Remaining Limitations

1. **No real WhatsApp message was sent to test the path.** Per the safety boundary, verification used signed synthetic events; no real inbound WhatsApp message was available during the observation window. The running service is now listening in normal inbound-only mode, and the full local GOWA-container-to-gate-to-ChiChi path passed synthetic verification.
2. **Admin UI gateway editors still send `allow_all: false` when saving.** The current stored encrypted policy and runtime operate correctly with `allow_all=true`; future edits to the GOWA channel should preserve `allow_all=true` via the backend/admin API or update the UI editor before using the simplified channel form to resave it, otherwise the save is rejected by the explicit sender-policy guard.
3. **Pre-existing legacy AI-provider config warning remains unchanged** in `chichi:config-check`; AI/ADK processing remains disabled for inbound-only operation and was not touched by this task.
