# Agent Studio (Laravel Go preview)

Open /admin/agents as the root admin after migrating. The existing AI provider configuration and credential are reused; each profile can override its model within that provider. No agents are activated until a default or channel assignment is saved. The original commerce runtime remains the fallback when no profile is selected.

- Create up to 16 profiles, each with instructions, specialization, optional commerce capabilities, up to 8 documents, and up to 8 permitted handoff targets.
- Select a default agent or override a specific configured gateway. The current agent can choose delegate_agent semantically. Handoff is only allowed before retrieval/action tools, at most twice per turn, with no revisits and a shared five-call budget and existing deadline. It transfers the original conversation context; it is not a parallel agent swarm or persistent cross-turn assignment.
- Documents are admin-approved customer-facing sources. Upload UTF-8 TXT/MD, DOCX or text PDF (requires Poppler pdftotext on PATH). 2 MiB upload / 28,000 extracted bytes, up to 100 documents. Split large documents first. Scanned PDFs need prior OCR. Text is encrypted with APP_KEY. Titles are metadata.
- Retrieval is bounded local lexical matching over 900-rune overlapping chunks from assigned documents only, top 3 excerpts per search. The agent can synthesize a document answer and append source references. References are validated against returned results; factual entailment is not guaranteed. No embeddings, semantic search or OCR are included in this first release.
- Existing catalog and verified commerce tools are still available only if the profile enables commerce. Existing confirmation and delivery state machines are unchanged. The default no-profile behavior preserves old tools, instructions and call limits.
- Removing a document requires unassigning it and saving first. Agent configuration uses encrypted versioned snapshots. Agent Studio is admin-only. Keep live delivery disabled until sandbox checks and provider/gateway validation are complete.

## Acceptance

1. Migrate a copy of the database; check /admin/agents for authenticated admin and deny restricted operator roles.
2. With no assignment, replay existing commerce fixtures and verify response/delivery behavior.
3. Create primary and specialist agents, assign WhatsApp and Instagram, verify direct response and authorized handoff, deny unknown targets, cycles and calls beyond shared budget.
4. Upload documents, assign one to one agent, verify relevant excerpts/source citations and no retrieval from unassigned documents; delete only after unassignment.
5. Run go test ./..., go vet ./..., npm run types:check, npm run build, and live sandbox checks using authorized test accounts before enabling production.
