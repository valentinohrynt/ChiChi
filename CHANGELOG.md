# Changelog

## Unreleased
- Added default-off evolution flags and additive migrations for AI runtime/providers/ADK, Workflow Studio, advanced RAG/visual retrieval, advanced CRM, evaluation, observability, web chat, MCP server and payments.
- Added native Google ADK Go v1.11.0 orchestration (`llmagent`/`runner.Run`) with native ADK tools, encrypted DB session persistence, unified model provider registry/router, tokenizer-aware context builder and structured-output validator; native ChiChi runtime remains the default.
- Added isolated per-customer/workspace deployment settings (`CHICHI_DEPLOYMENT_ID`, unique cache/session/vector namespaces), parent-module workspace path rejection, and tokenizer-aware context budgets with conservative fallback across runtime, workflow, review, CRM Copilot and query-rewrite paths.
- Added versioned Workflow Studio engine with bounded execution, durable checkpoints/approvals, templates, import/export and admin UI.
- Added Telegram gateway support, website web chat widget/API, read-only MCP server, Stripe payment webhook/services, observability/evaluation admin pages and SQLite backup/restore commands.
- Laravel Go is the sole application in the repository root; PHP runtime removed from the current tree.
- Existing Go agent, RAG, integration, CRM, automation, analytics, campaign, workspace and plugin code retained.
- CI/CD paused; manual acceptance required.

Previous release history remains in Git history.
