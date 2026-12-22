# ChiChi Public HTTPS Staging Readiness Report

**Date:** 2026-12-22

**Repository:** `D:\chatbot\ChiChi`

**Chosen final classification:** **D. BLOCKED — INFRASTRUCTURE AUTHORIZATION REQUIRED**

**Current ChiChi readiness:** `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`

**Production pilot:** **NO-GO**

---

## 1. Executive result

No authorized public staging domain, DNS routing, publicly trusted certificate, or public reverse proxy/tunnel infrastructure is available on this laptop. Preparatory local staging work completed successfully, but a real public HTTPS endpoint cannot be configured or validated without owner-provided/authorized infrastructure.

What was verified:

- No authorized staging hostname or DNS record exists locally.
- No `cloudflared`, Caddy, Nginx, ngrok, Traefik, or `wrangler` installation/tunnel configuration exists.
- Cloudflare WARP is installed as a **client VPN** only; Tailscale is installed but has no active tailnet state. Neither is an authorized public HTTPS staging endpoint for GOWA.
- No public listener exists on TCP `80`, `443`, `8080`, `8443`, or other proxy ports.
- No public domain certificate/private key or TLS renewal configuration exists.
- GOWA remains loopback-only (`127.0.0.1:3000`), healthy at `v10.8.0`, with its WhatsApp session preserved.
- Global GOWA webhook remains disabled/empty; device-specific webhook remains unset.
- An isolated ChiChi staging app was built and verified on loopback with disposable PostgreSQL, synthetic data, `APP_ENV=production`, `APP_DEBUG=false`, `CHICHI_GO_LIVE=false`, and temporary staging credentials/HMAC secret (removed after testing):
  - `chichi:config-check`: `Configuration is valid.`
  - `/up`: `200`; `/api/health/ready`: `200` (`database: ok`); `/api/version`: `200` and `live_messaging:false`.
  - `POST /api/webhooks/gowa` registered and reachable locally.
  - Valid signed synthetic `webhook.test`: `200 {"status":"verified"}`.
  - Invalid signature: `401 {"status":"invalid_signature"}`.
  - Signed malformed body: `400 {"status":"invalid_envelope"}`.
  - Valid signed message while `CHICHI_GO_LIVE=false`: `503 {"status":"migration_not_ready"}` (fail-closed).
  - Forged `Host` on health and signed webhook requests: `400`.
  - Unauthenticated `/admin`: `401`.
  - Staging gateway allowlist configured with one synthetic recipient, `allow_all=false`; no messages persisted.
  - Staging logs contained no staging secret/password/key material.
- Full current-tree Go test suite and `go vet` passed; documentation updated with public staging architecture, TLS/proxy/trust requirements, failure recovery, emergency disable, and teardown guidance.

**Blocking prerequisite:** the owner must provide/authorize a dedicated public staging hostname, DNS changes, and public HTTPS ingress (reverse proxy or tunnel with a publicly trusted certificate). No public TLS acceptance is claimed.

---

## 2. Current Git state

| Repository | Branch / HEAD | Working-tree status |
|---|---|---|
| ChiChi | `main` / `34be867cf0f0644586fa02da9890e2abf1bcc09a` | Dirty/uncommitted with all prior Phase 1–8 work preserved; docs updated and this report added; no application source changes in this task |
| GOWA | `main` / `1135b75642bff0f1e597065c3660363282d39d50` | Only existing intended `docker-compose.yml` loopback port modification (`127.0.0.1:3000:3000`) remains; source/`.env` unchanged |

- No commits, pushes, branch switches, resets, cleans, reverts, or stashes in either repository.
- ChiChi `git diff --check` passed.
- Existing historical acceptance reports preserved.
- ChiChi repository `.env` unchanged (SHA-256 `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19`).
- GOWA `src/.env` unchanged from cleanup state (SHA-256 `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8`).
- GOWA Compose loopback binding remains intact (`127.0.0.1:3000:3000`).

---

## 3. Existing authorized domain availability

**No authorized domain/subdomain is available or evidenced for ChiChi staging.**

