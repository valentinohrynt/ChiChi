# ChiChi

**AI-powered conversational commerce and customer service for any business.**

ChiChi is a self-hosted business assistant that connects WhatsApp conversations with published product and service catalogs, verified business knowledge and configurable AI providers.

> Status: early development. Text-based customer service and read-only discovery are implemented; production deployment and external integrations require testing.

## Capabilities

- Industry-neutral product and service catalog, including optional price, stock and descriptions.
- Business profile and published FAQs or policies.
- AI-native tool calling with bounded execution and validated arguments.
- OpenAI, Google Gemini and OpenRouter provider adapters; configure a compatible tool-calling model.
- GOWA WhatsApp webhook with HMAC validation, sender permissions and duplicate detection.
- Database queue, encrypted conversation text, scoped recent history and conservative delivery handling.
- Minimal authenticated operations dashboard and JSON import CLI.

## Quick start

Requirements: PHP 8.2+, Composer, PDO SQLite or MySQL, mbstring, OpenSSL, and a configured GOWA instance for WhatsApp delivery.

```bash
git clone https://github.com/valentinohrynt/ChiChi.git
cd ChiChi
composer install
cp .env.example .env
php artisan key:generate
php -r "file_exists('database/database.sqlite') || touch('database/database.sqlite');"
php artisan migrate
php artisan chichi:import examples/business.json
php artisan serve
```

On Windows PowerShell use `Copy-Item .env.example .env` instead of `cp` if necessary.

Configure the business name, AI provider and corresponding API key/model, GOWA URL and credentials, webhook secret (32+ characters), and allowed sender IDs in the environment. Sample catalog records are deliberately unpublished. Review and replace them before setting published to true and importing again. Keep `CHICHI_ENABLED=false` until testing is complete.

Run a separate worker:

```bash
php artisan queue:work database --queue=chatbot --timeout=150 --tries=10
```

Use a shared database cache and a database queue with retry_after greater than the worker timeout (300 seconds recommended). Configure GOWA to send signed message webhooks to `POST /api/webhooks/gowa` with the `X-Hub-Signature-256` header. Set `CHICHI_ENABLED=true` for a sandbox number; restart workers after configuration changes. Do not expose the dashboard without HTTPS or a private network. Set admin username and a password of at least 16 characters to enable `/admin`.

```bash
php artisan chichi:status
php artisan test
```

SQLite is the default development database. MySQL-compatible and PostgreSQL configurations are supplied; validate your server and TLS settings before production use.

## Architecture

GOWA → authenticated webhook → durable inbox/database queue → scoped conversation agent → validated read-only tools → durable reply → GOWA.

The model does not receive database credentials or arbitrary SQL/write capabilities. Business results are rendered from published data; free-form general replies are model-generated and are not verified business facts. Do not use unpublished/private information in public catalog descriptions or knowledge. Conversation content is sent to the selected model provider; review provider privacy terms and applicable consent requirements.

A send interrupted after entering sending state may have reached WhatsApp. Never blindly retry sending or delivery_unknown messages. Reconcile against the gateway first. Back up the database and application encryption key securely; establish retention and deletion procedures before production.

## Roadmap

- Business configuration and catalog/knowledge management UI, conversation inbox and provider controls.
- Generic catalog adapters (ERP/POS/API/CSV), semantic retrieval, image/PDF support and vector search.
- Quote, checkout, booking and handoff workflows with explicit customer consent and idempotent business adapters.
- Optional additional channels and tenant isolation; current deployment is one business per installation.
- Live-provider/GOWA integration tests, recovery tooling and production deployment hardening.

ChiChi does not currently execute real orders, bookings, payments or arbitrary database mutations through AI. No live external service validation has been completed.

Built by Valentino Hariyanto.
