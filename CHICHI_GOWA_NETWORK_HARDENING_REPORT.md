# ChiChi / GOWA Local Network Exposure Hardening Report

**Date:** 2026-12-22

**Final classification:** **A. GOWA LOOPBACK-ONLY — SESSION PRESERVED**

---

## 1. Executive result

The GOWA v10.8.0 REST API was successfully hardened to loopback-only host publishing without interrupting the existing WhatsApp session.

- The GOWA Compose service `whatsapp_go` was changed from wildcard port publishing `3000:3000` to:
  `127.0.0.1:3000:3000`.
- Docker now publishes only `3000/tcp -> 127.0.0.1:3000`.
- Windows listens only on `127.0.0.1:3000`; there is no `0.0.0.0:3000`, no `[::]:3000`, and no IPv6 wildcard publication.
- WSL/Docker internal relay now shows only `127.0.0.1:3000` (previously `*:3000`/`::` relay in Docker Desktop).
- Local host access remains available at `http://127.0.0.1:3000`:
  - `/health` returns `200 OK`.
  - Authenticated `/app/info` reports `v10.8.0`.
  - Authenticated GOWA UI `/` returns `200`.
  - Unauthenticated `/devices`, `/app/info`, and `/` return `401`; Basic Auth remains required.
- Local access through the laptop's LAN/WSL/Tailscale/WARP interface addresses did **not** reach port 3000 (bounded local connection attempts failed with no HTTP response).
- The existing WhatsApp device `***001` remains `logged_in`, `is_connected=true`, and `is_logged_in=true`.
- GOWA image ID, image tag, persistent bind mounts, Docker network, restart policy, and session databases were preserved.
- Global `WHATSAPP_WEBHOOK` remains empty and disabled; device-specific webhook remains unset.
- Only the GOWA service was recreated; unrelated containers and the ChiChi application on port `8081` were untouched.
- No WhatsApp message was sent, no external webhook was contacted, and no secret is included in this report.

---

## 2. GOWA repository branch and HEAD

| Item | Value |
|---|---|
| Repository | `D:\chatbot\gowa` |
| Branch | `main` |
| HEAD | `1135b75642bff0f1e597065c3660363282d39d50` |
| Initial working-tree status | Clean (`0` status entries) |
| Final working-tree status | Only `docker-compose.yml` modified (intended one-line port binding change) |
| Commits / pushes / branch changes | None |
| Reset / clean / revert / stash | None |
| Source files modified | None |
| `.env` changed | No; `D:\chatbot\gowa\src\.env` remains unchanged at SHA-256 `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8` |

Compose file: `D:\chatbot\gowa\docker-compose.yml`

Project: `gowa`

Service: `whatsapp_go`

---

## 3. ChiChi repository branch and HEAD

| Item | Value |
|---|---|
| Repository | `D:\chatbot\ChiChi` |
| Branch | `main` |
| HEAD | `34be867cf0f0644586fa02da9890e2abf1bcc09a` |
| Working-tree state | Dirty/uncommitted Phase 1–8 work and reports preserved |
| Commits / pushes / branch changes | None |
| Reset / clean / revert / stash | None |
| Application source modified | None |
| Repository `.env` changed | No; SHA-256 remains `2AC08C9049AC3103C6FE71823FD85DFE71F09A5FDE8737FF4A8FD85B995F4D19` |
| Documentation updated | `docs/GOWA.md`, `docs/PRODUCTION_DEPLOYMENT.md`, `docs/CONTROLLED_PILOT_RUNBOOK.md` |
| Report added | `CHICHI_GOWA_NETWORK_HARDENING_REPORT.md` |

Existing application on port `8081` was not disturbed (no listener).

---

## 4. Original container/image information

Observed before changing Compose:

| Field | Original value |
|---|---|
| Container | `gowa-whatsapp_go-1` |
| Container ID | `ebf4cdba558de25e4a75e609168b4fedf8a2eca8c3dbe660309d00340e811eba` |
| Image reference | `gowa-whatsapp_go` |
| Image ID | `sha256:fdad4ccadeef8e19eb354553f71e0c0e81fd8e8d6d5ef69841908fb56755acdc` |
| GOWA version | `v10.8.0` |
| Container created | `2026-12-22T06:37:20.136Z` |
| Container started | `2026-12-22T06:37:21.264Z` |
| Status | `running` |
| Health | No Docker HEALTHCHECK; HTTP `/health` returned `200 OK` |
| Restart policy | `on-failure` |
| Network | `gowa_default` (`172.18.0.2`, gateway `172.18.0.1`) |
| Port mapping | `3000/tcp -> :3000` (wildcard, IPv4/IPv6) |
| Bind mounts | `D:\chatbot\gowa\storages -> /app/storages` (`rw`); `D:\chatbot\gowa\statics -> /app/statics` (`rw`) |
| Compose labels | project `gowa`, service `whatsapp_go`, working dir `D:\chatbot\gowa`, config `D:\chatbot\gowa\docker-compose.yml`, version `5.8.1` |
| Session files | `D:\chatbot\gowa\storages\whatsapp.db` (`389,120` bytes) and `chatstorage.db` present |
| Basic Auth | Enabled; protected endpoints rejected unauthenticated requests with `401` |
| Global webhook | `WHATSAPP_WEBHOOK=` empty; no `webhook.site` in environment |
| Device-specific webhook | Unset (URL/secret/headers absent; events empty) |

---

## 5. Original port exposure

Original Compose:

```yaml
ports:
  - "3000:3000"
```

Original effective Docker mapping:

```text
3000/tcp -> :3000
```

Observed Windows listeners before hardening:

- `com.docker.backend.exe` (PID `28268`) listening on `[::]:3000` with wildcard dual-stack publication.
- `wslrelay.exe` (PID `34048`) listening on `[::1]:3000` forwarding loopback IPv6 traffic; WSL Docker relay also exposed `*:3000` internally alongside `*:5433` for the published PostgreSQL port.
- Active Chrome network-service connection from `::1` to `::1:3000` (local GOWA UI) was observed.
- The original Docker publication was wildcard (all interfaces), not loopback-only. Pre-change LAN HTTP reachability was not tested; wildcard publication itself was the exposure finding.

---

## 6. Consumer/dependency inventory

| Consumer classification | Finding | Required connection path |
|---|---|---|
| `HOST_BROWSER` | Existing Chrome network service connected locally to `::1:3000` for GOWA UI | `http://127.0.0.1:3000` (or loopback IPv6) preserved |
| `HOST_PROCESS` | `D:\chatbot\backend\.env` has `GOWA_BASE_URL=http://127.0.0.1:3000/`; backend is not currently running | Loopback `127.0.0.1:3000` preserved |
| `HOST_PROCESS` | ChiChi repo `.env` has `CHICHI_GATEWAYS_FILE` empty, `CHICHI_GO_LIVE=false`, no port-3000 gateway URL; GOWA UI placeholders/defaults and docs use `http://127.0.0.1:3000` | Loopback `127.0.0.1:3000` for future host-based ChiChi |
| `TRUSTED_CONTAINER` | No other running container is attached to `gowa_default`; only `gowa-whatsapp_go-1` is attached. No active container consumer currently exists | If added later, use existing trusted Docker internal network + service DNS `whatsapp_go:3000` |
| `REMOTE_LAN_CLIENT` | No remote/LAN client configuration found; no explicit inbound TCP 3000 firewall rule; no current remote connection | None identified; no LAN binding required |
| `UNKNOWN` / infrastructure | `wslrelay.exe` and WSL `*:3000` were Docker Desktop/WSL port-forwarding behavior matching published port `3000` (and `5433`), not a business consumer | Docker Desktop relay moved to loopback with the new binding |
| Separate deployment example | `D:\chatbot\backend\deploy\casaos\docker-compose.yml` defines a separate, non-running GOWA stack using internal service name `gowa:3000`; not part of the current laptop installation | If ever deployed there, use its own private Docker network/service DNS |

Search scope included relevant ChiChi/GOWA/other local config files, Compose definitions, running Docker networks/containers, host process connections, scheduled tasks, and host environment variable names. No LAN client dependency was found; loopback-only host publishing is sufficient.

Topology decision: **loopback-only port publishing** (`127.0.0.1:3000:3000`), preserving internal Docker network access on `gowa_default` without changing other containers or networks.

---

## 7. Final network topology

