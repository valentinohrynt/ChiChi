# ChiChi — Local-Only GOWA Device Webhook Activation Report

Date: 2026-12-22
ChiChi repository: `D:\chatbot\ChiChi` (branch `main`, HEAD `34be867cf0f0644586fa02da9890e2abf1bcc09a`)
GOWA repository/workspace: `D:\chatbot\gowa\src` / `D:\chatbot\gowa` (branch `main`, HEAD `1135b75642bff0f1e597065c3660363282d39d50`)

## A. Final Classification

**B. DEVICE WEBHOOK CONFIGURED, LIVE DELIVERY NOT YET OBSERVED**

The intended device-specific GOWA webhook for device `***001` is configured and read back successfully. ChiChi is running locally in verified inbound-only mode, the local webhook gate and HMAC validation pass all synthetic end-to-end checks from both Windows host and the GOWA container, and the callback path is restricted to the verified local loopback topology. No natural WhatsApp inbound event arrived during the observation window, so actual naturally occurring end-to-end delivery is classified as pending (no real message was sent or requested to test it).

## B. Activation Evidence

### ChiChi runtime status

- Running via supported supervisor `D:\chatbot\ChiChi\chichi.exe start`.
- Supervisor PID `36448`; active child processes:
  - server PID `25124`
  - `queue:work --queue=catalog` PID `31452`
  - `schedule:work` PID `3424`
  - `webhook:gate` PID `21748`
  - `queue:work --queue=chatbot` PID `35260`
- Listeners verified:
  - `127.0.0.2:8081` — ChiChi application (loopback Windows alias)
  - `127.0.0.1:8082` — webhook gate
  - `127.0.0.1:3000` — GOWA Docker loopback binding only
- Effective `/api/version` output from the running application:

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

- `/api/health/ready`: `{"status":"ready","checks":{"database":"ok"}}`.
- `/up`: HTTP `200`.
- `chichi:config-check`: valid with the existing legacy AI-provider warning only.
- Database target: local `D:\chatbot\ChiChi\storage\chichi-go.sqlite`; `PRAGMA quick_check=ok`; 42 applied migrations; no migration was needed or run; final `chichi_messages=0`, `jobs=0`, `failed_jobs=0`, `chichi_ai_usage=0`, `chichi_adk_sessions=0`.
- Encrypted gateway setting remains active (`chichi_settings` row `gateways`, ciphertext length 1480); no plaintext gateway config file exists.

### GOWA device-specific webhook read-back

Activation used the installed GOWA v10.8.0 device-specific administrative API after source/API contract verification:

- Route: `PATCH /devices/{redacted-device-id}/webhook`
- Request fields used: `webhook_url`, `webhook_secret`, `webhook_events`, `webhook_headers`, `webhook_insecure_skip_verify`
- API response code: `SUCCESS`
- Independent read-back via `GET /devices/{redacted-device-id}/webhook`:

| Field | Verified value |
| --- | --- |
| Device | `***001` (exactly one GOWA device; existing device matched ChiChi account) |
| Webhook URL | `http://host.docker.internal:8082/api/webhooks/gowa` |
| Event subscription | `message,message.ack` |
| Secret set | `true` (existing ChiChi gateway HMAC secret reused; no secret printed) |
| Headers set | `false` |
| `webhook_insecure_skip_verify` | `false` |
| Device state | `logged_in` |
| Connected / logged in | `true` / `true` |
| Global `WHATSAPP_WEBHOOK` | empty (length `0`) |
| Global webhook secret | empty (length `0`) |
| Merge global flag | `false` |
| Active env `webhook.site` present | `false` |

GOWA v10.8.0 source confirms:

- `message` and `message.ack` are supported event constants.
- Device-specific `webhook_events` uses comma-separated names with case-insensitive trimmed matching.
- GOWA signs the exact JSON body with `X-Hub-Signature-256: sha256=<64-hex HMAC-SHA256>`.
- Device webhook policy is read from the device storage for deliveries; no container recreation, logout, restart, or session replacement was performed.

### HMAC verification evidence

