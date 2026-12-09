# Storefront · fixed Persian commerce template

A Go service with one fixed, responsive Persian storefront template for independent stores. Each instance has an isolated PostgreSQL role, Redis ACL, RabbitMQ vhost, upload directory, secrets, and container limits.


## Storefront and panels

The RTL template follows the Banimode reference on desktop and mobile, including separate mobile campaign artwork, product filters, variant selection, basket, address and payment checkout, order tracking, saved addresses, verified reviews and returns. It is embedded in the Go image and has no frontend runtime dependency or CMS/page builder.

- `/` homepage; `/shop` and `/search` catalog; `/products/{slug}` product detail.
- `/flashsales`, `/outlet`, `/brands`, `/collections/{slug}` merchandising.
- `/order`, `/checkout`, `/payment/result` purchase flow; `/account` customer area.
- `/seller` manages products, stock, orders, fulfillment, campaigns, collections, fixed-slider banners, delivery, branding, reviews and returns.
- `/admin` manages optional modules, provider configuration and protected integration settings. Seller permissions cannot read or modify integration credentials.

The seller can change the name, logo, theme colors and ordered desktop/mobile slider banners. With no banners or disabled modules, the fixed layout uses a branded fallback and omits unavailable controls. Authenticated wishlists persist in PostgreSQL; guest lists merge into the account at login. Bestseller ordering is based on paid quantities in the last 90 days.

A separately provisioned local QA instance is available at `http://bmidemo.localhost`. Its demo seller is `09120000101` and admin is `09120000102`. Request an OTP in the UI; the local demo displays the code. These are local test identities, not production credentials. The explicit fixture option `"demoCatalog":"banimode"` installs 25 reference products, 62 variants, campaign artwork and collections without overwriting existing merchant records. See [asset sources](docs/reference-assets.md) and [QA evidence](docs/banimode-qa.md).

For a new isolated demo:

```sh
make storefront-image
# Send a validated provisioning JSON document on stdin to make storefront-create.
# Set demo:true, demoCatalog:"banimode", a unique *.localhost domain and the built image tag.
```

Gapchi uses its native `/widget/{channel}` iframe and origin-checked `postMessage` protocol. Configure the HTTPS service URL, website channel slug and identity signing key in the admin panel, and allow the storefront origin in the matching Gapchi channel. The admin signing key is encrypted at rest; `GAPCHI_IDENTITY_SECRET` remains an optional deployment fallback. Identity is never placed in the iframe URL.

SnappShop has a protected partner-onboarding catalog export. Automatic order synchronization is not advertised as connected; it requires the approved partner API contract and credentials. Torob and installment provider adapters are available without activating live accounts.

## Run and verify

```sh
make storefront-check
make storefront-integration
make storefront-image
```

The Go tooling runs in Docker. The integration target uses PgBouncer and an isolated schema that is rolled back. The service exposes process liveness at `/healthz` and database readiness at `/readyz`.

The opt-in smoke targets exercise a named local demo through nginx. They create labeled orders using the demo gateway. The commerce smoke also writes sample delivery rules.

```sh
STOREFRONT_SMOKE_HOST=shoptestqa.localhost make storefront-smoke
STOREFRONT_SMOKE_HOST=shoptestqa.localhost make storefront-commerce-smoke
```

## HTTP API

- `GET /api/session` provides the session and CSRF state. The OTP request and sign-in endpoints are `POST /api/auth/otp` and `POST /api/auth/login`. The server returns a test OTP in local demo mode. Live OTP delivery uses Kavenegar.
- `GET /api/products` and `GET /api/products/{slug}` provide active products, variant prices in integer IRR, stock, and media links.
- `POST /api/quote` calculates price, shipping, and eligible discounts. `POST /api/checkout` accepts an idempotency key, creates the order, and returns its next payment destination. `GET /api/orders` and `GET /api/orders/{id}` return the customer's orders.
- Customer APIs support saved addresses, profile, verified reviews and returns. Customer attachments use authenticated `/api/uploads` routes with ownership and file-type checks.
- Seller APIs manage products, media, orders, fulfillment, campaigns and commerce settings. `GET /api/seller/settings` masks credentials. Product media uses separate records and serves from `/media/{id}`.
- The protected Torob product feed and seller configuration are part of the integration API. Optional Gapchi signing uses the shop's configured identity secret.

