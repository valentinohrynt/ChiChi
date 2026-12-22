# Production deployment and release engineering

ChiChi is a single Go binary with embedded views and frontend assets. `chichi start` supervises the HTTP server, the catalog queue worker, the chatbot queue workers (including any configured queue shards), and the scheduler. A deployment is one isolated workspace with its own `.env`, `APP_KEY`, database, storage volume, credentials, logs, backups, and process group. This application is not shared-table multi-tenancy; see [GO_WORKSPACES.md](GO_WORKSPACES.md).

## 1. Runtime prerequisites

- **Build host:** Go 1.27+ and a Node.js version allowed by `package.json` (`^22.18.0 || ^24.11.0 || >=26.0.0`), plus npm.
- **Runtime host:** the compiled `chichi` binary, a writable private application directory (`APP_BASE_PATH`), and the selected database. No PHP or Composer runtime is required; Node is not required at runtime because static assets are embedded/copied from the build.
- **Database:** SQLite for a single-host deployment, or a dedicated MySQL/MariaDB or PostgreSQL database for production. The internal database is configured by `DATABASE_URL`. Business-source connectors have their own least-privilege credentials; see [DATABASE_CONNECTIONS.md](DATABASE_CONNECTIONS.md).
- **Optional packages:** Poppler (`pdftotext`) for PDF text extraction. OCR additionally requires Tesseract and language data when `CHICHI_DOCUMENT_OCR=true`.
- **Reverse proxy:** terminate HTTPS at a trusted reverse proxy. ChiChi's built-in HTTP listener does not terminate TLS itself.

## 2. Production configuration baseline

Start from `.env.example`, create a private `.env` (mode `0600` on POSIX, restricted ACL on Windows), and set:

```ini
APP_ENV=production
APP_DEBUG=false
APP_URL=https://shop.example.com
APP_KEY=base64:...                         # unique per deployment; back it up
DATABASE_URL=postgres://app_user:...@db.internal:5432/chichi?sslmode=require
CHICHI_ADMIN_USERNAME=pilot-admin
CHICHI_ADMIN_PASSWORD=<16+ random characters>
CHICHI_DEPLOYMENT_ID=shop-prod-01
SESSION_DRIVER=database
SESSION_ENCRYPT=true
SESSION_SECURE_COOKIE=true
SESSION_HTTP_ONLY=true
SESSION_SAME_SITE=lax
CACHE_STORE=database
QUEUE_CONNECTION=database
LOG_CHANNEL=stderr
LOG_FORMAT=json
LOG_LEVEL=info
TRUSTED_PROXIES=127.0.0.1                        # actual proxy IP/CIDR only
# TRUSTED_HOSTS=shop.example.com                 # defaults to APP_URL host and subdomains
CHICHI_GO_LIVE=false                             # remain false until sandbox acceptance
```

Rules:

- Never regenerate `APP_KEY` for an existing data set. Use `APP_PREVIOUS_KEYS` only during a controlled key rotation; see [CONFIGURATION.md](CONFIGURATION.md).
- Never commit `.env`, gateway JSON, provider keys, or backups to source control.
- Keep `CHICHI_GO_LIVE=false` and all optional feature flags off until the corresponding sandbox/authorization checks pass.
- `CACHE_STORE=database` (or `redis`) is required for cross-process locks, rate limits, and ordering. If using `CACHE_STORE=failover`, its **first** store must be `database` or `redis`; framework locks always use the primary failover store, never a fallback. A `memory` primary is rejected in production.
- `TRUSTED_PROXIES` must list only actual reverse-proxy IPs/CIDRs. The framework strips `Forwarded`/`X-Forwarded-*` from untrusted peers. `TRUSTED_PROXIES=*` trusts the immediate calling peer, so direct access to ChiChi must be blocked by firewall/proxy in that mode.
- `TRUSTED_HOSTS` optionally overrides the default host allowlist (APP_URL host and its subdomains). Do not use `*` in production.
- Run the validator before starting or upgrading:

```bash
./chichi chichi:config-check
```

The command exits non-zero on fatal configuration errors, prints actionable warnings separately, never prints secret values, and checks database connectivity and whether all migrations are applied. In `APP_ENV=production`, server/worker startup also runs the critical configuration preflight and refuses to start on fatal errors. `--skip-database` is available for offline configuration checks.

## 3. Build and static assets

From the repository root:

```bash
npm ci
npm run types:check
npm run build
go build -trimpath -o chichi .
```

`go build` embeds the production `public/build` assets. `prepareRuntime` writes/refreshes those assets under `APP_BASE_PATH/public` at startup. Build and run on the same architecture, or cross-compile with standard Go `GOOS`/`GOARCH` settings. The repository `Dockerfile` performs the frontend and Go builds and runs as non-root user `10001` with `/data` as the working data directory.

