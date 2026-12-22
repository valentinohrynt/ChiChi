# ChiChi — Local-Only GOWA Integration Audit and Remediation Report

Date: 2026-12-22
ChiChi repository: `D:\chatbot\ChiChi` (branch `main`, HEAD `34be867cf0f0644586fa02da9890e2abf1bcc09a`)
GOWA repository/workspace: `D:\chatbot\gowa\src` / `D:\chatbot\gowa` (branch `main`, HEAD `1135b75642bff0f1e597065c3660363282d39d50`)

## 1. Final Classification

**B. LOCAL CONNECTIVITY VERIFIED, WEBHOOK ACTIVATION PENDING**

A secure local-only route was implemented and verified end to end against a disposable ChiChi staging instance from the running GOWA container. The GOWA device-specific webhook was **not** configured or activated, and no production/local ChiChi `.env`, database, or GOWA configuration was changed. Owner authorization is still required before applying the local configuration and activating the device webhook.

## 2. Actual Architecture and Communication Path

### Observed runtime state before changes

- **ChiChi** is a Go application intended to run directly on Windows. It was **not running** during the audit: no process was listening on port `8081`, no ChiChi container existed, and no staging process remained.
- ChiChi’s local `.env` configures `APP_ENV=local`, `SERVER_HOST=127.0.0.1`, `SERVER_PORT=8081`, `APP_URL=http://127.0.0.1:8081`, SQLite (`storage/chichi-go.sqlite`), `CHICHI_GO_LIVE=false`, and an empty `CHICHI_GATEWAYS_FILE`.
- ChiChi’s SQLite `chichi_settings` table contains only the `onboarding` row; no `gateways` row exists and no inbound GOWA gateway was configured. `chichi_messages` count is `0`.
- **GOWA** runs in Docker as container `gowa-whatsapp_go-1` (image `gowa-whatsapp_go`, image ID `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc`, version `v10.8.0`) on the `gowa_default` bridge network at `172.18.0.2`.
- GOWA’s only published port is `127.0.0.1:3000:3000`. Its app listens on port `3000` inside the container.
- GOWA’s global `WHATSAPP_WEBHOOK` is empty (length `0`), `WHATSAPP_WEBHOOK_SECRET` is empty, `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`, and no `webhook.site` entry exists in active configuration. The device `***001` is `logged_in`/connected; its device-specific webhook URL, secret, headers, and events are all unset.

### Network-path verification

Using existing container tools and temporary host-only test listeners (removed after probing):

- `host.docker.internal` inside the GOWA container resolves to Docker Desktop’s host gateway (`192.168.65.254` for IPv4 traffic; DNS also advertises an IPv6 address).
- Docker Desktop’s `host.docker.internal` proxy reaches Windows listeners bound specifically to `127.0.0.1` (verified with temporary listeners and GOWA’s host-published `:3000` health endpoint).
- It does **not** reach listeners bound to `127.0.0.2` (connection refused from the container while local Windows access to `127.0.0.2` succeeded).
- A request to the Windows LAN address against a `127.0.0.1` listener was blocked.
- `localhost`/`127.0.0.1` inside the GOWA container therefore does not refer to the Windows host; the verified host route is `host.docker.internal`.

### Selected safe local topology

```text
GOWA container (gowa_default, 172.18.0.2)
  -> http://host.docker.internal:8082/api/webhooks/gowa
  -> Docker Desktop host proxy to Windows 127.0.0.1:8082
  -> ChiChi webhook:gate on 127.0.0.1:8082
       - accepts only Host host.docker.internal, exact POST /api/webhooks/gowa
       - strips unrelated headers, caps body at 65,536 bytes, no redirect/retry/cache/logging
  -> http://127.0.0.2:8081/api/webhooks/gowa
  -> ChiChi main application on Windows loopback alias 127.0.0.2:8081
       - HMAC verification and envelope handling remain in ChiChi
       - admin/health/version/MCP/gateway REST endpoints are not reachable on 8081 via host.docker.internal
```

Why this is safer than using the existing `127.0.0.1:8081` app directly:

- Binding the ChiChi app to the loopback alias `127.0.0.2` keeps it local to Windows while excluding it from Docker Desktop’s `host.docker.internal` proxy.
- The webhook-only gate is bound to `127.0.0.1` and only exposes the exact GOWA webhook endpoint. There is no LAN exposure, no public exposure, and no firewall change.
- The gate requires Host `host.docker.internal`, rejects forged/mismatched hosts, and does not expose admin, health, readiness, version, MCP, device, or send-message paths.
- No reverse proxy, tunnel, or public hostname is introduced. The path is local loopback only.

