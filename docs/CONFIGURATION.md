# Configuration

Use root [.env.example](../.env.example) as the authoritative environment
template. Initialize with `chichi init`; edit the private `.env`. Stop and
restart all ChiChi processes after changing environment settings. Encrypted
dashboard overrides are stored separately and may take precedence for their
feature.

## Core installation

| Setting | Purpose |
|---|---|
| APP_KEY | Unique encryption key for one deployment; generate only on fresh installation |
| APP_PREVIOUS_KEYS | Optional comma-separated old keys during controlled rotation; keep old keys until all encrypted records are re-encrypted |
| APP_URL / SERVER_HOST / SERVER_PORT | Deployment origin and listener (default loopback `8081`) |
| DATABASE_URL | Deployment database (default `sqlite:storage/chichi-go.sqlite`) |
| CACHE_STORE / SESSION_DRIVER / QUEUE_CONNECTION | Isolated deployment state; database-backed defaults |
| CACHE_PREFIX / SESSION_COOKIE | Unique cache and cookie namespace; workspace creation sets these automatically |
| CHICHI_DEPLOYMENT_ID | Unique customer/deployment identity added to trace attributes and runtime metadata |
| CHICHI_ADMIN_USERNAME / CHICHI_ADMIN_PASSWORD | Initial root admin; password at least 16 characters |
| AI_PROVIDER / AI_API_KEY / AI_MODEL | Legacy OpenAI, Gemini or OpenRouter configuration |
| CHICHI_GATEWAYS_FILE | Optional private gateway JSON; see GATEWAYS.md |
| CHICHI_GO_LIVE | Explicit live-message switch; default `false` |
| CHICHI_VECTOR_ENABLED / VOYAGE_API_KEY / QDRANT_URL | Optional legacy Voyage/Qdrant retrieval |
| CHICHI_DOCUMENT_OCR / CHICHI_OCR_LANGUAGE | Optional Poppler/Tesseract local OCR |
| CHICHI_CAMPAIGNS_ENABLED / CHICHI_CONTACT_ACL | Optional campaigns and contact ACL |
| CHICHI_MCP_STDIO_FILE / CHICHI_PLUGIN_CATALOG_FILE | Trusted host-owned registries; absolute paths |
| CHICHI_SSO_PROXY_SECRET / CHICHI_SSO_ADMIN_SUBJECT | Optional trusted identity proxy, unique per deployment |

Use the admin provider probe (synthetic text, may incur API cost) and Agent
Studio playground only through an authorized sandbox. Never share `.env`,
gateway JSON, OAuth credentials or `APP_KEY` between deployments.

## Feature flags (all default false)

`CHICHI_ADK_ENABLED`, `CHICHI_ADK_DEFAULT_RUNTIME`,
`CHICHI_UNIFIED_PROVIDER_ENABLED`, `CHICHI_MODEL_FALLBACK_ENABLED`,
`CHICHI_WORKFLOW_STUDIO_ENABLED`, `CHICHI_WORKFLOW_DURABLE_ENABLED`,
`CHICHI_ADVANCED_RAG_ENABLED`, `CHICHI_WEBSITE_KNOWLEDGE_ENABLED`,
`CHICHI_VISUAL_HASH_SEARCH_ENABLED`, `CHICHI_LOCAL_VECTOR_ENABLED`,
`CHICHI_VISUAL_RERANKING_ENABLED`, `CHICHI_TELEGRAM_ENABLED`,
`CHICHI_WEB_CHAT_ENABLED`, `CHICHI_EMAIL_ENABLED`, `CHICHI_TTS_ENABLED`,
`CHICHI_ADVANCED_CRM_ENABLED`, `CHICHI_AI_COPILOT_ENABLED`,
`CHICHI_MCP_SERVER_ENABLED`, `CHICHI_PAYMENT_ENABLED`,
`CHICHI_BOOKING_ENABLED`, `CHICHI_EVALUATION_ENABLED`,
`CHICHI_OPENTELEMETRY_ENABLED`.

All 22 flags are read in `services/services.go` and remain disabled in
`.env.example`. Run `chichi workspace create` generated `.env` files; it
preserves these defaults and disables live delivery.