- `D:\chatbot\ChiChi\.env` uses loopback only (`APP_URL=http://127.0.0.1:8081`, `CHICHI_GATEWAYS_FILE` empty, `CHICHI_GO_LIVE=false`).
- `D:\chatbot\backend\.env` uses `APP_URL=http://localhost:80/` and `GOWA_BASE_URL=http://127.0.0.1:3000/`.
- `D:\chatbot\gowa\src\.env` has no public ChiChi staging hostname (`APP_HOST=0.0.0.0` listener; webhook empty).
- Domains found in local docs/configs are placeholders or unrelated documentation URLs (`*.example.com`, `staging.chichi.local`, `chichi.example.com`, `gateway.example.com`, upstream OpenRouter/GOWA docs, etc.). No owner-authorized ChiChi staging hostname was found.
- No domain registration/ownership evidence, DNS zone file, tunnel hostname mapping, or public certificate for a ChiChi staging hostname exists locally.
- `staging.chichi.invalid` was used only as a local `Host` validation placeholder for isolated loopback testing; it is not a real domain and was not published.

**Prerequisite:** owner must provide/authorize a dedicated staging hostname (and DNS change authority or preconfigured tunnel hostname route).

---

## 4. DNS status

- Local DNS servers: Ethernet `192.168.1.1`; Cloudflare WARP interfaces `127.0.2.2`, `127.0.2.3`; Wi-Fi `192.168.1.1`.
- Windows hosts file contains only unrelated loopback/block entries (`tokio-app.local`, fake hosts entries); no ChiChi/GOWA staging hostname mapping.
- No local/public DNS zone configuration for a ChiChi staging hostname was found.
- Tailscale backend state is `NoState` (not an active tailnet DNS/public route).
- No DNS records were modified, and no external DNS lookups of unrelated domains were performed.

**Public staging DNS status:** `MISSING / BLOCKED — OWNER-PROVIDED STAGING HOSTNAME AND ROUTE REQUIRED`.

---

## 5. Existing infrastructure discovered

| Component | Finding | Suitability |
|---|---|---|
| Cloudflare Tunnel (`cloudflared`) | Command absent; no `~/.cloudflared`, `%APPDATA%\cloudflared`, `%LOCALAPPDATA%\cloudflared`, `C:\ProgramData\cloudflared` config; no tunnel container/process | **Not available** |
| Cloudflare WARP | Service `CloudflareWARP` running; client VPN status connected; `%LOCALAPPDATA%\Cloudflare` / `C:\ProgramData\Cloudflare` contain WARP client logs/runtime only | **Outbound client VPN only; not a public HTTPS ingress/tunnel** |
| Tailscale | Service installed/running; `tailscale status --json` BackendState `NoState`, no self DNS/tailnet address | **Not configured/not an authorized public staging endpoint** |
| Caddy | Command missing; no install/config directory found | **Not available** |
| Nginx | Command missing; no install/config directory found | **Not available** |
| ngrok | Command missing | **Not available** |
| Traefik | Command missing | **Not available** |
| `wrangler` | Command missing | **Not available** |
| Docker proxy/tunnel containers | Only running containers are `gowa-whatsapp_go-1` and `packident-postgres-1`; exited `drift-tidb-1`; no proxy/tunnel images/containers | **Not available** |
| Public web listeners | None on TCP `80`, `443`, `8080`, `8433/8443`, `2019`, `2020`; only `127.0.0.1:3000` (GOWA) | **No public ingress** |
| Existing certificates | Windows CurrentUser store has only UUID/WARP-style internal certs; no public web server/domain certificate; no Caddy/Nginx cert files found | **No publicly trusted staging cert** |
| VPS/staging server config | No authorized public staging endpoint found in local project config/deployment files | **Not available** |
| Cloudflare/Tunnel environment variables | No relevant env variable names (`CLOUDFLARE*`, `CF_*`, `TUNNEL*`, etc.) | **Not configured** |

**Infrastructure classification:** `LOCAL ONLY — NO PUBLIC HTTPS INFRASTRUCTURE` / `BLOCKED — OWNER AUTHORIZATION REQUIRED`.

---

## 6. Chosen staging architecture

No public infrastructure was created or modified. The intended architecture (once authorization exists) is:

```text
GOWA v10.8.0 (container, REST at 127.0.0.1:3000/private network)
  └─ outbound HTTPS POST (future device-specific webhook only)
       → https://<authorized-staging-hostname>/api/webhooks/gowa
            → authorized public reverse proxy / tunnel
                 → ONLY POST /api/webhooks/gowa routed internally
                      → isolated ChiChi staging app (bound loopback/private)
                           → disposable PostgreSQL (loopback/private)
```

