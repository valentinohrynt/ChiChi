# ChiChi GOWA Global Webhook Cleanup Report

**Date:** 2026-12-22

**Repository:** `D:\chatbot\ChiChi`

**ChiChi branch / HEAD:** `main` / `34be867cf0f0644586fa02da9890e2abf1bcc09a`

**GOWA Compose project:** `D:\chatbot\gowa\docker-compose.yml` (service `whatsapp_go`)

**Final classification:** **A. GLOBAL WEBHOOK REMOVED — GOWA SESSION PRESERVED**

---

## 1. Executive result

The unintended GOWA global `webhook.site` configuration was removed successfully without losing the existing WhatsApp session.

- Source found: `D:\chatbot\gowa\src\.env` line 106, loaded into the GOWA Compose service through `env_file: - src/.env`.
- Original value contained **two** comma-separated `https://webhook.site/...` URLs (unique path tokens not reproduced here).
- The file was byte-identical to upstream `src/.env.example` before cleanup; the webhook values were example/test configuration, not an intentional ChiChi integration.
- No other local application, environment file, script, scheduled task, compose service, or host environment variable referenced the destination. Dependency classification: **UNUSED TEST CONFIGURATION**.
- The private ACL-restricted backup of the original webhook lines and rollback metadata was created before editing.
- `WHATSAPP_WEBHOOK` was changed to an empty value (`WHATSAPP_WEBHOOK=`) in `src/.env`; all other webhook settings were left unchanged.
- The GOWA service was recreated with `docker compose up -d --no-build whatsapp_go` because the global webhook is process environment configuration with no runtime global-webhook API. The existing local image was reused, bind mounts were preserved, and no other container was restarted.
- Post-change checks confirmed:
  - GOWA `v10.8.0` running, `/health` HTTP `200`.
  - Same image ID (`sha256:fdad4cca…`), same persistent bind mounts.
  - Existing WhatsApp device `***001` remains `logged_in`, `is_connected=true`, `is_logged_in=true`.
  - Runtime `WHATSAPP_WEBHOOK` is present with length `0`; no `webhook.site` reference remains in source, Compose config, container environment, or post-change logs.
  - Device-specific webhook remains unset (URL, secret, headers absent; events empty).
- No WhatsApp message was sent, no request was made to `webhook.site`, and no private message payload was generated.

The global privacy risk from fallback forwarding is resolved for future events. ChiChi remains the planned exclusive integration destination, to be configured later through a dedicated verified HTTPS device-specific webhook.

---

## 2. GOWA version and container identity

| Item | Before cleanup | After cleanup |
|---|---|---|
| Container name | `gowa-whatsapp_go-1` | `gowa-whatsapp_go-1` |
| Container ID | `7e84642af9f6…` | `ebf4cdba558d…` (controlled Compose recreate) |
| Image reference | `gowa-whatsapp_go` | `gowa-whatsapp_go` (unchanged) |
| Image ID | `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc` | `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc` |
| GOWA version | `v10.8.0` | `v10.8.0` |
| Compose project / service | `gowa` / `whatsapp_go` | `gowa` / `whatsapp_go` |
| Restart policy | `on-failure` | `on-failure` |
| Created / start | Created `2026-12-21T17:19:25.096Z`; started `2026-12-22T02:32:11.510Z` | Recreated/started `2026-12-22T06:37:21.264Z` |
| Network | `gowa_default` (`172.18.0.2`, gateway `172.18.0.1`) | `gowa_default` |
| Port binding | `3000/tcp -> :3000` (IPv4/IPv6 wildcard) | Same existing binding (`3000/tcp -> :3000`) |
| Bind mounts | `D:\chatbot\gowa\statics -> /app/statics`; `D:\chatbot\gowa\storages -> /app/storages` | Same two bind mounts, `rw=true` |
| Health | No Docker healthcheck; `/health` `200 OK` | No Docker healthcheck configured; `/health` `200 OK` |
| Compose config hash label (original) | `59f12e51da98e9bf96c7330a0a3e666b608e3dbf7743a9755f2f10cabddc13ef` | Updated by expected Compose recreate due changed env file |

Existing port `8081` had no listener before or after; no ChiChi application was modified or started.

---

## 3. Original runtime webhook state

Inspected from container environment without printing secrets or tokens:

