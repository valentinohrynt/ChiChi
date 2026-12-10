# Migration to root Laravel Go
The last combined PHP/Go tree is [fcfb320](https://github.com/valentinohrynt/ChiChi/tree/fcfb320456f8d6b602085b77660a8200be36e9f0). The PHP source and export tool are retained in Git history, not in the current working tree. Root source now uses the former Go app without changing its module name or database schema for the directory move.

For an existing Go installation: stop all ChiChi processes; back up original go-app/.env, storage, database, private gateway files and APP_KEY to a secure location outside the repository. Build from the new root. Keep data in a dedicated directory with an absolute APP_BASE_PATH, or restore only Go data to a fresh root. Resolve relative DATABASE_URL and CHICHI_GATEWAYS_FILE paths against the chosen data directory. Do not mix legacy PHP data into it. Never generate a replacement APP_KEY. Migrate only after backup.

For an old PHP installation: stop all PHP traffic/workers, retain database and APP_KEY. If required, recover the old exporter from the historical commit in a separate checkout. Export with a private transfer key and validate using chichi:import-legacy --file ARCHIVE --key-file KEY, then --apply only to a fresh isolated Go DB. Unresolved archives are rejected; old requests/social/settings/operators/image files may not be restored. See historical source for exact exporter instructions. No PHP runtime is required for new installs.

The source relocation does not establish behavioral parity or production acceptance. See LOCAL_TESTING.md and PLATFORM_STATUS.md.