Required public exposure:

- Only `POST /api/webhooks/gowa` for the dedicated staging hostname.
- Deny/404 `/admin`, `/api/health/*`, `/api/version`, `/api/mcp`, all other API/admin/webhook routes, and all non-webhook paths at the public proxy.
- Never expose GOWA REST port `3000`, ChiChi admin, PostgreSQL, Redis/queue, Docker API, filesystem/debug routes, or the laptop itself.
- Keep GOWA Compose loopback binding `127.0.0.1:3000:3000`.

Local architecture assessment (performed in isolated disposable staging):

- Separate staging directory outside repo, ACL-restricted, removed after test.
- Binary built from current ChiChi working tree with production config (`APP_ENV=production`, `APP_DEBUG=false`, secure cookies, DB sessions/cache/queue, JSON logs).
- Disposable PostgreSQL `16.16-alpine` on loopback `127.0.0.1:55447`, database `chichi_staging_https`, `42 migrations ran.`.
- Synthetic business `ChiChi HTTPS Staging Assessment`; synthetic offering `STAGING-RAIN-1`; synthetic knowledge `staging-returns-policy`; no real customer data.
- Staging app bound `127.0.0.1:18332`, `APP_URL=https://staging.chichi.invalid` (local Host placeholder only), `TRUSTED_PROXIES=127.0.0.1`, `TRUSTED_HOSTS=staging.chichi.invalid`, `CHICHI_GO_LIVE=false`.
- Staging gateway config: `gowa` connection with `allow_all=false`, one synthetic allowlist entry, random temporary staging HMAC secret; no GOWA REST calls or device webhook configured.
- No public route/tunnel/firewall rule created.

---

## 7. TLS/certificate result

**Public TLS/certificate acceptance: `NOT TESTED / BLOCKED`.**

- No publicly trusted certificate for a staging hostname exists.
- No ACME/Caddy/Nginx/Tunnel certificate automation or renewal configuration exists.
- No certificate private key or public certificate was created or modified; no self-signed/local certificate was used to fabricate public acceptance.
- No public proxy exists to validate HTTP→HTTPS redirect, TLS 1.2+, HSTS, real public CA chain, or browser secure cookie behavior.

Local production-like HTTPS configuration validation (isolated loopback HTTP app, no public claim):

- `APP_URL=https://staging.chichi.invalid` accepted by `chichi:config-check`.
- `SESSION_SECURE_COOKIE=true`, `SESSION_HTTP_ONLY=true`, `SESSION_ENCRYPT=true`, `SESSION_DRIVER=database`; config-check valid.
- `TRUSTED_PROXIES=127.0.0.1`, `TRUSTED_HOSTS=staging.chichi.invalid`.
- Forged `Host` request returns `400`.
- No TLS verification was disabled.

**Required certificate result before public acceptance:** publicly trusted chain for the dedicated hostname, hostname match, TLS 1.2+, HTTP→HTTPS redirect, renewal/reload procedure, and certificate-failure recovery plan.

---

## 8. Reverse-proxy result

**Status:** `NOT CONFIGURED — NO AUTHORIZED PROXY/TUNNEL EXISTS`.

No Nginx/Caddy/Cloudflare Tunnel/Traefik proxy is installed/configured on the laptop. The canonical ChiChi docs already contain Nginx/Caddy examples; additional staging-specific requirements were documented:

- Terminate TLS at the authorized public edge; expose only the dedicated hostname and exact `POST /api/webhooks/gowa` route.
- Preserve raw request body, HTTP method, `Content-Type`, and `X-Hub-Signature-256` unchanged for HMAC validation.
- Forward only trustworthy `Host`/scheme/forwarded headers; strip client-supplied forwarded headers; no `TRUSTED_PROXIES=0.0.0.0/0`.
- Enforce `64 KiB` body limit (ChiChi webhook max), reasonable connection/read timeouts, and no caching (`Cache-Control: no-store` at app).
- Do not automatically retry POST webhook requests at the proxy unless an explicitly idempotent design is proven.
- Deny public admin/health/MCP/GOWA REST/database/internal paths.
- Use existing Tunnel only with exact single-hostname/single-service route and no account-wide/DNS-wide changes; do not expose the laptop or unrelated services.

Local staging application verified route/Host/signature behavior through loopback HTTP; this is not a public proxy result.

---