| Setting | Original value |
|---|---|
| `WHATSAPP_WEBHOOK` | Present: **2** comma-separated HTTPS destinations, both host `webhook.site`, path length 37 each (tokens redacted) |
| `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL` | `false` |
| `WHATSAPP_WEBHOOK_EVENTS` | `message,message.reaction,message.revoked,message.edited,message.ack,message.deleted,group.participants` |
| `WHATSAPP_WEBHOOK_INCLUDE_OUTGOING` | `false` |
| `WHATSAPP_WEBHOOK_INCLUDE_RAW` | `false` |
| `WHATSAPP_WEBHOOK_IGNORE_JIDS` | Empty |
| `WHATSAPP_WEBHOOK_INSECURE_SKIP_VERIFY` | `false` |
| `WHATSAPP_WEBHOOK_MAX_ATTEMPTS` | `5` |
| `WHATSAPP_WEBHOOK_TIMEOUT` | `10s` |
| `WHATSAPP_WEBHOOK_SECRET` | Absent/empty (length `0`) |
| `WHATSAPP_WEBHOOK_HEADERS` | Absent/empty (length `0`) |
| `APP_ALLOW_UNAUTHENTICATED` | `false` |
| `APP_DEBUG` | `false` |
| Device-specific webhook | Unset: URL absent, secret absent, headers absent, events empty, `webhook_insecure_skip_verify=false` |
| Registered devices | 1 device (`***001`), state `logged_in`, `is_connected=true`, `is_logged_in=true` |

Because the device had no device-specific webhook and `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`, the two global `webhook.site` URLs were the effective fallback for device events.

---

## 4. Actual configuration source

The global webhook was injected through the GOWA Compose project:

- `D:\chatbot\gowa\docker-compose.yml` defines service `whatsapp_go` with:
  - `env_file: - src/.env`
  - `build.context: .`, `dockerfile: ./docker/golang.Dockerfile`
  - bind mounts `./storages:/app/storages` and `./statics:/app/statics`
  - no `depends_on` and no other services.
- `D:\chatbot\gowa\src\.env` line 106 contained the two global `https://webhook.site/...` URLs.
- Before cleanup, `src/.env` and `src/.env.example` were byte-identical:
  - SHA-256 `05C84A0086F9D14597C171BF168130A114CCED3D14F10F32C825B92BB9D84A64` for both.
- `src/.env.example` also contains the two upstream `webhook.site` example URLs; therefore the runtime `.env` had been initialized directly from the upstream example/test template.
- No Compose override file existed (`docker-compose.override.yml`, `compose.yml`, etc.); `docker compose config` showed only the `whatsapp_go` service and the `src/.env` env file.
- No host-level environment variable, scheduled task, or local script injected `WHATSAPP_WEBHOOK`.

GOWA `v10.8.0` source confirms environment configuration is loaded via Viper (`viper.AutomaticEnv()` plus `utils.LoadConfig(".")`), and `initEnvConfig()` binds `whatsapp_webhook` through `envList`, which only sets `config.WhatsappWebhook` when a non-empty env value is provided.

---

## 5. Dependency investigation

Read-only investigation scope and results:

- GOWA project (`D:\chatbot\gowa`) search including hidden/ignored files for `webhook.site` and `WHATSAPP_WEBHOOK`:
  - Only `src/.env`, `src/.env.example`, upstream README/docs (`README.md`, `docs/webhook-payload.md`, `docs/neon.md`, and source tests) contain references.
  - No deployment scripts, Compose overrides, service definitions, or local automation consumed the destination.
- Local `.env` files under `D:\chatbot` (11 files scanned across ChiChi, GOWA, GramRift, backend, etc.):
  - Only `D:\chatbot\gowa\src\.env` and `D:\chatbot\gowa\src\.env.example` matched `webhook.site`/`WHATSAPP_WEBHOOK`.
- Local scripts/startup entries under `D:\chatbot` (`.ps1`, `.cmd`, `.bat`, `.service`, `.timer`; 6 files scanned):
  - No references to `webhook.site`, `WHATSAPP_WEBHOOK`, or GOWA webhook consumers.
- Host user/machine environment variable names:
  - No relevant `WHATSAPP_WEBHOOK`/GOWA webhook variables.
- Windows Scheduled Tasks:
  - No GOWA/ChiChi webhook consumer tasks found.
