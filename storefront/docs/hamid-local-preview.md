# حمید دیاموند — local boutique

URL: http://hamid.localhost

Women-only boutique using the independent `hamid-diamond` / Diamond Atelier presentation. Its identity combines a centered editorial wordmark, a faceted gemstone mark, original geometric SVG glyphs, angular photo frames and a forest-green signature dock.

The mobile navigation has five destinations: boutique, collections, central Diamond home, basket and account. A raised gemstone is the home control; the other destinations use an original hanger, fabric swatches, shopping bag and portrait glyph. Current destination, focus and the real basket count survive navigation and updates.

The homepage uses an asymmetric two-photo cover, typographic category links, four selected products, a magazine-style lookbook and the rest of the catalog. Dedicated product card markup shows concise titles, brand, authoritative variant prices, saved-product controls and faceted sale tags. Header, footer, product/account controls and public iconography use the Atelier presentation. The private management interface keeps its existing behavior.

## Local test access

- Seller: `09120000301` at http://hamid.localhost/seller
- Admin: `09120000302` at http://hamid.localhost/admin
- Any other test phone creates a customer. The local OTP appears in the login UI; no SMS is sent.
- Coupon: `HAMID10`, first purchase, 10%, maximum 200,000 toman, minimum basket 500,000 toman.
- Finish a sample purchase with **پرداخت آزمایشی — بدون برداشت وجه**.

The explicit local-only `demoCatalog:"hamid"` fixture contains 12 womenswear products, 48 size/color variants, eight womenswear categories and four automatic collections. One XL option is unavailable to demonstrate per-size stock. Product descriptions mark prices, sizes and inventory as examples. Merchant edits, inventory and settings survive restarts. Information pages explain the local purchase flow.

Enabled modules: discounts, wishlist, analytics and collections. Images are bundled locally; the storefront does not depend on Banimode being online. Real contact details, SMS delivery, support integrations and payment providers must be configured separately before any real store launch.

## Runtime

Private configuration and compose: `/home/admin1/infra-local/apps/hamid/`.
Uploads: `/home/admin1/infra-local/data/apps/hamid/uploads/`.
Image: `hamid-api:hamid-6ebc45ee25-20261129-v8`.

Uses the shared PgBouncer/PostgreSQL, Redis ACL, RabbitMQ vhost, nginx and telemetry. Runs as uid 65532, with resource limits, a read-only filesystem, health checks and an automatic restart policy.

To provision another isolated local demo, build a new immutable storefront image and pass `name`, `domain`, `title`, distinct local `ownerPhone`/`adminPhone`, `demo:true`, `demoCatalog:"hamid"`, `image`, and the desired module list as JSON on stdin to `make storefront-create`.

## Asset sources

The five existing womenswear reference products reuse the locally bundled images documented in [reference-assets.md](reference-assets.md).
Additional public catalog images were collected from https://www.banimode.com/ on 2026-11-29:

- Skirt 530171: `/3791600-large_default/530171.jpg`, `/3791612-large_default/530171.jpg`
- Tee 454702: `/3105073-large_default/454702.jpg`, `/3105070-large_default/454702.jpg`
- Blouse 525842: `/3752444-large_default/525842.jpg`, `/3752879-large_default/525842.jpg`
- Trousers 513584: `/3656960-large_default/513584.jpg`, `/3656963-large_default/513584.jpg`
- Shirt 562148: `/4285901-large_default/562148.jpg`, `/4285925-large_default/562148.jpg`
- Hoodie 587935: `/4586812-large_default/587935.jpg`, `/4586848-large_default/587935.jpg`
- Knit top 600592: `/4715680-large_default/600592.jpg`, `/4715676-large_default/600592.jpg`

These are demo references, not the merchant's real stock or measurements.

## Validation

Go formatting, vet, all unit/HTTP tests and build passed. Local API checks covered all 12 products and their images, 27 public/panel/health/SEO routes, role isolation, wishlist persistence, the welcome coupon, idempotent demo checkout, payment and exact inventory movement. A labeled paid sample order is available for test customer `09120000303`. Products, post-purchase stock and branding were verified to survive image upgrade and restart. See [QA evidence](hamid-qa-result.json).

Browser verification covered desktop, 390px mobile and 320px mobile, size selection, an unavailable XL option, adding to the guest cart and removing the test item. Long category labels wrap inside their mobile columns.

## Redesign verification

