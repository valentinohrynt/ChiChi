# Advanced RAG, website knowledge and visual product search

These packages are integrated with the application behind opt-in flags while the legacy document and Voyage/Qdrant paths remain the default until sandbox acceptance. Flags default false: `CHICHI_ADVANCED_RAG_ENABLED`, `CHICHI_WEBSITE_KNOWLEDGE_ENABLED`, `CHICHI_VISUAL_HASH_SEARCH_ENABLED`, `CHICHI_LOCAL_VECTOR_ENABLED`, `CHICHI_VISUAL_RERANKING_ENABLED`.

## Advanced document RAG (`services/rag`)

- **Chunking**: heading-aware Markdown headings, paragraph packing, fenced code and tables preserved whole when below limit, page markers via form feed, configurable max/overlap, deterministic content hash/IDs, source location metadata (`heading_path`, `page`, `block_type`, source). Tables split by rows with repeated header only when oversized.
- **Metadata/ACL**: `MetadataFilter.Matches` enforces workspace first, then knowledge base/document/source/category/tags/language/status/created dates. Restricted chunks (non-empty ACL) are never returned without matching caller principals.
- **Hybrid retrieval**: BM25 lexical ranking and cosine semantic ranking fused with reciprocal rank fusion (`1/(60+rank)`), candidate limits, deterministic tie-breaks. Hybrid degrades to lexical if semantic retrieval is unavailable and marks `semantic_fallback`; semantic-only returns an error when unconfigured.
- **Reranking**: pluggable `Reranker`; conditional trigger by policy (`always`, minimum top score, minimum score gap). Built-in deterministic `OverlapReranker` is available for local use.
- **Query rewriting**: optional `QueryRewriter`; the production provider rewriter separates trusted instructions from bounded untrusted history/query via the shared tokenizer-aware context builder; `RewriteQuery` preserves numbers, currency codes, dates, SKU-like identifiers and quoted phrases. Any missing constraint or empty/oversized output keeps the original query and marks the rewrite unapplied.
- **Embeddings**: `EmbeddingMeta` (provider/model/revision/dimensions/task/preprocessing) + `EmbeddingProvider` registry. `ProviderEmbedder` adapts unified OpenAI-compatible/Gemini/etc. provider embeddings; `VoyageEmbedder` supports text embeddings. Vectors from incompatible metadata or dimensions are never mixed.
- **Website crawler**: exact HTTPS host allowlist, optional path prefixes, no localhost/private host targets, DNS pinning to validated public IPs on port 443, redirect revalidation, configurable max pages/depth/page bytes/timeout, robots.txt (fail-closed when unverifiable; can be explicitly disabled), content hash dedup, incremental changed/unchanged detection, removed URL detection, script/style stripped, no JavaScript execution. Output provides `SourceDocument` metadata.
- **Evaluation**: Recall@K, Precision@K, MRR, NDCG@K, citation correctness, approximate lexical groundedness, average latency.
- Tests: `services/rag/rag_test.go`.

### Integration remaining

### Production integration

- `services/knowledge` persists encrypted documents/chunks in additive tables (`chichi_rag_documents`, `chichi_rag_chunks`) and enforces workspace, metadata and ACL filters before retrieval. Legacy `chichi_agent_documents` tables remain the source for existing agents.
- `agent.SaveDocument` and `agent.DeleteDocument` mirror changes into the advanced index when advanced RAG is enabled; `BackfillAdvancedDocuments` and `/admin/retrieval` mirror existing legacy documents without deleting legacy data.
- Retrieval rollout is controlled by `CHICHI_ADVANCED_RAG_MODE=shadow` (default: compare and keep legacy results) or `primary` (use validated advanced results with legacy fallback). Comparison traces include source overlap, latency, rewrite/rerank/semantic-fallback flags and errors when `CHICHI_OPENTELEMETRY_ENABLED=true`.
- Website knowledge sources are managed at `/admin/retrieval` (save/sync/delete) with explicit host/path allowlists and SSRF protections; `chichi-knowledge-websites` schedule runs at most one due crawl per tick. Changed pages replace their chunks, unchanged pages are skipped, and removed pages are de-indexed.
- Embedding provider/model/dimensions/revision are configured through `CHICHI_EMBEDDING_*` or a registered unified provider; vectors with incompatible embedding metadata or dimensions are never mixed. Optional reranking and query rewriting are configured through `CHICHI_RAG_RERANK_ENABLED` and `CHICHI_RAG_REWRITE_ENABLED`.
- Existing legacy tables, encrypted vectors and indexes are not deleted by migration; rollback disables the advanced flags and keeps the legacy retrieval path.

