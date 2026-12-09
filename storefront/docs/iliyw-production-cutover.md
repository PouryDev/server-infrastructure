# Iliyw production cutover — 2026-11-24

The new Storefront was deployed successfully through `http://manager.localhost/`, using the server-infra workflow. Manager job: `KZ3VZDR3PUNZ` (succeeded). Source image: `iliywstore-api:iliyw-iran-locations-20261124-v1`; destination image: `manager-shipped/iliywstore:b5836f148e1d0f57e2b1cb79`.

## Destination

- SSH host: `root@185.105.239.9`.
- Shared infrastructure: `/srv/infra`.
- Active project: `/srv/apps/iliywstore/compose.yaml`.
- Persistent media: `/srv/data/apps/iliywstore/uploads`.
- Canonical origin: `https://iliywstore.ir`.
- CDN origin: **HTTP `185.105.239.9:8088`**, with host `iliywstore.ir`.
- TLS terminates at the CDN. The shared nginx container listens on port 80 internally and is published on host port **8088**. Host port 80 belongs to another project and was left unchanged.
- DNS/CDN records were not modified. Public traffic must be directed to the origin above by the owner.

## Data verification

The initial fresh consistent read-only source export was taken at 07:34:49 UTC (11:04:49 Asia/Tehran). A final export at 07:46:04 UTC (11:16:04 Asia/Tehran) confirmed that all 20 source business tables remained unchanged. The old app was already in maintenance mode.

Compared with the earlier rehearsal, two users and one invoice/transaction pair were added to the local database. Existing local branding, theme, slider artwork, SEO articles, gateway configuration and other store settings were preserved.

| Data | Verified |
| --- | ---: |
| Users | 612 |
| Original password hashes retained byte-for-byte | 611 |
| Existing Argon2id upgrade preserved | 1 |
| Login aliases | 782 |
| Products / active products | 98 / 74 |
| Sellable + historical variants | 199 + 2 |
| Orders / paid orders | 241 / 235 |
| Order lines | 251 |
| Saved addresses | 313 |
| Archived invoices / transactions | 780 / 780 |
| Articles | 6 |
| Registered media | 119 |

The destination's **17 business tables matched the local rows exactly**, using deterministic JSON row checksums, both before and after the application started. All **119 media files matched byte-for-byte**, and all were also verified through the public HTTP origin. Source runtime sessions, OTPs and rate limits were not carried into production. No charge, callback replay or SMS was sent as part of validation. Zibal's existing enabled setting was preserved.

## Deployment and HTTP checks

Both services were deployed by Manager: the migration service exited successfully and the API became healthy. The API runs as uid/gid 65532, with a read-only root, resource limits, no host-published application ports and a persistent media bind mount, using shared PostgreSQL through PgBouncer and the project's shared infrastructure credentials.

Health, readiness, home, shop, categories, blog, account, checkout, public catalog, session and robots endpoints returned HTTP 200 through the real origin and host header. Eight embedded frontend assets matched the local source exactly. All 103 sitemap URLs returned HTTP 200 and use canonical HTTPS URLs: 23 pages, 74 products and 6 articles. All Go tests and 188 frontend tests passed.

## Old application and recovery

Only `docker compose down` was run in `/var/www/iliyw-store`. No `--volumes`, cleanup, prune or deletion of its files/data was performed. The original project directory, compose file and named MariaDB volume `iliyw-store_db_data` remain intact. The original maintenance state was retained.

Private backups and machine-readable evidence are outside the checkout:

- Local: `/home/admin1/infra-local/migrations/iliywstore-cutover-20261124/`.
- Server: `/root/iliywstore-cutover-20261124/`.

These include the consistent source SQL/JSON snapshots, original uploads, old compose/env/container metadata, the new PostgreSQL dump, media archives, checksums and validation reports. Files containing keys or customer data must remain private and must not be committed.

For a deliberate rollback, inspect the latest writes in the new application first, stop it without removing data, bring the original project back with `cd /var/www/iliyw-store && docker compose up -d`, and restore the previous CDN origin. The old application remains in maintenance until the owner chooses to remove that state. Never run both stores for live writes simultaneously.
