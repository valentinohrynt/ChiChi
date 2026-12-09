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
