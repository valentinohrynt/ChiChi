# ChiChi — Laravel Go migration

Development preview only. PHP at repository root remains the reference. Official Laravel Go v0.3.0, pinned starter b112e2d689376c3ed02a6f4899b98da7e862fa17. Go 1.27+, Node 22.18+/24.11+/26+. Inertia, React, TypeScript, Tailwind, Vite Plus. Native SQLite, PostgreSQL and MySQL drivers registered; TiDB compatibility not yet tested.

## Local Windows

```powershell
cd go-app
Copy-Item .env.example .env
go mod tidy
npm ci
npm run build
go run . key:generate
go run . migrate
go run .
```

Open http://127.0.0.1:8081, /up, and /api/version. Generate a separate key and use a separate database. Frontend assets live in public/build at this stage; not embedded in the binary yet. Go dependency checksums for added database drivers require tidy; CI verifies build and smoke checks.

Do not redirect live gateway traffic to this preview. Signed synthetic webhook.test is the only acknowledged event; other valid signed events return HTTP 503 until the transactional inbox and dispatch are migrated. Configure only isolated test credentials through CHICHI_GATEWAYS_FILE in private storage. See [migration acceptance](../docs/LARAVEL_GO_MIGRATION.md).
