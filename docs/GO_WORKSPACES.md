# Isolated Laravel Go workspaces
Windows:
```powershell
.\chichi.exe workspace create shop-a --port 8101
.\chichi.exe workspace create shop-b --port 8102
.\chichi.exe workspace list
.\chichi.exe workspace start shop-a
```
Run shop-b separately. Linux/macOS use ./chichi. Default root is OS user config directory under ChiChi/workspaces; override with CHICHI_WORKSPACE_ROOT pointing to a trusted private directory. Creation refuses existing names/known duplicate ports, generates independent admin credentials, APP_KEY and database migrations. Password is in the private .env. It strips inherited application environment overrides and disables live delivery. If creation fails inspect the new directory before removal. Start only necessary workspaces; each needs its own existing worker/scheduler group. Use separate HTTPS hostnames, gateway accounts, Qdrant collections, DB credentials and OS-level isolation for untrusted administrators. Separate ports alone do not isolate browser cookies. Protect Windows ACLs/filesystem permissions. Docker: use distinct project names, private env files, unique volumes and ports with compose.workspace.yaml; init/key:generate/migrate before starting. Never rekey existing workspaces.

## Dashboard directory
Set CHICHI_WORKSPACE_DIRECTORY to a JSON array of names and HTTPS origins (HTTP loopback is allowed only for local administration), restart the installation, and open Workspaces in the admin sidebar. For example `[{"name":"Shop A","url":"https://shop-a.example.com"},{"name":"Shop B","url":"https://shop-b.example.com"}]`. Links do not carry credentials, proxy data, or provide cross-instance SSO. Provision using the existing CLI and configure each workspace separately.
