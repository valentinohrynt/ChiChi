# Laravel Go migration acceptance

PHP main at 7b7f8511f4a53ca2331e3a83241da525ee1614ac remains the feature reference. Go lives in go-app on refactor/laravel-go, using the official framework, not Goravel.

- [x] Official framework starter, SQLite default, branded Inertia/React preview.
- [x] Initial HMAC verification, text normalization contracts, account/profile and sender checks, scoped dedupe keys and unit test source.
- [ ] CI green and updated Go checksums; cross-platform builds.
- [ ] Transactional inbox and durable queue with atomic dedupe, lease/recovery and no blind retry of ambiguous sends.
- [ ] GOWA/GramRift/generic adapters, receipts, media, quotes, edits/deletions, capability registry.
- [ ] OpenAI Responses, Gemini, OpenRouter, typed tools and bounded agent loop.
- [ ] Catalog, knowledge, external sync, Voyage/Qdrant indexing, image retrieval and recommendation media.
- [ ] Conversation memory, batching, summary, human takeover, transaction confirmation and audit.
- [ ] Auth/RBAC, configuration UI, inbox, analytics, retention, generic social operations.
- [ ] Data export/import with encryption compatibility review; do not share live database, APP_KEY, queue tables or migration tables.
- [ ] Database parity across SQLite/Postgres/MySQL/TiDB, smoke and acceptance tests.
- [ ] Portable binary packaging with embedded frontend and integrated worker/scheduler, Docker, documentation and release candidate.

Native Instagram publishing/comment-to-DM still depend on actual upstream contracts. Live external acceptance needs separately authorized test accounts. Never fabricate capabilities.
