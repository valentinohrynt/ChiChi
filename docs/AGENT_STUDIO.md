# Agent Studio (Laravel Go)

Open /admin/agents as root administrator after migrating. The legacy commerce assistant remains the default when no agent is assigned. All agents execute through Google ADK for Go; runtime selection is not configurable.

## Agent configuration

- Up to 32 profiles (aggregate encrypted configuration limited to 28 KB), with instructions, specialization, provider/model/key overrides, optional commerce tools and per-tool restrictions, document assignment, human escalation, and permitted agent handoffs.
- OpenAI, Gemini and OpenRouter. Keys remain encrypted and never appear in the rendered configuration; another provider cannot inherit the global provider key. Clear or rotate per-agent keys in the Studio.
- Select a default agent or per-gateway override. Save activates the revision. Restore up to ten historical configurations without restoring retired keys. A restore can be rejected if assigned documents or required provider credentials are missing.
- ADK-managed semantic handoffs occur before other tools, no repeated agent per turn, shared budget (default 5, configurable 2-8) and handoff depth (default 2, configurable 1-3). Existing deadline remains. Escalation holds the incoming row for operator handling. Optional sticky routing retains the final specialist from a successfully delivered AI response for 30 minutes within the same conversation and configuration revision. No parallel swarm. Legacy `runtime`/`default_runtime` values in saved or rollback configurations normalize to Google ADK; unknown values fail validation. Live execution traces (agent/model/tool/timing, no arguments or prompt text) are encrypted and displayed in the conversation view; erasure clears them.
- Playground runs saved configurations and keeps up to six synthetic turns in browser state, with agent/provider/model/tool timing trace. No outbound messaging, private lookup or transaction preparation. It invokes real providers and incurs usage.

## Built-in agent templates

A fresh installation seeds 14 editable starter profiles covering common chatbot roles (customer support, sales, lead qualification, product recommendation, booking, FAQ, follow-up, order status, retail, restaurant, hotel, clinic, education and professional services). They carry no credentials, documents, custom tools or delegations and remain drafts until saved; the legacy assistant stays the default until a default agent is selected. Their IDs (`template-<role>-assistant`) match the agent nodes in Workflow Studio starter templates, so publishing a workflow template works without extra ID mapping. If a profile is removed, it can be re-added from **Agent Studio → Start from a built-in template**; custom agents are added with **Add blank agent**. The selected agent's ID is shown for use in workflow `agent_id` fields, and Workflow Studio lists configured agents for reference.

## Document knowledge

- Upload text/Markdown/DOCX/text PDF or paste text. Up to 8 MiB raw and 512,000 UTF-8 bytes extracted; up to 100 documents and 8 per agent. Larger documents need splitting. Docker includes pdftotext; native hosts need Poppler on PATH. Scanned PDFs can use opt-in local OCR: CHICHI_DOCUMENT_OCR=true, Poppler and Tesseract with configured language data (CHICHI_OCR_LANGUAGE=eng or ind+eng). One OCR operation per process, 20 pages/90s, image scale capped; split larger scans. No extra permanent worker. Document text and vectors are encrypted with APP_KEY; titles remain metadata.
- Lexical mode is local; overlapping chunks of 900 runes, step 800, top 3 evidence results. Semantic and hybrid modes are optional and use the configured VOYAGE_API_KEY and VOYAGE_MULTIMODAL_MODEL; Qdrant is not required for document search. Indexing is explicit: each click indexes the next up to 32 missing chunks with up to 16 per external batch. Up to 640 chunks per document, with batched vector reads. Versioned vectors are stored locally and normalized; old model versions are ignored. The UI shows indexed chunk count for the current model and total chunks when available. Semantic retrieval searches indexed chunks only; complete indexing before use. Hybrid falls back to lexical retrieval if the embedding service is unavailable. Indexing sends approved text to Voyage; query text is also sent in semantic/hybrid modes.
- Each profile only retrieves its assigned documents. Source metadata is generated server-side; the answer synthesizes retrieved evidence and references, but factual entailment is not mathematically guaranteed. Remove document assignment before deleting; deletion clears encrypted chunks and vectors.
- Existing catalog/commerce confirmation and delivery state machines are unchanged.

## Verification

Run go test ./..., go vet ./..., npm run types:check, npm run build, migrate a backup, test legacy behavior, multi-provider/handoff, sandbox WhatsApp/Instagram, document indexing and playground with authorized credentials before enabling live operation.

CI additionally runs chichi:agent-smoke --confirm-disposable-db against a fresh sandbox database (no provider calls), verifying persisted settings, key redaction, document scoping, assigned-document deletion protection, stale revisions and rollback snapshots. Do not run this command against a real installation.

## Optional parallel advice
Enable on a non-commerce supervisor, assign at least two non-commerce delegates and set global call limit to 6–8. The supervisor may consult exactly two advisors concurrently with two calls each, then return their evidence. Advisors have no custom tools, private lookups, mutations, media, recursive handoffs, or independent delivery. The default serial path is unchanged. This is bounded advisory fan-out, not an unrestricted agent swarm.