- Compose publishes only `127.0.0.1:3000:3000`.
- Docker mapping: `3000/tcp -> 127.0.0.1:3000`.
- Windows listening socket: `127.0.0.1:3000` owned by `com.docker.backend.exe`.
- No `0.0.0.0:3000`, `[::]:3000`, or other wildcard IPv4/IPv6 listener remains.
- WSL/Docker relay listener on port 3000 is loopback `127.0.0.1:3000` only.
- Container internal network remains `gowa_default` (`172.18.0.2`); GOWA internal container port remains `3000`.
- No new Docker network was created; no existing network membership changed.
- Host-based ChiChi/backend/browser use `http://127.0.0.1:3000`; future authorized containers should join a trusted Docker internal network and use `whatsapp_go:3000` (service DNS) rather than host wildcard publication.

---

## 8. Compose changes

File changed: `D:\chatbot\gowa\docker-compose.yml`

Exact diff:

```diff
     ports:
-      - "3000:3000"
+      - "127.0.0.1:3000:3000"
```

Preserved unchanged:

- Service name `whatsapp_go`
- Image `gowa-whatsapp_go` / existing local image (`sha256:fdad4cca…`)
- Build context/dockerfile
- Restart policy `on-failure`
- Logging rotation configuration
- `env_file: src/.env` (including empty `WHATSAPP_WEBHOOK`)
- Bind mounts `./storages:/app/storages` and `./statics:/app/statics`
- Network `gowa_default`
- Basic Auth configuration and all other environment values

Hashes:

| Item | Before | After |
|---|---|---|
| `docker-compose.yml` SHA-256 | `9C420C1CD5351FD04687995C3DB3704FCB92E34F79C6C654925DE34ECB4A35C3` | `14C2CF45B86472747BCED9DFA16FF3F5D0D13A390D3C1CD0BCD847EAC7E5C860` |
| `src/.env` SHA-256 | `EB4A30B14AA113E60AC11EE2EB997ADE00485A9C152EAF07E2D9E4301053F9B8` | Unchanged |

`docker compose config` validation:

- Exit code `0`.
- Service list: `whatsapp_go` only.
- Image resolved: `gowa-whatsapp_go`.
- Port fields: `host_ip: 127.0.0.1`, `target: 3000`, `published: "3000"`, `protocol: tcp`.
- No wildcard host IP or wildcard published port.
- `contains_webhook_site=false`; global webhook remains empty.
- Rendered output not printed because it contains environment/credential values.

---

## 9. Windows socket verification

Final commands/observations:

```powershell
Get-NetTCPConnection -State Listen -LocalPort 3000
```

Result: only `127.0.0.1:3000` owned by `com.docker.backend.exe` (`PID 28268`). No `0.0.0.0:3000`, no `::` wildcard listener, no `wslrelay` wildcard/loopback listener on port 3000 after the change.

```powershell
docker port gowa-whatsapp_go-1
```

Result: `3000/tcp -> 127.0.0.1:3000`.

```bash
docker inspect ... HostConfig.PortBindings
```

Result: `3000/tcp -> HostIp=127.0.0.1, HostPort=3000`.

WSL `ss -ltnp` on port 3000 showed only `127.0.0.1:3000`.

---

## 10. LAN interface reachability result

Bounded local connection attempts (no external scanning, no internet services) were made from Windows to port 3000 on each active local interface address:

| Local interface address | Result |
|---|---|
| `192.168.1.9` (Ethernet 2 LAN) | Curl exit `28`, HTTP `000` (no connection/timeout) |
| `172.28.144.1` (vEthernet WSL) | Curl exit `28`, HTTP `000` |
| `172.16.0.2` (CloudflareWARP) | Curl exit `28`, HTTP `000` |
| `169.254.83.107` (Tailscale) | Curl exit `28`, HTTP `000` |

Port 3000 was not reachable through any tested non-loopback local interface. Local `http://127.0.0.1:3000/health` returned `200` in the same check.

---

## 11. Firewall audit

- Windows Defender Firewall profiles Domain, Private, and Public are all enabled.
- No explicit Windows Firewall inbound rule found for TCP port 3000.
- No GOWA-specific firewall rule was found.
- Pre-existing Docker Desktop program rule(s) for `com.docker.backend.exe` (Inbound Allow, Private/Public, Any port) remain enabled and unchanged; these are general Docker Desktop rules, not GOWA-specific, and were not modified.
- No firewall profile was disabled/reset, no broad allow rule was created, and no unrelated firewall rule was changed.
- With Docker publishing only on `127.0.0.1`, there is no LAN/WAN listening socket on TCP 3000 for firewall rules to expose.

