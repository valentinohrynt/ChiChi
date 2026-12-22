# ChiChi — Final Inbound Safety and Sender Readiness Report

Date: 2026-12-22
ChiChi repository: `D:\chatbot\ChiChi` (branch `main`, HEAD `34be867cf0f0644586fa02da9890e2abf1bcc09a`)
GOWA repository/workspace: `D:\chatbot\gowa\src` / `D:\chatbot\gowa` (branch `main`, HEAD `1135b75642bff0f1e597065c3660363282d39d50`)
Governing report read: `D:\chatbot\ChiChi\CHICHI_LOCAL_ONLY_GOWA_DEVICE_WEBHOOK_ACTIVATION_REPORT.md`

## Final Classification

**C. GOWA AUTO-REPLY COULD NOT BE SAFELY DISABLED**

The running GOWA container has automatic reply enabled through a non-empty `WHATSAPP_AUTO_REPLY` environment value. GOWA v10.8.0 implements this as a startup-configured, always-on private-message handler that sends WhatsApp replies directly through its own connected client, independently of ChiChi. There is no supported runtime API, database setting, or hot-reload mechanism to disable it. Disabling it requires restarting or recreating the GOWA process/container with a changed environment/flag, which was not performed because the task explicitly required preserving the existing container and WhatsApp device session.

ChiChi itself remains safely in `inbound_only` mode, the device-specific webhook is intact, and all ChiChi synthetic security checks passed. Authorized real sender configuration is also still pending, and no real WhatsApp message was sent or observed. However, the unresolved independent GOWA auto-reply capability is the controlling readiness blocker and is classified as **C**.

## 1. Effective GOWA Auto-Reply Status

### Source-of-truth behavior in GOWA v10.8.0

- `config/settings.go:62`: `WhatsappAutoReplyMessage string` has no non-zero initializer, so its default value is the empty string (disabled by default).
- `cmd/root.go:352`: startup configuration loads `WHATSAPP_AUTO_REPLY` into `config.WhatsappAutoReplyMessage` via `envString("autoreply", "whatsapp_auto_reply", ...)`. `envString` (`cmd/root.go:282-286`) only overrides the default when the environment value is non-empty.
- `cmd/root.go:561-565`: the same global setting is also exposed as startup flag `--autoreply <string>`.
- `infrastructure/whatsapp/event_message_handler.go:92-93`: `handleAutoReply` is called for incoming message events, independently of webhook forwarding.
- `infrastructure/whatsapp/auto_reply.go:19-41`: `handleAutoReply` returns only when the configured text is empty, there is no client, or `shouldAutoReply` rejects the event. For qualifying private text DMs, it schedules `sendAutoReply`, which calls `client.SendMessage(...)` directly through GOWA's connected WhatsApp client (`auto_reply.go:38-40`).
- `auto_reply.go:46-77`: the reply uses GOWA's own send allocation/pacing, then stores the sent reply in GOWA chat storage. It does not require ChiChi, a webhook, or ChiChi's authorization.
- `shouldAutoReply` (`auto_reply.go:19-28`) allows private inbound text DMs that are not from the account itself, not groups, not status broadcast, not private-chat-invalid, not edits, and not protocol/secret-encrypted wrappers.
- No runtime or database control was found: inspected REST route registration under `ui/rest/*.go` has no endpoint to read or change `WhatsappAutoReplyMessage` or other process-global settings; the setting is loaded once at process startup from environment/flags. There is no hot-reload or runtime environment mutation path in the inspected source.

### Effective running container state

- Container `gowa-whatsapp_go-1` is running image version `v10.8.0`.
- Container PID 1 runs `/app/whatsapp rest` through `/entrypoint.sh` (`exec su-exec gowauser /app/whatsapp "$@"`).
- Effective container environment includes `WHATSAPP_AUTO_REPLY`:
  - present: `true`
  - non-empty: `true`
  - length: `18`
  - value matches the pre-existing GOWA local placeholder text (value not reproduced here)
- Therefore GOWA auto-reply is **effective/enabled** in the running container. This was verified from the running container configuration and source behavior, not solely from `.env`.

### Independence from ChiChi

GOWA automatic replies can be sent independently whenever the connected device receives a qualifying private text message. They are not gated by ChiChi's inbound-only flags, ChiChi's allowlist, or ChiChi's webhook availability. A real inbound message to the currently connected GOWA device could therefore trigger an automatic WhatsApp reply even if ChiChi would ignore or store it.