- Docker Compose projects:
  - Only `gowa` and `packident`; GOWA has one service with no dependencies; no other service referenced the destination.
- ChiChi docs/reports mentioned the previously discovered `webhook.site` finding but no ChiChi gateway config pointed to `webhook.site`; ChiChi's GOWA gateway URL is the GOWA REST origin, not the global fallback.

No legitimate local dependency or workflow was found. No HTTP request was made to `webhook.site` or to any webhook consumer to test this.

---

## 6. Ownership assessment

- The user explicitly confirmed they never intentionally configured a webhook for their WhatsApp account in GOWA.
- The runtime `.env` was byte-identical to the upstream example `.env.example`, indicating copied example/test values rather than a deliberate local integration.
- No local consumer, automation, task, or secondary application relies on the destination.
- **Classification: `UNUSED TEST CONFIGURATION`.**
- Based on that evidence and the user's explicit authorization to remove the unintended global `webhook.site` configuration, cleanup was performed.

---

## 7. GOWA v10.8.0 fallback behavior evidence

Verified from the version-matched local source (`D:\chatbot\gowa\src`) and running `v10.8.0` container:

- `src/cmd/root.go`:
  - `envList` only assigns `config.WhatsappWebhook` if `viper.GetString("whatsapp_webhook")` is non-empty; an empty value leaves the default slice `nil`.
  - `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false` is bound to `config.WhatsappWebhookDeviceMergeGlobal`.
- `src/infrastructure/whatsapp/webhook_forward.go`:
  - `webhookURLs := getWebhookURLsFromConfig(deviceWebhookConfig)`.
  - If device URLs are empty, it falls back to `config.WhatsappWebhook` (global).
  - With merge-global `false`, a device-specific webhook replaces global targets; when no device webhook is set, global targets apply.
  - With no global URLs and no device URLs, no HTTP destination exists; `forwardToWebhooks` has `total=0` and returns without sending.
- `src/config/settings.go`:
  - `WhatsappWebhook` defaults to a zero/nil slice; no implicit `webhook.site` default exists.
- Therefore `WHATSAPP_WEBHOOK=` (empty) disables global forwarding in this exact installed version, and no implicit fallback is introduced.
- `WHATSAPP_WEBHOOK_SECRET` was not added. GOWA logs a warning about an ephemeral per-process signing key when the secret is unset, but with no global URLs there is no global webhook delivery/signing destination.

---

## 8. Backup and rollback preparation

Private backup created before editing GOWA:

- Location: `<local-protected-temp-dir>`
- ACL: restricted to current user (`<local-user>`) and `NT AUTHORITY\SYSTEM` only; inherited permissions removed.
- Files:
  - `webhook-original.conf` — exact original global webhook configuration lines from `src/.env` (11 relevant `WHATSAPP_WEBHOOK*` lines; includes the original two `webhook.site` URLs and is confidential; not reproduced in reports).
  - `metadata.json` — original container ID, image reference/ID, container timestamps, Compose file and `.env` SHA-256 hashes, original Compose config hash, mounts, restart policy, compose service identity, and session DB path/length. No full `.env`, GOWA credentials, session DB, or message data was copied.
- Original `src/.env` SHA-256: `05C84A0086F9D14597C171BF168130A114CCED3D14F10F32C825B92BB9D84A64`.
- Compose file SHA-256 (unchanged): `9C420C1CD5351FD04687995C3DB3704FCB92E34F79C6C654925DE34ECB4A35C3`.
- Persistent session evidence before change: `D:\chatbot\gowa\storages\whatsapp.db` (`389,120` bytes) and `chatstorage.db` existed under the bind-mounted `storages` directory; Docker Compose config preserved both bind mounts.

Rollback procedure if needed:

1. Stop further changes; do not attempt QR pairing, logout, or reset.
2. Restore the original `WHATSAPP_WEBHOOK*` lines from the private backup into `D:\chatbot\gowa\src\.env`.
3. Validate `docker compose config` without printing secrets.
4. Run `docker compose up -d --no-build whatsapp_go` (reuses the same local image and bind mounts).
5. Verify `/health`, `/app/info` version, and device `logged_in`/connected status.
6. Restoring the original configuration reactivates the `webhook.site` privacy risk; do so only for explicitly authorized service recovery and report that risk as unresolved until removed again.

