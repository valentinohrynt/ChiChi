# Installation
Build from the repository root. See [README](../README.md) for Windows commands and [manual acceptance](LOCAL_TESTING.md) for test steps. Go 1.27+ and a Node version permitted by package.json are required for source builds. No PHP, Composer, or separate Node server is needed at runtime.

On Linux/macOS: npm ci, npm run build, go build -o chichi ., ./chichi init, ./chichi key:generate (new installations only), configure .env, ./chichi migrate, ./chichi start. The default URL is http://127.0.0.1:8081/admin. Keep live flags off. For a disposable installation use SQLite; for production verify the selected DB driver.

Docker from root: docker compose build; prepare a private .env with unique APP_KEY and admin credentials; docker compose run --rm chichi migrate; docker compose up -d. The container uses /data and its own volume. Mount gateway configuration privately if required. Never regenerate existing keys. See [isolated workspaces](GO_WORKSPACES.md) for multiple instances. Back up before upgrading, stop workers, rebuild, migrate and restart. For the root migration see [migration](LARAVEL_GO_MIGRATION.md).
