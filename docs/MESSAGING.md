# Messaging and media

[Documentation index](README.md)

ChiChi uses the reviewed GOWA OpenAPI and webhook contracts (a85de9e05fd0828f54b0c86d2ca811ab0129f6e2) and GramRift API/schema v2 (c1980b3e7b75e9ad561ae609b3c10a90fb104205). These are implementation contracts, not live acceptance.

## Configure

Merge these optional flags into a complete, pinned connection definition; defaults are false.

| Flag | Effect |
| --- | --- |
| operator_media | Allow an authorized operator to attach a file to an existing paused conversation |
| operator_preview | Allow authenticated on-demand viewing of permitted incoming attachments |
| inbound_video | Hold ordinary MP4 messages for an operator; requires operator_preview |
| observe_changes | Observe exact-ID message edits and deletions |
| observe_receipts | Observe exact-ID delivery/read events |
| allow_experimental_media | Required for GramRift optional media |

For image/PDF/audio input, the existing inbound_media and inbound_audio flags and separate transcription configuration continue to apply. GramRift supports schema v2 single image/audio/video attachments, not PDF. Never download view-once, ephemeral or unsupported media. Older gateway versions may not expose these contracts. All flags are off by default.

## Manual attachment delivery

1. Open the existing conversation in /admin/messages and pause AI.
2. Select a sent or held incoming message in that conversation.
3. Choose an allowed file up to 4 MiB: JPEG/PNG/WebP, MP3, Ogg Opus, M4A, MP4. File MIME and basic container markers are checked; this is not full codec validation. Images must not exceed 16 megapixels. No transcoding, audio synthesis, stickers or arbitrary URL fetching.
4. Queue the upload. A private encrypted payload is persisted until a terminal outcome; a UUID deduplicates repeat submission. The worker rechecks account, route, sender policy, pause state and capability. GOWA uses multipart /send/image, /send/audio, /send/video with the documented field names and X-Device-Id. GramRift uses /send/media with thread_fbid, file, voice=false and known mid.* reply IDs; no captions. Audio is a normal attachment, not necessarily a voice-note bubble.
5. A confirmed response includes the remote message ID. Unknown delivery is not retried. After inspecting the gateway itself, an administrator may reconcile a known outcome (including a stale sending state after five minutes) without sending anything. Manual reconciliation is labelled separately.

Operator attachments are not generated automatically by the AI. Their receipts remain separate from text replies. Queued work is rejected if the conversation is resumed before delivery.

## Incoming preview and video

Enable operator_preview and the matching receive capability. An authenticated viewer can open a local inbox attachment link. ChiChi retrieves only the original configured gateway's bounded authenticated file endpoint; credentials and remote URLs are not passed to the browser. Maximum 5 MiB; PDFs are downloaded, images/audio/video opened when supported by the browser. Preview is on demand, not inbox polling. An expired or unsupported gateway file is unavailable. No attachment is persisted by this preview path.

With inbound_video enabled, the incoming message is held for manual review. The AI does not analyze video. Pause the conversation before submitting a manual reply.

## Message lifecycle and receipts

Subscribe to message.edited, message.deleted, message.revoked (GOWA) or message.edited/message.deleted (GramRift) plus the normal message events. With observe_changes enabled, exact matching IDs and pinned account/thread identify the existing journal row. Edits are labelled and original content retained for audit; deletion is hidden from the conversation rendering. Changed turns are excluded from future AI history, and stored memory for that scope is cleared. An unsent reply using the changed message is cancelled when the event is processed, including a merged aggregate. Already sent replies cannot be recalled by ChiChi; an in-flight send may complete before the event is processed. Unknown/unmatched events are ignored, not inferred. No automatic new model turn, remote mutation, full remote history synchronization, or guarantee of complete upstream event delivery.

Receipt updates require exact matching outgoing ID plus account/conversation/sender. No read receipt is inferred from a send acknowledgement. Operator attachment receipts are separate; original catalog photo receipt IDs remain in the recommendation delivery ledger. Native Instagram typing/reaction/mark-read writes remain blocked by the scoped key.

## Upgrade

Back up the database and APP_KEY. Pull the version, run php artisan migrate --force, php artisan config:clear, php artisan queue:restart, and restart the scheduler as appropriate. Configure upload limits (4 MiB PHP uploads, at least 8 MiB HTTP POST, enough DB packet capacity for encrypted data). Use the existing database-backed queue and shared cache. Check php artisan chichi:capabilities CONNECTION_ID. Live gateway behavior remains unverified until authorized sandbox acceptance.

## Branding and release

The original monochrome (CHI2) mark is stored in public/brand/chichi-icon.svg and chichi-wordmark.svg. The workspace uses a rounded icon and shared monochrome stylesheet. The 1280x640 social preview source is public/brand/social-preview.svg. Export it to a PNG at 1280x640 and upload under GitHub repository Settings > General > Social preview (repository admin access required). A version tag triggers the draft-release workflow; no automatic public release.

The explicit RELEASE_CANDIDATE file also permits the main-branch CI to generate a PNG preview artifact and create a draft release after automated tests pass. This does not upload the repository social preview or publish the release.