## 2. Evidence Auto-Reply Is Disabled, or Exact Blocker

**Exact blocker:** GOWA auto-reply is enabled, and GOWA v10.8.0 provides no supported runtime mechanism to disable it in the running process. `WHATSAPP_AUTO_REPLY`/`--autoreply` is read into a process-global config value at startup only; there is no config API, database setting, or reload path. Clearing it requires changing container/process startup configuration and restarting or recreating the container.

**Action taken:** No disable attempt was made through restart, recreation, image change, logout, re-pair, or process tampering, because those operations are prohibited by this task's preservation/session constraints. The existing container, image, device session, and GOWA `.env` were preserved unchanged.

**Safest alternative (requires explicit maintenance authorization):**

1. Keep real WhatsApp traffic away from this connected device until corrected.
2. Schedule a controlled maintenance window with explicit approval to restart/recreate GOWA using the same image, network, storage volumes, and preserved session data, changing only the startup configuration so `WHATSAPP_AUTO_REPLY` is unset/empty (or `--autoreply=""`).
3. After restart, independently verify the new process has an empty `WHATSAPP_AUTO_REPLY`, confirm the existing device returns to `logged_in` / connected, and re-read the device webhook settings.
4. If the session does not survive, stop before connecting real traffic and re-pair through the approved process.

Until that maintenance step is approved and completed, GOWA auto-reply remains an active independent outbound-capable path.

## 3. Effective ChiChi Sender Allowlist State (Redacted)

Effective encrypted `gowa` gateway configuration loaded by the running ChiChi application:

- Gateway enabled: `true`
- Gateway type: `gowa`
- `allow_all`: `false`
- Allowed sender entries: `1`
- Blocked sender entries: `0`
- `observe_receipts`: `true`
- The single allowed entry matches the previously documented synthetic placeholder identity (value redacted). It is not a real authorized sender identity.
- Account matches the existing connected GOWA device (redacted, ends `***001`).
- Gateway secret exists (64 characters, not displayed) and was not changed.
- No changes were made to the allowlist, blocked list, `allow_all`, or gateway settings.

Authoritative local record checks:

- `chichi_contacts`: `0` rows
- `chichi_operators`: `0` rows
- `chichi_requests`: `0` rows
- `chichi_settings`: only `gateways` and `onboarding` rows
- `storage/app/gateways.json`: absent
- `CHICHI_GATEWAYS_FILE`: empty (encrypted DB setting is the authoritative source)

No explicitly approved real sender identity exists in the inspected authoritative local configuration.

## 4. Whether Any Real Authorized Sender Is Configured

**No.** There is no real authorized sender identity configured in ChiChi. Sender authorization configuration remains **pending**.

These are distinct conditions:

| Condition | Current status |
| --- | --- |
| Configured webhook connectivity | **Configured and verified** (device-specific callback to local ChiChi gate, HMAC secret, events `message,message.ack`) |
| Accepted sender authorization | **Restrictive but synthetic-only** (`allow_all=false`, one synthetic placeholder entry redacted, no real sender configured) |
| Actual successful message ingestion | **Synthetic ingestion verified** (`202 stored`, duplicate `200 duplicate`); no natural real WhatsApp message was sent or observed, and non-allowlisted synthetic sender returned `200 ignored` |

## 5. Device-Specific Webhook Read-Back

Verified through GOWA's supported device API without modifying the webhook:

| Field | Verified value |
| --- | --- |
| Target device | `***001` |
| Device count | `1` (no other device configured/modified) |
| Device state | `logged_in` |
| Connected / logged in | `true` / `true` |
| Webhook URL | `http://host.docker.internal:8082/api/webhooks/gowa` |
| Webhook events | `message,message.ack` |
| Secret set | `true` (existing HMAC secret; value not displayed) |
| Headers set | `false` |
| `webhook_insecure_skip_verify` | `false` |
| Global `WHATSAPP_WEBHOOK` | empty (length `0`) |
| Global `WHATSAPP_WEBHOOK_SECRET` | empty (length `0`) |
| Merge-global flag | `false` |
| Global env `webhook.site` present | `false` |

No drift was found and no device-webhook update was required.

## 6. ChiChi Inbound-Only Operational Diagnostics

### Runtime and configuration