---

## 12. Local REST health/authentication

| Check | Result |
|---|---|
| `GET http://127.0.0.1:3000/health` | HTTP `200`, body `OK` |
| `GET http://127.0.0.1:3000/app/info` with Basic Auth | HTTP `200`, version `v10.8.0` |
| `GET http://127.0.0.1:3000/` with Basic Auth | HTTP `200` (GOWA UI reachable locally) |
| `GET http://127.0.0.1:3000/devices` without credentials | HTTP `401` |
| `GET http://127.0.0.1:3000/app/info` without credentials | HTTP `401` |
| `GET http://127.0.0.1:3000/` without credentials | HTTP `401` |
| Authenticated `/devices` | 1 device returned |
| Authenticated device status | `logged_in`, `is_connected=true`, `is_logged_in=true` |

Basic Auth remains enforced and was not weakened. No credentials were printed.

---

## 13. WhatsApp session verification

| Check | Result |
|---|---|
| Device identity (masked) | `***001` (same device) |
| State | `logged_in` |
| `is_connected` | `true` |
| `is_logged_in` | `true` |
| Session persistence | Existing `whatsapp.db` and `chatstorage.db` under `D:\chatbot\gowa\storages` |
| GOWA startup log | Confirmed automatic reconnection for existing device; no QR pairing |
| Logout / reset / re-pair | None |
| Device-specific webhook | Unset (URL/secret/headers absent; events empty) |

The WhatsApp session was preserved across the controlled GOWA service recreation.

---

## 14. GOWA version/image/volume preservation

| Item | Before | After | Preserved |
|---|---|---|---|
| Container ID | `ebf4cdba558d…` | `413766c8d34f…` | Recreated because port mapping changed |
| Container start | `2026-12-22T06:37:21.264Z` | `2026-12-22T06:48:25.843Z` | Expected new container instance |
| Image tag/ref | `gowa-whatsapp_go` | `gowa-whatsapp_go` | Yes |
| Image ID | `sha256:fdad4cca…` | `sha256:fdad4cca…` | Yes, unchanged |
| GOWA version | `v10.8.0` | `v10.8.0` | Yes |
| Bind mount `/app/statics` | `D:\chatbot\gowa\statics` | Same | Yes |
| Bind mount `/app/storages` | `D:\chatbot\gowa\storages` | Same | Yes |
| Docker network | `gowa_default` | `gowa_default` | Yes |
| Restart policy | `on-failure` | `on-failure` | Yes |
| Basic Auth config | Enabled | Enabled | Yes |
| Global webhook | Empty | Empty | Yes |
| Device webhook | Unset | Unset | Yes |
| `packident-postgres-1` | `1b64ab352a8b…` running | Same ID/start | Yes, untouched |
| `drift-tidb-1` | `83f6a29a9320…` exited | Same ID/start | Yes, untouched |
| Port `8081` | No listener | No listener | Yes, untouched |

GOWA was recreated using only `docker compose up -d --no-build whatsapp_go`; no build, pull, image upgrade, volume deletion, prune, `down`, or unrelated container restart occurred.

---

## 15. ChiChi connectivity compatibility

- Host-based ChiChi configuration should continue to use:
  `http://127.0.0.1:3000`
- ChiChi's current repository `.env` has `CHICHI_GATEWAYS_FILE` empty and no `:3000` gateway URL; it was not changed. `CHICHI_GO_LIVE=false` remains disabled.
- ChiChi UI defaults/placeholders (`GatewayEditor.tsx`, `SimpleChannels.tsx`), `examples/gateways.example.json`, docs, and tests already reference `http://127.0.0.1:3000` where a local host GOWA URL is expected.
- Old host backend `.env` also points to `http://127.0.0.1:3000/`; if used, it continues to work locally without exposing GOWA to the LAN.
- For a future ChiChi container deployment:
  - Place ChiChi and GOWA on an explicitly trusted existing Docker internal network and use the GOWA Compose service DNS name + internal port (`whatsapp_go:3000` for the `gowa` stack).
  - Do not use `host.docker.internal:3000` with wildcard host publication.
  - Do not publish an additional LAN/wildcard port.
