# ChiChi — Temporary Public HTTPS Staging Verification Report

Date: 2026-12-22
Repository: `D:\chatbot\ChiChi` (branch `main`, HEAD `34be867cf0f0644586fa02da9890e2abf1bcc09a`)
Final classification: **A — TEMPORARY PUBLIC HTTPS STAGING VERIFIED**

## 1. Executive Summary

A temporary Cloudflare Quick Tunnel (`https://<redacted>.trycloudflare.com`) was created against a loopback-only restricted ingress gate, which forwarded only `POST /api/webhooks/gowa` to an isolated disposable ChiChi staging instance. Public DNS, strict TLS certificate and hostname validation, route restrictions, forged-Host rejection, 64 KiB body limiting, HMAC verification, malformed-envelope rejection, no-persistence checks, and GOWA container HTTPS reachability all passed. The tunnel, processes, PostgreSQL container, temporary binary, scripts, logs, and secrets were removed after testing. GOWA and both repositories were preserved unchanged from baseline.

## 2. Scope and Classification

This exercise verified only temporary public HTTPS staging readiness using disposable infrastructure. It did not modify ChiChi or GOWA source/configuration, did not enable WhatsApp live messaging, did not call GOWA send-message or device-webhook APIs, and sent no WhatsApp messages. The temporary Quick Tunnel endpoint is not a permanent production domain, certificate, ingress tier, or authorization mechanism. Production pilot readiness therefore remains NO-GO pending permanent external infrastructure.

## 3. Baseline Preservation

| Area | Baseline | Final verification |
| --- | --- | --- |
| ChiChi branch/HEAD | `main` / `34be867cf0f0644586fa02da9890e2abf1bcc09a` | Unchanged |
| ChiChi working changes | Dirty status count `174`; `git diff --check` passed | Unchanged; `git diff --check` exit 0 |
| ChiChi `.env` SHA-256 | `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19` | Unchanged |
| GOWA branch/HEAD | `main` / `1135b75642bff0f1e597065c3660363282d39d50` | Unchanged |
| GOWA `docker-compose.yml` SHA-256 | `14C2CF45B86472747BCED9DFA16FF3F5D0D13A390D3C1CD0BCD847EAC7E5C860` | Unchanged |
| GOWA `src/.env` SHA-256 | `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8` | Unchanged |

Only `CHICHI_TEMPORARY_PUBLIC_HTTPS_STAGING_REPORT.md` was added to the ChiChi working tree for this task. No commits, pushes, branches, resets, clean operations, reverts, or stashes were performed. No production `.env`, production database, GOWA configuration, or unrelated services were modified.

## 4. Temporary Tooling Acquisition and Integrity

`cloudflared` was absent before this task. The official Cloudflare release asset for tag `2026.12.2` was downloaded from `https://github.com/cloudflare/cloudflared/releases/download/2026.12.2/cloudflared-windows-amd64.exe` into an ACL-restricted temporary directory. The SHA-256 digest was verified against the official GitHub release expanded-assets metadata before execution:

- Expected and observed SHA-256: `6957105acaf646bd45a85f651057bde93738a7124dc41d6324f8abfe530a7264`
- Observed size: `56,006,800` bytes
- Version output: `cloudflared version 2026.12.2 (built 2026-12-17T05:15 UTC)`

No global installation, Windows service, Cloudflare account, or purchase was used. The executable was deleted during final cleanup.

## 5. Isolated ChiChi Staging Environment

A disposable staging copy was run from a fresh temporary directory outside the repository using a current working-tree build. It used a fresh disposable PostgreSQL 16.16 container bound only to `127.0.0.1:55448` with a random password and database `chichi_quicktunnel`. Staging configuration used:

- `APP_ENV=production`, `APP_DEBUG=false`
- `CHICHI_GO_LIVE=false`, fallback disabled, feature flags locked, retention disabled
- Unique disposable `APP_KEY`, admin password, gateway signing secret, and session/cache prefixes
- `APP_URL=https://<redacted>.trycloudflare.com`
- `TRUSTED_PROXIES=127.0.0.1`
- `TRUSTED_HOSTS=<exact-redacted-host>.trycloudflare.com`
- Loopback-only app listener `127.0.0.1:18332`
- Synthetic gateway configuration targeting only loopback GOWA with placeholder credentials; no OpenRouter API key was supplied

