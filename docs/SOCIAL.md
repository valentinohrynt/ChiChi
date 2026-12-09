# Media and social operations

[Documentation index](README.md)

## Recommendation photos

Set CHICHI_RECOMMENDATION_PHOTOS=true in .env, then enable outbound_photos=true in the individual GOWA, GramRift or compatible generic gateway definition. For GramRift, additionally set allow_experimental_media=true; this is an explicit opt-in to an unverified experimental endpoint. See [capabilities](CAPABILITIES.md). Clear config cache and restart workers after environment changes. Attach approved photos in /admin/catalog or with chichi:catalog-image SKU FILE. Qdrant is optional for photo delivery: ordinary catalog results can also include photos.

The agent selects verified catalog result IDs. Only published SKUs with an attached local image enter the plan (up to three). The text reply is confirmed first; a separate job rechecks the connection fingerprint, current publication, exact image path/checksum, pause state and whether a newer customer message arrived. It then sends bounded multipart requests. Each confirmed photo ID is stored separately; a quote referring to one of the last 50 photo-bearing delivered turns may resolve its SKU. If a photo send fails or the job is interrupted, the status is unknown/sending or partial; never replay automatically. An unavailable image does not replay the text. GOWA uses /send/image, GramRift uses /send/media (no caption). Live compatibility must be tested.

## Generic media gateway

The generic gateway contract supports optional inbound image/PDF and outgoing photos. Extend the existing definition:

```json
{
  "type": "generic",
  "enabled": false,
  "url": "https://gateway.example.com",
  "account": "account-1",
  "secret": "REPLACE_WITH_RANDOM_32_PLUS_CHARACTER_SECRET",
  "auth": "bearer",
  "token": "REPLACE",
  "allow_all": false,
  "allowed": ["test-customer"],
  "send_path": "/send/text",
  "id_path": "id",
  "inbound_media": true,
  "media_download_path": "/media/download",
  "outbound_photos": true,
  "photo_send_path": "/send/photo",
  "social": {
    "comments": true,
    "publish_path": "/social/publish",
    "reply_path": "/social/reply"
  }
}
```

Use a distinct secret and scoped gateway credential. Paths are fixed operator-configured paths, not URLs supplied by incoming events. An incoming message may include a nonempty payload.image or payload.document marker. For an attachment, ChiChi POSTs account_id, chat_id and message_id to media_download_path and expects raw JPEG/PNG/WebP or PDF bytes (HTTP 2xx, up to 5 MiB; image up to 16 megapixels). MIME and image dimensions are checked; redirects and arbitrary media URLs are forbidden. The gateway must enforce account and message ownership. Sending an attachment uses multipart file, account_id, chat_id, caption and reply_to to photo_send_path, with the same confirmed response contract as text. Only explicit HTTP 200 plus the configured string ID/status confirms a send. No audio/video transcription or generic outgoing audio/video API is bundled.

## Comments and publication

The generic social capability is separate from direct messaging. Native GOWA and GramRift connections do not claim feed publication or comment support. GramRift schema v2 now supports opt-in incoming images/audio, and GOWA audio uses the native download endpoint; see [workspace operations](WORKSPACE.md). Build or deploy a compliant platform adapter (such as a service using the appropriate authorized platform API) implementing the contract below. The existing gateway secret authenticates the envelope.

POST /api/webhooks/CONNECTION_ID with X-Hub-Signature-256 equal to sha256= plus HMAC-SHA256 over the exact raw body:

```json
{"event":"comment","device_id":"account-1","payload":{"id":"comment-123","post_id":"post-456","from":"test-customer","is_from_me":false,"body":"Is this available?"}}
```

The receiver checks account, sender access policy and event identity. The comment body is encrypted; duplicate events do not create duplicate comments. This is an operator inbox, not an automatic public AI reply.

1. Open /admin/social. Create a publication draft or a comment reply using a local comment ID and exact text.
2. A publisher role may create drafts; only the administrator can approve one. The administrator reviews exact content and clicks Approve and queue.
3. ChiChi sends a JSON POST with account_id and text to publish_path; for replies it also includes comment_id and post_id. Header Idempotency-Key is the immutable action UUID. The gateway must durably deduplicate and authorize this action.
4. HTTP 200 or 201 with {"status":"confirmed","id":"external-post-or-comment-id"} confirms publication. HTTP 400/422 and status rejected explicitly rejects; all other results are unknown. A stopped job in sending may have committed externally. Reconcile before any manual action.

No direct native feed posting is performed by ChiChi without an adapter. Text posts/replies only; image-rich feed posts, social scheduling, moderation/delete actions and platform-specific policy management are not included. Do not use unauthorized accounts or unsolicited messaging. Test against a sandbox and use official APIs where available.