## 3. Relevant Runtime Configuration (Secrets Redacted)

| Area | Observed / staging configuration |
| --- | --- |
| ChiChi mode | Direct Windows Go process (not running during audit; staging binary built from current working tree) |
| ChiChi local app bind | Existing `.env`: `127.0.0.1:8081`; staging proof: `127.0.0.2:18432` |
| ChiChi webhook route | `POST /api/webhooks/{gateway}` implemented in `routes/webhooks.go` and `handlers/webhooks/webhooks.go`; configured gateway ID for this task is `gowa` |
| ChiChi HMAC | `gateways.Verify` requires `X-Hub-Signature-256: sha256=<64 hex HMAC-SHA256 of raw body>` with secret length >= 32 |
| ChiChi body limit | 65,536 bytes via `http.MaxBytesReader`; malformed/oversized rejected |
| ChiChi gateway config | Existing: `.env` `CHICHI_GATEWAYS_FILE=` empty, no `gateways` row in SQLite. Staging only: temporary `gateways.local.json` with gateway `gowa`, type `gowa`, GOWA REST URL `http://127.0.0.1:3000`, actual device ID as account/device, explicit synthetic allowlist `<redacted-synthetic-sender>`, `allow_all=false`, existing GOWA basic-auth credentials, ephemeral 64-hex HMAC secret |
| ChiChi live messaging | Existing and staging: `CHICHI_GO_LIVE=false` |
| ChiChi logs | `requestlog` logs only method, sanitized route, status, duration, outcome, request ID; no body/headers/query/auth; staging logs checked clean |
| GOWA container/network | `gowa-whatsapp_go-1`, `gowa_default` (`172.18.0.2`), image `gowa-whatsapp_go`, version `v10.8.0` |
| GOWA published port | `127.0.0.1:3000:3000` only |
| GOWA webhook global | `WHATSAPP_WEBHOOK` length `0`; `WHATSAPP_WEBHOOK_SECRET` length `0`; `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`; no `webhook.site` in `.env`, compose, or container environment |
| GOWA device webhook | Device masked `***001`; `webhook_url` unset, `webhook_secret` unset, `webhook_headers` unset, `webhook_events` empty |
| GOWA session | Device **001** state `logged_in`, `is_connected=true`, `is_logged_in=true`; health HTTP `200` |
| New staging gate env | `CHICHI_WEBHOOK_GATE_LISTEN=127.0.0.1:18433`, `CHICHI_WEBHOOK_GATE_UPSTREAM=http://127.0.0.2:18432`, `CHICHI_WEBHOOK_GATE_HOST=host.docker.internal` (all temporary and removed) |
| Secrets handling | APP_KEY, admin password, staging HMAC secret, and GOWA basic-auth credentials were generated/read only in memory or ACL-restricted temporary files, never printed in reports, and staging files were deleted. No API keys were created or requested. |

No repo `.env`, GOWA `.env`, GOWA compose file, production database, or GOWA session configuration was modified.

## 4. Source and Configuration Changes

Only narrowly scoped local-ingress code and tests were added:

- `services/webhookgate/gate.go` — new loopback-only webhook ingress:
  - validates listen address is a loopback IP and upstream is loopback HTTP without credentials/path/query;
  - binds only loopback, rejects non-POST and non-exact paths, rejects Host mismatch (`421`), limits body to `65536` bytes (`413`), preserves exact raw body and GOWA signature/request headers, does not forward `Authorization` or `Cookie`, disables proxy inheritance and redirects, applies bounded timeouts, and does not log requests;
  - forwards only to `http://<loopback-upstream>/api/webhooks/gowa`.
- `services/webhookgate/gate_test.go` — unit tests for config validation, exact-route/Host/method rejection, raw-body and header preservation, sensitive-header stripping, 64 KiB boundary/oversized rejection, upstream failure handling, and graceful run/shutdown.
- `webhook_gate.go` — loads existing `.env`/process environment via framework config, derives loopback upstream from `SERVER_HOST`/`SERVER_PORT` if not explicit, supports opt-in `webhook:gate` command, and emits no secrets.
- `webhook_gate_test.go` — tests disabled default, derived upstream, and rejection of non-loopback listen/upstream.
- `main.go` — dispatches the new `webhook:gate` subcommand. Existing pre-existing working-tree edits in this file were preserved; only the command dispatch was added.
- `runtime.go` — adds `webhook:gate` as a supervised child only when `CHICHI_WEBHOOK_GATE_LISTEN` is configured; default behavior is unchanged.

