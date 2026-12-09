# ChiChi documentation

This is the canonical developer and operator documentation. Start with Installation, then configure a model and one gateway. The system is self-hosted; no hosted ChiChi service or external account is created automatically.

| Guide | Contents |
| --- | --- |
| [Installation](INSTALLATION.md) | Prerequisites, Windows/Linux, database, workers, upgrade |
| [Configuration](CONFIGURATION.md) | Environment variables, private gateway files, provider test |
| [GOWA / WhatsApp](GOWA.md) | Account discovery, signed per-device webhooks, text and media |
| [GramRift / Instagram](GRAMRIFT.md) | Profiles, account IDs, scoped keys, signed webhooks |
| [Gateway contract](GATEWAYS.md) | Multiple connections, custom adapters and payload examples |
| [Business data](BUSINESS.md) | Catalog, services, FAQ, structured search and limits |
| [External catalog and visual search](CATALOG.md) | Read-only data adapters, sync, images, Voyage and Qdrant |
| [Checkout, booking and quotation](REQUESTS.md) | Explicit confirmation, local review, HTTP contract, uncertain results |
| [Architecture](ARCHITECTURE.md) | Internals, isolation, tool calling and capability matrix |
| [Deployment and operations](OPERATIONS.md) | Production process, security, backups, recovery |
| [Troubleshooting](TROUBLESHOOTING.md) | Diagnose each layer, status codes, test checklist |

[Return to project README](../README.md)

## Extended operations

| Guide | Contents |
| --- | --- |
| [Media and social operations](SOCIAL.md) | Recommendation photos, generic media API, signed comments, publishing and approval |
| [Conversation memory](MEMORY.md) | Persistent preferences, extractive summaries, expiry and clearing |
| [Tenant deployment and permissions](TENANTS.md) | Isolated Compose projects and restricted operator roles |

[Gateway capability registry and compatibility matrix](CAPABILITIES.md): contract classification, activation flags, inspection, and live verification boundaries.

[Workspace operations](WORKSPACE.md): inbox, media transcription, receipts, operator actions, AI summary, retention and analytics.

When running ChiChi, visit `/docs` for the same Markdown guides in a responsive browser interface. Release changes are tracked in [CHANGELOG.md](../CHANGELOG.md). A version tag can create a draft GitHub release; it is not automatically published.

[Messaging and media](MESSAGING.md): operator attachment sending, preview, video review, lifecycle events, receipts and reconciliation.