---

## 9. Exact configuration change (secret-safe)

Only one line in `D:\chatbot\gowa\src\.env` was changed:

- Line 106:
  - Before: `WHATSAPP_WEBHOOK=https://webhook.site/<token-1>,https://webhook.site/<token-2>` (two URLs; tokens redacted)
  - After: `WHATSAPP_WEBHOOK=`
- All other 202 lines of `src/.env` remained unchanged, including:
  - `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false`
  - `WHATSAPP_WEBHOOK_EVENTS=message,message.reaction,message.revoked,message.edited,message.ack,message.deleted,group.participants`
  - `WHATSAPP_WEBHOOK_INCLUDE_OUTGOING=false`
  - `WHATSAPP_WEBHOOK_INCLUDE_RAW=false`
  - `WHATSAPP_WEBHOOK_IGNORE_JIDS=`
  - `WHATSAPP_WEBHOOK_INSECURE_SKIP_VERIFY=false`
  - `WHATSAPP_WEBHOOK_MAX_ATTEMPTS=5`
  - `WHATSAPP_WEBHOOK_TIMEOUT=10s`
  - `WHATSAPP_WEBHOOK_SECRET=` (empty)
  - `WHATSAPP_WEBHOOK_HEADERS=` (empty)
- No device-specific webhook was configured.
- No GOWA source file, image, Compose file, volume, or session database was changed.
- `docker compose config` after edit:
  - exit `0`
  - service list: `whatsapp_go` only
  - effective line: `WHATSAPP_WEBHOOK: ""`
  - `compose_config_contains_webhook_site=false`
- `src/.env` SHA-256 after edit: `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8`.

---

## 10. Whether container recreation was required

Yes. GOWA `v10.8.0` exposes device webhook APIs (`GET/PATCH /devices/{device_id}/webhook`) but no runtime API to change the global `WHATSAPP_WEBHOOK` environment setting; global configuration is loaded at process startup. A controlled Compose service recreation was therefore necessary.

Applied command:

```powershell
cd D:\chatbot\gowa
docker compose up -d --no-build whatsapp_go
```

Observed result:

- Compose output: `Container gowa-whatsapp_go-1 Recreate` → `Recreated` → `Starting` → `Started`.
- Exit code `0`.
- No build, pull, image upgrade, `down`, volume deletion, prune, or stack-wide recreate occurred.
- Only service `whatsapp_go` was recreated.
- Old container ID `7e84642af9f6…` → new container ID `ebf4cdba558d…` (expected for env change).
- Image ID unchanged: `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc`.
- Bind mounts unchanged:
  - `D:\chatbot\gowa\statics -> /app/statics` (`rw`)
  - `D:\chatbot\gowa\storages -> /app/storages` (`rw`)
- Unrelated containers unchanged:
  - `packident-postgres-1` kept same ID prefix `1b64ab352a8b` and start time `2026-12-22T02:32:11.512310368Z`.
  - `drift-tidb-1` remained exited with same ID/start time.

---

## 11. Post-change health verification

| Check | Result |
|---|---|
| Container state | `running`, `Restarting=false`, `OOMKilled=false` |
| Health endpoint | `GET http://127.0.0.1:3000/health` → HTTP `200`, body `OK` |
| GOWA version | `/app/info` → `v10.8.0` |
| Image | Same image ID `sha256:fdad4cca…`; no rebuild/upgrade |
| Compose config | exit `0`; `WHATSAPP_WEBHOOK: ""`; no `webhook.site` text |
| Port binding | Existing `3000/tcp -> :3000` binding unchanged (pre-existing wildcard exposure; not newly introduced) |
| Network | Same `gowa_default` network |
| Mounts | Both persistent bind mounts attached |
| Post-change logs | No `webhook.site`; zero `Forwarding ... configured webhook` / `Failed forwarding` entries; startup shows `auto-connected device ***001` |
| Metrics | `gowa_device_connected{device_id="***001"} 1`; webhook attempt/delivery counters have no non-zero values after restart |

---

## 12. WhatsApp login/session verification

