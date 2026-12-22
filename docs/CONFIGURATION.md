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
| APP_ENV / APP_DEBUG | Set `production` and `false` for production; production startup rejects debug mode |
| APP_URL / SERVER_HOST / SERVER_PORT | Deployment origin and listener (default loopback `8081`); production `APP_URL` must be HTTPS |
| TRUSTED_PROXIES / TRUSTED_HOSTS | Comma-separated reverse-proxy IP/CIDR trust list; optional explicit host allowlist. Never trust arbitrary peers or use `TRUSTED_HOSTS=*` in production |
| SESSION_ENCRYPT / SESSION_SECURE_COOKIE / SESSION_HTTP_ONLY / SESSION_SAME_SITE | Production session cookie baseline: enabled, Secure, HttpOnly, Lax/Strict as appropriate |
| LOG_CHANNEL / LOG_FORMAT / LOG_LEVEL | Structured logging; `stderr` + `json` recommended for external collection; see [OPERATIONS_AND_MONITORING.md](OPERATIONS_AND_MONITORING.md) |
| DATABASE_URL | Deployment database (default `sqlite:storage/chichi-go.sqlite`) |
| CACHE_STORE / SESSION_DRIVER / QUEUE_CONNECTION | Isolated deployment state; production requires a shared primary cache/session store and durable queue. `CACHE_STORE=failover` uses only its first store for distributed locks, so that primary store must be `database` or `redis` |
| CACHE_PREFIX / SESSION_COOKIE | Unique cache and cookie namespace; workspace creation sets these automatically |
| CHICHI_DEPLOYMENT_ID | Unique customer/deployment identity added to trace attributes and runtime metadata |
| CHICHI_ADMIN_USERNAME / CHICHI_ADMIN_PASSWORD | Initial root admin; 16+ character non-placeholder password required in production |
| CHICHI_RETENTION_DAYS | 0 disables retention; 1-3650 enables bounded, audited conversation/stale-session pruning; see backup/data-lifecycle guide |
| CHICHI_FEATURE_FLAGS_LOCKED | Deployment-level kill switch ignoring dashboard flag overrides |
| AI_PROVIDER / AI_API_KEY / AI_MODEL | Selected deployment values: `openrouter` / `openrouter/free` (template leaves `AI_MODEL` blank); `AI_API_KEY` is the legacy/global fallback, while the selected unified route stores its credential encrypted at `/admin/providers` |
| CHICHI_GATEWAYS_FILE | Optional private gateway JSON; see [GATEWAYS.md](GATEWAYS.md) |
| CHICHI_GO_LIVE | Explicit live-message switch; default `false` |
| CHICHI_VECTOR_ENABLED / VOYAGE_API_KEY / QDRANT_URL | Optional legacy Voyage/Qdrant retrieval |
| CHICHI_DOCUMENT_OCR / CHICHI_OCR_LANGUAGE | Optional Poppler/Tesseract local OCR |
| CHICHI_CAMPAIGNS_ENABLED / CHICHI_CONTACT_ACL | Optional campaigns and contact ACL |
| CHICHI_MCP_STDIO_FILE / CHICHI_PLUGIN_CATALOG_FILE | Trusted host-owned registries; absolute paths |
| CHICHI_SSO_PROXY_SECRET / CHICHI_SSO_ADMIN_SUBJECT | Optional trusted identity proxy, unique per deployment |

Run `chichi:config-check` before deployment/upgrade. It reports fatal errors and actionable warnings, validates URL/feature/dependency/secret-shape checks without printing secret values, and verifies database connectivity/migration state unless `--skip-database` is passed. Production server/worker startup runs critical preflight checks and fails safely on errors. See [PRODUCTION_DEPLOYMENT.md](PRODUCTION_DEPLOYMENT.md) for the complete baseline.

Use the admin provider probe (synthetic text, may incur API cost) and Agent
Studio playground only through an authorized sandbox. Never share `.env`,
gateway JSON, OAuth credentials or `APP_KEY` between deployments.

