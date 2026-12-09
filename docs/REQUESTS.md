# Checkout, booking and quotation

[Documentation index](README.md)

ChiChi implements a generic business-request protocol. It does not process payment, reserve inventory or calculate real calendar availability by itself. A business may review requests locally or configure a trusted API that owns actual order/booking processing.

## Enable local mode

```dotenv
CHICHI_REQUESTS_ENABLED=true
CHICHI_REQUESTS_MODE=local
```
Clear config cache and restart worker. Keep disabled if the business does not accept requests. Populate approved catalog SKUs first; checkout requires published product, nonnull price, known sufficient stock. Booking requires published service and a future requested time including offset, e.g. 2027-01-15T14:00:00+07:00. Quotation may use products/services with price unknown. Quantities 1–100, 1–5 distinct lines, one currency per request. The review subtotal excludes additional costs not in the catalog. Validate actual shipping, tax, calendar and payment separately.

## Customer flow

1. Customer explicitly requests an order, booking or quote in natural language. The model identifies items or asks for clarification. It cannot submit a request; it may only prepare a server-rendered draft review.
2. Backend looks up published SKUs, validates quantity and price, generates a random 12-character hexadecimal confirmation code and stores the encrypted review, scoped to the original conversation. A newer draft supersedes the prior one.
3. Review must actually be confirmed delivered via the originating gateway. Customer replies exactly CONFIRM <CODE> or CANCEL <CODE> within 15 minutes. This deterministic authorization protocol is separate from AI intent classification. Quoted messages, media and confirmation commands are excluded from message merging. A different account or conversation cannot use the code.
4. Backend checks the delivered review, same scope, expiry, current price, published data and stock, requested time and unchanged destination. Changes require a new review.
5. A confirmed local request is marked received and shown in /admin/requests. Staff can approve or reject it locally. That decision does not automatically send another message, charge the customer or book inventory/calendar. Use human takeover to communicate a verified decision.

Repeated confirmation returns the existing state and never repeats an external write. A draft with an undelivered review cannot be confirmed. Interrupted or unknown transactions require reconciliation; no automatic retransmission.

## External HTTP adapter

Set:
```dotenv
CHICHI_REQUESTS_ENABLED=true
CHICHI_REQUESTS_MODE=http
CHICHI_REQUESTS_URL=https://erp.example.com/api/customer-requests
CHICHI_REQUESTS_TOKEN="REPLACE"
```
Use a fixed trusted HTTPS endpoint. Only a backend-validated explicit confirmation can trigger it. No arbitrary API endpoints, raw SQL or model write credentials. The server persists processing before POST. It sends an optional bearer token and Idempotency-Key equal to the immutable request UUID, with a 15-second request timeout and no redirects/retries. The external API must atomically deduplicate that key, perform its own authorization, inventory/price/calendar validation and write transaction, and expose a separate reconciliation lookup for administrators. Treat identifiers as strings. Customer identifiers are sent to the configured business system; ensure appropriate privacy authorization.

Example body:
```json
{
  "request_id": "5b0f38be-0f1c-4d48-88eb-938cdde1b001",
  "kind": "checkout",
  "gateway_id": "wa-shop",
  "account_id": "account-1",
  "conversation_id": "customer-chat",
  "sender_id": "customer-id",
  "details": {
    "items": [{"sku":"ERP-001","name":"Air filter","quantity":2,"price":"75000.00","currency":"IDR","kind":"product"}],
    "slot": null,
    "currency": "IDR",
    "total_minor": 15000000
  }
}
```
Amounts use the catalog's two-decimal internal representation; total_minor is subtotal × 100, even for IDR. External adapters must explicitly handle currency rules and business charges.

Supported responses:
- HTTP 200/201, {"status":"accepted","request_id":"ERP-123"} means received for review only.
- HTTP 200/201, {"status":"confirmed","request_id":"ERP-123"} means the trusted business system confirms its own order/booking/quote operation. Return only after that operation is durably committed. ChiChi reports the external reference and does not claim payment.
- HTTP 400/422, {"status":"rejected"} means explicitly rejected.
- All other outcomes including 202, timeout, malformed response, missing reference and server error are unknown. Inspect the business system using the ChiChi request UUID before further action. No automatic retry. A crash after the processing state also needs manual reconciliation.

Request destination changes invalidate drafts. Credentials can be rotated without changing the endpoint, but use the same authorized business account. A prior processing/unknown request blocks new drafts in that scope. Current dashboard exposes received requests for local review; resolving interrupted external requests requires a controlled operator/database procedure with verified external evidence, not blindly changing state. No card collection, payment processing, stock reservation, appointment availability check or direct ERP procedure is bundled.

## Tests before enabling live traffic

Confirm local flow, cancellation, expiry, changed price/stock, wrong scope, duplicate confirmation, unavailable gateway, acknowledged versus confirmed response, and timeout after external commit. Verify the external adapter's idempotency behavior independently. Use a test customer and staging business system; automated mocked tests do not prove external fulfillment.