Do not serve Vite development files (`public/hot`) in production; startup refuses a stale `public/hot` marker.

## 4. Database preparation and migrations

Create a dedicated database and least-privilege application account. Run migrations once per release from one host:

```bash
APP_BASE_PATH=/srv/chichi ./chichi migrate --force
```

`migrate` is forward-only. Migrations are additive in the current release line; still take a verified backup before every upgrade. In production, `migrate` requires `--force` for non-interactive deploy scripts. The database must be reachable and all migrations applied before declaring readiness.

For SQLite, keep `DATABASE_URL=sqlite:storage/chichi-go.sqlite` in the deployment's private data directory and do not run multiple active SQLite writers on shared/network storage.

## 5. Service startup and process supervision

Use `chichi start` under a process supervisor. It starts and supervises:

- HTTP server
- `queue:work --queue=catalog`
- `schedule:work`
- `queue:work --queue=chatbot` (plus shard/social workers when configured)

Example systemd unit (paths and account are placeholders):

```ini
[Unit]
Description=ChiChi
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=chichi
Group=chichi
WorkingDirectory=/srv/chichi
Environment=APP_BASE_PATH=/srv/chichi
ExecStart=/srv/chichi/chichi start
Restart=on-failure
RestartSec=5
# Optional: bounded worker crash restart inside the supervisor
# Environment=CHICHI_RESTART_WORKERS=true
TimeoutStopSec=35
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ReadWritePaths=/srv/chichi/storage

[Install]
WantedBy=multi-user.target
```

Do not run duplicate schedulers or duplicate worker groups for the same deployment/queue namespace. `chichi start` starts one worker per queue, and each `queue:work` process acquires a renewed one-worker-per-queue lease in the shared cache store: a duplicate worker exits non-zero with a clear error, while separate queue names (`catalog`, `chatbot`, shards) may run concurrently. The short lease lets a replacement worker take over after an abrupt crash. This enforcement requires the production shared `CACHE_STORE`. `CHICHI_RESTART_WORKERS=true` restarts crashed workers up to three times in five minutes; server and scheduler failures remain fail-fast for the process supervisor to restart the whole deployment. `SERVER_SHUTDOWN_TIMEOUT` controls graceful shutdown waiting for in-flight requests/background work.

Docker:

```bash
cp .env.example .env   # edit privately; set APP_KEY/admin credentials
docker compose build
docker compose run --rm chichi migrate --force
docker compose up -d
```

The default Compose file runs ChiChi in container mode (`CHICHI_CONTAINER_MODE=true`), publishes the app on `127.0.0.1:8081` and the signed webhook gate on `127.0.0.1:8082`, and mounts `./storage` at `/data/storage` so the same SQLite database and encrypted settings work for both the Docker and native binaries. Gateway URLs stored as loopback (`127.0.0.1`, `localhost`) are resolved through `host.docker.internal` only while container mode is enabled; native runs keep them unchanged. For a TLS reverse proxy in another container, put both on a private network and restrict published app ports; set `TRUSTED_PROXIES` to the proxy's container IP/CIDR.

## 6. Reverse proxy, TLS, and firewall

Expose only the reverse proxy's HTTPS listener publicly. Keep ChiChi's application port, database port, workspace manager (`8090`), GOWA REST port (`3000`), and queue/worker ports on loopback or a private network.

For GOWA on the Windows host, publish the REST/admin API only on loopback in its Compose service (`127.0.0.1:3000:3000`), never `3000:3000`, `0.0.0.0:3000:3000`, or an IPv6 wildcard binding. Host-based ChiChi/backend and the local browser connect to `http://127.0.0.1:3000`; container-based clients must join an explicitly trusted Docker internal network and use the GOWA service DNS name on internal port `3000` (for the `whatsapp_go` service, `whatsapp_go:3000`). Keep `APP_BASIC_AUTH` enabled with `APP_ALLOW_UNAUTHENTICATED=false`. Verify with `docker port`, Windows `Get-NetTCPConnection -State Listen -LocalPort 3000` (only loopback), a failed request through the host LAN IPv4 address, an authenticated `/health`/API check, and an unauthenticated `401` check. Keep the global `WHATSAPP_WEBHOOK` empty; configure a device-specific HTTPS ChiChi webhook with HMAC-SHA256 secret, minimal events, and allowlisting only after the authorized HTTPS endpoint is ready. Rollback only with explicit approval if a legitimate consumer breaks, and report any temporary wildcard exposure.

### Public HTTPS staging endpoint for GOWA webhooks

A future staging webhook endpoint must use a dedicated owner-authorized public hostname, for example `https://<authorized-staging-hostname>/api/webhooks/gowa`, with a publicly trusted certificate. Keep ChiChi itself on loopback/private binding and publish only the single `POST /api/webhooks/gowa` route through the reverse proxy/tunnel; deny admin (`/admin`), health/version, MCP, database, queue, and all other routes publicly. Use an existing authorized Cloudflare Tunnel or equivalent only with its exact hostname-to-service route and no account-wide/DNS-wide changes; do not expose the laptop or GOWA REST port through the tunnel.

