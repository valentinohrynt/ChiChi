# Gateway capability registry

[Documentation index](README.md)

ChiChi is gateway-agnostic, not capability-agnostic. A connection's platform name, a global feature flag or a mocked test does not establish support in a remote service.

## Classification

| Contract | Meaning |
|---|---|
| native | ChiChi has a dedicated adapter for the documented contract. Not a claim of live verification. |
| experimental | ChiChi implements a limited or experimental contract. Live behavior may differ. |
| adapter | Requires a compatible external service implementing ChiChi's generic contract. |
| upstream_only | An upstream API capability exists but ChiChi has no implementation for it. |
| unsupported | No compatible ChiChi implementation is provided for this connection. |

The registry also exposes a separate enabled flag. Enabled means the connection and applicable local feature flags allow the operation. It does not certify a working gateway, valid credentials, a compatible AI model, permission to act, the global bot switch, or successful delivery. An invalid connection is shown as inactive in the manager/CLI. Do not infer upstream nonexistence from unsupported.

## Matrix

| Feature | GOWA | GramRift | Generic |
|---|---|---|---|
| Receive/send text | native | native | adapter |
| Quoted reply | native | experimental (known mid.* for outbound quote) | adapter if reply field mapped |
| Receive image | native, inbound_media | experimental, schema v2 + opt-in | adapter, inbound_media + media_download_path |
| Receive PDF | native, inbound_media | unsupported | adapter, inbound_media + media_download_path |
| Receive audio/transcribe | native download + separate transcription | experimental schema v2 download + separate transcription | unsupported |
| Send catalog image | native | experimental | adapter, photo_send_path |
| Send video/audio manually | native, operator_media | experimental, operator_media + opt-in | unsupported |
| Send operator-selected image | native, operator_media | experimental, operator_media + opt-in | unsupported |
| Receive video for operator review | native, inbound_video + operator_preview | experimental, schema v2 + opt-in | unsupported |
| Observe edits/deletions | native, observe_changes | experimental, observe_changes | unsupported |
| Operator reaction/typing/mark-read | native, operator_actions | upstream_only; scoped key denies | unsupported |
| Observe read/delivery receipts | native, observe_receipts | experimental, observe_receipts; exact matching IDs only | unsupported |
| Receive comment | unsupported | unsupported | adapter, social.comments |
| Reply comment | unsupported | unsupported | adapter, social.reply_path |
| Publish text | unsupported | unsupported | adapter, social.publish_path |
| Publish Story/Reels | unsupported | unsupported | unsupported |

GramRift's contract was reviewed against repository main at commit c1980b3e7b75e9ad561ae609b3c10a90fb104205, including docs/API.md and cmd/gramrift/openapi.json. Its signed webhook uses chat_id derived from thread_fbid. Text sending uses thread_id when present, and media uses thread_fbid. Schema v2 provides account-scoped /media/{id} downloads. The scoped integration key allows GET media/messages and POST send/message or send/media, not reaction, typing or mark-read mutations. Feed/Story/Reels publishing and comment operations are not exposed by the reviewed API. No arbitrary native feature override is supported.

## Enable experimental GramRift photos

Set CHICHI_RECOMMENDATION_PHOTOS=true in ChiChi .env. In the existing private gateway JSON or encrypted runtime override, set both:

```json
{
  "outbound_photos": true,
  "allow_experimental_media": true
}
```

Merge these fields into the full definition; this is not a complete connection definition. Keep allow_experimental_media=false until verified on an authorized sandbox account. Existing installations that only enabled outbound_photos will now send text without photos on GramRift. GOWA and generic photo settings do not require this additional opt-in.

```bash
php artisan config:clear
php artisan chichi:capabilities ig-shop
php artisan queue:restart
```

Review /admin/gateways. The social page only lists connections compatible with the specific publish or reply operation. Native GramRift/GOWA are not offered as publication destinations.

## Enforcement

GatewayCapabilities::describe exposes contract and activation, and allows checks the same effective rules. The webhook, workers, recommendation plan and delivery, media adapter, social draft/approval/execution, AI context and dashboard use these rules. Image search accepts an image argument only when an actual readable image is attached and permitted; semantic text retrieval is independent of media support. Text-based commerce, memory and knowledge remain available subject to their own configuration. Queued optional work is rechecked before execution; disabling an opt-in prevents future sends, not an already in-flight HTTP request. A text acknowledgement is not a photo acknowledgement. Unknown outcomes are never blindly retried.

## Live acceptance

1. Inspect local capabilities; then run chichi:webhook-test CONNECTION_ID and validate actual inbound text delivery.
2. Check the remote conversation identifiers, profile scoping, sender policy and a confirmed text response in the real inbox.
3. Enable a single optional capability for one sandbox connection and verify the real remote result and receipt.
4. If media is rejected or uncertain, reconcile the inbox and disable the experimental flag. Do not repeat ambiguous sends.
5. For social operations, deploy a compatible authorized adapter first; verify its own contract, scopes, idempotency and external confirmation.

CI uses mocked HTTP and SQLite. This guide does not assert that a real Instagram account or media upload was tested.

GOWA contract reviewed at upstream commit a85de9e05fd0828f54b0c86d2ca811ab0129f6e2 (docs/openapi.yaml and docs/webhook-payload.md). See [WORKSPACE.md](WORKSPACE.md) for the latest opt-ins. These are code/contract assessments, not live acceptance.

Manual attachment delivery is separate from AI recommendations. See [MESSAGING.md](MESSAGING.md) for per-account opt-ins, operator review, receipts, file limits and reconciliation. Exact-ID edits/deletions are observed, not replayed as new AI messages. Video input is for operator review only.