- Existing ChiChi encrypted `gowa` gateway secret was reused; no new API key or HMAC secret was generated and no secret was displayed.
- The same secret was submitted in the authorized GOWA device-specific webhook `PATCH`; read-back confirms `webhook_secret_set=true` and the callback URL/event settings exactly match the ChiChi receiver config.
- Synthetic verification from Windows host and from the GOWA container through `host.docker.internal:8082`:
  - valid signed `webhook.test` -> `200 {"status":"verified"}`
  - invalid signature -> `401 {"status":"invalid_signature"}`
  - correctly signed malformed JSON -> `400 {"status":"invalid_envelope"}`
  - oversized 65,537-byte body -> `413 {"status":"payload_too_large"}`
- Raw body bytes, `Content-Type`, and `X-Hub-Signature-256` are preserved by the local gate; HMAC verification occurs in ChiChi before envelope trust.

## C. Inbound-Only Guarantees

Local effective configuration (ignored `.env`, SHA-256 `9E48147C9E8F55237CF53732C2876B3F21E705F16067181CC51AD98C8524F2EF`):

- `CHICHI_INBOUND_ENABLED=true`
- `CHICHI_AUTO_REPLY_ENABLED=false`
- `CHICHI_GO_LIVE=false`
- `CHICHI_GATEWAYS_FILE=` empty; encrypted gateway setting loaded from database
- `CHICHI_WEBHOOK_GATE_LISTEN=127.0.0.1:8082`
- `SERVER_HOST=127.0.0.2`, `SERVER_PORT=8081`

Verified guarantees:

- `CHICHI_INBOUND_ENABLED=true`: real inbound messages are accepted and durably persisted with status `stored`.
- `CHICHI_AUTO_REPLY_ENABLED=false`: no automatic AI reply path is enabled.
- `CHICHI_GO_LIVE=false`: live outbound authorization is false at the centralized gateway boundary.
- AI/ADK execution disabled for inbound-only messages: provider/ADK tables remained `0`; inbound-only tests use provider spies with `0` hits; `inbox.Process` skips stored/disabled rows before AI/ADK/automation.
- Outbound messaging disabled: `outbound_sending_enabled=false`; gateway boundary rejects unauthorized sends before HTTP and all application paths attach authorization only when `LiveEnabled=true`.
- No automatic replies: no queue job was created in synthetic inbound-only verification (`jobs=0`); stored rows never enter `pending`/`ready`.
- No outbound GOWA HTTP request: no GOWA `/send/*`, media, audio, status, or social endpoint was called; no provider API was called.

## D. Security Evidence

### Local path tests after activation

Host through `127.0.0.1:8082` with expected Host:

| Test | Result |
| --- | --- |
| GET `/api/webhooks/gowa` | `405` |
| GET `/up` | `404` |
| GET `/admin` | `404` |
| Forged Host `evil.invalid` | `421` |
| Invalid signature | `401` |
| Malformed signed JSON | `400` |
| Oversized 65,537-byte body | `413` |
| Valid signed `webhook.test` | `200 {"status":"verified"}` |
| Valid signed synthetic message | `202 {"status":"stored"}` |
| Duplicate same message | `200 {"status":"duplicate"}` |

GOWA container via existing BusyBox `wget` to `http://host.docker.internal:8082`:

| Test | Result |
| --- | --- |
| DNS resolve `host.docker.internal` | succeeded |
| Valid signed `webhook.test` | `200 {"status":"verified"}` |
| Invalid signature | `401` |
| Malformed signed JSON | `400` |
| Duplicate signed synthetic message | `200 {"status":"duplicate"}` |
| Oversized body | `413` |
| GET `/api/webhooks/gowa` | `405` |
| GET `/up`, `/api/health/ready`, `/api/version`, `/admin`, `/devices` | `404` |
| POST `/send/message`, `/api/mcp`, `/api/webhooks/other` | `404` |
| Forged Host `evil.invalid` | `421` |
| Direct app route `http://host.docker.internal:8081/up` | Connection refused (exit `1`) |

### Gateway route and network restrictions