Validation results:

- `chichi:config-check`: `Configuration is valid.`
- Migrations: `42 migrations ran.` and 42 public tables verified
- Synthetic seed data: 1 synthetic offering record, 1 synthetic knowledge record
- Local `/up` readiness on `127.0.0.1:18332`: HTTP 200
- Message rows after all tests: `0`

## 6. Restricted Ingress Gate

A dedicated Node.js loopback HTTP gate listened only on `127.0.0.1:18333` and accepted only exact `POST /api/webhooks/gowa`:

- Exact raw request URL required; all other paths returned 404
- All non-POST methods on the webhook path returned 405 with `Allow: POST`
- Host header normalized and matched against the exact Quick Tunnel hostname; mismatch returned 421
- Maximum body size: 65,536 bytes; larger bodies returned 413 `{"status":"payload_too_large"}`
- Raw body bytes, `Content-Type`, `X-Hub-Signature-256`, and required request identifiers were preserved to the loopback upstream
- Fixed 15-second request/upstream timeouts; no retry logic; no caching
- No request body, signature, authorization header, or staging secret logging
- No GOWA credentials or OpenRouter keys embedded in the gate
- Forced `Cache-Control: no-store` on responses

The gate forwarded only to the staging app port, never directly to GOWA. The Cloudflare tunnel itself targeted only `http://127.0.0.1:18333`.

## 7. Cloudflare Quick Tunnel

Command pattern: `cloudflared.exe tunnel --url http://127.0.0.1:18333 --no-autoupdate`.

- Tunnel URL matched `https://<redacted>.trycloudflare.com`
- Origin was loopback-only restricted gate port `18333`, not the ChiChi app port
- Quick Tunnel process was alive during validation and terminated during cleanup
- URL is redacted in this report because a Quick Tunnel hostname is not authentication; HMAC-SHA256 verification remained mandatory

## 8. Public DNS and TLS Validation

- DNS resolution succeeded with 2 IPv4 addresses
- Windows Schannel `curl.exe` public HTTPS request reported `ssl_verify_result=0` without `-k`
- .NET `SslStream.AuthenticateAsClient` succeeded with strict hostname validation (`IsAuthenticated=true`)
- Negotiated protocol: `Tls13`
- Certificate subject: `CN=trycloudflare.com`
- Certificate issuer: `CN=WE1, O=Google Trust Services, C=US`
- Certificate validity: `2026-12-03T22:13:51Z` to `2027-03-03T23:00:34Z`
- Plain HTTP request to `/up` returned 301 redirect with TLS verification passing on the public HTTPS endpoint

## 9. Public Route Restriction Tests

All tests were performed against the public `https://<redacted>.trycloudflare.com` hostname:

| Test | Method / Path | Observed | Expected | Result |
| --- | --- | --- | --- | --- |
| Webhook GET rejected | GET `/api/webhooks/gowa` | 405 | 405 | PASS |
| Health not exposed | GET `/up` | 404 | 404 | PASS |
| Readiness not exposed | GET `/api/health/ready` | 404 | 404 | PASS |
| Version not exposed | GET `/api/version` | 404 | 404 | PASS |
| Admin not exposed | GET `/admin` | 404 | 404 | PASS |
| MCP not exposed | GET `/api/mcp` | 404 | 404 | PASS |
| GOWA devices not exposed | GET `/devices` | 404 | 404 | PASS |
| GOWA send-message not exposed | POST `/send/message` | 404 | 404 | PASS |
| Other webhook not exposed | POST `/api/webhooks/other` | 404 | 404 | PASS |

## 10. Webhook Security and HMAC Tests

