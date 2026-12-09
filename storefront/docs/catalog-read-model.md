# Automatic collections and catalog reads

Products accept up to 50 normalized tags. Collection `mode` defaults to `manual`
for existing stores. An `automatic` collection has a bounded rule:

```json
{"mode":"automatic","rule":{"categories":["لباس مردانه"],"tags":["زمستان"],"match":"all"}}
```

Within categories, any selected category matches. `all` requires that category
group and every selected tag; `any` accepts the category group or any tag. An
automatic collection always requires an active product with a current, sellable
variant whose stock is positive. This condition is outside the rule's OR.
Whitespace and common Persian/Arabic keyboard differences are normalized.

Migration `20261123000002_catalog_read_model.sql` backfills public product-card,
collection, membership and configuration projections. PostgreSQL triggers update
them in the same transaction as product, variant, reservation/release or settings
changes, including direct SQL writes. Removed historical variants are excluded.
Changing branding does not rebuild collection membership. A changed product only
recalculates its own memberships. Changing a collection rule rebuilds that rule.
Catalog writes take one consistent transaction lock before source row locks;
this serializes projection mutations within an instance's database and avoids
product/variant/settings lock inversions. Paid-sales ranking is projected by day;
order transitions update it and the existing worker ages its 90-day window daily.
Migration `20261123000003_catalog_color_names.sql` indexes both color names and
hex values; display facets retain Persian color names and original size casing.

Public reads use these projections and a versioned Redis cache with the instance's
`REDIS_URL` and `REDIS_KEY_PREFIX`. Credentials never enter public projections or
cache values. Cache keys have TTLs/jitter, loads coalesce across requests and
instances, and Redis failure falls back to indexed PostgreSQL projections.
Large bounded documents use compression and chunks no larger than 64 KiB;
an evicted chunk causes a complete reload, never a partial catalog response.
Redis is disposable; checkout always validates price and stock in PostgreSQL.

The durable outbox coalesces committed changes into a monotonically increasing
generation. A successful application transaction wakes the worker immediately;
there is no frequent database polling. Startup and a 60–66 second recovery sweep
recover a crash between commit and wake or a direct SQL change. Claims use leases
and `SKIP LOCKED`; acknowledging an older generation cannot discard a new change.
No `LISTEN/NOTIFY` or session lock is used through PgBouncer.

Automatic summaries/pages and availability-filtered pages additionally make one
batched check of current public cards/revision. This catches depleted stock and
newly eligible members before an asynchronous invalidation arrives. A warm
ordinary catalog/config read uses Redis without loading shop settings, the full
catalog or product/variant joins. Strict availability reads still perform that
one PostgreSQL check; the system does not claim zero database reads.

The storefront uses `/api/catalog` and `/api/collections/{slug}` for bounded
server-side filtering and pagination. `/api/storefront` includes collection counts
and six-card previews in one batch. Cart/wishlist hydration uses
`/api/products?ids=...` (at most 100 IDs), with current price/stock loaded in two
batch queries. Seller endpoints include `/api/seller/catalog/facets` and
`POST /api/seller/collections/preview`; preview does not persist settings and
respects role/module restrictions.

Validation includes domain rules, HTTP boundaries, cache-hit source counters,
concurrent cache misses, Redis failure/recovery, durable outbox recovery and real
shared PostgreSQL/PgBouncer and Redis integration tests. Run
`make storefront-check`, `make storefront-integration`, and
`node --test storefront/internal/adapter/web/tests/*.test.cjs`.