- Gate binds only `127.0.0.1:8082`; accepts only exact `POST /api/webhooks/gowa`, only expected Host `host.docker.internal`, max 65,536-byte body, no redirects/proxies/retries/caching/body-or-auth logging.
- ChiChi application binds only `127.0.0.2:8081`; not reachable from the GOWA container through `host.docker.internal`.
- No listener on `0.0.0.0`, LAN interfaces, ports `80`, or `443`.
- No Cloudflare/`cloudflared` process or CLI, no `.cloudflared` config/tunnel files, no ngrok process/CLI, no tunnel/reverse proxy/public hostname/DNS record created.
- Windows Firewall profiles remain enabled with unchanged default inbound actions; no firewall rules changed.

### Sender and message policy findings

- ChiChi `gowa` gateway: `enabled=true`, `type=gowa`, `allow_all=false`, `allowed_count=1`, `blocked_count=0`, `observe_receipts=true`; allowlist contains the existing synthetic placeholder entry from the prior verification report (value redacted), and was **not** changed or broadened.
- ChiChi `NormalizeText` retains direct-message-only behavior: only direct inbound messages (`chat_id`/`from` matching WhatsApp direct JID, `is_from_me=false`, not group/recovered/view-once/ephemeral, supported text/non-unsupported media) whose sender matches the existing allowlist will be persisted as `stored`.
- A synthetic non-allowlisted sender event returned `200 {"status":"ignored"}` and created no row; group/from-me/unsupported events follow existing ignore rules.
- `message.ack` events are passed to the existing `Observe` receipt mechanism when inbound is enabled; they update existing `sent` outgoing-row receipt metadata without AI/queue/outbound activity. No outgoing messages exist in the local database.
- Privacy: no API keys, HMAC secrets, authorization headers, full phone numbers, message bodies, or signatures appear in this report or active logs. Active ChiChi log hygiene checks showed no signature pattern, no synthetic body, and no auth/secret content. Raw GOWA recent log observation showed no forwarding activity during the window.

## E. Data and Privacy

- Synthetic signed `webhook.test`, invalid, malformed, oversized, forged-host, route, and synthetic direct-message events were used; no real WhatsApp messages were sent or requested.
- Pre-activation synthetic message was persisted (`202 stored`), duplicate returned `200 duplicate`, database showed one `stored` row with `jobs=0`, `ai_usage=0`, `adk_sessions=0`; the exact synthetic pre-activation row was removed before activation.
- Post-activation synthetic message was persisted (`202 stored`) from the host and duplicate acknowledged (`200 duplicate`) from the GOWA container; database showed `stored`, `jobs=0`, `failed_jobs=0`, `ai_usage=0`, `adk_sessions=0`; the exact synthetic post-activation row was removed afterward using its exact synthetic event key.
- Final local database: `chichi_messages=0`, `jobs=0`, `failed_jobs=0`, `chichi_ai_usage=0`, `chichi_adk_sessions=0`.
- No naturally occurring inbound event arrived during the observation window; `chichi_messages` remained `0` after synthetic cleanup, and GOWA recent log counts showed no forwarding/delivery activity. Therefore no natural message was persisted and live delivery evidence remains pending.
- No message content, sender number, secret, or credential was displayed in terminal output or report.

## F. Preservation Evidence

| Item | Verified state |
| --- | --- |
| GOWA container ID | `413766c8d34f87009c307973b93675c9ce070c9873c06e7e14d82d8d7268073c` |
| Container started | `2026-12-22T06:48:25.843756904Z` (unchanged) |
| Image ID | `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc` |
| GOWA version / health | `v10.8.0` / HTTP `200` |
| Device | `***001`, `logged_in`, connected=true, logged_in=true |
| Device count | `1`; no other devices modified |
| Network / port | `gowa_default`, `172.18.0.2`; `3000/tcp -> 127.0.0.1:3000` |
| Global webhook | `WHATSAPP_WEBHOOK` length `0`; global secret length `0`; merge-global `false`; no `webhook.site` |
| Device webhook | Callback `http://host.docker.internal:8082/api/webhooks/gowa`; events `message,message.ack`; secret set; headers unset; TLS verification enabled |
| GOWA compose hash | `14C2CF45B86472747BCED9DFA16FF3F5D0D13A390D3C1CD0BCD847EAC7E5C860` (unchanged) |
| GOWA `.env` hash | `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8` (unchanged) |