Order checkout uses authoritative prices, stock reservation, address validation and immutable order snapshots. Expired unpaid reservations are released. Late verified payments are marked for review. Discounts support eligibility, schedules, redemption limits, stacking and first-paid-order restrictions. Buyer attachments are private.

Administrator and seller order-status changes never require fulfillment details. Carrier,
tracking code and shipment note are independently optional in the shared panel and API;
`POST /api/seller/orders/{id}/shipment` accepts `{}` for shipping, courier and pickup.
This behavior is shared by every template and newly provisioned storefront. Existing
payment and status-transition rules still apply.

## Payments

The service supports Zibal, Zarinpal, SnappPay, DigiPay, Azkivam, TorobPay and Tara. See [provider contracts and sandbox notes](docs/payment-contracts.md) for provider behavior, sandbox evidence, callbacks and settlement.

Zibal and Zarinpal sandbox credentials are available in local demo instances. Live acceptance requires credentials and provider-approved callback reachability. The demo gateway has a separate test completion endpoint.

## Provisioning and release

Run `make storefront-create` from the infrastructure root with a JSON document on standard input:

```json
{
  "name": "newshop",
  "domain": "newshop.localhost",
  "title": "فروشگاه من",
  "ownerPhone": "+989121234567",
  "adminPhone": "+989121234568",
  "demo": true,
  "image": "storefront-api:<built-immutable-tag>",
  "modules": ["attachments", "discounts", "wishlist", "analytics"]
}
```

For a live store, set `demo` to false and supply the public domain, `smsKey`, and `smsTemplate`. Keep secrets out of tracked files and shell arguments. DNS, TLS, and CDN routing are managed by the destination infrastructure. The Manager provisioning API uses the authenticated runner and the same make target.

The provisioner writes private env files and a runtime manifest under `<APPS_DIR>/<store>/`. Keep the instance's `STORE_SECRET` with database and upload backups because it protects stored payment credentials. Images run as non-root, join `infra`, and use a read-only filesystem aside from the instance upload mount and temporary space.

```sh
make storefront-release NAME=shoptestqa IMAGE=storefront-api:<new-tag>
```

Release applies migrations in a one-shot service and waits for health. A failed release restores the previous image and manifest. Applied migrations stay in place. Verify recovery on an isolated instance with its database, uploads, and private configuration.

## Source layout

Owner order messages are configured in Admin → Service integrations. See [order notifications](docs/order-notifications.md) for bot setup, shared VPN routing, delivery retries and privacy.

```text
internal/domain/shop       catalog, orders, discounts and payment policy
internal/usecase/identity  phone authentication and sessions
internal/usecase/commerce  checkout, commerce transactions and provider ports
internal/usecase/care      customer reviews, returns and fulfillment
internal/usecase/syndication  provider-facing product feeds
internal/usecase/notifications  durable owner order notifications
internal/adapter/store     PostgreSQL and encrypted configuration
internal/adapter/payments  payment providers and settlement
internal/adapter/sms       Kavenegar delivery
internal/adapter/ordernotify  Telegram and Bale Bot API delivery
internal/adapter/web       HTTP APIs, media and payment handoff
internal/bootstrap        service assembly, seed and process lifetime
migrations                 one-shot PostgreSQL migrations
```

### Storefront search indexing and merchant articles

Every instance serves `/sitemap.xml` (an index), `/sitemaps/pages.xml`, and product/article
sitemaps split into at most 5,000 URLs each. Only active products and published articles
whose publication date has arrived are included. Images use the image sitemap namespace;
`lastmod` is taken from stored content timestamps and is omitted when unknown. Errors return
503 so a temporary database outage cannot publish an empty, successful sitemap.

URLs, canonical tags, Open Graph data and structured data use `STORE_ORIGIN`. Set this to the
real HTTPS origin when deploying (for Iliyw: `https://iliywstore.ir`), together with the usual
edge routing. No localhost or demo origin is embedded in merchant content. `/robots.txt`
advertises the index; panel and API paths are disallowed. Anonymous account, checkout, cart and search pages
remain crawlable so their `noindex` directives can be read; canonical category and product URLs stay stable. HTML titles and metadata
are updated during client navigation as well as on direct requests. Product URLs always
serve HTML; JSON consumers must use `/api/products/{slug}`.