| Check | Result |
|---|---|
| Device discovered | 1 device, masked `***001` |
| Device state | `logged_in` |
| Connection flags | `is_connected=true`, `is_logged_in=true` |
| Session persistence | Existing `whatsapp.db` / `chatstorage.db` under `D:\chatbot\gowa\storages`; startup log records `auto-connected device ***001` |
| QR pairing required | **No** |
| Logout/reset/re-pair performed | **No** |
| Session database copied/deleted | **No** |

The existing WhatsApp session was preserved across the controlled container recreation.

---

## 13. Global webhook state

Post-change state verified from source, Compose effective config, runtime container environment, and HTTP/log checks:

| Check | Result |
|---|---|
| `D:\chatbot\gowa\src\.env` `WHATSAPP_WEBHOOK` | Empty |
| `src/.env` contains `webhook.site` | `false` |
| `docker compose config` contains `webhook.site` | `false` |
| Effective Compose value | `WHATSAPP_WEBHOOK: ""` |
| Runtime container `WHATSAPP_WEBHOOK` | Present with value length `0` |
| Runtime container environment contains `webhook.site` | `false` |
| Active global destinations | None |
| Implicit default destination | None (source verified) |
| Global secret added | No |
| Global headers added | No |
| `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL` | Preserved `false` |
| Global event/include/retry/timeout settings | Preserved unchanged |
| Post-change GOWA webhook delivery logs | None (`0` forwarding/failure entries) |

A device with no device-specific webhook now has no global webhook destination and GOWA will not forward events to `webhook.site` or another unintended external endpoint.

---

## 14. Device-specific webhook state

Verified via authenticated `GET /devices/{device_id}/webhook` after cleanup:

| Field | Result |
|---|---|
| `webhook_url` | Unset/absent |
| `webhook_secret_set` | `false` |
| `webhook_headers_set` | `false` |
| `webhook_events` | Empty |
| `webhook_insecure_skip_verify` | `false` |
| Future ChiChi endpoint configured? | **No** (intentionally deferred) |

No device-specific webhook was activated during this cleanup.

---

## 15. Privacy risk resolution

- The unintended global `webhook.site` destination was removed from the active source and runtime environment.
- No global webhook fallback remains; no unintended external webhook destination is configured.
- Device-specific webhook is unset, so no forwarding currently occurs.
- No request or synthetic payload was sent to `webhook.site` during this task.
- The original tokenized URLs remain only in the ACL-restricted private backup needed for rollback; they were not printed in this report.
- Whether `webhook.site` received historical events before this cleanup was not investigated (would require contacting/authorizing the external destination); this task ensures no future fallback forwarding from the corrected runtime.
- Future ChiChi configuration must use an approved HTTPS device-specific endpoint and signing secret; until then, no webhook is configured.

---

## 16. ChiChi documentation updated

Updated only relevant GOWA/pilot documentation (historical reports preserved untouched):

- `D:\chatbot\ChiChi\docs\GOWA.md`:
  - Documented GOWA v10.8.0 global-vs-device webhook behavior and the active fallback privacy risk.
  - Documented the current cleanup state (global webhook empty, device webhook unset).
  - Added dedicated future ChiChi device webhook preparation requirements: verified public HTTPS endpoint `/api/webhooks/gowa`, unique HMAC signing secret, minimal events `message,message.ack`, explicit allowlist/no wildcard, workspace/gateway mapping, receipt observation, verification via GET and synthetic signed webhook test, emergency disable, and owner-approved rollback procedure.
- `D:\chatbot\ChiChi\docs\CONTROLLED_PILOT_RUNBOOK.md`:
  - Added GOWA precondition requiring no unintended `webhook.site`/test fallback, explicit approved HTTPS ChiChi destination, empty global `WHATSAPP_WEBHOOK` unless owner-approved, merge-global false, and verification via device/global inspection.
  - Added named pilot-owner prerequisite and emergency-disable note that ChiChi `CHICHI_GO_LIVE=false` does not disable GOWA's independent webhook forwarding.

No secrets, full webhook.site tokens, credentials, or full phone numbers were added to documentation.

---

## 17. Tests performed

