# jemeh shop — local preview

> Subsequently deployed with explicit authorization on 2026-11-24; see
> [production cutover](jemehshop-production-cutover.md). The notes below describe
> the original local preview and its validation.

URL: http://jemehshop.localhost

The independent public template is named **jemeh shop**, persisted as
`theme.template = "jemeh-shop"`. It uses Jemeh's cherry/burgundy palette
(`#bf224a`, pink accent `#fb7185`), original logo, photographs and Vazirmatn.
Its mobile home, floating navigation, editorial sections and motion are separate
from the classic storefront. Seller/admin routes retain the existing light UI.
Motion pauses in hidden tabs and follows `prefers-reduced-motion`.

The read-only source snapshot was exported on 2026-11-24 at 08:53:49 UTC.
The local database contains 123 users, 137 products (63 active), 48 paid orders
with 53 lines, 48 saved addresses and 3 campaign/discount records. All original
password hashes, prices and stock were preserved. Two low-priced inactive
drafts remain inactive; publication still requires valid selling prices in both
application validation and database constraints.

82 referenced media files were imported and verified byte-for-byte over HTTP.
The source upload archive retains all 179 original files. Products without source
photos retain the source store's placeholder. The inactive pants category stays
hidden, along with its generated collection. Expired promotions do not appear
as current offers. The original Enamad code and Jemeh social links are retained.

The full SQL snapshot, original media and normalized document are private under
`/home/admin1/infra-local/migrations/jemehshop-local-20261124/` (directory mode
0700). No customer records, source secrets or gateway credentials belong in Git.
827 business records are also retained in `shop_legacy_records`; runtime caches,
jobs, tokens and sessions are deliberately not reused. Local gateway settings
retain encrypted real credentials but remain disabled. No payment or SMS was
sent during QA, and no test order was created.

The local instance uses the existing shared PostgreSQL via PgBouncer, Redis,
edge and telemetry services. Its configuration is under
`/home/admin1/infra-local/apps/jemehshop/`, and uploads under
`/home/admin1/infra-local/data/apps/jemehshop/uploads/`. Initial generated owner
and admin bootstrap credentials were removed after importing source users.

Validation: 199 frontend tests, all Go unit/HTTP tests, and real PostgreSQL
integration tests passed. All 63 active product pages and 14 other public,
protected and health routes returned HTTP 200. Browser QA covered 320px and
390px mobile layouts and 1440px desktop, bidirectional hero dragging, category
browsing, search, guest cart, wishlist and login presentation. Guest cart/wishlist
changes were cleared after QA.

This work is local only. The Jemeh production application, containers, database,
DNS and deployment configuration were not changed. A later deployment requires
a fresh source reconciliation; this preview is a dated snapshot, not live sync.

The public account has a Jemeh-specific guest view, identity header, order
summary, quick actions and matching settings/subpage cards. Public icons use an
independent rounded SVG set. The mobile bottom bar keeps a single persistent
indicator that translates between destinations; reduced-motion users receive
instant state changes. The former introductory slogan section is removed from
both initial HTML and the hydrated home page.

Both active legacy hero banners originally referenced inactive products. Their
local destinations now show the related active Gothic and lion/sun selections
through search. Product activation and inventory remain unchanged. The importer
keeps active product destinations and sends archived/missing targets to a valid
related search, active category, or catalog. Six converter tests cover this, and
both active banner click paths were verified in the browser.