| Test | Observed result | Result |
| --- | --- | --- |
| Valid signed `webhook.test` envelope | HTTP 200 `{"status":"verified"}`; SSL verify 0 | PASS |
| Response cache control | `no-store` enforced | PASS |
| Invalid `X-Hub-Signature-256` | HTTP 401 `{"status":"invalid_signature"}` | PASS |
| Correctly signed malformed JSON envelope | HTTP 400 `{"status":"invalid_envelope"}` | PASS |
| Forged Host to public hostname | HTTP 403 from Cloudflare edge | PASS |
| Forged Host directly to loopback gate | HTTP 421 `{"status":"misdirected_request"}` | PASS |
| Oversized 65,537-byte body | HTTP 413 `{"status":"payload_too_large"}` | PASS |
| Valid signed `message` event while live messaging off | HTTP 503 `{"status":"migration_not_ready"}`; no message persisted | PASS |

No inbound message rows were created in staging PostgreSQL. No outbound, retry, or delivery activity occurred.

## 11. GOWA Container HTTPS Reachability

Using only tools already present in the existing GOWA container (BusyBox `wget` and `/usr/bin/getent`), with no installation, configuration edit, webhook registration, or API mutation:

- Container DNS resolution for the Quick Tunnel hostname succeeded (`DNS_OK`)
- Container HTTPS POST to `https://<redacted>.trycloudflare.com/api/webhooks/gowa` with a synthetic signed `webhook.test` envelope returned `{"status":"verified"}` with `WGET_RC=0`

Certificate and hostname validation were independently confirmed from the Windows host using strict Schannel and .NET validation; the container's existing BusyBox tooling was not modified or replaced.

## 12. GOWA State Preservation

GOWA before and after verification was identical:

- Container ID: `413766c8d34f87009c307973b93675c9ce070c9873c06e7e14d82d8d7268073c`
- Started at: `2026-12-22T06:48:25.843756904Z`
- Image ID: `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc`
- Version: `v10.8.0`; `/health` HTTP 200
- Device: `***001`, `logged_in`, connected=true, logged_in=true
- Global `WHATSAPP_WEBHOOK`: present but length 0; no `webhook.site` entries
- `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`
- Device webhook URL/secret/headers unset; webhook events empty
- Port binding unchanged: `3000/tcp -> 127.0.0.1:3000`

No logout, restart, re-pair, device-webhook call, send-message call, or WhatsApp message occurred.

## 13. Logging and Secret Hygiene

Staging logs were checked before deletion:

- No staging HMAC secret, database password, admin password, or app key appeared in app/gate logs
- No 64-hex `sha256=` signature material appeared in app/gate logs
- Gate emitted only startup readiness text and did not log request bodies or authorization headers
- No staging secrets or Quick Tunnel hostname are included in this report
- Temporary secrets, environment files, SQL seed files, logs, and headers were deleted with the staging directory

## 14. Cleanup Verification

Final cleanup removed the temporary stage directory, official `cloudflared` executable, gate script, runner script, debug artifacts, and disposable PostgreSQL container/volume. Observed post-cleanup state:

- Temporary stage, runner, and debug directories absent
- `cloudflared` processes: `0`
- Temporary ports `18332`, `18333`, `55448`, `55449`: no listeners
- Leftover `chichi-quicktunnel-pg` / debug PostgreSQL containers: `0`
- Existing unrelated containers remained untouched (`gowa-whatsapp_go-1` loopback `127.0.0.1:3000`; pre-existing `packident-postgres-1`)
- No temporary matching entries remain under the OpenCode temp directory
- ChiChi and GOWA repository state and file hashes verified unchanged as listed in Section 3

## 15. Residual Blockers and Next Steps

The temporary Quick Tunnel proves the ChiChi webhook path can operate over public HTTPS with strict host routing, TLS validation, and HMAC enforcement. It does not resolve production blockers:

- Permanent production domain, DNS, TLS certificates, ingress proxy, uptime monitoring, and alert delivery
- Off-host encrypted backup and production service-manager deployment with rollback
- Real operator usability validation and named pilot-owner authorization
- OpenRouter account spending controls
- GOWA device webhook activation (must occur only in an authorized later step after permanent HTTPS ingress exists)

Final determination: **A — TEMPORARY PUBLIC HTTPS STAGING VERIFIED**. Production pilot remains **NO-GO** until permanent infrastructure and remaining readiness items are completed.