| Check | Result |
|---|---|
| GOWA original Compose/config source inspection | Confirmed `src/.env` line 106 and byte-identical upstream example; no other source |
| Local dependency search (GOWA/ChiChi/local `.env`/scripts/tasks/host env) | No dependent consumer found |
| Private backup + ACL check | Backup created; ACL restricted to current user + SYSTEM |
| `docker compose config` pre/post edit | Exit `0`; only `whatsapp_go` service; post-edit `WHATSAPP_WEBHOOK: ""`, no `webhook.site` |
| Source-based version-matched fallback semantics | Empty `WHATSAPP_WEBHOOK` leaves no global URLs; no implicit fallback |
| Controlled service recreation | `docker compose up -d --no-build whatsapp_go` exit `0`; only GOWA recreated |
| Image preservation | Before/after image ID identical `sha256:fdad4cca…` |
| Mount persistence | Same `D:\chatbot\gowa\storages` and `statics` bind mounts |
| GOWA health | `/health` HTTP `200 OK` |
| GOWA version | `v10.8.0` |
| Device session | Same device `***001`, `logged_in`, `is_connected=true`, `is_logged_in=true` |
| Runtime env check | `WHATSAPP_WEBHOOK` empty; no `webhook.site`; no secret/headers added; merge/event/include settings unchanged |
| Device webhook check | URL/secret/headers/events unset/empty |
| GOWA post-change logs/metrics | No `webhook.site`; no webhook delivery/failure entries; device connected gauge `1` |
| Unrelated containers | `packident-postgres-1` and `drift-tidb-1` unchanged |
| ChiChi docs privacy scan | No `webhook.site` token, OpenRouter key pattern, or full phone number in updated docs |
| `git diff --check` | Pass |

No WhatsApp messages were transmitted and no HTTP requests were sent to `webhook.site`.

---

## 18. Cleanup and preserved resources

- Old GOWA container replaced by Compose with new container ID; old container removed automatically by `docker compose up`.
- GOWA image preserved; bind mounts and session databases preserved; no volumes removed; no prune.
- `D:\chatbot\gowa\src\.env` updated only at line 106; GOWA project git status remains clean (`.env` is gitignored).
- Private backup retained at `<local-protected-temp-dir>` with restricted ACL for explicit rollback/audit; contains only relevant webhook lines and metadata (no full `.env`, credentials, or session DB).
- No temporary staging containers, scripts, or modified Docker volumes were created for this operation.
- Existing ChiChi application on port `8081` untouched (no listener).
- `D:\chatbot\ChiChi\.env` unchanged SHA-256 `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19`.
- No production database or customer data modified.

---

## 19. Git state

ChiChi repository:

- Branch: `main`
- HEAD: `34be867cf0f0644586fa02da9890e2abf1bcc09a`
- Working tree: dirty/uncommitted with all Phase 1–8 work preserved; closure docs and prior reports intact.
- Changes in this task: `docs/GOWA.md`, `docs/CONTROLLED_PILOT_RUNBOOK.md`, and this report only.
- No commits, pushes, branch changes, resets, cleans, reverts, or stashes.
- `git diff --check` passes.

GOWA repository (`D:\chatbot\gowa`):

- Branch: `main`
- HEAD: `1135b75642bff0f1e597065c3660363282d39d50`
- Working tree status: clean (`src/.env` is ignored); no source code modified.

---

## 20. Remaining blockers

1. **Dedicated ChiChi HTTPS device webhook not yet configured:** intentionally deferred until an authorized public HTTPS staging/production endpoint, reverse proxy/TLS certificate, and unique signing secret exist.
2. **Public TLS/reverse-proxy staging:** still NOT TESTED/BLOCKED.
3. **External monitoring/alerting and off-host encrypted backup:** still NOT TESTED/BLOCKED.
4. **Real business-operator usability:** 0 participants / NOT TESTED.
5. **CGO race detection:** NOT RUN (host lacks C compiler/CGO; WSL has gcc but no Go toolchain).
6. **Production OS service-manager installation and cross-version rollback:** NOT TESTED.
7. **OpenRouter account spending controls and provider-account reliability policy:** NOT TESTED; acceptance budget is not a production quota.
8. **Named pilot-owner authorization and emergency-disable live drill:** NOT TESTED/BLOCKED.
9. **Existing GOWA port exposure:** GOWA port `3000` remains bound to `0.0.0.0`/`[::]` as before this task (existing configuration not changed). Production hardening must restrict public exposure/firewall or place behind private authenticated proxy.
10. **ChiChi overall readiness:** remains `READY FOR PILOT PREPARATION — EXTERNAL VALIDATION PENDING`; production pilot remains **NO-GO**.