Required proxy/application settings:

- Preserve the raw request body, HTTP method, `Content-Type`, and `X-Hub-Signature-256` header; do not transform/compress webhook bodies.
- Send trustworthy `Host` and `X-Forwarded-Proto`/forwarded headers from the proxy only; strip client-supplied forwarded headers.
- Set `APP_URL=https://<staging-hostname>`, `TRUSTED_HOSTS=<staging-hostname>`, `TRUSTED_PROXIES=<exact proxy loopback/private IP or CIDR>` (never `0.0.0.0/0`), `SESSION_SECURE_COOKIE=true`, `SESSION_HTTP_ONLY=true`, `SESSION_ENCRYPT=true`.
- Enforce request body limit `64 KiB` (ChiChi webhook max), connection/read timeouts above normal webhook handling, `Cache-Control: no-store`/no proxy caching, and no automatic proxy retries for POST webhooks.
- Verify certificate chain/hostname using a publicly trusted CA (no `-k`/skip-verify), HTTP-to-HTTPS redirect, TLS 1.2+, and certificate renewal/reload. On certificate failure, keep serving a valid old certificate if available, pause/disable webhook sending rather than disabling verification, and restore/renew before re-enabling.
- Verify from the GOWA container that DNS resolves, the public certificate chain validates, and HTTPS is reachable without Basic Auth on the webhook route; authenticate webhooks only with the unique HMAC-SHA256 secret.
- Before setting any GOWA device webhook, send only a synthetic signed `webhook.test`; require `200 verified`, `401` for bad signature, and `400` for malformed signed bodies. Keep GOWA REST on `127.0.0.1:3000`, global `WHATSAPP_WEBHOOK` empty, and the device webhook unset until public HTTPS acceptance passes.
- Staging teardown: remove/disable the public proxy/tunnel route or certificate only after owner confirmation, clear any temporary GOWA device webhook (keeping global empty), stop/remove disposable staging app and PostgreSQL, and verify GOWA still runs healthy with its session and loopback binding.

### Example Nginx edge (placeholders)

```nginx
server {
    listen 443 ssl http2;
    server_name shop.example.com;

    ssl_certificate     /etc/letsencrypt/live/shop.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/shop.example.com/privkey.pem;

    add_header Strict-Transport-Security "max-age=31536000; includeSubDomains" always;
    add_header Referrer-Policy "strict-origin-when-cross-origin" always;
    add_header Permissions-Policy "camera=(), microphone=(), geolocation=()" always;
    client_max_body_size 16m;

    location / {
        proxy_pass http://127.0.0.1:8081;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_read_timeout 150s;
        proxy_buffering off;       # required for /api/webchat/stream SSE and long polls
    }
}

server {
    listen 80;
    server_name shop.example.com;
    return 301 https://$host$request_uri;
}
```

With this setup set `APP_URL=https://shop.example.com`, `TRUSTED_PROXIES=127.0.0.1`, and `SESSION_SECURE_COOKIE=true`. If the proxy is on another host/container, list its exact IP/CIDR instead of loopback. Do not trust forwarded headers from arbitrary clients. The reverse proxy should strip/replace any client-supplied forwarded headers before setting its own.

### Example Caddy edge

```caddy
shop.example.com {
    encode zstd gzip
    header {
        Strict-Transport-Security "max-age=31536000; includeSubDomains"
        Referrer-Policy "strict-origin-when-cross-origin"
        Permissions-Policy "camera=(), microphone=(), geolocation=()"
    }
    reverse_proxy 127.0.0.1:8081 {
        header_up X-Forwarded-Proto https
        flush_interval -1
    }
}
```

`flush_interval -1` / proxy buffering off is important for the bounded SSE stream endpoint. Keep request timeout above the 65-second web-chat agent deadline (for example 150 seconds). Do not expose the admin interface without HTTPS and authentication. The application sets `Cache-Control: no-store, private`, `X-Frame-Options: DENY` on admin auth responses, `X-Frame-Options: SAMEORIGIN`, and `X-Content-Type-Options: nosniff`.

## 7. Health checks and log collection

- **Liveness:** `GET /up` (process is alive; no dependency probe) or `GET /api/health/live` for JSON.
- **Readiness:** `GET /api/health/ready` performs a bounded `SELECT 1`; returns `200 {"status":"ready","checks":{"database":"ok"}}` or `503 {"status":"not_ready","checks":{"database":"unavailable"}}`.
- **Identity:** `GET /api/version` returns application/engine/framework and actual `live_messaging` state.