Rationale: ChiChi runs on Windows and GOWA is in a standalone Docker bridge network. Although `host.docker.internal` can reach Windows `127.0.0.1`, pointing GOWA at ChiChi’s full `127.0.0.1:8081` app would expose admin, health, version, MCP, and other routes to the container. Binding ChiChi’s main app to loopback alias `127.0.0.2` and adding a loopback-only webhook gate on `127.0.0.1` gives least-privilege reachability without firewall changes, public listeners, Docker port additions, or changes to GOWA.

### Compatibility audit result

- GOWA signs each delivery with `X-Hub-Signature-256: sha256=<hex>` where the hex is HMAC-SHA256 of the exact marshaled JSON body using the configured webhook secret. ChiChi’s `gateways.Verify` expects the same format and validates before JSON decoding.
- GOWA sends top-level `event`, `device_id`, `device_jid`, `timestamp`, and `payload` (plus `X-Webhook-Request-Id` and timestamp signature headers). ChiChi decodes `event`, `device_id`, and `payload` and ignores extra fields. GOWA populates `device_id` from the registered device slot ID; the staging gateway `account` matched the actual GOWA device ID.
- GOWA message payload fields (`id`, `chat_id`, `from`, `is_from_me`, `body`, etc.) match ChiChi’s `NormalizeText` expectations for direct WhatsApp text messages. No incompatible format or signature mechanism was found, so no verification bypass was introduced.
- Existing ChiChi implementation verifies the body signature only; it does not check GOWA’s separate `X-Webhook-Timestamp` header. That behavior was unchanged.

## 5. Local Connectivity and Security Test Results

### Isolated staging setup

- Built current ChiChi working tree to an ACL-restricted temporary staging directory.
- Fresh disposable SQLite database in the staging directory; `42 migrations ran.`; `chichi:config-check` returned `Configuration is valid.`
- Staging app bound `127.0.0.2:18432`; staging gate bound `127.0.0.1:18433`; `CHICHI_GO_LIVE=false`; synthetic gateway config with ephemeral HMAC secret; no production data touched.
- Actual route inventory confirmed `POST /api/webhooks/{gateway}`, `GET|HEAD /up`, `GET|HEAD /api/version`, `/api/health/live`, `/api/health/ready`, and `POST /api/mcp` exist; `/admin` is present but only accessible on the Windows loopback alias, not through the gate.

### Windows-host checks (through the loopback gate and app alias)

| Test | Result |
| --- | --- |
| ChiChi app `/up` on `127.0.0.2:18432` | `200` |
| ChiChi `/admin` directly on `127.0.0.2:18432` | `401` (auth protected, reachable only on Windows loopback alias) |
| Gate `GET /api/webhooks/gowa` with expected Host | `405 {"status":"method_not_allowed"}`, `Allow: POST` |
| Gate `GET /up` and `GET /admin` with expected Host | `404 {"status":"not_found"}` |
| Gate forged `Host: evil.invalid` | `421 {"status":"misdirected_request"}` |
| Valid signed `webhook.test` (GOWA-shaped envelope) | `200 {"status":"verified"}` |
| Invalid signature | `401 {"status":"invalid_signature"}` |
| Correct signature over malformed JSON | `400 {"status":"invalid_envelope"}` |
| Valid signed message event with `CHICHI_GO_LIVE=false` | `503 {"status":"migration_not_ready"}`; no message persisted |
| Oversized 65,537-byte body | `413 {"status":"payload_too_large"}` |

### GOWA-container path checks using existing BusyBox `wget`

No tools were installed into the container and no GOWA config was changed. The container sent HTTP requests to `http://host.docker.internal:18433/api/webhooks/gowa`:

| Test from GOWA container | Observed HTTP status |
| --- | --- |
| DNS resolution of `host.docker.internal` | Succeeded |
| Valid signed synthetic `webhook.test` | `200` (`{"status":"verified"}`) |
| Invalid signature | `401` |
| Malformed signed JSON | `400` |
| Valid signed message event while live off | `503` |
| Oversized 65,537-byte body | `413` |
| `GET /api/webhooks/gowa` | `405` |
| `GET /up` | `404` |
| `GET /api/health/ready` | `404` |
| `GET /api/version` | `404` |
| `GET /admin` | `404` |
| `GET /devices` | `404` |
| `POST /send/message` | `404` |
| `POST /api/mcp` | `404` |
| `POST /api/webhooks/other` | `404` |
| Forged `Host: evil.invalid` | `421` |
| Direct app route `http://host.docker.internal:18432/up` | Connection refused (exit `1`) |