- Runtime `/api/version`:

```json
{
  "inbound_enabled": true,
  "auto_reply_enabled": false,
  "automatic_replies_active": false,
  "live_messaging": false,
  "outbound_sending_enabled": false,
  "operating_mode": "inbound_only"
}
```

- `/api/health/ready`: `{"status":"ready","checks":{"database":"ok"}}`
- Effective local `.env` flags:
  - `CHICHI_GO_LIVE=false`
  - `CHICHI_INBOUND_ENABLED=true`
  - `CHICHI_AUTO_REPLY_ENABLED=false`
  - `CHICHI_WEBHOOK_GATE_LISTEN=127.0.0.1:8082`
  - `SERVER_HOST=127.0.0.2`, `SERVER_PORT=8081`
  - `CHICHI_GATEWAYS_FILE=` (empty)
- ChiChi supervisor `chichi.exe start` PID `36448` with five active children:
  - server PID `25124`
  - catalog worker PID `31452`
  - scheduler PID `3424`
  - webhook gate PID `21748`
  - chatbot worker PID `35260`
- Listeners remain loopback-only:
  - `127.0.0.2:8081` ChiChi application
  - `127.0.0.1:8082` webhook gate
  - `127.0.0.1:3000` GOWA Docker loopback binding
- Local SQLite DB `storage/chichi-go.sqlite`: `PRAGMA quick_check=ok`, 42 migrations, encrypted `gateways` setting present (1480 chars), no plaintext gateway config file.

### Centralized outbound authorization guard

- `services/gateways/outbound.go`: contexts without an explicit `true` authorization decision are denied. All outbound gateway methods check `OutboundAuthorized(ctx)` before attempting HTTP:
  - `SendText` (`services/gateways/delivery.go:31-33`)
  - `SendMedia` and `OperatorAction` (`services/gateways/operator.go`)
  - `SendAudio` (`services/gateways/outbound_audio.go`)
  - `SendSocial` (`services/gateways/social.go`)
  - `Activity` (`services/gateways/activity.go`)
- `services/controls.go:27-28`: `OutboundAuthorizedContext` grants authorization only when `LiveEnabled=true` and gateway configuration is valid. With `CHICHI_GO_LIVE=false`, every authorization context is denied.
- `services/inbox/process.go:31-56`: inbox worker returns without AI/agent execution when `LiveEnabled` is false; stored rows (`StatusStored`) always return without processing; pending/ready rows also return when automatic replies are disabled. Retries/recovery cannot bypass these checks.
- `services/gateways/outbound.go` logs `outbound_delivery_blocked` for denied operations.
- Provider/ADK execution is behind the disabled automatic pipeline; no provider configuration rows exist (`chichi_provider_configs=0`) and no ADK session rows exist (`chichi_adk_sessions=0`).
- Verified by tests:
  - `TestOutboundDeliveryFailsClosedWithoutAuthorization` passed
  - `TestOutboundGuardBlocksInboxWorkerRetryAndDirectPaths` passed
  - `TestWorkflowOutboundApprovalCannotSendWhileLiveDisabled` passed
  - `TestInboundOnlyConfigurationMatrix`, `TestInboundOnlyPersistenceIdempotencyAndRuntimeDiagnostics`, `TestInboundOnlyAcknowledgmentUpdatesReceiptWithoutAI`, `TestInboundOnlyRejectsInvalidAndOversizedRequests`, `TestInboundOnlyConfigDiagnostics` passed
  - All ChiChi packages passed `go test -count=1 ./...`

## 7. Synthetic Test Results

All synthetic tests used locally generated signed events sent only through the local ChiChi webhook gate or in-process test fixtures. No real WhatsApp message was sent and no synthetic event was injected into WhatsApp/GOWA.

### Active local path (after all controls inspection; gate via host and GOWA container)

Host `127.0.0.1:8082` with expected Host:

| Test | Result |
| --- | --- |
| Valid signed `webhook.test` | `200 {"status":"verified"}` |
| Valid signed synthetic message from allowed synthetic identity | `202 {"status":"stored"}` |
| Duplicate same message | `200 {"status":"duplicate"}` |
| Synthetic `message.ack` against a synthetic `sent` row | `200 {"status":"observed"}`; row receipt updated to `delivered`, metadata only |
| Unauthorized synthetic sender message | `200 {"status":"ignored"}`, no row created |
| Invalid signature | `401 {"status":"invalid_signature"}` |
| Malformed signed JSON | `400 {"status":"invalid_envelope"}` |
| Oversized 65,537-byte body | `413 {"status":"payload_too_large"}` |
| Forged Host `evil.invalid` | `421 {"status":"misdirected_request"}` |
| GET `/api/webhooks/gowa` | `405 {"status":"method_not_allowed"}` |
| GET `/up`, `/admin` | `404 {"status":"not_found"}` |
| POST `/api/webhooks/other`, `/send/message` via gate | `404 {"status":"not_found"}` |

GOWA container via `host.docker.internal:8082` (existing BusyBox `wget`):

| Test | Result |
| --- | --- |
| DNS resolve `host.docker.internal` | succeeded |
| Valid signed `webhook.test` | `200 {"status":"verified"}` |
| Duplicate signed message | `200 {"status":"duplicate"}` |
| Unauthorized synthetic sender message | `200 {"status":"ignored"}` |
| Invalid signature | `401` |
| Malformed payload | `400` |
| Oversized payload | `413` |
| Forged Host | `421` |
| GET `/api/webhooks/gowa` | `405` |
| GET `/up`, `/admin`, `/devices` | `404` |
| POST `/send/message`, `/api/webhooks/other` | `404` |
| Direct app route `http://host.docker.internal:8081/up` | connection refused |

Synthetic cleanup:

- Synthetic pre-test sent row had receipt delivered and was removed by its exact event key + outgoing ID + status + receipt match.
- Synthetic stored message row was removed by its exact synthetic event key and status.
- Final `chichi_messages=0`, `jobs=0`, `failed_jobs=0`, `chichi_ai_usage=0`, `chichi_adk_sessions=0`; no existing user data was deleted.
- Log hygiene checks showed no secret, signature pattern, synthetic message body, or auth header content.

## 8. Evidence of Zero AI/ADK Execution

Final runtime database counts after all synthetic tests and cleanup:

| Table | Rows |
| --- | --- |
| `chichi_ai_usage` | `0` |
| `chichi_adk_sessions` | `0` |
| `chichi_acceptance_model_requests` | `0` |
| `chichi_acceptance_model_budgets` | `0` |
| `chichi_provider_configs` | `0` |
| `chichi_model_routes` | `0` |
| `chichi_messages` | `0` |
| `jobs` | `0` |
| `failed_jobs` | `0` |

Inbound-only feature tests use provider and gateway spies and assert `providerHits=0` and `gatewayHits=0` for stored messages, acknowledgment events, worker retries, direct outbound calls, and workflow approval attempts. No provider API, ADK runtime, or model request was invoked during this audit.

## 9. Evidence of Zero Outbound GOWA HTTP Requests

- This task made only read-only GOWA administrative API `GET` requests (`/app/info`, `/devices`, device status, device webhook read-back) plus local Docker inspection. It never called any GOWA `/send/*`, media, audio, status, or social endpoint.
- The synthetic `/send/message` path test was sent to ChiChi's local webhook gate, which returned `404` locally and never forwarded to GOWA or made an outbound HTTP request.
- ChiChi's centralized outbound guard blocked all outbound attempts in tests and runtime because `LiveEnabled=false`; test server/proxy spies recorded zero outbound calls.
- GOWA recent log observation showed `0` send/auto-reply matches and `0` webhook-forwarding matches; no real incoming event existed to trigger delivery.
- No automatic reply job was created (`jobs=0`, `failed_jobs=0`) and no automatic AI delivery occurred.

## 10. Confirmation That No Real WhatsApp Message Was Sent

- No real WhatsApp message was sent or requested.
- No GOWA send/media/audio/social endpoint was called.
- No real provider API or ADK request was invoked.
- No synthetic event was delivered to GOWA's WhatsApp session; synthetic events went only to ChiChi's local HTTP gate or test fixtures.
- No natural inbound WhatsApp message arrived during the observation window (`chichi_messages=0` after synthetic cleanup).

## 11. Confirmation That GOWA Container and Device Session Were Preserved