## Feature flags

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

All 20 flags are read in `services/services.go` and remain `false` in
`.env.example`. Workspace creation preserves that default-off baseline; enable
only the flags required for a scoped deployment. The selected deployment
enables `CHICHI_UNIFIED_PROVIDER_ENABLED=true` for the OpenRouter Free route
while keeping `CHICHI_MODEL_FALLBACK_ENABLED=false` so no paid/fallback
substitution is configured.

## Selected AI model: OpenRouter Free Models Router

The selected model for this deployment is **`openrouter/free`** with provider
`openrouter`, using the existing unified provider route:

```text
AI_PROVIDER=openrouter
AI_MODEL=openrouter/free
CHICHI_UNIFIED_PROVIDER_ENABLED=true
```

Configure the encrypted provider and route at **`/admin/providers`**:

- Provider ID `openrouter-free`, type `openrouter`, model `openrouter/free`
- Endpoint: OpenRouter's built-in `https://openrouter.ai/api/v1` (do not add
  `AI_BASE_URL`; it is not a supported ChiChi environment key)
- Route ID `default`, primary provider `openrouter-free`, **fallbacks empty**
- `max_attempts=1`, provider `max_retries=0` for bounded validation
- `CHICHI_MODEL_FALLBACK_ENABLED=false` and `CHICHI_UNIFIED_PROVIDER_ENABLED=true`

The legacy agent validator rejects `openrouter/` model IDs, so the unified
provider route is required. Do not use a Gemma-specific model ID, Gemini
provider, direct Google endpoint, `openrouter/auto`, a paid fallback, or
another dynamic router. Keeping the literal string `free` in an environment
label is not sufficient: verify the route has no fallback providers and the
fallback flag is disabled.

The Free Models Router can select different free upstream models across
requests within one turn; requested model (`openrouter/free`) and actual
returned model are retained as separate metadata in usage/traces. Provider
rate limits (for example HTTP 429) are classified provider failures; missing
usage/cost metadata is never converted into provider-reported zero, and
estimated cost remains separate from provider-reported cost. Historical
fixed-model Gemma acceptance reports remain retained as historical evidence,
but Gemma models are not part of the selected configuration.

The flags are also editable at **System configuration → Feature flags** in the
dashboard for administrators. Dashboard changes are stored as an encrypted
`features` override row in `chichi_settings` and apply immediately to new
requests/jobs without editing `.env` or restarting; only values that differ
from `.env` defaults are stored. `.env` remains the default and
`CHICHI_FEATURE_FLAGS_LOCKED=true` ignores dashboard overrides and disables the
toggle controls as a deployment-level kill switch. `CHICHI_GO_LIVE` and secret
credentials remain `.env`-managed.

## Runtime, provider and context settings

- Google ADK for Go is the only agent runtime and is always enabled. There is no
  runtime selector or feature flag. Obsolete `CHICHI_ADK_ENABLED` and
  `CHICHI_ADK_DEFAULT_RUNTIME` values in old `.env` files or stored overrides
  are ignored safely and never re-enable a native runtime. Legacy Studio
  `runtime: "native"` / `"adk"` values normalize to Google ADK on load/read/save;
  unknown runtime values fail validation.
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

- Agent execution always requires a valid configured legacy model or unified
  provider/route. Invalid or missing model configuration fails closed with an
  explicit error; there is no native runtime fallback.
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
  feature flags plus valid configuration; website chat also requires
  `CHICHI_GO_LIVE=true` before accepting visitors. Invalid/missing prerequisites
  fail closed with actionable errors.

See [PHASE4_ARCHITECTURE_DECISIONS.md](PHASE4_ARCHITECTURE_DECISIONS.md),
[OPERATIONS_EVOLUTION.md](OPERATIONS_EVOLUTION.md) and
[GO_WORKSPACES.md](GO_WORKSPACES.md) for rollout, rollback and isolated
deployment requirements.