Articles live in the existing `shop_articles` table. Their text, headings, internal links,
article metadata and JSON-LD are rendered on the server. No generic fashion articles are
injected into stores that have no published content. The reviewed Iliyw bundle is
`content/iliywstore.json` and includes six product guides plus policy and footer content.
To apply that bundle after migrations, use the **target store's** environment and service:

```sh
docker compose -f /path/to/iliywstore/compose.yaml run --rm --no-deps -T \
  --entrypoint /publish-content iliywstore-api < storefront/content/iliywstore.json
```

The command checks the target store name, validates the entire bundle, and applies it in one
transaction. It updates only article rows and the named public content fields; users, orders,
products, media and encrypted integration credentials are preserved. Reapplying the bundle
updates the same article IDs. Keep a database backup before applying reviewed content to a
production instance. Publishing local content does not apply it to production automatically.

References: [Google sitemap guidance](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap),
[article structured data](https://developers.google.com/search/docs/appearance/structured-data/article),
[product structured data](https://developers.google.com/search/docs/appearance/structured-data/product-snippet).

### Product combinations and payment methods

The seller product editor supports up to six selectable attributes (for example
طرح، جنس، مدل), 50 options per attribute and 100 sellable combinations per
product. Each combination has a stable variant ID, its own SKU, price, optional
previous price and stock. A product may offer only some combinations. Attribute
and option IDs stay stable when labels are renamed. Generating combinations
retains existing inventory once and creates additional combinations with zero
stock; ambiguous merges require the seller to remove excess combinations first.
Legacy size/color variants are converted in the editor while retaining their IDs.
Fixed descriptive specifications remain separate from customer selections.

`/admin/gateways` manages the configured list of installed payment adapters:
add, remove, rename, enable/disable, update individual credential fields and
restrict eligible products or variants. Changes apply together on Save using the
settings revision. Empty fields preserve saved secrets; explicit clearing requires
a disabled gateway. Merchant credentials are encrypted at rest and never returned
to the browser. Adapter-controlled sandbox/BNPL metadata cannot be overridden in
a settings request. Removing a gateway prevents new checkout selection; pending
orders continue verification using their own encrypted gateway snapshot. Adding a
new provider protocol still requires an installed adapter; arbitrary payment URLs
are not accepted. Demo environments list unavailable credit providers honestly
and normalize bank test gateways to their official sandbox configuration.

For a real store, set `STORE_DEMO=false`. This loads only real bank and credit
provider adapters and does not add sandbox credentials. Add the desired provider
in `/admin/gateways`, enter merchant credentials and enable it after configuration.
On localhost, `STORE_AUTH_MOCK` may be configured separately from payment mode.

A store can set `STORE_FAVICON` to a local `/assets/` or `/media/` image URL.
Without that override, pages use the store's configured logo and then the generic
icon as a fallback. Iliyw points `STORE_FAVICON` at its configured header logo under `/media/`.
The `/favicon.ico` endpoint redirects to that same logo. Icon URLs include the
asset version to refresh browser caches.

## Ulduz Gallery local preview

[اولدوز گالری](http://ulduz.localhost) uses the independent cream/burgundy `ulduz-gallery` template. The opt-in local fixture `demoCatalog:"ulduz"` provisions 12 sample apparel products with 48 variants, three automatic collections, a welcome coupon, article and information pages. All six modules are enabled on the running local instance. See [local access and setup](docs/ulduz-local-preview.md) and [QA results](docs/ulduz-qa-result.json). Run `python3 scripts/storefront-ulduz-smoke.py` from the infrastructure root to exercise the named local demo; it creates labeled test business records.

## Hamid Diamond local boutique

[حمید دیاموند](http://hamid.localhost) uses the independent `hamid-diamond` emerald/white template with a women-only demo catalog, editorial wordmark, original faceted icons, asymmetric photo cover, dedicated product cards and a five-destination signature Diamond navigation. The opt-in local fixture `demoCatalog:"hamid"` includes 12 womenswear products, 48 variants and four automatic collections. See [local access and setup](docs/hamid-local-preview.md).
