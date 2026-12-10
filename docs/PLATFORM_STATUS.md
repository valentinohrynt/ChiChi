# Platform completion checklist

Source implementation status only. GitHub Actions are temporarily paused at the owner's request. New changes have not been compiled or tested locally; do not treat this as production acceptance.

| Area | Implemented in source | Remaining / limits |
|---|---|---|
| Agent Studio | Multi-agent profiles, provider credentials, delegation, bounded parallel specialist advice, playground, history, grants, traces | Live provider validation; parallel advice is bounded and does not execute side effects |
| RAG | TXT/MD/DOCX/PDF, optional local OCR, 512 KB extracted text, batched indexing, lexical/semantic/hybrid, scope, sources | Poppler/Tesseract installation, live embedding validation, mixed text/scanned PDFs may need preprocessing |
| Tools | REST/MCP, nested bounded schemas, OAuth PKCE/client credentials/refresh, host-approved stdio, approval ledger | Real provider compatibility, no unrestricted JSON Schema or arbitrary shell execution |
| CRM | Profiles, assignment, teams, optional contact ACL, pipeline, verified links, consented shared memory | Live isolation and consent-revocation validation |
| Automation | DAG, conditions, triggers, schedules, UTC cron, external action drafts, dedupe, campaigns with recipient consent and approval | Gateway delivery and failure-path validation; campaign limits intentional |
| Analytics | Usage, CSAT, pipeline, invoice CSV reconciliation, confirmed request-linked verified payment/refund attribution | Real invoice/payment data, no automatic proof of payment or causal marketing attribution |
| Workspaces | Separate database/credentials/storage/processes, provisioning CLI and loopback GUI, optional trusted identity proxy | External identity provider/proxy setup; shared-database tenancy not implemented |
| Ecosystem | SDK, local plugin catalog, manifest preview/import as disabled tool, examples, security/contribution guides | Public hosted marketplace, root project license decision, community release and redistribution review |

See [LOCAL_TESTING.md](LOCAL_TESTING.md). Do not enable live delivery before controlled sandbox acceptance. Keep production credentials, database and accounts separate. Never blindly retry uncertain external mutations.