The public catalog projection retains `hamid-diamond` through a new migration, including SSR and client navigation. Real PgBouncer integration tests verify Jemeh, Ulduz and Hamid template persistence. Go formatting, vet, all unit/HTTP tests, builds and 241 frontend tests passed. Final navigation edits also passed 17 targeted frontend tests.

Browser QA covered 320×568, 390×844, 768×1024 and the default desktop viewport. No horizontal overflow or broken images were observed. Product size selection, unavailable XL, basket add/remove, active destinations and basket count were checked. Product data and stock matched the snapshot taken before the upgrade. Current screenshots are `design/hamid/atelier-mobile-390.jpg` and `design/hamid/atelier-desktop.jpg`.


## Atelier verification

All 241 frontend tests passed with two test-file workers; the first fully parallel run hit an existing timed panel-picker test while Go checks ran concurrently. Go formatting, vet, unit/HTTP tests and build passed. The final image is immutable and only the Hamid instance was released.

Browser checks verified all five navigation destinations, drawer open/close, product size M, unavailable XL, basket add/remove and its live badge. Mobile 320px, 390px and tablet 768px had no horizontal overflow. No broken product images or browser console errors were observed. Catalog and stock matched the pre-release snapshot.


## Shopping bag and mobile drawer

The cart glyph is a simple shopping bag with a curved handle, shared by the header, product purchase action and five-destination dock. Mobile navigation opens a dedicated right-hand drawer with full-width category rows, product counts, native nested category groups, a separate scroll area and a fixed account/contact footer. The desktop mega menu remains available above the mobile breakpoint.

The drawer isolates the background with `inert`, locks page scrolling, traps keyboard focus and restores the trigger when closed. Close button, Escape, backdrop and category navigation were verified in the browser. The 320px drawer measures about 282×568px; the 390px drawer measures about 343×844px. Menu scrolling left the page at scroll position 0, and the fixed footer remained at the viewport bottom. No horizontal overflow or console errors were observed. Go tests/build, 243 frontend tests and 28 targeted UI tests passed.

Current screenshots: `design/hamid/bag-mobile-390.jpg` and `design/hamid/sidebar-mobile-390.jpg`.

## Empty cart icon

The empty cart now uses a dedicated empty shopping trolley glyph instead of the generic parcel icon. Hamid renders it at 88px in emerald, with an empty basket, handle and two wheels. Header and dock shopping bags keep their existing presentation. The 28 targeted cart, Hamid and navigation tests passed. The v9 image was released only to Hamid and reported ready; browser checks at 390px and 320px confirmed the empty state and no horizontal overflow. Screenshot: `design/hamid/empty-cart-mobile-390.jpg`.

## Smooth page navigation

Hamid and Ulduz use a text-free, 3px progress bar in their own accent color. It advances while navigation is pending, completes after rendering, then fades out. Reduced motion uses a stationary indicator. Deferred-request tests cover rendering, overlapping requests, navigation during fade, failures and timer cleanup; all 249 frontend tests passed. Both instances were released with `smooth-navigation-6ebc45ee25-20261129-v1` and reported ready. Browser checks confirmed the emerald and burgundy colors, 240ms progress transitions, empty visible loading text, completion cleanup and no horizontal overflow at 390px. Ready-page screenshots are in `design/navigation-progress/`.

## Personal shopping pages

Hamid now has its own cart and account presentation, including a compact branded header, an editorial empty cart, a four-product recommendation grid, a separate order summary, a guest account entry and a signed-in workspace. The cart presenter moves the existing validated rows and summary into its layout, retaining stock warnings, quantity repair, checkout blocking and removal handlers. Account views use the shared controller for authentication, orders, profile, addresses and saved products. Mobile checkout actions stay in the summary rather than floating over the page.

All 253 frontend tests passed; the final refinements passed 25 targeted tests. The `hamid-personal-6ebc45ee25-20261129-v2` image was released only to Hamid. Browser QA covered 320px, 390px, 768px and 1280px, guest and signed-in accounts, the existing order, profile fields, the address dialog, saved products, cart quantity changes, checkout navigation and removal of the last item. No horizontal overflow or console errors were observed. The test item was removed and the browser session returned to guest mode. See `hamid-personal-pages-qa-result.json` and the current screenshots `design/hamid/cart-empty-mobile-390.jpg`, `cart-mobile-390.jpg`, `cart-desktop.jpg`, `account-guest-mobile-390.jpg`, `account-mobile-390.jpg` and `account-desktop.jpg`.
