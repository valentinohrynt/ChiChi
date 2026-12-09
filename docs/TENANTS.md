# Tenant deployment and operator access

[Documentation index](README.md)

## Restricted operator roles

Configure CHICHI_ADMIN_USERNAME and CHICHI_ADMIN_PASSWORD (at least 16 characters). The root account controls all functions of its business instance. Create additional Basic Auth operators with CLI; passwords are prompted interactively, hashed using Laravel Hash, and not printed or stored as plaintext.

```bash
php artisan chichi:operator alice support
php artisan chichi:operator bob catalog
php artisan chichi:operator carol publisher
php artisan chichi:operator dan viewer
php artisan chichi:operator alice support --disable
```

| Role | Permission |
| --- | --- |
| admin | All routes; settings, gateway credentials, social approval and operational controls |
| viewer | Read operations dashboard and message history/detail |
| support | Message history, pause/resume/manual replies, request review |
| catalog | Catalog, image attachments, knowledge management |
| publisher | Social comment inbox and draft creation; cannot approve publication |

Permissions are enforced on server routes, not only the UI. Roles apply to the entire business instance, not individual gateway accounts. Links to unauthorized pages may remain visible but return 403. Use HTTPS, private networking, strong unique credentials and restricted host access. To rotate a password rerun the CLI command; disable immediately when staff leave. The root admin is required to enable the dashboard.

## Isolated multi-business deployment

ChiChi implements instance-per-tenant isolation. Do not share the same database, cache, queue, storage, APP_KEY, gateway account or Qdrant collection prefix across unrelated businesses. A shared-database SaaS tenant router and central provisioning dashboard are not bundled.

A Dockerfile and compose.tenant.yaml provide PHP/Apache, initialization/migrations, worker and scheduler. Each Compose project has a separate storage volume, SQLite database, queue, cache and private network; the web port binds to localhost. Generate a distinct APP_KEY for every business using `php -r "echo 'base64:'.base64_encode(random_bytes(32)),PHP_EOL;"`. Copy .env.example to private files outside the build context (for example /secure/tenant-a.env and /secure/tenant-b.env); set distinct business name, admin credentials, APP_KEY and APP_URL, plus authorized gateway and provider credentials. Use unique ports and project names.

Linux examples:
```bash
TENANT_ENV_FILE=/secure/tenant-a.env TENANT_PORT=8101 docker compose -p chichi-a -f compose.tenant.yaml up -d --build
TENANT_ENV_FILE=/secure/tenant-b.env TENANT_PORT=8102 docker compose -p chichi-b -f compose.tenant.yaml up -d --build
curl -f http://127.0.0.1:8101/up
curl -f http://127.0.0.1:8102/up
```

PowerShell:
```powershell
$env:TENANT_ENV_FILE = 'C:\secure\tenant-a.env'
$env:TENANT_PORT = '8101'
docker compose -p chichi-a -f compose.tenant.yaml up -d --build
```
Run tenant-specific CLI commands with the same environment variables and project:
```bash
docker compose -p chichi-a -f compose.tenant.yaml exec worker php artisan chichi:gateways
```

Expose each tenant via a separate authenticated HTTPS reverse-proxy host or private network. The gateway must reach the matching tenant endpoint; localhost inside another container is not the host. Do not mount the Docker socket into any application. When connecting external database/Qdrant services, use separate credentials and isolation boundaries. The SQLite Compose profile is intended for small isolated installations; larger production tenants should use separately provisioned DB servers with a deployment tailored to those databases. Back up each named volume and its APP_KEY separately. Never use docker compose down -v unless intentionally deleting that tenant's stored data.

Before deployment validate both instances with distinct admin credentials, business profiles, signed webhooks, queues and catalog records. Confirm that each admin cannot log into the other instance and records cannot cross boundaries. This is host/deployment isolation, not a shared multi-tenant application with per-request tenant selection.
