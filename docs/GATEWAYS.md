# Multi-gateway integration

ChiChi is an omnichannel operator, not a gateway itself. It processes a common signed inbound envelope and sends the response through the connection that received the message. One installation shares a business profile and knowledge catalog across its connections, but conversation histories are isolated by connection, external account, conversation and sender. Verified identity linking is manual; histories remain scoped and only explicitly consented facts may be shared.

## Configure connections

Recommended: copy [examples/gateways.example.json](../examples/gateways.example.json) to storage/app/private/gateways.json and set CHICHI_GATEWAYS_FILE=storage/app/private/gateways.json in .env. The dashboard also supports encrypted gateway settings. See [GOWA setup](GOWA.md) and [GramRift setup](GRAMRIFT.md). Each key is a stable connection ID. Configure a distinct secret and the actual account identifier for each connection. The account ID must match the signed device_id field, not the local profile name.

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

Enable a connection after replacing credentials, then enable CHICHI_GO_LIVE globally. Restart the ChiChi process group after environment edits. Do not share credentials or expose unencrypted gateway traffic across untrusted networks. Use private networking or HTTPS. Each additional account should have its own connection ID and secret. Do not reuse IDs for different accounts or endpoints.

## Webhook URLs

- GOWA connection: POST /api/webhooks/wa-shop
- GramRift connection: POST /api/webhooks/ig-shop
- Generic connection: POST /api/webhooks/custom-support

Configure the actual ChiChi URL in each gateway. Use an explicit connection ID and signed account pinning for each gateway.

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

Use the generic adapter contract in services/gateways/contracts.go and delivery.go, or implement a new adapter in those Go packages with regression tests. See PLUGIN_SDK.md. Never blindly retransmit unknown delivery.


## Verification
Use the dashboard gateway settings and provider probe, and a signed synthetic webhook.test (examples/plugins/sign_webhook.py). Verify actual delivery with explicit authorized test accounts. See CAPABILITIES.md and LOCAL_TESTING.md.