## 9. Trusted proxy/host validation

Local isolated staging configuration:

| Setting | Verified value |
|---|---|
| `APP_ENV` | `production` |
| `APP_DEBUG` | `false` |
| `APP_URL` | `https://staging.chichi.invalid` (local placeholder) |
| `TRUSTED_PROXIES` | `127.0.0.1` (exact loopback proxy; not `0.0.0.0/0`) |
| `TRUSTED_HOSTS` | `staging.chichi.invalid` |
| `SESSION_SECURE_COOKIE` / `HTTP_ONLY` / `ENCRYPT` | `true` / `true` / `true` |
| `chichi:config-check` | exit `0`, `Configuration is valid.` |
| Trusted host health check | `GET /api/health/ready` with `Host: staging.chichi.invalid` → `200` (`database: ok`) |
| Forged Host | `Host: evil.invalid` on health/webhook → `400 Bad Request` |
| Webhook route with valid host and trusted forwarded scheme | reachable locally; HMAC behavior verified |
| Unauthenticated `/admin` | `401` |

Existing automated coverage verifies untrusted peers cannot spoof forwarded client IP/scheme and that `TRUSTED_PROXIES`/`TRUSTED_HOSTS` are validated. Public proxy source address is not yet known because no proxy exists; it must be configured explicitly once supplied, never with wildcard trust.

---

## 10. Public exposure audit

Current exposure:

- Public HTTP/HTTPS/proxy listener check on Windows found **no listener** on TCP `80`, `443`, `8080`, `8443`, `2019`, `2020`, `8090`, or `8081`.
- Only GOWA REST listener is `127.0.0.1:3000` (Docker loopback publication; no LAN/public socket).
- No Cloudflare Tunnel/ngrok/Caddy/Nginx process or Docker proxy container.
- Cloudflare WARP is an outbound client VPN; Tailscale is not connected to a tailnet.
- Existing unrelated `packident-postgres-1` remains on its pre-existing port `5433`; it was not touched (outside task scope; preserve separately).
- Disposable staging app `127.0.0.1:18332` and PostgreSQL `127.0.0.1:55447` were loopback-only and removed after tests.
- GOWA loopback binding preserved; no public tunnel exposing the laptop was created.

---

## 11. HTTPS webhook endpoint validation

**Public HTTPS endpoint validation: `NOT TESTED / BLOCKED` — no public hostname/certificate/proxy exists.**

Local isolated staging webhook verification (`POST /api/webhooks/gowa`, `CHICHI_GO_LIVE=false`):

| Check | Result |
|---|---|
| Route registered | `POST /api/webhooks/gowa` reachable locally |
| Valid signed synthetic `webhook.test` (raw HS256/HMAC-SHA256 signature) | HTTP `200`, `{"status":"verified"}` |
| Invalid signature | HTTP `401`, `{"status":"invalid_signature"}` |
| Signed malformed JSON body | HTTP `400`, `{"status":"invalid_envelope"}` |
| Valid signed synthetic `message` while live disabled | HTTP `503`, `{"status":"migration_not_ready"}` (fail-closed) |
| Forged `Host` on signed webhook | HTTP `400` |
| Staging message rows after tests | `0` |
| Staging offering/knowledge counts | `1` synthetic offering / `1` synthetic knowledge |
| Staging gateway allowlist | 1 synthetic recipient, `allow_all=false`, `workspace=default` |
| Staging auth boundary | `/admin` unauthenticated `401` |
| Staging logs secret scan | no temporary HMAC secret, DB password, admin password, or app key; no signature hex leaked |

These results prove the local application route and verification logic only; they do not satisfy public HTTPS acceptance.

---

## 12. HMAC verification

- A temporary staging-only random 64-hex-character HMAC secret was generated in memory and written only to the ACL-restricted disposable staging gateway config, then deleted with the staging directory.
- No HMAC secret was placed in repository `.env`, source, logs, reports, shell output, or GOWA configuration.
- Local verification confirmed raw-body HMAC-SHA256 behavior:
  - Valid signature → `200 verified` for `webhook.test`.
  - Invalid signature → `401 invalid_signature`.
  - Validly signed malformed body → `400 invalid_envelope`.
  - Validly signed message with live disabled → `503 migration_not_ready` and no message row.
