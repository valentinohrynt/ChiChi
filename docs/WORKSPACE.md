# Workspace operations

The following features are local ChiChi implementations based on reviewed GOWA and GramRift API contracts. They are not proof of successful real account operations.

## Unified inbox
Open /admin/messages. Filter by gateway or state, then open a recorded turn to see the last 30 turns in its exact conversation scope, replies, voice transcripts and observed receipts. Local metadata refreshes every eight seconds using authenticated /admin/messages/poll; no Instagram or WhatsApp requests are made by this poll. A detail page can be refreshed manually. Human takeover continues to use the original connection. No imported upstream history is automatically exposed in the inbox.

## Voice note transcription
Set in .env:
```dotenv
CHICHI_TRANSCRIPTION_ENABLED=true
CHICHI_TRANSCRIPTION_API_KEY=REPLACE
CHICHI_TRANSCRIPTION_MODEL=gpt-4o-mini-transcribe
```
This uses the separate OpenAI audio transcription endpoint regardless of conversation model provider. The key/model must be supported by your account. Enable inbound_audio=true on the intended gateway; for GramRift also allow_experimental_media=true and a schema v2-capable version. For GramRift images enable inbound_media=true too. Existing GOWA image/PDF mode remains separate.

GOWA fetches /message/{id}/download then the validated local statics/media path; GramRift fetches /media/{64-hex ID} through the exact profile-scoped gateway. Only one recognized attachment, no view-once, arbitrary CDN URL or automatic link opening. Maximum 5 MiB. Common supported audio container types are accepted; no local transcoding is included. Transcription has a separate 20-second HTTP timeout, is stored encrypted and passed as customer text; it cannot directly authorize a transaction. If unreadable the bot requests text instead. Obtain appropriate permission before sending voice recordings to an external provider.

## Receipts and operator actions
Set observe_receipts=true for the connection and subscribe to message.ack on GOWA or message.read on GramRift. Only matching account, conversation, sender and exact outgoing ID update the receipt. Missing identifiers are ignored; no inference from a later receipt or HTTP send acknowledgement. Delivery cannot downgrade read state.
For GOWA set operator_actions=true to offer explicit mark-read, reaction and typing start/stop on a selected incoming message. Endpoints match its OpenAPI: /message/{id}/read, /message/{id}/reaction, /send/chat-presence. No automatic retry. GramRift's scoped integration key cannot invoke its corresponding mutation endpoints; those controls remain absent, and admin credentials are not substituted.

## AI summaries
Set CHICHI_MEMORY_ENABLED=true and CHICHI_AI_SUMMARY_ENABLED=true. On the conversation page, an administrator can generate a summary, or use:
```bash
php artisan chichi:summarize MESSAGE_ID
```
The queued job uses the configured conversational provider, bounded redacted customer excerpts and a summary-only function. It is on-demand, not continuous. Its output remains untrusted historical context, stored encrypted, with 30-day freshness. Excludes confirmation commands/reviews; no claim of exhaustive privacy filtering.

## Retention
CHICHI_RETENTION_DAYS=0 disables automatic erasure. Set 1–3650 days only after reviewing business obligations. Scheduler processes up to 30 inactive scopes per run; scopes over 5,000 rows require a controlled maintenance procedure and are not erased automatically. Or explicitly erase from the conversation page as administrator. Pending/held/unknown delivery, unknown photo results and unresolved business requests block erasure. Erasure removes stored message text, transcript, media reference, remote routing identifiers and memory. Hashed event keys/scope and record IDs, gateway/time metadata and separately retained business records remain to prevent duplicate delivery and preserve business records. Does not delete messages in WhatsApp/Instagram, gateway caches, logs, backups or external provider records. Review applicable retention policies separately.
```bash
php artisan chichi:retention-prune
```

## Analytics
/admin/analytics shows 30-day grouped message state counts, provider calls, returned input/output token counts, average HTTP latency and actual reported USD costs where supplied. Unknown costs/usage are not estimates. Only conversational provider HTTP responses are recorded (including summary calls), not embeddings/transcription, external systems or provider invoices. No text or keys are recorded in usage metrics.

## Activation
Merge new flags into private configuration, run migrations and restart workers/scheduler after changes. Keep optional features off until ready. Use chichi:capabilities to see local configuration. Do not use a gateway or account outside its authorized permissions.

## Extended messaging

See [MESSAGING.md](MESSAGING.md) for operator attachments, incoming attachment preview, video review, lifecycle events and manual reconciliation of uncertain sends. All are opt-in. The inbox does not import historical remote messages or poll gateway accounts automatically.