- Existing ChiChi gateway allowlist/webhook/device configuration was not changed; no webhook endpoint configured; no production secrets changed.

---

## 16. Documentation changes

Updated only relevant canonical ChiChi documentation:

1. `D:\chatbot\ChiChi\docs\GOWA.md`
   - Documented loopback-only GOWA REST binding (`127.0.0.1:3000:3000`).
   - Documented host browser/ChiChi path and trusted Docker internal network/service DNS path for container clients.
   - Prohibited wildcard host bindings (`3000:3000`, `0.0.0.0`, IPv6 `::`).
   - Documented Basic Auth requirement, empty global webhook, device-specific HTTPS/HMAC/minimal events/allowlisting, exposure verification commands/checks, and approval-gated rollback.
   - Updated webhook examples to an HTTPS placeholder and emphasized keeping global `WHATSAPP_WEBHOOK` empty.
2. `D:\chatbot\ChiChi\docs\PRODUCTION_DEPLOYMENT.md`
   - Added GOWA loopback-only deployment/firewall guidance under reverse-proxy/firewall section, host/container connectivity rules, verification steps, webhook constraints, and rollback guidance.
3. `D:\chatbot\ChiChi\docs\CONTROLLED_PILOT_RUNBOOK.md`
   - Added GOWA loopback-only and no-wildcard prerequisite, Basic Auth/host-vs-container access requirements, exposure verification, and network-hardening rollback guidance.

No secrets, full account identifiers, or webhook tokens were added.

---

## 17. Rollback procedure

Private backup location: `<local-protected-temp-dir>` (ACL restricted to current user and `SYSTEM`).

Backup contents:

- `docker-compose.yml` — exact pre-hardening Compose file with original `3000:3000` binding.
- `metadata.json` — original Compose/.env hashes, container ID/image/start, mounts, network, restart policy, session DB existence, and rollback notes.

Rollback steps if a legitimate authorized consumer breaks and explicit approval is obtained:

1. Do not change GOWA image/version/volumes/session files.
2. Restore the backed-up Compose file or change only the port line back to the approved previous mapping:
   `- "3000:3000"` (this restores wildcard LAN exposure and requires explicit approval; preferred alternative is moving the consumer to a trusted Docker internal network and using service DNS/internal port).
3. Validate with `docker compose config` without printing secrets.
4. Run `docker compose up -d --no-build whatsapp_go` in `D:\chatbot\gowa` (reuses existing local image and bind mounts).
5. Verify `/health`, version `v10.8.0`, image ID unchanged, mounts unchanged, and device `***001` remains `logged_in`/connected.
6. Report that LAN exposure was temporarily restored if rollback is used; restore loopback-only hardening promptly.

For restoring only the previous Compose state without changing anything else, replace `D:\chatbot\gowa\docker-compose.yml` from the backup and recreate only `whatsapp_go`.

---

## 18. Tests performed

| Check | Result |
|---|---|
| GOWA repo pre-change Git status/branch/HEAD | Clean; `main` @ `1135b756…` |
| ChiChi repo pre/post Git status/branch/HEAD/diff check | Preserved dirty work; `main` @ `34be867…`; `git diff --check` pass |
| GOWA Compose config pre/post | Pre: wildcard `3000:3000`; Post: `host_ip: 127.0.0.1`, `target: 3000`, `published: 3000`, exit `0` |
| Controlled GOWA service recreate | `docker compose up -d --no-build whatsapp_go` exit `0`; only GOWA recreated |
| Docker image preservation | Before/after image ID `sha256:fdad4cca…` unchanged |
| Docker port mapping | `3000/tcp -> 127.0.0.1:3000` |
| Windows listener state | Only `127.0.0.1:3000`; no `0.0.0.0`/`::`; WSL only `127.0.0.1:3000` |
| LAN/local-interface reachability | All four non-loopback local IP attempts failed (no HTTP response) |
| Local REST `/health` | HTTP `200 OK` |
| Local authenticated `/app/info` / `/` | HTTP `200`; version `v10.8.0` |
| Unauthenticated protected endpoints | `/devices`, `/app/info`, `/` all HTTP `401` |
| WhatsApp device | `***001`, `logged_in`, connected/logged-in true; same persistent session DBs |
| GOWA logs | No `webhook.site`; auto-connected existing device; zero webhook forwarding/delivery entries |
| Global webhook runtime state | `WHATSAPP_WEBHOOK=` empty; no `webhook.site`; merge-global false |
| Device-specific webhook | URL/secret/headers/events unset/empty |
| Unrelated containers | `packident-postgres-1`, `drift-tidb-1` unchanged |
| Firewall | No explicit port 3000 inbound rule; Docker program rules unchanged |
| No WhatsApp messages / no external webhook requests | Confirmed operation performed read-only REST checks only |
| No temporary test containers created | Confirmed |