- Future GOWA device configuration (not yet applied) must use:
  - URL: `https://<authorized-staging-hostname>/api/webhooks/gowa`
  - Gateway ID: `gowa`; workspace `default`
  - Unique staging signing secret (32+ random bytes/64 hex) stored via authorized staging secret mechanism
  - Device-specific webhook only; global `WHATSAPP_WEBHOOK` stays empty
  - Events initially `message,message.ack`
  - One authorized recipient, `allow_all=false`, no wildcard
  - `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`
  - HTTPS certificate verification enabled (`webhook_insecure_skip_verify=false`)

---

## 13. GOWA-container HTTPS reachability

**Public endpoint reachability from GOWA container: `NOT TESTED / BLOCKED` — endpoint does not exist.**

- No GOWA device webhook was configured, so no request from GOWA to a public URL was made.
- No WhatsApp message was sent.
- GOWA remains running `v10.8.0` on image `gowa-whatsapp_go` / image ID `sha256:fdad4cca…`, container ID prefix `413766c8d34f`.
- GOWA REST port remains loopback: `3000/tcp -> 127.0.0.1:3000`; Windows listener only `127.0.0.1:3000`.
- Health `200`, authenticated `/devices` reports one device `***001` with `state=logged_in`, `is_connected=true`, `is_logged_in=true`.
- GOWA session DB bind mounts remain intact.
- Future verification after public endpoint exists: DNS resolution and TLS certificate validation from inside `gowa-whatsapp_go-1`, HTTPS reachability without Basic Auth on webhook route, and no public exposure of GOWA REST/admin UI.

---

## 14. Confirmation that GOWA device webhook remains unset

Verified via authenticated GOWA API after staging assessment:

| Field | State |
|---|---|
| Device ID (masked) | `***001` |
| `webhook_url` | Unset/absent |
| `webhook_secret_set` | `false` |
| `webhook_headers_set` | `false` |
| `webhook_events` | Empty |
| `webhook_insecure_skip_verify` | `false` |

No device-specific webhook configuration was applied or changed.

---

## 15. Confirmation that global webhook remains disabled

Verified from runtime container environment, source hash, and GOWA API/session checks:

- `WHATSAPP_WEBHOOK` present with value length `0` (empty/disabled).
- Runtime environment contains no `webhook.site`.
- `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`.
- `D:\chatbot\gowa\src\.env` SHA-256 unchanged from cleanup state: `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8`.
- GOWA Compose loopback binding remains `127.0.0.1:3000:3000`.
- No global webhook secret/headers added.

---

## 16. Security and secret handling

- No API keys, TLS private keys, webhook signing secrets, database passwords, admin passwords, or full WhatsApp numbers included in this report or updated docs.
- Disposable staging generated unique random credentials/secrets in memory and ACL-restricted temp files; removed after test.
- Staging log scan found no generated secret/password/app key/signature hex and no message content.
- No external webhook was contacted; no `webhook.site` request; no WhatsApp message sent.
- No DNS/certificate/firewall/router changes were made.
- No credential values were printed in tool output or logs.
- Repository `.env` files unchanged.
- GOWA Basic Auth remains enabled; GOWA REST remains loopback-only; global webhook remains empty; device webhook remains unset.

---

## 17. Documentation changes

Updated only relevant canonical ChiChi docs (historical reports preserved):

- `D:\chatbot\ChiChi\docs\PRODUCTION_DEPLOYMENT.md`
  - Added public HTTPS staging endpoint architecture subsection: dedicated hostname/public CA certificate, expose only `POST /api/webhooks/gowa`, preserve raw body/method/content type/signature header, exact `TRUSTED_PROXIES`/`TRUSTED_HOSTS`, body 64 KiB limit/timeouts/no cache/no proxy POST retries, TLS renewal/certificate failure recovery, GOWA container DNS/TLS validation, internal port protection, staging teardown.
- `D:\chatbot\ChiChi\docs\GOWA.md`
  - Added public HTTPS staging endpoint subsection with same proxy/TLS/HMAC/GOWA connectivity/internal protection/teardown requirements and explicit keep-global-empty/device-unset/loopback state.
- `D:\chatbot\ChiChi\docs\CONTROLLED_PILOT_RUNBOOK.md`
  - Added public HTTPS staging prerequisite covering authorized hostname, publicly trusted certificate, restricted public route, trusted proxy/host settings, certificate renewal/failure recovery, GOWA container verification, and teardown.
