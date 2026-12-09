# External catalog and visual search

[Documentation index](README.md) · [Business schema](BUSINESS.md)

All integrations are optional. Use the manual catalog if your business does not need external sources or vector search. External sources import into ChiChi's own database; the LLM never receives credentials or arbitrary SQL. Current price and stock mean the most recently synced approved snapshot, not a real-time guarantee.

## 1. HTTP catalog adapter

Configure an authenticated, trusted endpoint which returns the approved catalog schema:
```json
{
  "complete": true,
  "offerings": [
    {"sku":"ERP-001","kind":"product","name":"Air filter","category":"Parts","description":"Approved description","price":75000,"currency":"IDR","stock":10,"published":true}
  ]
}
```
In ChiChi .env (single line, no real credentials in Git):
```dotenv
CHICHI_CATALOG_SOURCES='{"erp":{"enabled":true,"type":"http","url":"https://erp.example.com/api/public-catalog","token":"REPLACE","snapshot":true}}'
CHICHI_CATALOG_SYNC_ENABLED=false
```
The fixed URL is selected by the administrator, not the LLM or customer. ChiChi issues a GET with optional bearer authentication, no redirects, a 60-second timeout, a 16 MiB body cap and up to 20,000 rows. External feeds cannot modify knowledge or other sources' records. Use globally unique SKUs; conflicts fail the transaction. An authoritative snapshot requires complete=true and a nonempty validated offerings array; missing records owned by that source become unpublished, not deleted. For incremental feeds set snapshot=false; omissions do not affect existing records. No remote attachment URLs are downloaded. Only approved facts belong in this feed.

## 2. External database adapter

Use a separate SELECT-only database user on a curated table/view; grant no INSERT/UPDATE/DELETE, DDL, administrative access or access to private customer tables. MySQL/TiDB and PostgreSQL configurations use the dedicated catalog_readonly connection. Oracle is not bundled; export it through a read-only HTTP adapter or add an explicitly tested driver/adapter. Example MySQL:
```dotenv
CATALOG_DB_DRIVER=mysql
CATALOG_DB_HOST=erp-db.internal
CATALOG_DB_PORT=3306
CATALOG_DB_DATABASE=erp
CATALOG_DB_USERNAME=chichi_reader
CATALOG_DB_PASSWORD="REPLACE"
CATALOG_DB_SSL_CA=/secure/ca.pem
CHICHI_CATALOG_SOURCES='{"erp":{"enabled":true,"type":"database","table":"public_catalog","snapshot":true,"columns":{"sku":"item_code","kind":"item_type","name":"title","category":"category_name","description":"public_description","price":"selling_price","currency":"currency_code","stock":"available_qty","published":"visible"}}}'
```
For PostgreSQL choose pgsql, port 5432, and CATALOG_DB_SSLMODE=require or a stricter deployment-appropriate TLS configuration. Multiple mapped tables can use the one configured read-only database connection. Column and table names must be simple SQL identifiers; arbitrary expressions, joins and SQL strings are rejected. For joins or transformed data, create a read-only view in the source system. Required aliases: sku, kind, name, category, price, currency, stock, published. Description is optional. Publication flags must be 0 or 1. Provide string-compatible SKU values to preserve leading zeroes. Curate the view to at most 20,000 rows. ChiChi blocks Artisan migrations/seeds/wipe on this connection, but real protection depends on database permissions.

## 3. Sync and verify

```bash
php artisan config:clear
php artisan chichi:catalog-sync erp --dry-run
php artisan chichi:catalog-sync erp
```
Dry run verifies fetch and row validation, not all database conflicts. Inspect /admin/catalog recent sync runs and compare SKU, currency, stock, visibility and price. To enable scheduled sync every 15 minutes set CHICHI_CATALOG_SYNC_ENABLED=true and restart scheduler. Multiple configured enabled sources run sequentially. Snapshot failures leave previously committed data intact. If a source stops updating, disable affected entries or take the business workflow offline until data is trustworthy. Do not use a stale snapshot to promise fulfillment. Manual records have no external owner; edit external facts at the source. Images can still be attached locally to imported entries.

## 4. Qdrant + Voyage multimodal retrieval

Run a private Qdrant instance or configure Qdrant Cloud. For a local sandbox, for example:
```bash
docker run -d --name chichi-qdrant -p 127.0.0.1:6333:6333 -v chichi-qdrant:/qdrant/storage qdrant/qdrant
```
Pin a tested image version for production. Do not expose unauthenticated Qdrant publicly. Obtain a Voyage API key from your authorized account and select a compatible 1024-dimensional multimodal model:
```dotenv
CHICHI_VECTOR_ENABLED=true
VOYAGE_API_KEY="REPLACE"
VOYAGE_MULTIMODAL_MODEL=voyage-multimodal-3
QDRANT_URL=http://127.0.0.1:6333
QDRANT_API_KEY=
QDRANT_COLLECTION=chichi_catalog
CHICHI_VECTOR_REVISION=1
CHICHI_VECTOR_MIN_SCORE=0.35
CHICHI_VECTOR_AUTO_INDEX=false
```
The model name is a configurable default; confirm availability and dimensionality with your Voyage account. The versioned Qdrant collection uses a hash of model, revision, dimension and prefix; size 1024, distance Cosine. Do not reuse the same prefix across independent businesses on a shared Qdrant instance. Embedding and storage provider costs are separate from the conversational AI. Private deployments must comply with consent and privacy requirements.

Attach operator-approved product photos via /admin/catalog or:
```bash
php artisan chichi:catalog-image ERP-001 /path/to/photo.jpg
php artisan chichi:vector-setup
php artisan chichi:vector-index --limit=100
```
Private JPEG/PNG/WebP images are content-addressed by SHA-256, up to 5 MiB and 16 megapixels. No arbitrary image URL retrieval. An offering with a photo gets an image embedding; without a photo it gets an embedding of SKU, name, category, kind and description. Indexing is incremental based on content fingerprint and model version. Each invocation attempts up to 100 changed rows. Re-run to continue; scheduled mode attempts up to 20 every ten minutes when CHICHI_VECTOR_AUTO_INDEX=true. Failed records are logged by internal offering ID; fix persistent failures. Unpublished/deleted points are removed in bounded cleanup batches; retrieval also checks current rows, point identity and fingerprint before returning any result. If Qdrant data is lost while the local ledger remains, change revision and rebuild a fresh collection, or force reindex for small catalogs. Old version collections are not automatically deleted.

For photo search, enable inbound_media on the GOWA connection and use a conversation model supporting image input and native tool calling. A validated customer image is sent to Voyage when the agent selects the similarity tool. Text similarity uses the same embedding space. Queries are bounded and return at most five revalidated published entries; score is similarity, not probability or proof of product identity. If the vector service fails, the agent can use ordinary catalog tools. Enable CHICHI_RECOMMENDATION_PHOTOS=true and outbound_photos=true for the selected gateway to send up to three approved matching photos after the confirmed text result. See [media operations](SOCIAL.md). GramRift also requires allow_experimental_media=true for outbound photos; its schema v2 inbound images can be enabled with inbound_media and allow_experimental_media. See [capability registry](CAPABILITIES.md).

## 5. Staging checks

Test unchanged indexing, changed description/image, unpublish, source SKU conflicts, incomplete feeds, model revision changes, wrong dimensions, Qdrant failures, unknown stock and one authorized GOWA photo. Automated tests use mocks and SQLite; real external services must be validated before enabling production.