Note: BusyBox `wget` does not print error response bodies for HTTP error statuses, so response JSON bodies were verified from the host side through the same gate; the container side verified every HTTP status listed above. No response body contained data from a real user or WhatsApp message.

### Database, message, and logging checks

- Staging database counts: `85` tables, `0` `chichi_messages`, `0` `chichi_offerings`, `0` `chichi_knowledge`.
- No WhatsApp send API, device-webhook API, or real message operation was invoked. No real WhatsApp message was sent.
- Staging app/gate logs contained no staging HMAC secret, no GOWA password, no app/admin secret, no `sha256=` signature material, and no synthetic message body. Request logs contained only method, route pattern, status, duration, outcome, and request ID.
- Gate stdout contained only its startup line (87 bytes); gate stderr was empty.

### Regression checks

- `go test -count=1 ./...` in ChiChi: **passed** (all packages, including new `services/webhookgate` tests).
- `go vet ./...` in ChiChi: **passed** (exit 0).
- GOWA `docker compose config --quiet`: **passed** (exit 0); no output containing secrets.
- No frontend files were modified; frontend checks were not required.
- No live WhatsApp test or OpenRouter request was run.

## 6. Evidence That Public Exposure Is Absent

- No `cloudflared` process is running; `cloudflared` CLI is not installed; no `.cloudflared` user configuration or tunnel certificate/config files exist.
- Existing `C:\ProgramData\Cloudflare` content belongs to the pre-existing Cloudflare WARP client service only; no tunnel or certificate files were found. No WARP/tunnel/DNS/zone setting was changed.
- No `ngrok` process or CLI is installed; no Named Tunnel, Quick Tunnel, reverse proxy, public hostname, public DNS record, or external networking configuration was created in this task.
- Previously completed temporary Quick Tunnel staging report remains intact at `CHICHI_TEMPORARY_PUBLIC_HTTPS_STAGING_REPORT.md`.
- No listener exists on ports `80`, `443`, `8081`, `18432`, or `18433`. GOWA’s only listener is `127.0.0.1:3000` (and its Docker-published mapping is `127.0.0.1:3000:3000`).
- Temporary staging directory, runner, result JSON, staging binary, staging database, processes, and logs were removed. No `chichi-local` or `webhook:gate` process remains.
- Windows Firewall profiles remain enabled with unchanged default inbound actions; no firewall rule was added or weakened.
- Active `.env`, GOWA compose, GOWA `.env`, and GOWA container environment contain zero `webhook.site` matches. GOWA `WHATSAPP_WEBHOOK` remains empty and the device webhook remains unset.
- No public ChiChi listener exists; the main application is not currently running.

## 7. GOWA Session and Device Preservation

| Check | Before | After |
| --- | --- | --- |
| Container ID | `413766c8d34f87009c307973b93675c9ce070c9873c06e7e14d82d8d7268073c` | Same |
| Container started | `2026-12-22T06:48:25.843756904Z` | Same |
| Image ID | `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc` | Same |
| Version / health | `v10.8.0` / HTTP `200` | Same |
| Device | `***001`, `logged_in`, connected | Same; `logged_in`, `is_connected=true`, `is_logged_in=true` |
| Global `WHATSAPP_WEBHOOK` | empty (length `0`) | empty (length `0`) |
| Global webhook secret | empty (length `0`) | empty (length `0`) |
| Merge-global flag | `false` | `false` |
| Device webhook URL/secret/headers/events | unset / unset / unset / empty | unset / unset / unset / empty |
| Port binding / network | `3000/tcp -> 127.0.0.1:3000`, `gowa_default` | Same |

Hashes remained identical:

- GOWA `docker-compose.yml`: `14C2CF45B86472747BCED9DFA16FF3F5D0D13A390D3C1CD0BCD847EAC7E5C860`
- GOWA `src/.env`: `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8`
- ChiChi `.env`: `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19`
- GOWA `git status --porcelain`: only pre-existing `M docker-compose.yml` (the previously applied loopback-only port binding).

No logout, restart, re-pair, device replacement, or session mutation occurred.

## 8. Confirmation That No Real WhatsApp Message Was Sent

- No GOWA `/send/*` endpoint was called.
- No device-specific webhook was configured or activated.
- No real WhatsApp events were generated; only synthetic `webhook.test` and synthetic signed envelope traffic was sent to the disposable staging receiver.
- `CHICHI_GO_LIVE=false` during all testing; a synthetic message event was rejected with HTTP `503` before processing, and staging `chichi_messages` count remained `0`.
- No OpenRouter request was made.

