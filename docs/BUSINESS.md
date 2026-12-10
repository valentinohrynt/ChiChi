# Business catalog and knowledge

[Documentation index](README.md)

ChiChi operates on business-approved, published data, not an unrestricted external SQL connection. Each installation has one public business profile shared by its gateway connections. Configure company name, description and assistant name in .env. Avoid putting internal notes, personal data or credentials in the public profile.

## Import

Copy examples/business.json to a private working file, replace sample entries, and use:
```bash
chichi chichi:import --file storage/app/private/business.json
```
The command validates the JSON then upserts within one database transaction by SKU for offerings and slug for knowledge. Omitted rows are not deleted. Set published=false for entries that should no longer be visible. Reimport the full desired values for each entry; omitted optional columns may retain their prior value on update. Use explicit null to clear nullable price, description and stock.

Example for a repair shop:
```json
{
  "offerings": [
    {"sku":"PART-001","kind":"product","name":"Air filter","category":"Parts","description":"Compatible models must be confirmed.","price":75000,"currency":"IDR","stock":12,"published":true},
    {"sku":"SERV-001","kind":"service","name":"General inspection","category":"Services","description":"Contact staff to schedule.","price":null,"currency":"IDR","stock":null,"published":true}
  ],
  "knowledge": [
    {"slug":"hours","title":"Opening hours","body":"Monday to Saturday, 08:00–17:00.","published":true},
    {"slug":"booking","title":"Booking policy","body":"Contact our staff to request a schedule. A request is not a confirmed appointment.","published":true}
  ]
}
```

All examples are fictional. Publish only verified information relevant to your own business.

| Field | Rules |
| --- | --- |
| sku | unique, string up to 100 characters; preserve leading zeros |
| kind | product or service |
| name / category | required, up to 255 characters |
| description | nullable, up to 2,000 characters |
| price | nullable, nonnegative decimal, max 999999999999; null = quote needed, not free |
| currency | uppercase three-letter currency code |
| stock | nullable nonnegative integer; null = unknown/not applicable, 0 = zero known stock |
| published | boolean; false excludes entry from AI lookup |
| slug | unique knowledge key, up to 100 characters |
| title / body | knowledge title up to 255, body up to 3,000 |

## Tool selection

The model selects semantic capabilities, while Go validates all arguments. Available tools include welcome_customer, catalog_overview, search_offerings, filter_offerings, count_offerings, get_offering_details, get_knowledge, respond and finish. Optional features add find_similar_offerings and prepare_business_request. Keyword search is a bound SQL LIKE query; structured filters use fixed allowlisted columns and typed price bounds. Exact SKUs are public identifiers. Price sorting/filtering requires a currency; no cross-currency conversion. Count means matching catalog entries, not total stock units. Pagination uses offsets of five, with a bounded maximum; it is not a snapshot across changing stock. Results are server-rendered from published records, and finish selects only IDs returned during the current turn. General free-form model replies are not guaranteed grounded business facts.

For efficient QA, use distinct categories, normalized SKU values, a complete FAQ, and a sandbox scenario suite: opening, budget filter, product details, unavailable stock, unknown policy, continuation, reply to an earlier message, and attempted access to unpublished data.

## Integration with POS or ERP

The application catalog is the canonical local snapshot used by the agent. Use [external catalog adapters and indexing](CATALOG.md) to import approved records from a fixed HTTP endpoint or a curated SELECT-only database table/view. Each external source owns its SKU records; edit source-managed facts at the source. Manual records can be created/edited or hidden at /admin/catalog. Use /admin/knowledge to create, edit or unpublish knowledge. [Business request workflows](REQUESTS.md) describe checkout, booking and quotation. ChiChi never assumes payment, available booking slots or stock allocation merely from a request review.
