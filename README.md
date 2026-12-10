<p align="center">
  <img src="public/brand/chichi-icon.svg" width="144" height="144" alt="ChiChi (CHI2) logo">
</p>

# ChiChi

**AI-powered omnichannel social media operator and conversational commerce for any business.**

ChiChi is a self-hosted business assistant that connects customer conversations across social media and messaging gateways with published product and service catalogs, verified business knowledge and configurable AI providers.

> Status: early development. Omnichannel customer service, external catalog sync, visual retrieval, confirmed business-request workflows and operational administration are implemented. Live staging validation is required before production.

## Laravel Go platform

The Laravel Go migration branch adds Agent Studio, dynamic integrations, CRM, local automation, analytics and isolated workspace provisioning. See [Go quick start](go-app/README.md), [platform modules](docs/PLATFORM.md), [workspace provisioning](docs/GO_WORKSPACES.md) and [plugin SDK](docs/PLUGIN_SDK.md). PHP below remains the legacy reference until migration acceptance is complete.

## Documentation

The running application serves a searchable developer documentation workspace at `/docs`, rendered from the same canonical Markdown files below. No duplicate content or frontend build is required.

**[Complete developer documentation](docs/README.md)** — [Installation](docs/INSTALLATION.md) · [Configuration](docs/CONFIGURATION.md) · [GOWA](docs/GOWA.md) · [GramRift](docs/GRAMRIFT.md) · [Custom gateways](docs/GATEWAYS.md) · [Business data](docs/BUSINESS.md) · [External catalog & vectors](docs/CATALOG.md) · [Checkout & booking](docs/REQUESTS.md) · [Architecture](docs/ARCHITECTURE.md) · [Operations](docs/OPERATIONS.md) · [Troubleshooting](docs/TROUBLESHOOTING.md).

## Capabilities

- Industry-neutral product and service catalog, including typed price/stock filters, exact SKU comparisons and category discovery.
- Business profile and published FAQs or policies.
- AI-native tool calling with bounded execution and validated arguments.
- OpenAI, Google Gemini and OpenRouter provider adapters; configure a compatible tool-calling model.
- Multi-gateway webhook engine with GOWA (WhatsApp), GramRift (Instagram), and a configurable generic gateway adapter; HMAC validation, account pinning, sender permissions and duplicate detection.
- Database queue, encrypted conversation text, scoped recent history, quoted references, text debounce and conservative prepared-reply recovery.
- Optional incoming image/PDF analysis through GOWA and experimental image/audio input through GramRift schema v2, plus opt-in voice transcription.
- Authenticated operations dashboard: encrypted AI/business and gateway configuration, catalog and knowledge editing, conversation takeover/manual replies, request review, sync and index metrics.
- Optional external catalog sync from bounded HTTP feeds or SELECT-only database views.
- Optional versioned Voyage multimodal embeddings and Qdrant visual/semantic retrieval.
- Checkout, booking and quotation drafts with explicit customer confirmation, revalidation, and local or idempotent HTTP submission.

## Quick start

Requirements: PHP 8.2+, Composer, PDO SQLite or MySQL, mbstring, OpenSSL, and at least one configured messaging gateway for live delivery.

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

Configure the business name, AI provider and corresponding API key/model, gateway connections, signing secrets (32+ characters), credentials and allowed sender IDs in the environment. See [Gateway setup and adapter contract](docs/GATEWAYS.md). Sample catalog records are deliberately unpublished. Review and replace them before setting published to true and importing again. Keep `CHICHI_ENABLED=false` until testing is complete.

Copy examples/gateways.example.json into storage/app/private/gateways.json, replace placeholders and set CHICHI_GATEWAYS_FILE=storage/app/private/gateways.json. Run chichi:gateways, chichi:capabilities, chichi:webhook-test CONNECTION_ID and chichi:probe-ai before enabling the bot.

Run a separate worker:

```bash
php artisan queue:work database --queue=chatbot --timeout=150 --tries=10
```

In another terminal run `php artisan schedule:work` for ready-reply recovery.

Use a shared database cache and a database queue with retry_after greater than the worker timeout (300 seconds recommended). Configure each gateway to send signed message webhooks to `POST /api/webhooks/{connection-id}` with the `X-Hub-Signature-256` header. Legacy `/api/webhooks/gowa` remains supported. Set `CHICHI_ENABLED=true` for a sandbox number; restart workers after configuration changes. Do not expose the dashboard without HTTPS or a private network. Set admin username and a password of at least 16 characters to enable `/admin`. Use `/admin/settings` for encrypted runtime AI and business overrides, and `/admin/messages` for message history and human takeover; `/admin/catalog`, `/admin/knowledge`, `/admin/gateways` and `/admin/requests` for other operations. See [operations](docs/OPERATIONS.md).

```bash
php artisan chichi:status
php artisan test
```

SQLite is the default development database. MySQL-compatible and PostgreSQL configurations are supplied; validate your server and TLS settings before production use.

## Architecture

GOWA / GramRift / compatible gateways → authenticated connection-specific webhook → normalized durable inbox/database queue → scoped conversation agent → validated discovery / review tools → durable reply → originating gateway adapter.

The model does not receive database credentials or arbitrary SQL/write capabilities. Business results are rendered from published data; free-form general replies are model-generated and are not verified business facts. Do not use unpublished/private information in public catalog descriptions or knowledge. Conversation content is sent to the selected model provider; review provider privacy terms and applicable consent requirements.

A send interrupted after entering sending state may have reached the external channel. Never blindly retry sending or delivery_unknown messages. Reconcile against the gateway first. Back up the database and application encryption key securely; establish retention and deletion procedures before production.

## Extended operations

- Optional catalog recommendation photos with durable per-attachment receipts through GOWA, experimental opt-in GramRift and compatible generic media gateways. See the [gateway capability matrix](docs/CAPABILITIES.md).
- Optional scoped, encrypted preferences and rolling extractive memory.
- Signed comment inbox, text publication and comment-reply drafts with explicit administrator approval through a compatible social API gateway.
- Restricted operator roles and a Docker Compose deployment profile for separate business instances, with isolated application keys, databases, queues and storage.

See [Media and social operations](docs/SOCIAL.md), [Conversation memory](docs/MEMORY.md), and [Tenant deployment and permissions](docs/TENANTS.md).

## Workspace and operations

The unified inbox refreshes local message metadata every eight seconds without querying the gateway. The workspace includes optional incoming image and voice-note processing, observed receipts, operator actions where permitted, AI summary generation, local conversation erasure and retention, and provider-reported token analytics. See [workspace operations](docs/WORKSPACE.md) and the [capability matrix](docs/CAPABILITIES.md).

## Extended messaging

Operator image/audio/video sends, incoming attachment previews, video review, exact-ID edit/delete observations, and manual reconciliation are available as opt-in capabilities. See [Messaging and media](docs/MESSAGING.md). No automatic retry of uncertain media sends or privileged Instagram mutation bypass is included.

## Remaining scope

- Additional native social publishing adapters, AI video inference, media-rich feed posts and remote-history synchronization.
- Shared SaaS tenant control plane and native social publishing. The supplied multi-business deployment uses separate instances rather than a shared database.
- Specialized POS/ERP writes, inventory allocation, calendar availability and payment adapters depend on the business integration.
- Live model, gateway, Qdrant/Voyage and external business-system validation, recovery tooling and deployment hardening.

The model can prepare a request review but cannot submit a transaction itself. Explicit customer confirmation permits a local request or a configured HTTP adapter. Only an explicit external confirmation with a reference is reported as business-system confirmation; payment is not verified. No live external service validation has been completed.

Built by Valentino Hariyanto.
