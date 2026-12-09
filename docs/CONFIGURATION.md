# Configuration

[Documentation index](README.md)

## Configuration precedence and secrets

Laravel loads .env into configuration; config:cache freezes that snapshot. Set CHICHI_GATEWAYS_FILE to a readable private JSON file (absolute path or project-relative path); it overrides CHICHI_GATEWAYS, which otherwise accepts a single-line JSON object. The legacy GOWA_* configuration is added only when no explicit connection named gowa exists and a legacy secret is set. Never configure two receiver IDs for the same account unless deliberately isolating independent deployments: duplicate external replies may result.

Suggested path: storage/app/private/gateways.json. Copy examples/gateways.example.json there and replace every placeholder. Do not put credentials in public/, source control, shell history, screenshots or support tickets. Restrict file permissions to the application service account. A cached configuration also contains secret values: restrict bootstrap/cache and backups.

After editing configuration:
```bash
php artisan config:clear
php artisan chichi:gateways
php artisan queue:restart
```
Restart the long-running scheduler/web processes. In production use php artisan config:cache after validating. Changing a URL, account, profile, device or delivery mapping invalidates the route fingerprint of queued messages; those rows become gateway_unavailable instead of being sent to a different destination.

## Core environment variables

| Variable | Default / meaning |
| --- | --- |
| APP_NAME | ChiChi |
| APP_ENV | local in example; production on server |
| APP_KEY | Generate once with artisan key:generate; never regenerate on an existing encrypted database |
| APP_DEBUG | false; keep false in production |
| APP_URL | http://localhost:8000; actual externally reachable ChiChi URL for probes |
| DB_CONNECTION | sqlite; mysql or pgsql optional |
| DB_DATABASE / DB_HOST / DB_PORT / DB_USERNAME / DB_PASSWORD | Application database settings |
| MYSQL_ATTR_SSL_CA / DB_SSLMODE | Database TLS configuration |
| CACHE_STORE | database; use shared database cache for multi-worker locks |
| SESSION_DRIVER | database |
| QUEUE_CONNECTION | database required for atomic inbox enqueue |
| DB_QUEUE_RETRY_AFTER | 300; larger than worker timeout 150 |
| CHICHI_BUSINESS_NAME | Public company name |
| CHICHI_BUSINESS_DESCRIPTION | Approved description, not secrets |
| CHICHI_BOT_NAME | ChiChi |
| CHICHI_ENABLED | false; global receiver and worker switch |
| CHICHI_ALLOW_ALL_SENDERS | false |
| CHICHI_ALLOWED_SENDERS / CHICHI_BLOCKED_SENDERS | Comma-separated IDs; blocklist wins |
| CHICHI_SESSION_MINUTES | 30; clamped 1–1440 |
| CHICHI_HISTORY_TURNS | 10; clamped 1–20 |
| CHICHI_DEBOUNCE_SECONDS | 2; clamped 0–5; only eligible plain text |
| CHICHI_RECOVER_READY | true; scheduler requeues stale ready replies only |
| CHICHI_ADMIN_USERNAME / CHICHI_ADMIN_PASSWORD | Empty disables /admin; password at least 16 characters |
| CHICHI_GATEWAYS_FILE | Optional private JSON path |
| CHICHI_GATEWAYS | {} when no file supplied |
| GOWA_URL / GOWA_USERNAME / GOWA_PASSWORD / GOWA_WEBHOOK_SECRET / GOWA_DEVICE_ID | Legacy single gateway; prefer explicit connection config |

Per-connection allow_all, allowed and blocked override their global equivalents individually. Explicit connections require enabled=true, type, URL, secret at least 32 characters, and exact account ID. Prefer a different strong secret per account. Generate a random value with `php -r "echo bin2hex(random_bytes(32)), PHP_EOL;"` and copy it privately. Do not use sample values.

## Model configuration

Select exactly one conversation provider. All three use native function calling, not a prompt-only JSON router. Use a model supported by the chosen provider that accepts function tools and required tool choice; for image/PDF, model and route must also support that modality.

```dotenv
AI_PROVIDER=openrouter
OPENROUTER_API_KEY="YOUR_KEY"
OPENROUTER_MODEL="vendor/model-id"
OPENROUTER_EFFORT=low
```

Alternatively:
```dotenv
AI_PROVIDER=openai
OPENAI_API_KEY="YOUR_KEY"
OPENAI_MODEL="YOUR_TOOL_CALLING_MODEL_ID"
```
or:
```dotenv
AI_PROVIDER=gemini
GEMINI_API_KEY="YOUR_KEY"
GEMINI_MODEL="gemini-YOUR_MODEL_ID"
```