| Item | Verified state |
| --- | --- |
| Container | `gowa-whatsapp_go-1` |
| Container ID | `413766c8d34f87009c307973b93675c9ce070c9873c06e7e14d82d8d7268073c` |
| Started at | `2026-12-22T06:48:25.843756904Z` (unchanged) |
| Image ID | `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc` |
| Version / HTTP response | `v10.8.0` / `/app/info` HTTP `200` |
| Status | `running` |
| Device | `***001`, `logged_in`, connected=`true`, logged_in=`true`, exactly one device |
| Network / IP | `gowa_default` / `172.18.0.2` |
| Port mapping | `3000/tcp -> 127.0.0.1:3000` |
| GOWA compose SHA-256 | `14C2CF45B86472747BCED9DFA16FF3F5D0D13A390D3C1CD0BCD847EAC7E5C860` (unchanged) |
| GOWA `.env` SHA-256 | `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8` (unchanged) |
| Global webhook | empty; secret empty; merge-global `false` |
| Device webhook | intact and read back unchanged |

No container restart, recreation, logout, re-pair, session replacement, image change, compose edit, `.env` edit, or device modification was performed.

## 12. Confirmation That No Public Exposure Was Introduced

- Only loopback listeners exist: `127.0.0.2:8081`, `127.0.0.1:8082`, `127.0.0.1:3000`.
- No listener on `0.0.0.0`, LAN interface, port `80`, or port `443`.
- `cloudflared` processes: `0`; `ngrok` processes: `0`; neither CLI exists.
- User `.cloudflared` directory: absent; Cloudflare `ProgramData` tunnel/certificate files: `0`.
- Windows Firewall profiles remain enabled with default inbound action `NotConfigured`; no firewall rules changed.
- No public tunnel, domain, reverse proxy, DNS record, or firewall rule was created.

## 13. Git Status and Modified-File Inventory

### ChiChi

- Branch `main`; HEAD `34be867cf0f0644586fa02da9890e2abf1bcc09a` (unchanged).
- Pre-existing dirty/untracked work from prior tasks preserved; no commits, pushes, branches, resets, stashes, cleans, or reverts.
- Working tree before creating this report: 203 status entries (`124` tracked modified / `79` untracked), including all prior reports and source changes.
- This task added only `CHICHI_FINAL_INBOUND_SAFETY_READINESS_REPORT.md`; final status expected `204` entries (`124` modified / `80` untracked). Temporary probe helper source and private temp artifacts were removed.
- No ChiChi source, `.env`, database schema, gateway setting, or runtime configuration was modified by this task.
- Local `.env` SHA-256 unchanged: `9E48147C9E8F55237CF53732C2876B3F21E705F16067181CC51AD98C8524F2EF`.
- `git diff --check` passed.

### GOWA

- Branch `main`; HEAD `1135b75642bff0f1e597065c3660363282d39d50` (unchanged).
- Working tree status remains only pre-existing `M docker-compose.yml`; no source/config/compose/`.env` edits by this task.
- `git diff --check` passed.
- `docker compose config --quiet` passed.

### Verification commands

- `go test -count=1 ./...`: passed all packages.
- `go vet ./...`: passed (exit 0).
- Targeted inbound-only/outbound-guard tests: passed.
- `git diff --check` ChiChi and GOWA: passed.
- GOWA `docker compose config --quiet`: passed.

## 14. Remaining Requirements Before Accepting Real WhatsApp Traffic

1. **Disable GOWA auto-reply in an approved maintenance operation:** restart/recreate GOWA with `WHATSAPP_AUTO_REPLY` empty/unset (or `--autoreply=""`) using the existing image/network/storage, then verify the running process no longer has a non-empty auto-reply setting and the existing device session is still `logged_in`. Do not accept real traffic until this is confirmed.
2. **Configure an explicitly authorized real sender identity in ChiChi:** the current single allowlist entry is a synthetic placeholder. Replace/add only the owner-approved real sender identity in a separate authorized change, keep `allow_all=false`, and verify without exposing phone numbers or broadening access.
3. **Re-verify after maintenance:** confirm the device-specific webhook read-back remains exact, global `WHATSAPP_WEBHOOK` remains empty, ChiChi remains `inbound_only` with `CHICHI_GO_LIVE=false` and `CHICHI_AUTO_REPLY_ENABLED=false`, and no auto-reply/outbound regression occurs.
4. **Operational monitoring:** after safe GOWA auto-reply disablement and sender authorization, test with owner-approved real sender traffic or explicitly approved end-to-end verification, and confirm persistence/deduplication/no AI/no outbound under the final configuration.
