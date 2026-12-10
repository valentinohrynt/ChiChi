# Configuration
Use root [.env.example](../.env.example) as the authoritative environment template. Initialize with chichi init; edit the private .env. Stop and restart all ChiChi processes after changing environment settings. Encrypted dashboard overrides are separate and may take precedence.

| Setting | Purpose |
|---|---|
| APP_KEY | Unique encryption key; generate only on fresh installation |
| APP_URL / SERVER_HOST / SERVER_PORT | URL and listener (default loopback 8081) |
| DATABASE_URL | Internal database (default sqlite:storage/chichi-go.sqlite) |
| CACHE_STORE / SESSION_DRIVER / QUEUE_CONNECTION | Database-backed defaults |
| CHICHI_ADMIN_USERNAME / CHICHI_ADMIN_PASSWORD | Root admin; password at least 16 characters |
| AI_PROVIDER / AI_API_KEY / AI_MODEL | OpenAI, Gemini or OpenRouter configuration |
| CHICHI_GATEWAYS_FILE | Private JSON configuration; see GATEWAYS.md |
| CHICHI_GO_LIVE | Explicit live-message switch, false initially |
| CHICHI_VECTOR_ENABLED / VOYAGE_API_KEY / QDRANT_URL | Optional catalog retrieval |
| CHICHI_DOCUMENT_OCR | Optional Poppler/Tesseract |
| CHICHI_CAMPAIGNS_ENABLED / CHICHI_CONTACT_ACL | Optional campaigns and contact ACL |
| CHICHI_MCP_STDIO_FILE / CHICHI_PLUGIN_CATALOG_FILE | Trusted host-owned registries |
| CHICHI_SSO_PROXY_SECRET / CHICHI_SSO_ADMIN_SUBJECT | Optional trusted identity proxy |

See .env.example for other flags. Use the admin settings provider probe (synthetic text, may incur API cost) and Agent Playground before enabling delivery. Never share .env, gateway JSON, OAuth credentials or APP_KEY. Generate independent random gateway signing secrets and retain explicit test sender allowlists.