No model ID is forced because availability changes. OpenAI uses Responses, Gemini generateContent and OpenRouter chat completions. OpenRouter requires a compatible parameter-supporting, zero-data-retention route with data collection denied; if no route matches, the call fails rather than silently relaxing the privacy policy. The adapter validates the vendor/model format. Model keys are never placed into prompts. ChiChi does not provide free model credits. See provider documentation: [OpenAI](https://platform.openai.com/docs), [Gemini](https://ai.google.dev/gemini-api/docs), [OpenRouter](https://openrouter.ai/docs).

Run php artisan chichi:probe-ai. A successful probe verifies one exact synthetic tool call; it does not validate conversational quality or media support. For errors check storage/logs, provider balance, model name, tool compatibility and privacy routing. Never paste secrets into issue reports.

The current fixed default planning budget is five tool calls, 90 seconds, individual request timeout 30 seconds; limits are defined in config/commerce.php and AgentLimits. Keep the worker timeout larger than the worst-case generation, media retrieval and delivery budget. Do not independently raise it without increasing lock lease and queue retry_after.

## Runtime configuration dashboard

After migration and configuring CHICHI_ADMIN_USERNAME and a password of at least 16 characters, open /admin/settings over a protected HTTPS endpoint or localhost. Choose a provider, its model ID and effort, and set the business name, assistant name and description. Enter a new key only to replace the selected provider's key; blank keeps its existing effective value. Keys are not displayed in HTML, API responses or browser JavaScript. The form validates the model ID shape but does not prove the provider supports it. Run chichi:probe-ai after saving and before enabling production traffic.

Approved runtime overrides are stored as authenticated encrypted JSON in the application database, using APP_KEY. They take precedence over environment defaults for the overridden fields only; .env is not rewritten. A turn uses a consistent snapshot and restores process configuration afterwards. Changes apply on the next AI generation, not an already prepared reply. A stale settings revision is rejected; reload before saving. Restore previous settings swaps the current and previous encrypted overrides; Reset to environment defaults clears the current override while retaining the previous snapshot. Rotate the key at the provider itself if a previously stored key must be revoked. Reset does not revoke provider keys or erase all old copies. Gateway definitions can also be overridden via the encrypted /admin/gateways manager; global enable, database, queue, admin credentials and optional catalog/vector/request integration settings remain environment-backed. Back up APP_KEY and database securely.

See [external catalog/vector configuration](CATALOG.md) and [business requests](REQUESTS.md) for the additional environment variables. Gateway precedence: database override > private JSON file > inline JSON > legacy GOWA fallback. A new connection needs an exact account ID and valid credentials. The gateway manager never renders stored definitions; supply a full replacement with the displayed revision. Reset restores the environment definition, or removes a database-only connection. Do not change a live connection ID's account without reconciling queued messages.

## Extended options

CHICHI_RECOMMENDATION_PHOTOS=false and CHICHI_MEMORY_ENABLED=false are optional feature flags. Per-connection outbound_photos=true enables supported catalog photo delivery, subject to the global flag and, for GramRift, allow_experimental_media=true; generic gateways may also configure photo_send_path, media_download_path and social capabilities. See [SOCIAL.md](SOCIAL.md) and [MEMORY.md](MEMORY.md). Keep all optional features disabled until validated on a sandbox account.

See [CAPABILITIES.md](CAPABILITIES.md) for the effective capability registry. No arbitrary native capability overrides are accepted.

Workspace flags: CHICHI_TRANSCRIPTION_ENABLED, CHICHI_TRANSCRIPTION_API_KEY, CHICHI_TRANSCRIPTION_MODEL, CHICHI_AI_SUMMARY_ENABLED and CHICHI_RETENTION_DAYS. Connection flags inbound_audio, observe_receipts and operator_actions are described in [WORKSPACE.md](WORKSPACE.md). Optional features default off.

Connection flags `operator_media`, `operator_preview`, `inbound_video`, `observe_changes` are optional booleans, disabled by default. For GramRift media, `allow_experimental_media` remains mandatory. See [MESSAGING.md](MESSAGING.md). For manual uploads allow at least 4 MiB files in PHP and reverse proxy (e.g. upload_max_filesize=4M, post_max_size=8M); ensure database packet limits accommodate encrypted payloads. Apply migrations before starting workers.
