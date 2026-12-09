# اولدوز گالری — local preview

URL: http://ulduz.localhost

Independent `ulduz-gallery` template with warm cream surfaces, burgundy `#7b243c`, warm accent `#a66b4f`, an original star wordmark, original fashion campaign image, responsive home and matching public catalog, product, cart and account surfaces. Seller/admin use the existing management interface. Branding, banners and colors remain editable in the seller panel.

## Local access

- Seller: `09120000201` at http://ulduz.localhost/seller
- Admin: `09120000202` at http://ulduz.localhost/admin
- Any other local test phone creates a customer. The local OTP is shown in the login UI; no SMS is sent.
- Test coupon: `ULDUZ10`, first purchase, 10%, maximum 200,000 toman, minimum basket 500,000 toman.
- Choose the explicitly labeled demo gateway to finish checkout without a bank payment.

All six modules are enabled: attachments, discounts, wishlist, support, analytics and collections. Catalog filtering, dynamic size/color variants, customer accounts/addresses, orders, delivery, reviews, returns, articles, SEO, seller and admin tools retain the shared storefront implementation. Gapchi support, message bots, marketplace feeds and real/sandbox provider use still require their own integration configuration. No live provider credentials were copied from another store.

The explicit local-only `demoCatalog: "ulduz"` seeds 12 apparel products, 48 variants, four categories, three automatic collections, a welcome coupon, an article and six information pages. Photos are reused from the existing local Banimode reference fixture as demo imagery; these are not the merchant’s actual catalog or size measurements. Product descriptions label them as examples. One sample tee accepts an optional order attachment. A sold-out XS option demonstrates independent stock. Existing product edits, stock, branding and collections survive restarts.

## Runtime

Compose and private environment: `/home/admin1/infra-local/apps/ulduz/`.
Uploads: `/home/admin1/infra-local/data/apps/ulduz/uploads/`.
Image: `ulduz-api:ulduz-20261129-v10`.

Uses the shared PgBouncer/PostgreSQL, Redis ACL, RabbitMQ vhost, nginx and telemetry. The container is non-root, resource-limited, read-only and restarts automatically. Only the local instance and its nginx route were created. Existing storefront containers were not upgraded.

A new migration extends the public catalog projection’s template allowlist so Ulduz survives SSR and client hydration; classic and Jemeh remain supported.

## Validation

- Go unit/HTTP tests and go vet passed.
- 232 frontend tests passed, none skipped.
- Real PostgreSQL/PgBouncer integration tests passed, including both Jemeh and Ulduz template projection.
- `python3 scripts/storefront-ulduz-smoke.py` exercises the named local demo, creates labeled example business records, and validates routes, catalog/media, mock OTP roles, coupon, wishlist, private attachments, checkout replay, payment, inventory, fulfillment, review and return lifecycle.
- Browser checks cover 320px and 390px mobile, the default desktop viewport, product size selection, unavailable XS, add-to-cart and removal. Guest QA cart is cleared.

## Campaign asset

Built-in ImageGen generated `internal/adapter/web/assets/images/ulduz-campaign.jpg` (the original generated PNG is retained by the tool). It was encoded as an optimized JPEG for the embedded storefront.

Final prompt: "Use case: product-mockup. Asset type: original horizontal campaign photograph for Ulduz Gallery, a Persian teen casual clothing shop. Create a polished photorealistic overhead editorial flat lay on warm cream cotton canvas: a burgundy oversized college sweatshirt with a tiny cream embroidered star (no words), cream relaxed trousers, a folded vanilla knit cardigan, burgundy canvas sneakers and a burgundy baseball cap. Tasteful youthful fashion styling, rich real cotton textures, soft warm daylight and editorial shadows, analog fashion magazine quality. Arrangement compact but airy, balanced garments across the wide image with no cropped clothing, in a landscape 3:2 composition. Strict palette cream, deep burgundy, warm sand, small dark denim detail. No people, no letters, no logos, no watermarks, no website UI. This is a photograph used beside real HTML headings, so no text inside image."

Hover correction: isolated photo blending and hide the base photo while the alternate is shown. Browser verification on the running v4 instance confirmed base opacity 0 and alternate opacity 1 during hover; both were 1 before the fix. Cards without an alternate retain their base image.


## Product-first redesign

The home now starts with eight shoppable products; the campaign, collections and category artwork follow them. SSR also renders product photos and prices before the campaign, with eager loading on the first images. Mobile headers use natural two-row height, avoiding the former search overlap. The first row and its prices fit above navigation on a 320×568 viewport.

A persistent floating burgundy navigation bar uses custom star/grid/bag/profile icons, a sliding cream indicator and a real cart count. It preserves destinations and focus across navigation. Checkout controls stay above it; the product purchase bar keeps its dedicated layout. Cards lift and zoom on hover, saved hearts pop, the sticker rocks, and lower sections reveal on entry. The first products stay visible immediately; reduced-motion users receive static presentation. Observers are disconnected on route changes and motion pauses in hidden tabs.

Validation: all Go packages and vet passed; 237 frontend tests passed. Browser QA covered 320×568, 390×844, 768×1024 and 1440×900, category/account navigation, product size selection, guest cart add/remove and the existing hover-photo correction. Browser console had no errors. See the QA JSON for measured first-screen positions.
