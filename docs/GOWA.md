# Connect GOWA (WhatsApp)

[Documentation index](README.md)

GOWA is an independent gateway maintained by [aldinokemal](https://github.com/aldinokemal/go-whatsapp-web-multidevice). ChiChi only connects to its REST and signed webhook interfaces. Use a compatible multi-device GOWA release; this integration assumes the device-scoped REST contract, not old single-device releases. Review the [upstream configuration](https://github.com/aldinokemal/go-whatsapp-web-multidevice), [webhook payload](https://github.com/aldinokemal/go-whatsapp-web-multidevice/blob/main/docs/webhook-payload.md) and [OpenAPI](https://github.com/aldinokemal/go-whatsapp-web-multidevice/blob/main/docs/openapi.yaml) for your exact version.

## 1. Start and pair the gateway

Install GOWA separately using its release or container instructions. Set a strong APP_BASIC_AUTH (username:password) before exposing a non-loopback listener. Use a private network or HTTPS. Open its dashboard, create/select the device, pair via QR or supported pairing method, and confirm it is connected. In examples below GOWA is http://127.0.0.1:3000 and ChiChi is http://127.0.0.1:8000; adjust to real addresses.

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
  "allowed": ["6281234567890"],
  "blocked": [],
  "inbound_media": false
}
```

This is the value inside the root object under wa-shop, not the whole file. Replace test number with your own sandbox sender's international digits (no plus or spaces) or exact JID, including a full @lid identifier when the gateway uses LID. Do not guess that a LID equals a phone number. Set CHICHI_GATEWAYS_FILE=storage/app/private/gateways.json in ChiChi .env, APP_URL to the ChiChi address, configure AI, and leave CHICHI_ENABLED=false initially.

## 3. Configure GOWA webhook

For a single account or global fallback, set on GOWA (not ChiChi):
```dotenv
WHATSAPP_WEBHOOK=http://127.0.0.1:8000/api/webhooks/wa-shop
WHATSAPP_WEBHOOK_SECRET=THE_EXACT_SAME_RANDOM_SECRET
WHATSAPP_WEBHOOK_EVENTS=message
WHATSAPP_WEBHOOK_INSECURE_SKIP_VERIFY=false
```

Restart GOWA following its deployment instructions. Prefer per-device webhooks for multiple accounts. The current GOWA API provides PATCH /devices/{device_id}/webhook; replace placeholders, URL-encode the device ID as needed, and use the same signing secret as that connection.

```bash
curl -u YOUR_ADMIN -X PATCH 'http://127.0.0.1:3000/devices/DEVICE_ID/webhook' \
  -H 'Content-Type: application/json' \
  -d '{"webhook_url":"http://127.0.0.1:8000/api/webhooks/wa-shop","webhook_secret":"YOUR_RANDOM_SECRET","webhook_events":"message"}'
```

Inspect GET /devices/{device_id}/webhook to verify the configuration without sharing secrets. Per-device settings vary by GOWA version; consult its OpenAPI when field validation differs. Disable global merging (WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false) unless needed by another integration; prevent two ChiChi connections responding to the same message. Do not redirect an existing live production bot without a cutover plan.

## 4. Test in order

```bash
php artisan config:clear
php artisan chichi:gateways
php artisan chichi:webhook-test wa-shop
php artisan chichi:probe-ai
```

The signed synthetic test must return HTTP 200 / verified. It tests ChiChi's own receiver, not GOWA reachability. Ensure GOWA can actually reach the URL. Then enable CHICHI_ENABLED=true, restart worker, run scheduler, and send a new WhatsApp text from the allowed separate number. Look for queued → pending/ready → sent via php artisan chichi:status. The response should appear in the same WhatsApp chat. Test duplicate webhook handling and blocklist before enabling public senders.

## Media (opt-in)

Set inbound_media=true on the explicit GOWA connection. Enable GOWA auto-download or its on-demand message download support as required by the installed version. ChiChi requests /message/{id}/download?phone={chat_id} and retrieves only a validated /statics/media/ path from the configured GOWA origin. It does not follow redirects or arbitrary attachment URLs. Images JPEG/PNG/WebP and PDFs up to 5 MiB, images up to 25 megapixels, are validated and sent to the chosen multimodal provider. No audio/video transcription or outbound media in this version. Disable media if the business does not authorize sending attachments to the model provider. A failed download yields a text fallback, not an invented visual analysis.

## Docker / separate hosts

127.0.0.1 inside a container refers to that container, not the Windows host or another container. For same Compose network use the actual service DNS name and internal port. For a Docker Desktop container reaching ChiChi on the host, host.docker.internal can be used if the server listens on an accessible host interface and firewall allows it. For a remote host use a protected HTTPS endpoint; do not expose raw gateway admin ports. Configure ChiChi outbound URL independently from the inbound webhook URL.

## Contract and credit

Outbound text uses POST /send/message with phone, message, reply_message_id and X-Device-Id, optionally Basic Auth. A confirmed response must have HTTP 200, code=SUCCESS and results.message_id. Non-confirmed outcomes are never blindly replayed. GOWA uses an unofficial WhatsApp client; use authorized accounts, comply with platform rules and review service risks. This guide does not imply affiliation with WhatsApp or GOWA.

## Optional recommendation photo delivery

Set CHICHI_RECOMMENDATION_PHOTOS=true and outbound_photos=true for the explicit connection. ChiChi sends approved catalog photos via multipart POST /send/image (image, phone, caption, reply_message_id, X-Device-Id). The text result is delivered first; each confirmed photo gets a separate recorded message ID. See [media and social operations](SOCIAL.md).

## Voice notes and operator actions

Set inbound_audio=true on an explicit connection and enable the separate transcription configuration. GOWA uses the existing message download endpoint for audio. Set operator_actions=true for manual mark-read, reaction and typing start/stop in the inbox. Set observe_receipts=true and subscribe to message.ack to observe exact matching remote IDs. See [WORKSPACE.md](WORKSPACE.md).

## Extended messaging

Enable operator_media for manual attachment sends using /send/image, /send/audio or /send/video; enable operator_preview and inbound_video for video review. Set observe_changes and subscribe to message.edited, message.deleted and message.revoked to observe exact matching messages. See [MESSAGING.md](MESSAGING.md).