The flags are also editable at **System configuration → Feature flags** in the
dashboard for administrators. Dashboard changes are stored as an encrypted
`features` override row in `chichi_settings` and apply immediately to new
requests/jobs without editing `.env` or restarting; only values that differ
from `.env` defaults are stored. `.env` remains the default and
`CHICHI_FEATURE_FLAGS_LOCKED=true` ignores dashboard overrides and disables the
toggle controls as a deployment-level kill switch. `CHICHI_GO_LIVE` and secret
credentials remain `.env`-managed.

## Runtime, provider and context settings

- `CHICHI_ADK_ENABLED=true` enables explicit per-agent `runtime: "adk"`
  selection. `CHICHI_ADK_DEFAULT_RUNTIME=true` only takes effect when ADK is
  also enabled. Native remains the default and no existing agent is changed
  automatically.
- Unified providers/routes require `CHICHI_UNIFIED_PROVIDER_ENABLED=true`.
  Provider credentials and routes are stored encrypted per workspace and
  managed at `/admin/providers`. Fallbacks require
  `CHICHI_MODEL_FALLBACK_ENABLED=true`.
- Provider API modes are validated against the actual adapter:
  `chat_completions` for OpenAI/OpenRouter/OpenAI-compatible,
  `chat_completions` or `ollama_chat` for Ollama, and `generate_content` for
  Gemini. Unsupported modes (for example `responses`) are rejected rather
  than silently ignored. Streaming is not implemented by the current
  adapters and is advertised as unsupported.
- `CHICHI_CONTEXT_BUDGET_TOKENS` (1000–200000, default 12000) sets the
  configured context budget before model limits and safety reserves.
  `services/agent/tokenizer` resolves the provider/model counter and safety
  margin. Unknown models are conservatively capped at 32,000 effective tokens;
  no model context window is guessed. Binary attachments are accounted
  separately and the serialized request transport ceiling is 10 MiB.
- Optional settings: `CHICHI_WEB_CHAT_ORIGINS`,
  `CHICHI_WEB_CHAT_IDENTITY_SECRET`, `CHICHI_STRIPE_WEBHOOK_SECRET`,
  `CHICHI_STRIPE_API_KEY`, `CHICHI_STRIPE_BASE_URL`,
  `CHICHI_TTS_API_KEY`/`CHICHI_TTS_BASE_URL`/`CHICHI_TTS_MODEL`/`CHICHI_TTS_VOICE`/`CHICHI_TTS_FORMAT`/`CHICHI_TTS_LOCAL`,
  `CHICHI_STT_API_KEY`/`CHICHI_STT_BASE_URL`/`CHICHI_STT_MODEL`/`CHICHI_STT_LOCAL`,
  `CHICHI_BOOKING_PROVIDER_ID`, advanced RAG embedding/rollout settings.

## Dependency order and fail-safe behavior

- ADK selection requires `CHICHI_ADK_ENABLED=true` and a valid configured
  legacy model or unified provider/route; invalid references fail closed.
- Unified routes require the unified provider flag; fallbacks additionally
  require the fallback flag.
- Admin workflow execution/debug/approval/cancel requires both
  `CHICHI_WORKFLOW_STUDIO_ENABLED=true` and
  `CHICHI_WORKFLOW_DURABLE_ENABLED=true`.
- `send_audio` requires `CHICHI_TTS_ENABLED=true`, `CHICHI_GO_LIVE=true`,
  valid TTS configuration, and a gateway declaring `outbound_audio: true`
  (GOWA, Telegram, or GramRift with experimental media). Unsupported gateways
  are rejected at publication/execution.
- Booking workflow nodes and request confirmation require
  `CHICHI_BOOKING_ENABLED=true` and an enabled workspace booking provider.
- Email, webchat, Telegram, payments, MCP and evaluation require their own
  feature flags plus valid configuration; invalid/missing prerequisites fail
  closed with actionable errors.

See [PHASE4_ARCHITECTURE_DECISIONS.md](PHASE4_ARCHITECTURE_DECISIONS.md),
[OPERATIONS_EVOLUTION.md](OPERATIONS_EVOLUTION.md) and
[GO_WORKSPACES.md](GO_WORKSPACES.md) for rollout, rollback and isolated
deployment requirements.
