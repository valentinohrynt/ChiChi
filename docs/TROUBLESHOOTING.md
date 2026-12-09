# Troubleshooting

[Documentation index](README.md)

Diagnose from inbound to outbound, not by randomly restarting all services.

## 1. Local app

```bash
php artisan --version
php artisan migrate:status
php artisan route:list --path=api/webhooks
php artisan chichi:gateways
php artisan chichi:status
```

GET /up should return 200. Verify APP_URL and network path from the gateway host. If missing PHP extensions, check php --ini and php -m. For a 500 check storage/logs/laravel.log (do not share raw logs containing customer content). If configuration changed, config:clear and restart long-running processes.

## 2. Webhook HTTP responses

| Response | Meaning / action |
| --- | --- |
| 200 verified | signed synthetic test only; no chat queued |
| 202 queued | inbound accepted and queued |
| 200 duplicate | same message already accepted; expected on retry |
| 200 ignored/disabled | unsupported event, outgoing, sender denied, bot disabled or unsupported media |
| 400 | malformed JSON |
| 401 | signature missing or secret mismatch; verify raw bytes and correct connection secret |
| 403 | signed source account differs from configured account |
| 404 | connection missing/disabled or wrong path |
| 413 | raw body exceeds 64 KiB |
| 422 | invalid identifier or text beyond 2,000 characters; inspect validation response |
| 429 | conversation rate limit, max 20 per minute |
| 503 | invalid gateway config or unsupported queue setup |
| 5xx | local processing failure; inspect application logs and gateway retry policy |

Run chichi:webhook-test ID while the app is serving APP_URL. It does not prove the gateway can reach the endpoint; separately test from the actual gateway, including HTTPS certificates. A 2xx ignored is intentional and does not create an AI response. For valid API errors include Accept: application/json. GramRift and GOWA both sign the exact body with X-Hub-Signature-256; do not rewrite the JSON at an intermediate proxy.

## 3. Webhook accepted, no response

Run php artisan chichi:status. Ensure database queue is configured and a worker listens on chatbot, not default. Check php artisan queue:failed and storage logs. Verify global enable and allowlist. With debounce a burst intentionally produces one reply. A merged state is not a lost message. Inspect ready recovery using --dry-run; sending and unknown are not safe to retry.

## 4. Provider errors

Run chichi:probe-ai. Verify API key, model identifier, balance, provider tool calling, rate limits and routing constraints. OpenRouter zero-data-retention requirements may eliminate otherwise available routes. Test a known compatible model rather than loosening safety defaults. If media fails but text succeeds, confirm chosen provider route supports the image/PDF content format.

## 5. GOWA

Check pairing state and exact /devices ID. Compare account to webhook device_id and device to outbound X-Device-Id. Confirm the sender's full JID or normalized phone digits is allowed. @lid identifiers cannot be mapped by guessing. Ensure webhook URL belongs to the intended device and secret matches. If /send/message fails, inspect authenticated gateway status, destination chat JID and API response. See [GOWA setup](GOWA.md).

## 6. GramRift

Check connected profile, token scope and actual numeric account ID. session_id=default is not an account selector for multi-profile routing. Use a profile-scoped send key and correct profile UUID. Verify webhook events include message and exclude outgoing. Check its journal for delivery attempts and actual IDs. If 502 or missing message_id, reconcile the Instagram inbox; do not retry blindly. If FBID-only thread send is rejected, test the gateway's documented thread_id resolution rather than guessing. See [GramRift setup](GRAMRIFT.md).

## 7. Reporting bugs

Include ChiChi commit, gateway/version, PHP and database version, sanitized HTTP status, timestamp, connection type, state transitions and reproduction steps with fictional identifiers. Never share .env, gateway config file, APP_KEY, API keys, signatures, session data, private messages or unredacted logs.

## End-to-end acceptance checklist

- One signed synthetic probe per configured connection.
- One allowed test sender and one denied sender per channel.
- Same inbound message delivered twice creates one queue entry.
- Two gateways with identical external IDs do not share history.
- Outgoing events and historical recovery do not trigger AI.
- Provider tool call, published catalog query, price filter, unknown FAQ and scoped quote.
- Text burst merged; stale ready recovery; uncertain send not replayed.
- Optional GOWA media: supported image/PDF, invalid MIME, oversized file, unavailable media.
- Verify response appears in the originating account/chat; confirm external send ID and check backup/restart behavior.

## Optional catalog and requests

For source sync, run chichi:catalog-sync SOURCE --dry-run, then inspect the actual sync status and recent runs in /admin/catalog. An incomplete/empty authoritative snapshot is rejected rather than hiding all records. Duplicate SKU ownership conflicts are intentionally refused. For vectors run chichi:vector-setup then chichi:vector-index; confirm model, 1024-dimensional cosine collection, private image format, embedding key, Qdrant URL/API key and current publication. A skipped record is based on the local fingerprint; if the Qdrant collection is externally cleared, use --force in bounded batches or bump the revision and reindex. A vector match is similarity only.

For request problems check /admin/requests. A draft must have been successfully delivered and the confirmation code must be entered exactly within 15 minutes in the same conversation. A changed price, stock or expired requested slot requires a new review. Processing/unknown external status must be reconciled with the business system using the request UUID/idempotency key; never blindly repeat the request. See [request workflow](REQUESTS.md).
