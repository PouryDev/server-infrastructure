# Banimode reference fixture

Reference reviewed on 2026-11-23: <https://www.banimode.com/>.

The fixed storefront template uses local copies of the public reference's current
campaign graphics, category graphics and catalog photographs for the requested
comparison demo. The exact source URL and original Persian alt text for every
download are recorded in
`internal/adapter/web/assets/images/manifest.json`. These files are served locally;
customer visits do not request the reference's assets or tracking scripts.

The assets retain the reference's branding. The store name, logo and theme colors
remain configurable by the administrator. The reference fonts are YekanBakh 400,
600 and 700, preserved as `yekanbakh-regular.woff2`,
`yekanbakh-semibold.woff2` and `yekanbakh-bold.woff2`.

## Asset names

- `top-banner.gif`: 2660 × 90 campaign strip.
- `hero-1.jpg` through `hero-11.jpg`: 1900 × 920 campaign slides, in the reference
  order (Tara, DigiPay, TorobPay, Tolin, Mashhad Leather, Balloon, Iran Teb,
  Lelonancy, Nilcook, Pierre Cardin, Jeanswest).
- `mobile-hero-1.jpg` through `mobile-hero-11.jpg`: the reference's dedicated
  mobile artwork in the corresponding desktop campaign order;
  `mobile-hero-12.jpg` is the additional Koton campaign. `mobile-top-banner.gif`
  is the separately observed mobile campaign strip. Mobile assets were obtained
  from the reference's actual 390-pixel browser layout, rather than by cropping
  the desktop artwork.
- `category-1.png` through `category-8.png`: men's clothing, women's clothing,
  children's clothing, bags and shoes, sport and travel, home, beauty, watches.
- `product-{reference ID}-{gallery index}.jpg`: catalog photographs.
- `winning-product.jpg`: daily winning offer photograph.
- `section-*.jpg`, `amazing.png`, `mag-*`: section artwork and magazine cards.
- `logo.svg`: reference logo for the demo's default branding.

## Seeded catalog

`internal/bootstrap/demofixtures/banimode.json` contains 25 demo products and 62
variant records. Names, brands, images, color and size choices and the first 24
reference prices come from the public homepage's catalog hydration payload.
Reference prices are in toman; the fixture multiplies by ten because the domain
uses integer IRR. Stock quantities are deliberate demo quantities. The daily
winning offer is a demo shirt derived from the public offer photograph.

Provision an isolated local demo with `"demo": true` and
`"demoCatalog": "banimode"`. This writes `STORE_DEMO_CATALOG=banimode` to its
private environment. Use `"title": "بانی‌مد"` to display the reference title.

The seed is opt-in, runs only in demo mode, inserts missing fixture IDs and never
replaces existing products, prices or stock. Existing collections are retained.
New fixture stores receive four editable collections (the category collections
are automatic and contain only products in stock), sample product tags and the first-order `BANI10`
discount (10%, capped at 200,000 toman, minimum basket 500,000 toman). Restarting a
demo does not renew or reset a campaign already in the database.

The same opt-in seed also creates 28 days of explicitly marked sample orders
and analytics events for testing the seller reports. It never calls a payment
provider or changes live product stock. History is inserted once and is not
renewed on restart. The sample customer `09120000103` has delivered and canceled
orders, a saved address and a wishlist item; sign in using the OTP shown by the
local demo login. These records are fixtures, not actual sales.

Panel validation and the current local deployment are recorded in
`panel-qa-result.json`, including backend checks, responsive browser flows and
local screenshot paths.

For a normal store, omit `demoCatalog`; no reference catalog is inserted. Payment
providers remain separately configured and an imported image or provider mark
does not activate a provider integration.
