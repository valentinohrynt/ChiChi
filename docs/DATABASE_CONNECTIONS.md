# Database connections

The application database remains configured through DATABASE_URL, with SQLite as the default. The admin Database connections screen reports a real SELECT 1 and elapsed time. An external connection probe does not migrate or switch the internal store. Preserve APP_KEY, database and pending-work states; do not hot-switch a running server or worker to an empty database.

Business sources support MySQL/MariaDB, TiDB-compatible MySQL, PostgreSQL and an existing SQLite file under storage/imports. Create a least-privilege account granted SELECT on approved public catalog views only. Remote database connections require verified TLS; PostgreSQL verify-full may require trusted CA configuration. No raw SQL entry, table writes, customer-private lookups, or AI-generated SQL. Drivers still require real-server verification. Oracle, SQL Server and REST sources are future work.

1. Add source ID and connection details, Test & save. Passwords are encrypted using APP_KEY. The application never returns the stored password to the browser.
2. Discover views and column types. Map SKU and name; optional category, description, exact decimal price (major units), integer stock, currency and kind (product/service). Approve only public fields and enable synchronization.
3. Sync now or configure 5–1440 minute interval (0 manual). The catalog queue is separate from the chatbot queue. Run chichi start to supervise both.
4. Successful complete snapshots update only the source's own SKUs and unpublish missing source records. A manual or other source SKU conflict aborts the transaction. Empty/oversize/invalid snapshots fail rather than unpublish an entire catalog accidentally. Editing a source revokes its published records until another successful sync. Failed sync status indicates prior catalog data may be stale; verify before live use.

Maximum 32 sources, 200 discoverable views/columns, 20,000 rows and bounded snapshot size. SQL statements use discovered, validated identifiers and read-only transactions. Admin should grant read-only credentials at the database itself; the transaction mode is additional protection, not a substitute for grants. No live customer data is used for CI. Internal switching/migration and private per-customer policies remain unfinished.

Disable a source from its list without reconnecting to the external server. It revokes publication of that source's records; this is available even when credentials expire or the server is unreachable, provided no sync is queued/running.

## REST snapshots

Set driver to HTTPS REST API and enter a fixed HTTPS endpoint (no embedded credentials, query or redirects). Optional bearer token is stored encrypted. GET must return a complete snapshot: `{"complete":true,"items":[{"sku":"A1","name":"Item","price":"1000.00"}]}`. Discover the items view and map scalar fields. Partial pages, empty snapshots and oversized responses are rejected. No arbitrary HTTP methods.

## Oracle and SQL Server

Oracle 12c+ via pure-Go go-ora (TCPS, certificate verification, explicit SET TRANSACTION READ ONLY) and SQL Server via go-mssqldb (verified TLS, permission checks, restricted SELECT-only database account). SQL Server does not support a read-only BeginTx option; permission checks are not a proof that every server permission is safe. Both require real-server validation. Use exact schema case (usually uppercase for Oracle, dbo for SQL Server). The initial connector does not reproduce vendor-specific business price functions; expose an approved view containing the already calculated price.

## Photo references and private status

Map an image column to a local basename under storage/imports/images/SOURCE_ID, or a fixed HTTPS public image origin. Use Sync images after catalog sync; each job processes up to ten missing images. References are validated, downloads do not follow redirects or access private addresses, and changing a reference invalidates the old image hash. The worker validates image data before storage. A failed image import can be retried manually.

A private SQL source may expose only an approved reference/status pair. Select Customer status (private), pin gateway ID, channel and account, and map identity, reference and status columns. It is excluded from public catalog and scheduled sync. Lookup binds the exact signed sender, does not accept model-provided identity, requires the reference in the current message and rejects ambiguous or cross-owner matches. Private results are rendered directly, not returned to the LLM, and excluded from future AI history and quote context. Revisions are checked before delivery. A WhatsApp LID is not guessed as a phone number. Use this only for data approved for release to verified gateway identities; it is not a replacement for stronger business authentication when sensitive account data is involved.

## Internal database wizard and offline SQLite relocation

The wizard probes a candidate MySQL/MariaDB/TiDB/Postgres target with verified TLS and SELECT 1; this does not change the active connection or prove write access. SQLite destinations are validated by filename. For a file-backed SQLite source, stop HTTP, both workers and scheduler, disconnect incoming webhooks, set CHICHI_GO_LIVE=false, then run `chichi chichi:database-relocate --file chichi-new.sqlite --offline-confirmed`. The command refuses unresolved queue/delivery states, uses VACUUM INTO, verifies integrity and selected table row counts, and writes a separate .env.next with the existing APP_KEY and new relative DATABASE_URL. It does not activate the copy or delete anything. Keep the original DB and .env; activate only while all original processes remain stopped. Cross-engine transfer is not automated; do not switch to an empty target. The operator confirmation is not a process detector.
