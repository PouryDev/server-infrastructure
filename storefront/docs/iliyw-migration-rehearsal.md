# Iliyw production-data migration rehearsal

> The subsequent, explicitly authorized production cutover on 2026-11-24 is recorded in [iliyw-production-cutover.md](iliyw-production-cutover.md). This document describes the earlier local rehearsal.

The read-only source snapshot was taken on **2026-11-24 at 00:57:49 Asia/Tehran**.
Only the local `http://iliywstore.localhost` instance was replaced. No production
application, database, deployment, gateway setting or service was changed.

## Verified data

| Item | Verified count |
| --- | ---: |
| Source MariaDB tables, including schema | 29 |
| Users with byte-identical source password hashes | 610 |
| Login aliases | 780 |
| Products / published products | 98 / 74 |
| Products with dynamic selectable attributes | 41 |
| Sellable combinations / additional historical variants | 199 / 2 |
| Orders / order lines | 241 / 251 |
| Paid / historical unpaid orders | 235 / 6 |
| Saved addresses | 313 |
| Archived source invoices / transactions | 779 / 779 |
| Preserved local articles | 6 |
| Available registered media files | 119 |
| Sitemap URLs checked | 103 |
| Old published-product redirects checked | 61 |

Every user hash and alias, product identity, combination price and stock, order
amount, item quantity, status, payment reference, address and source timestamp was
compared with the prepared snapshot. Source amounts in tomans are converted using
exact decimal arithmetic to integer IRR. Missing-size combinations remain distinct;
no legacy variant inventory is merged. Source users with non-mobile identifiers
retain their original login aliases.

The full SQL dump, original files, source environment and APP_KEY are kept privately. Business
records are also retained in the destination's legacy archive. Cache entries,
sessions, password-reset records, personal access tokens, queues and migration
bookkeeping are excluded from application data. Source payment secrets are encrypted
with the destination STORE_SECRET and are not copied into plaintext legacy JSON.
The inactive, unsupported card-to-card configuration is retained in the private
source archive; it is not advertised as an available checkout adapter.

The source was exported inside a consistent read-only InnoDB transaction. Files
were streamed from the existing server containers without running migrations,
maintenance mode, deployment or configuration writes there. The export command is
`scripts/storefront-snapshot-iliyw.php`; its stdout must go directly to a private
file, since it includes customer data and keys. Preparation and synthetic conversion
tests are in `scripts/storefront-import-iliyw.py` and
`scripts/test_storefront_import_iliyw.py`.

## Local runtime and recovery

The local runtime uses `STORE_DEMO=false`, `STORE_AUTH_MOCK=false` and the local
origin and infrastructure credentials. Production service URLs and the Laravel
APP_KEY are not substituted for the new Go application's origin or STORE_SECRET.
A restored destination database must retain its original STORE_SECRET to decrypt
settings, or be imported again with the new target key. The Laravel APP_KEY is
a separate key and does not replace STORE_SECRET.

Real supported gateway credentials were migrated, with all gateways disabled for
this local rehearsal. No payment request, callback replay or SMS was sent.

The local dark theme, custom slider artwork, Enamad markup, social links,
collections, return policy and six articles were carried forward. Source delivery
fees and business data were refreshed. Old unpaid orders retain their history and
are excluded from the new stock-expiry worker.

The import was validated in an isolated PostgreSQL schema through shared PgBouncer,
then promoted locally in an atomic schema swap while the local API was stopped.
The original local schema remains available for rollback. Catalog revisions were
advanced before restarting so the previous Redis cache cannot hide migrated data.

Private backups and machine-readable reports are outside the checkout at:

`/home/admin1/infra-local/migrations/iliywstore-rehearsal-20261124/`

This directory contains `snapshot-manifest.json`, `source-mariadb.sql`, source
archives, `local-before.dump`, local configuration and upload backups,
`schema-plan.json`, `rollback-local.sql`, `reconciliation.json` and
`http-verification.json`. Do not commit or publish this directory. A local rollback
requires stopping the local API, applying `rollback-local.sql` through its local
PgBouncer connection, restoring the backed-up local configuration and image, and
restarting the local API. The private backup schema is intentionally retained.

## Before an explicitly authorized production cutover

This rehearsal is a snapshot, not continuous replication. After deployment is
explicitly requested, take another current backup, account for orders and payments
created since the rehearsal, and coordinate the final checkout pause and outstanding
legacy callbacks before the final import. Confirm the six historical unpaid orders
and any newly pending provider transactions rather than replaying charges. Set the
real HTTPS STORE_ORIGIN and provider callback URLs on the approved production
target, validate the destination reconciliation and health, then enable the desired
live gateways. Keep the old application and data available for recovery. No part
of that production cutover has been executed by this rehearsal.
