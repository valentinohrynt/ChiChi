# Architecture
ChiChi is one Laravel Go application with HTTP, chatbot queue, catalog queue and scheduler supervised by the same executable. React/Inertia pages and assets are built separately then embedded.

| Component | Source |
|---|---|
| Entrypoint, supervisor, workspace manager | main.go, runtime.go, workspaces.go, workspace_manager.go |
| Framework wiring, routes and migrations | bootstrap/app.go, routes/, database/migrations/ |
| Signed gateway contracts and delivery | services/gateways/, handlers/webhooks/ |
| Inbox, conversation lifecycle, memory and recovery | services/inbox/ |
| Agent tools, provider calls, RAG and orchestration | services/agent/ |
| Catalog, external data and vector search | services/catalog/, services/datasource/, services/vector/ |
| Integration tools, OAuth, MCP and plugins | services/integrations/ |
| CRM, ACL, automation, campaigns and analytics | services/crm/, services/operators/, services/automation/, services/campaigns/, services/analytics/ |
| Business requests and social review | services/requests/, services/social/ |
| Dashboard and frontend | handlers/admin/, resources/js/ |

Workspaces isolate data using independent processes, databases, keys and configuration. External mutation requires explicit approval and ambiguous execution is not blindly retried. See PLATFORM_STATUS.md for boundaries and LOCAL_TESTING.md for acceptance. The former PHP application is retained in Git history only.
