# Connect GramRift (Instagram)

[Documentation index](README.md)

GramRift is a separate Instagram messaging gateway. See the [repository](https://github.com/valentinohrynt/GramRift), [API contract](https://github.com/valentinohrynt/GramRift/blob/main/docs/API.md) and [configuration](https://github.com/valentinohrynt/GramRift/blob/main/docs/CONFIGURATION.md). Its upstream integration is experimental; validate using an authorized test account before production.

## 1. Start and connect GramRift

Follow its installation instructions. For a native Go checkout, the typical development command is go run ./cmd/gramrift from that repository; use a release or supported deployment method as appropriate. Default local address http://127.0.0.1:18743. Configure strong admin Basic Auth; do not use defaults on public hosts. Open GramRift, create/select the intended account profile, complete login and verify inbox messages appear.

## 2. Obtain the three distinct identifiers / credentials

- Source account: the actual numeric Instagram account ID found in a real signed message envelope's device_id or the connected profile/account info. It is not the username.
- Local profile: default for the default profile; otherwise the exact profile UUID. Normal message envelopes always use session_id=default, even for additional profiles. Do not use it for selecting a non-default sending profile.
- API key: in GramRift Operations, create a Read + Send integration key scoped to that exact profile. Save the generated token privately at creation; it is not displayed later. The read-only scope cannot send replies. Use Authorization: Bearer TOKEN for ChiChi; avoid storing admin Basic Auth in ChiChi.
- Sender: the numeric from/sender_id of your separate sandbox account. Preserve all IDs as strings, including large IDs. Do not substitute usernames.

If the account ID is uncertain, inspect GramRift's profile-scoped event feed / app events or its webhook journal using its authenticated UI; never use a guessed ID or publish private payloads.

## 3. Configure ChiChi

Use the ig-shop entry in examples/gateways.example.json copied into private storage. Example entry value:
```json
{
  "type": "gramrift",
  "enabled": true,
  "url": "http://127.0.0.1:18743",
  "account": "ACTUAL_NUMERIC_INSTAGRAM_ACCOUNT_ID",
  "profile": "default",
  "secret": "YOUR_OWN_RANDOM_64_HEX_SECRET",
  "auth": "bearer",
  "token": "YOUR_PROFILE_READ_SEND_KEY",
  "allow_all": false,
  "allowed": ["ACTUAL_TEST_SENDER_ID"],
  "blocked": []
}
```

For another profile use its exact UUID, a different key and secret, and a distinct connection ID such as ig-support. Set CHICHI_GATEWAYS_FILE in .env and configure AI. Keep the bot globally disabled while verifying connectivity.

## 4. Configure GramRift webhook

Select the same profile in the dashboard. Open Webhooks (or profile Settings for the installed version). Set:
- Destination: http://127.0.0.1:8000/api/webhooks/ig-shop on the same host, or an HTTPS ChiChi URL on another host.
- Signing secret: exact same random secret used in ChiChi.
- Events: message.
- Include outgoing: false.
- Historical recovery: leave disabled for initial testing. Recovered messages are ignored by ChiChi to avoid responding to old DMs.

Save. GramRift supports only HTTPS or loopback HTTP webhook destinations. Container hostnames and remote plain HTTP do not meet that policy; use a protected HTTPS reverse proxy if needed. Before the first settings save, GramRift .env may seed INSTAGRAM_WEBHOOK, INSTAGRAM_WEBHOOK_SECRET, INSTAGRAM_WEBHOOK_EVENTS=message and INSTAGRAM_WEBHOOK_INCLUDE_OUTGOING=false. Persisted UI settings override bootstrap variables, so update the UI for existing profiles.

Use the profile's Webhook Test action. It should report a 2xx destination response; ChiChi returns verified for synthetic test events and sends no reply. Run php artisan chichi:webhook-test ig-shop to test the receiver from ChiChi as well.

## 5. Test account delivery

Check php artisan chichi:gateways and php artisan chichi:probe-ai. Enable CHICHI_ENABLED=true and restart queue worker. Send a fresh DM from the allowed separate account to the connected profile. Verify the original Instagram chat shows the reply and chichi:status reports sent for ig-shop.

For troubleshooting, use the GramRift gateway event journal to distinguish an inbound event from failed webhook delivery. Check its HTTP status and dead-letter state. Inspect actual thread_id, thread_fbid and message_id in the event/inbox. ChiChi uses thread_id when available and otherwise the signed chat_id (FBID). The route accepts both forms, but upstream acceptance of FBID-only events must be tested with your account. Never guess another thread ID or send to a username instead.

## 6. Delivery and limitations

ChiChi uses POST /send/message with chat_id, message, and reply_to_message_id only for known mid.* identifiers. Uses X-GramRift-Profile for non-default profile; the bearer key is profile-scoped. Requires HTTP 200 and top-level message_id to confirm a send. A timeout, 502 or missing confirmation is unknown; check the inbox before retrying anything. An asynchronous 202 is not success. Schema v2 incoming image/audio and observed exact-ID receipts can now be enabled; comments, edit/reaction actions and outgoing posts are not implemented by the native adapter. This is text customer support, not a full Instagram management suite yet.

Use authorized accounts, respect platform rules and avoid unsolicited bulk messaging. ChiChi is independent of Instagram/Meta and does not bypass private account restrictions.

## Optional recommendation photo delivery

Set CHICHI_RECOMMENDATION_PHOTOS=true in ChiChi and both outbound_photos=true and allow_experimental_media=true on the GramRift connection. Without the additional opt-in ChiChi sends text only. Run php artisan chichi:capabilities ig-shop to inspect the configured state; this is not a live test. ChiChi uses multipart POST /send/media with file and the signed conversation's numeric chat_id (thread FBID). GramRift's endpoint is experimental and no caption is supported; text results are sent separately. Verify the actual media receipt and inbox before enabling for customers. Do not retry uncertain uploads. GramRift schema v2 adds a matching account-scoped inbound media API, documented below. Feed publishing/comment replies still require a separate compatible adapter. See [media and social operations](SOCIAL.md).

## Schema v2 incoming attachments

Use GramRift version containing commit c1980b3e7b75e9ad561ae609b3c10a90fb104205 or compatible later release. Enable inbound_media and allow_experimental_media for images; inbound_audio additionally requires the configured transcription service. ChiChi accepts one recognized image/audio attachment with a validated 64-hex ID and retrieves only /media/ID on the configured gateway, preserving scoped Bearer credentials and profile. No CDN URLs, view-once, arbitrary links or video downloads. Enable observe_receipts for exact outgoing-ID matching and configure message.read webhook events. Scoped keys cannot invoke typing, reaction or mark-read mutations. See [WORKSPACE.md](WORKSPACE.md).

## Extended messaging (experimental)

Enable operator_media plus allow_experimental_media for manual image, audio and MP4 delivery through the existing scoped send key. Enable operator_preview for permitted incoming attachments, inbound_video for manual review of supported schema v2 video, and observe_changes for exact-ID edit/delete observation. Configure the upstream webhook event filters accordingly. See [MESSAGING.md](MESSAGING.md). Scoped mutation permissions remain unchanged.