Use `/up` or `/api/health/live` for process supervision and `/api/health/ready` for traffic admission. Readiness does not prove queue workers, scheduler, AI providers, gateways, or a restored backup are healthy; monitor those separately. See [OPERATIONS_AND_MONITORING.md](OPERATIONS_AND_MONITORING.md) for structured log collection and alerting.

## 8. Optional integrations

Every optional feature flag defaults to `false`. Enable only the flags required by the pilot, in dependency order, after sandbox verification:

- Unified provider registry/routes require `CHICHI_UNIFIED_PROVIDER_ENABLED=true`; fallback requires `CHICHI_MODEL_FALLBACK_ENABLED=true`.
- Workflow durable execution requires both workflow Studio and durable flags.
- Website knowledge requires advanced RAG; AI Copilot requires advanced CRM.
- WebChat requires `CHICHI_WEB_CHAT_ENABLED=true`, `CHICHI_WEB_CHAT_ORIGINS`, and `CHICHI_GO_LIVE=true`.
- Payments, booking, TTS, vector search and MCP validate their own credentials/prerequisites; `chichi:config-check` reports missing/inconsistent settings.

Use `CHICHI_FEATURE_FLAGS_LOCKED=true` when a deployment should be controlled only by `.env` and dashboard toggles disabled.

## 9. Fresh installation procedure

1. Provision a private deployment directory and persistent storage, or Docker volume.
2. Build frontend assets and binary; copy/install under the service account.
3. Create `.env` from `.env.example` with a fresh unique `APP_KEY` (`key:generate` only for new data) and strong admin credentials.
4. Configure database URL, cache/session/queue stores, `APP_URL`, `TRUSTED_PROXIES`, logging, and backup destination.
5. Run `./chichi migrate --force`.
6. Run `./chichi chichi:config-check` and resolve errors/warnings.
7. Start `./chichi start` under the process supervisor, with `CHICHI_GO_LIVE=false`.
8. Verify `/up`, `/api/health/live`, `/api/health/ready`, `/api/version`, `GET /admin` auth, and log output (`request_id`, `service`, `environment`, route pattern only).
9. Configure providers/routes and channels in the admin UI or `.env`; leave live messaging off until the [CONTROLLED_PILOT_RUNBOOK.md](CONTROLLED_PILOT_RUNBOOK.md) prerequisites are signed off.

## 10. Upgrade procedure

1. Announce a maintenance window if a migration or restart is needed.
2. Back up the database using the native procedure in [BACKUP_AND_DISASTER_RECOVERY.md](BACKUP_AND_DISASTER_RECOVERY.md), plus `.env`/`APP_KEY`, private storage and gateway config. Verify the backup archive/restore is readable.
3. Build/verify the new frontend and binary in an isolated environment; run tests and `chichi:config-check` against a staging database.
4. Stop traffic (reverse proxy maintenance/drain), let in-flight requests finish (`SERVER_SHUTDOWN_TIMEOUT`), stop `chichi start` and wait for workers/scheduler to exit. Set `CHICHI_GO_LIVE=false` while performing maintenance.
5. Replace the binary/assets and run `./chichi migrate --force` once. Do not edit/rename applied migrations or drop migration history.
6. Start the new binary, verify readiness and a synthetic read-only business flow, then re-enable live traffic only after checks pass.
7. Keep the previous binary and verified backup until the pilot/upgrade observation window closes.

## 11. Rollback and recovery distinction

- **Application-only rollback (no incompatible schema):** stop processes, deploy the previous binary with the existing configuration/data, start, verify readiness and a synthetic read-only operation. Additive tables from the newer version may remain; do not drop them manually while other data may reference them.
- **Rollback after a database migration:** migrations are forward-only and there is no automatic down-migration. Restore the pre-upgrade backup into a new empty database or deployment directory, verify schema/data with the same `APP_KEY`, then cut over during a maintenance window. Data written after the backup will be lost; do not restore over a live database.
- **Disaster recovery from backup:** restore into a new isolated database/directory, validate schema, rows, encrypted data, `chichi:config-check`, readiness, and a read-only admin flow, then point the service at the restored copy. Never overwrite the only copy of production data.

## 12. Operational limitations

- Native TLS termination is not built into the binary; use a reverse proxy.
- The portable backup command supports SQLite only; use native database tools for MySQL/PostgreSQL.
- Queue workers and scheduler are supervised by `chichi start`; one active worker per queue name is enforced with a shared-cache lease (do not duplicate process groups or share credentials/queues between deployments).
- `chichi:config-check` validates configuration shape and database readiness; it does not make live provider/channel calls or prove account ownership.
- Review [PHASE6_PRODUCTION_READINESS_REPORT.md](../PHASE6_PRODUCTION_READINESS_REPORT.md) for the actual Phase 6 test evidence and remaining blockers.
