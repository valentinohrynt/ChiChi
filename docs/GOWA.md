# Connect GOWA (WhatsApp)

[Documentation index](README.md)

GOWA is an independent gateway maintained by [aldinokemal](https://github.com/aldinokemal/go-whatsapp-web-multidevice). ChiChi only connects to its REST and signed webhook interfaces. Use a compatible multi-device GOWA release; this integration assumes the device-scoped REST contract, not old single-device releases. Review the [upstream configuration](https://github.com/aldinokemal/go-whatsapp-web-multidevice), [webhook payload](https://github.com/aldinokemal/go-whatsapp-web-multidevice/blob/main/docs/webhook-payload.md) and [OpenAPI](https://github.com/aldinokemal/go-whatsapp-web-multidevice/blob/main/docs/openapi.yaml) for your exact version.

## 1. Start and pair the gateway

Install GOWA separately using its release or container instructions. Set a strong APP_BASIC_AUTH (username:password) before exposing a non-loopback listener. Use a private network or HTTPS. Open its dashboard, create/select the device, pair via QR or supported pairing method, and confirm it is connected. In examples below GOWA is http://127.0.0.1:3000 and ChiChi is http://127.0.0.1:8081; adjust to real addresses.

Discover registered device IDs using the GOWA dashboard or REST:

```bash
curl -u YOUR_ADMIN http://127.0.0.1:3000/devices
```

curl prompts for password when omitted. On Windows use curl.exe. Choose the exact registered device ID, not a guessed phone number. Verify that the signed inbound device_id and X-Device-Id for outbound REST refer to that device. The explicit device field pins the sending device if webhook session_id differs.

## 2. Configure ChiChi

Copy the gateway example file to private storage:
```powershell
Copy-Item examples/gateways.example.json storage/app/private/gateways.json
```
Linux: cp examples/gateways.example.json storage/app/private/gateways.json.

Edit wa-shop:
```json
{
  "type": "gowa",
  "enabled": true,
  "url": "http://127.0.0.1:3000",
  "account": "ACTUAL_SIGNED_DEVICE_ID",
  "device": "ACTUAL_REST_DEVICE_ID",
  "secret": "YOUR_RANDOM_64_HEX_SECRET",
  "auth": "basic",
  "username": "YOUR_GOWA_USER",
  "password": "YOUR_GOWA_PASSWORD",
  "allow_all": false,
  "allowed": ["YOUR_SENDER_NUMBER_OR_JID"],
  "blocked": [],
  "inbound_media": false
}
```

This is the value inside the root object under wa-shop, not the whole file. Replace test number with your own sandbox sender's international digits (no plus or spaces) or exact JID, including a full @lid identifier when the gateway uses LID. Do not guess that a LID equals a phone number. Set CHICHI_GATEWAYS_FILE=storage/app/private/gateways.json in ChiChi .env, APP_URL to the ChiChi address, configure AI, and leave CHICHI_GO_LIVE=false initially.

## 3. Configure GOWA webhook

For pilot/production, keep the global `WHATSAPP_WEBHOOK` empty and configure a device-specific webhook over HTTPS (preferred; see below). A global webhook is only for an explicitly owner-approved deployment with no unintended test fallback; never use a localhost HTTP or public test destination for production.

Global environment example (owner-approved deployments only; leave it empty on the hardened ChiChi deployment):

```dotenv
WHATSAPP_WEBHOOK=
WHATSAPP_WEBHOOK_SECRET=THE_EXACT_SAME_RANDOM_SECRET
WHATSAPP_WEBHOOK_EVENTS=message,message.ack
WHATSAPP_WEBHOOK_INSECURE_SKIP_VERIFY=false
```

Restart GOWA following its deployment instructions when changing global environment settings. Prefer per-device webhooks for multiple accounts. A compatible GOWA API provides PATCH /devices/{device_id}/webhook; replace placeholders, URL-encode the device ID as needed, and use the same signing secret as that connection. Use a verified public HTTPS URL for real/staging endpoints (for example `https://chichi.example.com/api/webhooks/wa-shop`); `http://127.0.0.1` is only for isolated local testing, never production.

```bash
curl -u YOUR_ADMIN -X PATCH 'http://127.0.0.1:3000/devices/DEVICE_ID/webhook' \
  -H 'Content-Type: application/json' \
  -d '{"webhook_url":"https://chichi.example.com/api/webhooks/wa-shop","webhook_secret":"YOUR_RANDOM_SECRET","webhook_events":"message,message.ack"}'
```

Inspect GET /devices/{device_id}/webhook to verify the configuration without sharing secrets. Per-device settings vary by GOWA version; consult its OpenAPI when field validation differs. Disable global merging (WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false) unless needed by another integration; prevent two ChiChi connections responding to the same message. Do not redirect an existing live production bot without a cutover plan.

### Global fallback privacy check (GOWA v10.8.0)

With `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false` (the default), a configured per-device webhook **replaces** the global `WHATSAPP_WEBHOOK` targets for that device. A cleared or unset device webhook **falls back to the global targets**, and newly paired devices without a device webhook inherit them. GOWA sends configured event payloads (including message body, sender/chat JIDs, sender names, message/receipt IDs, and event metadata) to the active destination; `WHATSAPP_WEBHOOK_INCLUDE_RAW=true` and `WHATSAPP_WEBHOOK_INCLUDE_OUTGOING=true` broaden what is sent.

Before enabling ChiChi live messaging or pairing a production device:

- Inspect the GOWA global webhook (`WHATSAPP_WEBHOOK`, event list, secret/header presence) and each device's `GET /devices/{device_id}/webhook` without printing secrets.
- Confirm there is no unintended public/test fallback such as `webhook.site`. Treat any global destination as an external data recipient requiring explicit owner authorization.
- Prefer an explicit HTTPS per-device ChiChi webhook URL with its own random signing secret and minimal event list (`message,message.ack` for ChiChi). Do not rely only on a per-device override if an unapproved global fallback remains: clearing the override later reactivates the global destination.
- Change or remove a global fallback only after confirming no other application/device depends on it, through a planned reversible configuration change with owner approval. Do not silently modify global GOWA configuration.
- Restore and verify any temporary device webhook after tests; `PATCH` an empty `webhook_url` clears it back to global fallback, so only clear it when that fallback is safe/approved.
- `CHICHI_GO_LIVE=false` stops ChiChi processing but does **not** disable GOWA's independent webhook deliveries. For emergency isolation, stop/disconnect GOWA or remove/repoint its webhook destination at GOWA as well as disabling ChiChi live mode.

### Dedicated ChiChi device webhook preparation (only after HTTPS exists)

The global `WHATSAPP_WEBHOOK` fallback is intentionally empty on this GOWA deployment and the existing device has no device-specific webhook yet, so GOWA currently forwards no WhatsApp events to any webhook destination. Do not configure the future ChiChi endpoint until an authorized public HTTPS endpoint and signing secret are ready.

When preparing the future device-specific ChiChi webhook:

1. Use a verified public HTTPS URL (valid certificate, trusted proxy, no localhost HTTP in production) routed to `/api/webhooks/gowa`.
2. Keep `WHATSAPP_WEBHOOK` empty and `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`. That way clearing the device webhook returns to **no destination**, not to a global fallback, and device/global legs cannot duplicate delivery.
3. Set the device webhook with `PATCH /devices/{device_id}/webhook`: exact HTTPS `webhook_url`, a unique random HMAC signing secret (32+ random bytes/64 hex characters), `webhook_events` initially `message,message.ack`, `webhook_headers` empty unless required, and `webhook_insecure_skip_verify=false`. Do not add a global webhook secret for this device-only setup.
4. In ChiChi's private gateway config, use `type: "gowa"`, the loopback/private GOWA REST URL, exact `account`/`device` ID, the same webhook secret, `allow_all: false`, an explicit authorized recipient allowlist (no wildcard), `inbound_media: false`, and `observe_receipts: true`. Map the gateway explicitly to the intended workspace; never expose GOWA admin, ChiChi admin, or database ports publicly.
5. Verify without sending a real message: `GET /devices/{device_id}/webhook` shows the expected URL, secret present, headers unset, and events `message,message.ack`; a synthetic signed `webhook.test` returns `200 {"status":"verified"}` and an invalid signature returns `401`; ChiChi's channel probe reports connected. Then send one bounded authorized synthetic message and verify one outbound reply plus delivery receipt with no duplicates.
6. For emergency disable, set ChiChi `CHICHI_GO_LIVE=false` **and** clear the GOWA device webhook (`PATCH` with empty `webhook_url`) or stop/disconnect GOWA. With global `WHATSAPP_WEBHOOK` empty, clearing the device webhook leaves no webhook forwarding destination.
7. To roll back an owner-approved temporary change, restore the private backup of the relevant `src/.env` line(s), validate `docker compose config` without printing secrets, and recreate only the service with `docker compose up -d --no-build whatsapp_go`; verify image ID, mounts, health, and WhatsApp login. Do not restore the unintended `webhook.site` value unless explicitly required and re-authorized for service recovery—restoring it reopens the privacy risk.

### Host network exposure and container access

The GOWA REST API is an administrative/integration service and must not be published on LAN or public interfaces. On this Windows host, GOWA Compose publishes only loopback:

```yaml
ports:
  - "127.0.0.1:3000:3000"
```

Never use `3000:3000`, `0.0.0.0:3000:3000`, or an IPv6 wildcard binding for GOWA. Existing deployment invariants:

- Host-based ChiChi/backend and the local browser use `http://127.0.0.1:3000`.
- Container-based clients must share an explicitly trusted Docker internal network and use the GOWA Compose service DNS name plus internal port (for the GOWA Compose service, `whatsapp_go:3000`; do not use `localhost:3000` or a host wildcard binding from inside a container).
- Keep strong `APP_BASIC_AUTH` enabled and leave `APP_ALLOW_UNAUTHENTICATED=false`; protected endpoints must return `401` without credentials.
- Keep the global `WHATSAPP_WEBHOOK` empty and the device-specific webhook unset until the future HTTPS ChiChi endpoint is authorized; then use a device-specific HTTPS `/api/webhooks/gowa`, unique HMAC-SHA256 secret, minimal events (`message,message.ack`), explicit allowlisting, and `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`.
- Verify exposure after every Compose change: `docker port gowa-whatsapp_go-1` must show `3000/tcp -> 127.0.0.1:3000`; `Get-NetTCPConnection -State Listen -LocalPort 3000` must show only `127.0.0.1`/loopback; a local request through the machine's LAN IPv4 address must fail; `http://127.0.0.1:3000/health` must return `200`; unauthenticated `/devices` must return `401`; authenticated `/app/info` must report the expected GOWA version and the existing device must remain `logged_in`/connected.
- Emergency rollback: if the loopback binding genuinely breaks an authorized consumer, restore the previous Compose port mapping from the private backup only with explicit approval, run `docker compose up -d --no-build whatsapp_go`, verify image/mounts/session, and report the temporary LAN exposure. Prefer adding the consumer to a private Docker network or using loopback rather than leaving a wildcard binding; restore loopback-only hardening as soon as possible.

## 4. Test in order

Start ChiChi with `chichi start`. In the admin dashboard, review the connection settings and run the provider probe. Use a signed synthetic webhook.test to verify the receiver (see GATEWAYS.md). Enable CHICHI_GO_LIVE=true only on an authorized sandbox connection, restart ChiChi, and send a fresh test message. Verify delivery in the original chat and the dashboard. Test deduplication and blocklist before production.

## Media (opt-in)

Set inbound_media=true on the explicit GOWA connection. Enable GOWA auto-download or its on-demand message download support as required by the installed version. ChiChi requests /message/{id}/download?phone={chat_id} and retrieves only a validated /statics/media/ path from the configured GOWA origin. It does not follow redirects or arbitrary attachment URLs. Images JPEG/PNG/WebP and PDFs up to 5 MiB, images up to 25 megapixels, are validated and sent to the chosen multimodal provider. Audio transcription and operator media actions are separate opt-in features; see MESSAGING.md. Disable media if the business does not authorize sending attachments to the model provider. A failed download yields a text fallback, not an invented visual analysis.

## Docker / separate hosts

127.0.0.1 inside a container refers to that container, not the Windows host or another container. For same Compose network use the actual service DNS name and internal port. For a Docker Desktop container reaching ChiChi on the host, host.docker.internal can be used if the server listens on an accessible host interface and firewall allows it. For a remote host use a protected HTTPS endpoint; do not expose raw gateway admin ports. Configure ChiChi outbound URL independently from the inbound webhook URL.

### Public HTTPS staging endpoint for GOWA webhooks

For a public HTTPS staging assessment, the public route must be a dedicated owner-authorized hostname with a publicly trusted certificate and a reverse proxy/tunnel that exposes only `POST /api/webhooks/gowa` to an isolated loopback/private ChiChi staging app. Do not expose `/admin`, health/version, MCP, database, queue, or GOWA REST port publicly; do not use `TRUSTED_PROXIES=0.0.0.0/0`; configure `TRUSTED_HOSTS` to the exact hostname, `APP_URL=https://...`, secure cookies, raw-body preservation, 64 KiB body limit, no caching/POST retries, and certificate renewal/rollback. Verify from the GOWA container that DNS and TLS validate and the endpoint requires no Basic Auth; then use only a synthetic signed `webhook.test` (`200 verified`, bad signature `401`) before any future device webhook configuration. Keep GOWA REST on `127.0.0.1:3000`, global `WHATSAPP_WEBHOOK` empty, and device webhook unset until verified; staging teardown removes the public route and disposable staging app/DB after owner confirmation.

## Contract and credit

Outbound text uses POST /send/message with phone, message, reply_message_id and X-Device-Id, optionally Basic Auth. A confirmed response must have HTTP 200, code=SUCCESS and results.message_id. Non-confirmed outcomes are never blindly replayed. GOWA uses an unofficial WhatsApp client; use authorized accounts, comply with platform rules and review service risks. This guide does not imply affiliation with WhatsApp or GOWA.