- No duplicate entire documents or new infrastructure scripts were created.
- Docs contain placeholders only (`https://<authorized-staging-hostname>` / `staging.chichi.invalid` local test host), no real credentials/tokens or full account identifiers.

---

## 18. Cleanup

- Disposable staging app process stopped.
- Disposable PostgreSQL container `chichi-https-staging-pg` removed.
- Temporary staging directory `chichi-https-staging-readiness-20261222`, logs, `.env`, staging gateway config (including temporary HMAC secret), synthetic database, binary, and temporary setup script removed.
- Temp artifact check: `0` remaining `chichi-https-staging*` / `https-staging-readiness*` artifacts.
- No public tunnel/proxy/certificate/DNS/firewall infrastructure created.
- GOWA container untouched during this task; session/device and loopback binding preserved.
- Existing containers `gowa-whatsapp_go-1`, `packident-postgres-1`, `drift-tidb-1` preserved; port `8081` untouched (no listener).
- Repository `.env` files unchanged; no source files changed.

---

## 19. Remaining infrastructure blockers

1. **Authorized staging hostname / DNS authority:** owner must supply a dedicated hostname under owner control and authorize DNS record/challenge changes (or preconfigured tunnel hostname route). No public DNS name currently exists.
2. **Authorized public HTTPS ingress:** owner must provide/authorize a reverse proxy or tunnel (for example an existing Cloudflare Tunnel account/route, or Nginx/Caddy on an owner-authorized public staging host) with:
   - publicly trusted certificate and automatic renewal/reload,
   - public HTTP→HTTPS redirect and TLS 1.2+,
   - route only `POST /api/webhooks/gowa` to the isolated ChiChi staging app,
   - no exposure of `/admin`, health/version, MCP, GOWA REST `3000`, database, queue, Docker API, or laptop services.
3. **Exact proxy trust source:** actual proxy source IP/CIDR or tunnel loopback address so `TRUSTED_PROXIES` can be set narrowly (never `0.0.0.0/0`), plus `TRUSTED_HOSTS` set to the authorized hostname.
4. **GOWA container outbound TLS/DNS verification:** once endpoint exists, verify from inside `gowa-whatsapp_go-1` that DNS resolves, certificate chain validates, HTTPS is reachable, and no Basic Auth is required on the public webhook route. Do not use internal Docker HTTP as public TLS substitute.
5. **Certificate failure/renewal procedure validation:** document/verify renewal restart/reload, expiry monitoring, and safe fallback without disabling TLS verification.
6. **Other unchanged pilot gates:** external monitoring/alerting, off-host encrypted backup, real business-operator usability, CGO race detection, production OS service-manager/rollback rehearsal, provider spending controls, and named pilot-owner authorization remain outstanding.
7. **Existing unrelated `packident-postgres-1` port `5433` wildcard binding** remains pre-existing and untouched; not part of ChiChi/GOWA staging scope, but review separately for host exposure.

---

## 20. Exact next step

**Owner-authorized prerequisite required before any public endpoint can be created:**

Provide/authorize a dedicated staging hostname and a public HTTPS ingress path under the owner's control — for example an existing Cloudflare Tunnel hostname-to-service route or an owner-authorized Nginx/Caddy VPS endpoint with a publicly trusted certificate — plus the DNS/account authority and exact proxy source IP/CIDR to trust.

Only after that infrastructure is supplied should an operator:

1. Configure the public proxy/tunnel to expose only `POST https://<authorized-staging-hostname>/api/webhooks/gowa` to the isolated loopback/private ChiChi staging app.
2. Configure `APP_URL=https://<authorized-staging-hostname>`, `TRUSTED_HOSTS=<authorized-staging-hostname>`, `TRUSTED_PROXIES=<exact proxy source>`, secure cookies, and staging-only HMAC secret.
3. Verify public DNS, public CA certificate chain, HTTP→HTTPS redirect, forged-Host rejection, invalid-signature `401`, valid synthetic signed `webhook.test` `200`, malformed-body `400`, and GOWA-container HTTPS/TLS reachability.
4. Configure GOWA **device-specific** webhook only after all public checks pass; keep global `WHATSAPP_WEBHOOK` empty, `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`, events `message,message.ack`, explicit one-recipient allowlist, and `CHICHI_GO_LIVE=false` until the final staging approval.
5. Do not ask the user to paste credentials/keys into chat; use the authorized staging secret mechanism.