## 9. Remaining Limitations and Exact Next Step

### Limitations / pending items

- The actual ChiChi local `.env` was not changed and the actual ChiChi gateway configuration does not yet exist. The verified route ran against a disposable, ACL-restricted staging instance using the current working-tree binary.
- ChiChi is not currently running; the existing local SQLite database reports 41 applied migrations vs 42 defined (`chichi:config-check` earlier reported the pending migration as pre-existing state). It was not migrated or modified.
- Local activation requires binding ChiChi’s main app to `127.0.0.2` instead of `127.0.0.1` so Docker Desktop cannot reach admin/health routes directly. Local browser/operator bookmarks using `http://127.0.0.1:8081` would need to use `http://127.0.0.2:8081` after that change.
- The device-specific GOWA webhook remains unset because explicit activation authorization was not given.
- Real WhatsApp message flow, AI replies, and live processing were not tested. ChiChi still verifies only `X-Hub-Signature-256` (existing behavior) and not GOWA’s separate timestamp signature.

### Exact next step after owner authorization

1. Obtain explicit owner approval for local gateway activation; back up local SQLite data and apply any approved pending migration.
2. Configure ChiChi’s local gateway (`gowa`) with the actual GOWA device ID, existing GOWA loopback REST credentials, `allow_all: false`, an explicit authorized sender allowlist, and a unique random HMAC secret (stored privately, never printed). Keep `CHICHI_GO_LIVE=false` until separately authorized.
3. Set the local ChiChi settings: `SERVER_HOST=127.0.0.2`, `SERVER_PORT=8081`, `APP_URL=http://127.0.0.2:8081`, `CHICHI_WEBHOOK_GATE_LISTEN=127.0.0.1:8082`, `CHICHI_WEBHOOK_GATE_UPSTREAM=http://127.0.0.2:8081`, `CHICHI_WEBHOOK_GATE_HOST=host.docker.internal`. Start ChiChi; `chichi start` will supervise the gate only when `CHICHI_WEBHOOK_GATE_LISTEN` is set.
4. Only after that, if explicitly authorized, configure GOWA’s device-specific webhook to `http://host.docker.internal:8082/api/webhooks/gowa` with the same unique HMAC secret and events `message,message.ack`; keep global `WHATSAPP_WEBHOOK` empty and merge-global `false`. Verify with a synthetic signed `webhook.test` from the GOWA container and confirm `/admin`, `/up`, `/api/version`, `/devices`, `/send/message`, and `/api/mcp` remain inaccessible through the gate and via `host.docker.internal:8081`.
5. Keep all changes local-only; do not introduce a public tunnel or public hostname.

## 10. Git Status and Changed-File Inventory

### ChiChi

- Branch: `main`; HEAD: `34be867cf0f0644586fa02da9890e2abf1bcc09a`.
- `git diff --check`: passed (exit `0`).
- Baseline pre-existing dirty state (108 modified tracked files, 67 untracked entries = 175 total entries) was preserved; no commit, push, branch switch, reset, stash, clean, or revert was performed.
- Files added/modified by this task:
  - `main.go` — pre-existing working-tree edits preserved; added `webhook:gate` dispatch.
  - `runtime.go` — added opt-in gate child role when `CHICHI_WEBHOOK_GATE_LISTEN` is configured.
  - `services/webhookgate/gate.go` — new loopback-only webhook ingress.
  - `services/webhookgate/gate_test.go` — new tests.
  - `webhook_gate.go` — new main-package command/environment loader.
  - `webhook_gate_test.go` — new tests.
  - `CHICHI_LOCAL_ONLY_GOWA_INTEGRATION_REPORT.md` — this report.
- No `.env`, migrations, database files, frontend files, or unrelated source files were modified by this task. The existing `CHICHI_TEMPORARY_PUBLIC_HTTPS_STAGING_REPORT.md` and all prior reports remain present.

### GOWA

- Branch: `main`; HEAD: `1135b75642bff0f1e597065c3660363282d39d50`.
- Working-tree status: only pre-existing `M docker-compose.yml` (`127.0.0.1:3000:3000` loopback binding).
- No GOWA source, `.env`, compose, image, session, device, or Docker network change was made by this task.

### Final operating boundary

Local-only connectivity and security verification are complete. No live device webhook is active and no public exposure exists. Await explicit authorization before configuring the real local ChiChi gateway and GOWA device webhook.
