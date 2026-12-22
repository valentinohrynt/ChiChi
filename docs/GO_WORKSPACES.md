# Isolated Laravel Go workspaces

> **ADK-only note:** Generated workspaces no longer include
> `CHICHI_ADK_ENABLED` or `CHICHI_ADK_DEFAULT_RUNTIME`. Google ADK for Go is
> always the sole agent runtime. See [AI_RUNTIME.md](AI_RUNTIME.md).

## Deployment isolation requirement

ChiChi is designed for **one isolated deployment per customer/workspace**,
not shared-table multi-tenancy. Each workspace must own its directory/process
group, `.env`, unique `APP_KEY`, database, storage root, provider and gateway
credentials, cache/session namespace, vector collection or store, worker
configuration, logs/traces and backup destination.

The workspace root must be outside the source/Go-module tree. The framework
discovers `.env` by walking upward for `go.mod`; placing a workspace beneath a
module root could otherwise load the parent installation's `.env` (including
its `APP_KEY` and database credentials). `workspace create` and `workspace
start` reject such paths. Use the default OS config workspace root, a dedicated
volume outside the source tree, or a built binary installed in its own
deployment directory.

`workspace create` writes `CHICHI_DEPLOYMENT_ID`, `CACHE_PREFIX`,
`SESSION_COOKIE` and a unique `QDRANT_COLLECTION` in addition to the unique
admin password, port and `key:generate`/`migrate` steps. It runs child
processes with a filtered environment that strips inherited application
secrets and configuration.

Windows:
```powershell
.\chichi.exe workspace create shop-a --port 8101
.\chichi.exe workspace create shop-b --port 8102
.\chichi.exe workspace list
.\chichi.exe workspace start shop-a
```
Run shop-b separately. Linux/macOS use ./chichi. Default root is OS user config directory under ChiChi/workspaces; override with CHICHI_WORKSPACE_ROOT pointing to a trusted private directory. Creation refuses existing names/known duplicate ports, generates independent admin credentials, APP_KEY and database migrations. Password is in the private .env. It strips inherited application environment overrides and disables live delivery. If creation fails inspect the new directory before removal. Start only necessary workspaces; each needs its own existing worker/scheduler group. Use separate HTTPS hostnames, gateway accounts, Qdrant collections, DB credentials and OS-level isolation for untrusted administrators. Separate ports alone do not isolate browser cookies. Protect Windows ACLs/filesystem permissions. Docker: use distinct project names, private env files, unique volumes and ports with compose.workspace.yaml; init/key:generate/migrate before starting. Never rekey existing workspaces.

## Manual provisioning and operations sequence

1. Create a new deployment directory/volume owned by the service account
   (or use `workspace create` for a local installation) and verify it is not
   beneath a Go module/source tree.
2. Provision an independent database and least-privilege credentials
   (SQLite file in the deployment's `storage` or a dedicated MySQL/PostgreSQL
   database/schema). Never point a workspace at another deployment's DB.
3. Generate a unique `APP_KEY` only for the new deployment (`key:generate` on
   a fresh `.env`); record it in the deployment secret manager and back it up
   separately from the database. Record old keys in `APP_PREVIOUS_KEYS` only
   during a disciplined rotation.
4. Configure deployment settings and private gateway configuration
   (`CHICHI_DEPLOYMENT_ID`, `CACHE_PREFIX`, `SESSION_COOKIE`, storage/backup
   roots, provider/gateway credentials). Keep `CHICHI_GO_LIVE=false` and all 22
   feature flags false initially.
5. Run `migrate`, create the initial administrator/operators, and verify
   `/up` and admin authentication on loopback.
6. Configure backup destination and test a restore into a separate empty
   directory (SQLite portable command or native DB tool). Confirm encrypted
   records decrypt only with that deployment's key.
7. Start the server and its dedicated queue/scheduler workers. Do not share a
   worker/queue namespace with another deployment.
8. Activate features in dependency order in staging using synthetic data and
   authorized sandbox credentials: unified providers -> Google ADK agent checks
   -> workflow/booking/audio/channels/RAG/
   visual/CRM/observability. Keep live delivery off until acceptance.
9. Upgrades: back up DB/`APP_KEY`/`.env`/storage, stop workers and web
   processes, deploy binary/source, run additive `migrate`, verify legacy data
   and smoke tests, restart workers and server. Never reset migration history.
10. Rollback: stop processes, disable the affected feature flags/restore the
    previous binary/config, leave additive tables/data intact. For a data
    restore, restore into a new empty directory/database and verify before
    switching traffic.

## Dashboard directory
Set CHICHI_WORKSPACE_DIRECTORY to a JSON array of names and HTTPS origins (HTTP loopback is allowed only for local administration), restart the installation, and open Workspaces in the admin sidebar. For example `[{"name":"Shop A","url":"https://shop-a.example.com"},{"name":"Shop B","url":"https://shop-b.example.com"}]`. Links do not carry credentials, proxy data, or provide cross-instance SSO. Provision using the existing CLI and configure each workspace separately.

## Host manager GUI
Run `chichi workspace manager --port 8090` (Windows: ` .\\chichi.exe workspace manager --port 8090`). Open the localhost URL printed in the terminal and authenticate as manager with the generated one-process password. Create/migrate independent workspaces and start/stop process groups launched by this manager. Existing external processes are not managed. Never reverse-proxy the manager or expose its port. Do not close the manager while relying on its lifecycle controls; independently started workspaces remain independent.
 
## Optional shared sign-on
Each workspace can trust an already authenticated identity reverse proxy on loopback. Set a unique `CHICHI_SSO_PROXY_SECRET` (32+ random characters) per workspace; the proxy must remove incoming X-ChiChi-SSO-Subject and X-ChiChi-SSO-Proxy-Key headers and inject its verified username and the workspace-specific secret only after successful identity authentication. Raw workspace ports must be inaccessible to users. Create an enabled local operator with the matching subject. Only an explicitly configured CHICHI_SSO_ADMIN_SUBJECT maps to administrator. The same IdP login can be reused across workspace hostnames, but roles and data remain independent. This adapter does not implement a native IdP or OIDC discovery. Verify trusted proxy, HTTPS, header stripping, direct-port protection and revocation before enabling.
