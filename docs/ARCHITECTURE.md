# Architecture and capability matrix

[Documentation index](README.md)

```mermaid
flowchart TD
  G[GOWA / GramRift / Generic] --> W[Connection-specific signed webhook]
  W --> V[Signature, account, sender policy, normalizer]
  V --> I[Durable inbox and database queue]
  I --> L[Scoped lock and bounded conversation context]
  L --> A[AI-native conversation agent]
  A --> M[Provider adapter]
  M --> A
  A --> T[Validated tools]
  T --> C[(Published catalog and knowledge)]
  A --> R[Verified result selection / prepared reply]
  R --> D[Originating gateway adapter]
  D --> G
```

## Directory map

| Path | Responsibility |
| --- | --- |
| routes/api.php | dynamic connection webhook route |
| app/Http/Controllers/GatewayWebhookController.php | signature, receiver, dedupe, access, queue |
| app/Services/Gateways | adapter interface, transport normalization, registry, delivery |
| app/Jobs/ProcessMessage.php | scoped locks, generation, durable delivery state |
| app/Services/Commerce/ConversationContext.php | recent delivered turns, bounded debounce, quote lookup |
| app/Services/Commerce/ConversationAgent.php | native function-call loop, contract validation, result selection |
| app/Services/Commerce/*Provider.php | provider-specific transport and native replay |
| app/Services/Commerce/BusinessCatalog.php | fixed read-only published queries and rendering |
| database/migrations | application database schema |
| app/Services/Catalog | external read-only imports, versioned vector indexing and revalidated retrieval |
| app/Services/Commerce/BusinessRequests.php | draft, explicit scoped confirmation, idempotent request submission |
| app/Services/Gateways/GatewayConfiguration.php | encrypted gateway overrides |
| app/Http/Controllers/AdminOperationsController.php | catalog, knowledge, gateway, request and human takeover controls |
| config | environment-backed settings |
| app/Services/Commerce/RuntimeConfiguration.php | encrypted allowlisted runtime overrides, revision checks and per-turn snapshot |
| app/Http/Controllers/AdminSettingsController.php | authenticated, validated runtime settings changes |
| routes/console.php | import, diagnostics, recovery and probe commands |
| resources/views/admin.blade.php | minimal operations dashboard |
| tests/Feature | mocked gateway, agent, routing and application tests |

## Data and boundaries

Incoming requests are authenticated before processing. A connection pins source account and outbound credentials. Message identity is deduplicated within its gateway/account/chat; current non-legacy history includes sender identity. A conversation lock serializes turns. Text bursts up to six messages within a configurable 0–5-second window are combined if eligible and within 2,000 characters; original rows remain with merged links. Quotes and media are excluded. Only sent turns inside the configured session window enter prompt history; explicit scoped quoted references may reach older sent turns. Missing quotes are represented as unresolved. Optional encrypted memory provides bounded historical preferences and an extractive summary for the same scope only; it is disabled by default. No cross-conversation summary is injected.

A model proposes a single typed tool; the backend rejects unknown tools and invalid arguments, executes bounded published queries or prepares a request review, and sends verified results selected by ID. A separate backend confirmation protocol permits explicitly authorized request submission, never an autonomous model write. If no valid final selection is reached, fail rather than automatically choosing unrelated business results. General replies remain model-generated. Current behavior uses prompt instructions for some semantic safeguards; mocked tests do not establish real model accuracy. No arbitrary SQL or generic write tool exists.

Message text, replies and buffered text are encrypted at rest with APP_KEY. Identifiers and operational states are stored as metadata; restrict DB access. No automatic cross-platform identity joining. The external provider receives permitted conversation context and optional validated media. Keep secrets out of logs. One installation is one business security boundary. Separate Compose projects provide deployment-level tenant isolation; there is no shared SaaS tenant control plane.

## Feature coverage and deliberate exclusions

| Capability | State |
| --- | --- |
| AI-native tool selection / OpenAI, Gemini, OpenRouter | implemented, live model evaluation required |
| Welcome, category overview, keyword and structured price/stock search, exact SKU comparison and FAQ | implemented for generic published data |
| Context, scoped quotes, debounce and persistent memory | implemented; optional typed filters and bounded extractive summary, plus optional on-demand AI summary |
| Database queue, dedupe, locks, prepared-response recovery and unknown-outcome handling | implemented |
| Multi-gateway text delivery | GOWA, GramRift, compatible generic adapter |
| Incoming image/PDF | opt-in GOWA only; live compatibility required |
| Provider/model/key, effort and business profile editing | implemented with encrypted overrides and previous-settings rollback |
| Message history and human takeover | authenticated paginated listing, explicit detail view, pause/resume and manual reply to held inbound messages |
| Catalog / knowledge / gateway GUI | create, update, unpublish, private image attachment, encrypted gateway definition overrides |
| External catalog and visual search | bounded HTTP/SQL sync, incremental Voyage/Qdrant text/image indexing and current publication checks |
| Generic checkout, booking and quotation | explicit delivered-review confirmation; local staff queue or HTTP request adapter; external confirmation requires a reference |
| Payment, inventory allocation, calendar availability and actual fulfillment | business-specific; not built in |
| Photo delivery | GOWA, experimental opt-in GramRift and compatible generic media adapter; separate queued sends with receipts and quoted SKU lookup |
| Role-based permissions | admin plus restricted viewer, support, catalog and publisher accounts |
| Text publishing and comment replies | compatible generic social gateway with signed events and explicit admin approval |
| Inbound media | GOWA image/PDF/audio; GramRift experimental schema v2 image/audio; compatible generic image/PDF; video processing and media-rich publication not implemented |
| Tenant-wide isolation | separate Docker Compose projects per business; no shared-database SaaS or central tenant control plane |

Domain-specific pricing, fixed external schemas, sector-specific education packs and write procedures are intentionally excluded. Reimplement the underlying universal capabilities through typed domain adapters rather than hardcoding sector rules. This matrix describes shipped code, not marketing promises.

The GatewayCapabilities registry classifies adapter contracts separately from activation and external verification; see [CAPABILITIES.md](CAPABILITIES.md). AI receives a scoped capability list, and image similarity arguments are exposed only when an actual readable image is available. Worker and social-action boundaries enforce effective capabilities independently of model output.

The inbox polls local journal metadata; receipt observation is strictly scoped, and GOWA operator actions are explicit. Separate transcription, AI summary, retention and analytics services do not depend on a publishing API. See [WORKSPACE.md](WORKSPACE.md).