- No `docker compose down`, container recreation, restart, logout, re-pair, device replacement, or session mutation occurred.
- No GOWA SendText/media/audio/status/social endpoint was called; no real WhatsApp outbound message was sent.
- No public tunnel, DNS/zone change, firewall change, or public exposure was introduced.
- Pre-existing GOWA `WHATSAPP_AUTO_REPLY` remains unchanged in local GOWA configuration; it was not triggered by this task. See remaining limitations.

## G. Verification and Git

### Commands and results

- ChiChi `go test -count=1 ./...`: **passed** all packages.
- ChiChi `go vet ./...`: **passed** (exit 0).
- ChiChi `git diff --check`: **passed** (exit 0).
- GOWA `docker compose config --quiet`: **passed** (exit 0).
- GOWA `git diff --check`: **passed** (exit 0).
- Final runtime `/api/version`: verified `inbound_enabled=true`, `auto_reply_enabled=false`, `automatic_replies_active=false`, `live_messaging=false`, `outbound_sending_enabled=false`, `operating_mode=inbound_only`.
- GOWA device read-back: verified exact callback URL, events `message,message.ack`, secret set true, headers unset, TLS verification enabled, device `***001` connected/logged in, global webhook empty.
- Final public exposure audit: no cloudflared/ngrok process or CLI, no tunnel files/config, no public listeners, firewall profiles unchanged.

### Git and changed-file inventory

- **ChiChi**:
  - Branch `main`; HEAD `34be867cf0f0644586fa02da9890e2abf1bcc09a`.
  - Pre-existing dirty/untracked work from prior tasks preserved; no commits, pushes, branches, resets, stashes, cleans, or reverts.
  - Working tree before this report: 202 status entries (124 tracked modified / 78 untracked) including all prior reports and source changes; this task added only `CHICHI_LOCAL_ONLY_GOWA_DEVICE_WEBHOOK_ACTIVATION_REPORT.md` (final status after report: 203 entries).
  - Local `.env` unchanged by this task; hash remains `9E48147C9E8F55237CF53732C2876B3F21E705F16067181CC51AD98C8524F2EF`.
  - Local database final remains 42 migrations, 0 messages/jobs, no schema change; ignored runtime logs/binary remain; temporary activation probe source/artifacts and secret-bearing private files were removed.
- **GOWA**:
  - Branch `main`; HEAD `1135b75642bff0f1e597065c3660363282d39d50`.
  - Git working-tree status remains only pre-existing `M docker-compose.yml`; no source, compose, or `.env` change by this task.
  - The authorized change is the persistent device-specific webhook record for device `***001` in GOWA's local storage via its API. No other device or global webhook setting changed.

### Remaining limitations / recommended next step

1. **Natural end-to-end delivery pending:** No natural WhatsApp message arrived during the task; live delivery is classified as pending (B). Future naturally occurring inbound events must be monitored without printing contents/full sender numbers; confirm GOWA delivery, ChiChi 200 stored, dedupe, no AI/ADK, no jobs/outbound.
2. **Existing sender allowlist is synthetic placeholder:** ChiChi's existing `gowa` gateway has `allow_all=false` with one synthetic placeholder allowlist entry (redacted); preservation constraints forbade changing it. Real senders outside that entry will be ignored until the owner intentionally configures the authorized sender allowlist in a separate change.
3. **Pre-existing GOWA auto-reply:** GOWA's local `.env` already had non-empty `WHATSAPP_AUTO_REPLY`; it was not changed because GOWA container/config preservation is mandatory. Because this is an independent GOWA feature, review/disable it if unintended before allowing real WhatsApp traffic to reach the connected device.
4. **No public infrastructure:** No public domain, TLS ingress, tunnel, reverse proxy, or monitoring was created; this is intentionally local-only and not production deployment.
5. ChiChi runs manually via `chichi.exe start`; no Windows service/reboot persistence was installed.
