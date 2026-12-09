# Multi-gateway integration

ChiChi is an omnichannel operator, not a gateway itself. It processes a common signed inbound envelope and sends the response through the connection that received the message. One installation shares a business profile and knowledge catalog across its connections, but conversation histories are isolated by connection, external account, conversation and sender. No cross-platform identity matching is attempted.

## Configure connections

Recommended: copy [examples/gateways.example.json](../examples/gateways.example.json) to storage/app/private/gateways.json and set CHICHI_GATEWAYS_FILE=storage/app/private/gateways.json in .env. Alternatively set CHICHI_GATEWAYS to a single-line JSON object (single-quoted in dotenv). See [GOWA setup](GOWA.md) and [GramRift setup](GRAMRIFT.md). Each key is a stable connection ID. Configure a distinct secret and the actual account identifier for each connection. The account ID must match the signed device_id field, not the local profile name.

Example structure (replace every placeholder; enabled=false is intentional):

```json
{
  "wa-shop": {
    "type": "gowa", "enabled": false,
    "url": "http://127.0.0.1:3000",
    "account": "ACTUAL_GOWA_DEVICE_ID",
    "device": "ACTUAL_GOWA_SEND_DEVICE",
    "secret": "REPLACE_WITH_UNIQUE_32_PLUS_CHAR_SECRET",
    "auth": "basic", "username": "REPLACE", "password": "REPLACE",
    "allow_all": false, "allowed": ["TEST_PHONE_NUMBER"]
  },
  "ig-shop": {
    "type": "gramrift", "enabled": false,
    "url": "http://127.0.0.1:18743",
    "account": "ACTUAL_NUMERIC_INSTAGRAM_ACCOUNT_ID",
    "profile": "default",
    "secret": "REPLACE_WITH_DIFFERENT_32_PLUS_CHAR_SECRET",
    "auth": "bearer", "token": "REPLACE_WITH_PROFILE_SEND_KEY",
    "allow_all": false, "allowed": ["TEST_INSTAGRAM_SENDER_ID"]
  },
  "custom-support": {
    "type": "generic", "channel": "custom", "enabled": false,
    "url": "https://gateway.example.com",
    "account": "account-1",
    "secret": "REPLACE_WITH_ANOTHER_32_PLUS_CHAR_SECRET",
    "auth": "bearer", "token": "REPLACE",
    "send_path": "/send/text", "id_path": "result.id",
    "status_path": "status", "status_value": "sent",
    "fields": {"chat":"conversation_id","text":"text","reply":"reply_to","account":"account_id"},
    "allow_all": false, "allowed": ["test-customer"]
  }
}
```

Enable a connection after replacing credentials, then enable CHICHI_ENABLED globally. Restart queue workers and clear/rebuild configuration cache after edits. Do not share credentials or expose unencrypted gateway traffic across untrusted networks. Use private networking or HTTPS. Each additional account should have its own connection ID and secret. Do not reuse IDs for different accounts or endpoints.

## Webhook URLs

- GOWA connection: POST /api/webhooks/wa-shop
- GramRift connection: POST /api/webhooks/ig-shop
- Generic connection: POST /api/webhooks/custom-support

Configure the actual ChiChi URL in each gateway. The legacy GOWA route /api/webhooks/gowa remains available with the original GOWA_* environment values if no explicit gowa connection is defined. Legacy connections retain the original history scope and may accept multiple devices; new connections require explicit account pinning. Do not configure legacy and new connections for the same source simultaneously.

For GramRift, use the selected account's Webhooks page, set the destination, and use the same secret. Create a Read + Send API key for that profile in Operations. The normal message webhook uses the Instagram account ID in device_id and session_id=default even for additional profiles. ChiChi deliberately does not use that session_id to select the sending profile. Use the configured profile UUID for additional profiles, or omit the profile header for default. GramRift permits HTTPS or loopback HTTP destinations; use HTTPS if ChiChi runs on another host.

## Common inbound protocol

Content-Type: application/json. X-Hub-Signature-256 must equal sha256= followed by the hex HMAC-SHA256 of the exact raw request body using the connection secret. Body limit: 64 KiB.

```json
{"event":"message","device_id":"account-1","session_id":"device-1","payload":{"id":"message-1","chat_id":"chat-1","from":"customer-1","is_from_me":false,"body":"Hello"}}
```

Preserve identifiers as strings. A generic gateway must normalize its input to this envelope itself or implement a native adapter. ChiChi verifies the signature, source account, sender policy, and idempotency before queueing. Synthetic webhook.test is acknowledged without triggering the AI. Outgoing, explicit group, history recovery and unsupported media events are ignored; GOWA image/PDF input can be enabled per connection. Some gateways do not expose group metadata; use a sender allowlist and verify behavior in a sandbox before enabling open access. Signed comment events may be stored in the social inbox when a compatible generic connection enables comments; replies require operator drafting and administrator approval.

The generic outbound contract is a JSON POST to a configured fixed send_path. Map chat/text/reply/account/device fields; optional reply/account/device are omitted if not configured. A confirmed response must have HTTP 200 and a nonempty string identifier at id_path, plus an optional exact status field/value. Example: {"status":"sent","result":{"id":"outbound-1"}}. Do not map an asynchronous acknowledgement ID as a delivery confirmation.

GOWA sends phone, message and reply_message_id with X-Device-Id; expects code=SUCCESS and results.message_id. GramRift sends chat_id, message, reply_to_message_id with a scoped key; expects a top-level message_id. GramRift uses thread_id if supplied, otherwise the webhook chat_id (FBID). The latter is accepted by the gateway route but upstream delivery must be validated live. Only known mid. identifiers are used for native replies.

## Extend the core

Implement App\\Services\\Gateways\\GatewayAdapter with normalize() and sendText(), then register its type in GatewayRegistry. Neither the conversation agent nor the queue should require platform-specific changes. All send endpoints and credentials come from trusted operator configuration, never from inbound messages or the LLM. Unknown outcomes are recorded without automatic retransmission.

## Operations and limitations

/admin lists configured connections and delivery state counts, not live connection health or credentials. chichi:status groups by gateway. This version handles inbound text and outbound text replies, plus optional validated GOWA image/PDF input. The operations dashboard supports gateway overrides, held-message human takeover and manual replies through the originating gateway. Recommendation photos and optional generic image/PDF input are implemented. Compatible generic social gateways can ingest comments and publish approved text or replies. Native GramRift inbound attachment retrieval, audio/video and direct social publication adapters remain unsupported. See [media and social operations](SOCIAL.md). No native API adapter for other platforms is claimed. Real gateway sessions, identifier compatibility and LLM outputs must be verified in staging; the automated tests use synthetic payloads and mocked HTTP.

## Capability registry

See [CAPABILITIES.md](CAPABILITIES.md) for adapter-specific support, required flags and the distinction between configured support and verified live delivery. Run `php artisan chichi:capabilities CONNECTION_ID` and inspect `/admin/gateways`. GramRift photo delivery requires an additional explicit `allow_experimental_media: true` opt-in; text delivery is unchanged.
