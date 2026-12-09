# Messenger connection test — production rollout

The administrator integrations page now offers **ارسال پیام تست**. It sends a
distinct diagnostic message using the store's saved Telegram or Bale connection.
Unsaved routing/token changes must be saved first. A stored connection can be
tested while automatic order notifications are disabled. The API requires an
administrator session and CSRF token and permits three tests per minute per
store. It accepts no custom destination, token, or message body.

Tests are sent once outside the payment outbox. Success requires a messenger
acknowledgement with a message ID. Provider errors are classified without
exposing tokens; tests neither create orders nor change paid-order notification
counts. Telegram continues to use the shared VPN, while Bale uses direct egress.

Both stores were deployed through Manager on 2026-11-24:

| Store | Origin | Manager job | Destination image |
| --- | --- | --- | --- |
| Iliyw | https://iliywstore.ir | `IQFHOALJBRFG` | `manager-shipped/iliywstore:be41518e49460c13f93c3827` |
| Jemeh | https://jemehshop.ir | `GHJCW2Z4H6AS` | `manager-shipped/jemehshop:be41518e49460c13f93c3827` |

Source images use immutable tag `storefront-test-message-20261124-v1`.
Both jobs succeeded and both APIs are healthy, run as uid/gid 65532 with read-only
root filesystems, and use their own shared PostgreSQL/PgBouncer credentials.
Existing Iliyw production data and configuration were retained; a database
backup was taken before its upgrade. No local database replaced Iliyw production.

Validation passed: all Go tests, vet/format checks, real PostgreSQL integration
tests and 202 frontend tests. Browser QA confirmed the button and saved-connection
state in both local admin panels, using temporary local accounts that were then
removed. Provider sends and failure paths were tested with fake transports;
no real bot message, payment, SMS or test order was sent during rollout QA.

All 74 active Iliyw product pages and 63 active Jemeh product pages, both stores'
two active banners, and six core/health routes per store returned HTTP 200 over
their real HTTPS domains (153 routes total). Origin assets match the tested
source byte-for-byte. The public CDN reformats some styles; delivered feature
markers and Jemeh's hydrated public layout were checked independently.
Anonymous access to administrator settings, notification status and test-send
endpoints returns 401. Sitemap origins use each store's canonical HTTPS domain.

Private backups, prepared bundles and machine-readable verification reports are
under `/home/admin1/infra-local/migrations/dual-store-deploy-20261124/`.
Iliyw's server backup is under `/root/storefront-message-deploy-20261124/`.
Jemeh's initial production migration is recorded in
[jemehshop-production-cutover.md](jemehshop-production-cutover.md).