---

## 19. Cleanup result

- No temporary test containers were created for network hardening.
- No unrelated containers were restarted or modified.
- No session logout, reset, QR pairing, or DB deletion occurred.
- No WhatsApp message was sent; no request was made to `webhook.site` or any external webhook.
- Server is running with loopback-only publication; no port 3000 wildcard binding remains in Docker or Windows sockets.
- Existing port `8081` was untouched (no listener).
- Global webhook remains disabled (`WHATSAPP_WEBHOOK=` empty); device-specific webhook remains unset.
- GOWA v10.8.0, image ID, bind mounts, session database files, network, restart policy, and other containers preserved.
- Private rollback backup retained until the agreed rollback window closes; contains only Compose config/metadata, no `.env` secrets/session DB.
- Repository `.env` files unchanged; no secrets printed into report/logs.

---

## 20. Remaining blockers

1. **Dedicated ChiChi HTTPS device-specific webhook not yet configured:** pending an authorized public HTTPS endpoint, verified reverse proxy/TLS certificate, and unique HMAC signing secret. Global `WHATSAPP_WEBHOOK` remains empty and must stay disabled.
2. **Public TLS/domain/reverse-proxy staging, external monitoring/alerting, off-host encrypted backup, real operator usability, CGO race detection, production OS service-manager/rollback rehearsal, provider spending controls, and named pilot-owner authorization** remain outstanding from the closure report.
3. **General Docker Desktop firewall rules:** pre-existing `com.docker.backend.exe` Inbound Allow rules on Private/Public profiles (Any port) remain unchanged because they are not GOWA-specific; loopback Docker publication prevents exposure of GOWA on LAN regardless. Review firewall policy for Docker Desktop separately if desired.
4. **GOWA `gowa_default` network:** currently only GOWA is attached; any future container admitted to that network can reach GOWA on internal port 3000 with Basic Auth. Keep the network private to trusted containers and do not reuse it for unrelated workloads.
5. **ChiChi overall readiness:** remains `READY FOR PILOT PREPARATION - EXTERNAL VALIDATION PENDING`; controlled production pilot remains **NO-GO** until all external authorization/operational gates are evidenced and signed off.

---

## Re-verification addendum (repeat request, 2026-12-22)

A repeat inspection found the loopback hardening already active before this request; no further configuration, container, firewall, or documentation changes were made. The historical hardening record above remains intact.

| Check | Re-verified value |
|---|---|
| GOWA Compose port | `127.0.0.1:3000:3000` (`docker-compose.yml` SHA-256 `14C2CF45B86472747BCED9DFA16FF3F5D0D13A390D3C1CD0BCD847EAC7E5C860`) |
| Docker mapping | `3000/tcp -> 127.0.0.1:3000` |
| Windows listener | Only `127.0.0.1:3000` (`com.docker.backend.exe`) |
| WSL listener | No matching listener printed on port 3000 during re-check; previously loopback-only |
| GOWA health/version | HTTP `200`, `v10.8.0` |
| WhatsApp device | `***001`, `logged_in`, connected/logged-in true |
| Global webhook | Empty; no `webhook.site`; merge-global false |
| Device-specific webhook | Unset |
| Unauthenticated `/devices` | HTTP `401` |
| GOWA image | Image ID unchanged `sha256:fdad4cca…`; container ID prefix `413766c8d34f` |
| Unrelated containers | `packident-postgres-1` and `drift-tidb-1` unchanged |

For this repeat-only inspection the applicable classification is **E. ALREADY SECURE** because port 3000 was already loopback-only before any modification; the original hardening action recorded in sections 1–20 was classified **A. GOWA LOOPBACK-ONLY — SESSION PRESERVED**.