## Visual product search (`services/vector`)

- **Preprocessing** (`PreprocessImage`): content-type and decoded-dimension checks before full decode, byte/pixel/dimension limits, EXIF orientation application, aspect-preserving normalization (default 512), white alpha composite, deterministic PNG normalization.
- **Hashes**: source SHA-256, normalized SHA-256, 64-bit DCT perceptual hash and difference hash; Hamming distance; perceptual similarity is never treated as proof of product identity.
- **Exact matching**: `AttachVisualImage` stores the validated original and writes source/normalized SHA and perceptual hashes to `chichi_offerings`; pipeline resolves exact hash candidates first and short-circuits paid embedding calls when `IncludeSimilar` is false.
- **Embedding cache** (`chichi_embedding_cache`): encrypted vectors keyed by workspace + normalized source hash + provider + model + revision + dimensions + preprocessing version + task; TTL and provider/model invalidation. Cache keys are workspace-isolated when written by the visual pipeline (legacy empty-workspace keys simply miss once).
- **VectorStore abstraction**: encrypted local SQL store (`chichi_local_vectors`) and Qdrant adapter (`QdrantStore`), querying only compatible embedding space and workspace/collection; local store scans bounded rows and ranks cosine.
- **Pipeline**: preprocessing → exact SHA → optional perceptual candidates → cached Voyage multimodal embedding → vector candidates → authoritative SQL lookup of published products → combined/rerank scoring → top K. Product price, stock, identity and publication status always come from SQL; unpublished records are filtered out even if a vector exists.
- Legacy `vector.Config.Search` and Qdrant schema/collection versioning are unchanged. `VoyageImageEmbedder` preserves multimodal provider behavior.
- Tests: `services/vector/vector_test.go`, `tests/feature/visual_search_test.go` (exact short-circuit, perceptual resize/JPEG variant, local encrypted vector store, DB embedding cache hit/invalidation, unpublished filtering).

### Integration remaining

### Production integration

- The agent `find_similar_offerings` image path and workflow `product_image_search` node use `SearchImageWithRollout` when `CHICHI_VISUAL_HASH_SEARCH_ENABLED=true`: shadow mode keeps legacy results and records comparisons (only using visual fallback when the legacy callback itself errors, preserving the existing supported fallback behavior); `primary` selects validated visual results with legacy fallback. The legacy Voyage/Qdrant path remains the default while the flag is off.
- Catalog image attachment (`AttachBytes`/`services/datasource` image jobs) records source/normalized SHA-256 and perceptual hashes when the visual flag is enabled. `chichi:vector-index` and `/admin/retrieval` index catalog images into the configured vector store using Voyage multimodal embeddings and the encrypted embedding cache.
- `VectorStore` supports the existing Qdrant adapter and an optional encrypted local store (`CHICHI_LOCAL_VECTOR_ENABLED=true`); cache keys include source hash, provider, model, revision, dimensions, preprocessing version and task type. `CHICHI_VISUAL_RERANKING_ENABLED=true` adds optional candidate reranking.
- Product price, stock, identity and publication status are always re-read from authoritative SQL rows; vector/perceptual similarity never overrides catalog data or marks unpublished products searchable.
- No live embedding-model benchmark (SigLIP/DINOv3/Marqo/Voyage) has been executed in Phase 3 or Phase 4; only deterministic local pipeline/retrieval tests and SQL-authoritative checks were run. Live benchmarks require authorized provider infrastructure.

