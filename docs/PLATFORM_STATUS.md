# Platform completion checklist

Code status, not a promise of production readiness. See the latest pull request CI for test results.

| Area | Implemented | Remaining |
|---|---|---|
| Agent Studio | Configurable multi-agent profiles, provider credentials, delegation, sticky routing, playground, history, tool grants, traces | Authorized live model/gateway evaluation, more advanced parallel orchestration if needed |
| RAG | TXT/MD/DOCX/text PDF, lexical/semantic/hybrid, document scoping, source IDs | OCR, larger document ingestion and live Voyage validation |
| Tools | REST GET, approval-gated POST/MCP, approved catalog read, typed schemas, redacted secrets, execution ledger | Full OAuth flows, native stdio, unsupported nested MCP schemas, live integrations |
| CRM | Scoped profiles, notes, labels, assignment, pipeline, manual verified links | Per-contact ACL/teams and cross-channel memory not included |
| Automation | Sequential or draggable DAG, yes/no conditions, trigger filters, local actions, durable dedupe, daily/delivery scheduler | External action nodes, arbitrary graph plugins, outbound campaigns and richer schedules |
| Analytics | Provider usage, token-rate estimates, delivery/agent/channel metrics, customer-submitted CSAT, stage transition history and distinct conversion-to-customer by gateway | Verified revenue, causal marketing attribution, billing reconciliation |
| Workspaces | CLI provisioning, independent credentials/database/storage, admin directory links, Compose | Shared-DB multi-tenancy, central provisioning UI/SSO (intentionally separate process model) |
| Ecosystem | SDK examples, docs, security and contribution guide | Owner-selected root license, community release, verified compatibility/redistribution rights |

Live production acceptance requires authorized GOWA/GramRift accounts, actual provider/model and Voyage credentials, approved external tools, production database and staging backup. Do not enable live traffic based on CI alone. Feedback links are bearer secrets; share only with the intended recipient and redact token paths in reverse-proxy access logs.
