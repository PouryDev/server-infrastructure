# Jemeh production cutover — 2026-11-24

The independent **jemeh shop** storefront is live at https://jemehshop.ir.
Manager deployment job `GHJCW2Z4H6AS` succeeded, using
`manager-shipped/jemehshop:be41518e49460c13f93c3827`.

The final consistent source export was taken at 10:27:01 UTC. Every source
table matched the earlier local snapshot, and all 179 original source media
files still matched their archived copies. The destination contains 123 users,
137 products (63 active), 48 paid orders with 53 lines, 48 saved addresses,
82 registered media files and 827 archived business records. Its 17 business
tables matched the prepared production rows both before and after startup.
Password hashes and existing local Argon2id upgrades were preserved.
Runtime sessions, OTPs, rate limits, local analytics and local audit data were
excluded from the production database copy.

The saved Jemeh template, original palette/logo, current account/navigation UI,
corrected banner destinations and Enamad/social links were retained. The original
active Zibal gateway was enabled on the production copy with its real encrypted
credentials; local gateway activation was unchanged. The legacy Telegram bot
and owner group were carried over into encrypted notification settings. The
old custom Bot API proxy was replaced by the application's existing fixed
Telegram endpoint through the shared infrastructure VPN.

- Application: `/srv/apps/jemehshop/compose.yaml`.
- Persistent media: `/srv/data/apps/jemehshop/uploads/` (uid/gid 65532).
- Infrastructure: `/srv/infra` on `root@185.105.239.9`.
- Canonical origin: `https://jemehshop.ir`; TLS terminates at the CDN.

The old Jemeh containers were already down. Only the old database was temporarily
started to take a fresh read-only export, after a stopped-volume backup. It was
then brought down again with `docker compose down`, without `--volumes`.
`/var/www/jemeh-shop`, `jemeh-shop_db_data`, `jemeh-shop_storage_data`, the old
images and configuration files were preserved.

The shared edge now publishes HTTP on host ports **80 and 8088**. Port 80 serves
Jemeh's existing CDN origin; 8088 retains Iliyw's existing CDN origin. Only the
shared nginx service was recreated for this binding change. The previous edge
Compose is backed up at
`/root/storefront-message-deploy-20261124/infra-compose-before-http80.json`.
No DNS or CDN-account settings were changed. Preserve both bindings during
future infrastructure rollouts unless the CDN origins are intentionally updated.

Private source snapshots, the stopped MariaDB volume backup, prepared PostgreSQL
dump, media archive, checksums and restoration evidence remain under
`/root/jemehshop-cutover-20261124/` on the server and
`/home/admin1/infra-local/migrations/dual-store-deploy-20261124/` locally.

For rollback, first reconcile any new production writes and stop the new Jemeh
application. Restore the previous edge configuration to free port 80, retaining
Iliyw's port 8088, before bringing up the legacy Compose if needed. Never run
both Jemeh applications for live writes at the same time, and never remove the
legacy named volumes as part of rollback.
