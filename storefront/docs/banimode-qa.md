# Banimode demo QA

The fixed storefront implementation is compared with the public Banimode
reference captured on 2026-11-23. A successful API test does not establish
pixel-identical rendering or authenticated reference behavior. Browser coverage
and provider acceptance are recorded separately below.

## Disposable seeded demo

Provision a named `.localhost` store with `demo: true`,
`demoCatalog: "banimode"`, `title: "بانی‌مد"`, and the default optional modules.
The API smoke refuses non-localhost and non-demo instances. It reads only the
named instance's demo identity and sign-in fields from its private `storefront.env`; it does
not print phone numbers, OTPs, credentials or session tokens.

```sh
STOREFRONT_SMOKE_HOST=bmidemo.localhost \
STOREFRONT_SMOKE_REPORT=/tmp/storefront-banimode-qa.json \
python3 scripts/storefront-banimode-smoke.py
```

If `APPS_DIR` cannot be resolved from the infrastructure `.env`, provide
`STOREFRONT_SMOKE_INSTANCE_ENV` as an absolute path to that demo's
`storefront.env`. The alternative `STOREFRONT_SMOKE_OWNER_PHONE` and
`STOREFRONT_SMOKE_ADMIN_PHONE` variables are also supported. Use them only for an
explicitly disposable demo with returned demo OTP codes.

Customer accounts exercise the returned demo OTP flow. Seller and admin accounts
use their generated private demo passwords when the instance environment is
available, avoiding repeated OTP cooldowns on the fixed management identities.

To additionally send one **real sandbox request** to Zibal:

```sh
STOREFRONT_SMOKE_HOST=bmidemo.localhost \
STOREFRONT_SMOKE_ZIBAL_REQUEST=1 \
STOREFRONT_SMOKE_REPORT=/tmp/storefront-banimode-qa.json \
python3 scripts/storefront-banimode-smoke.py
```

This optional check requires a successful provider-issued authority and a
`https://gateway.zibal.ir/start/...` destination. It submits an incorrectly bound
callback and verifies that the order is not marked paid. It neither opens the
payment page nor fabricates payment verification. The unpaid sandbox order
remains reserved until normal expiration. Completing an actual sandbox payment
and verifying the provider response is a separate browser acceptance step.

The normal smoke leaves a labeled, paid **demo gateway** order, a moderated
verified-purchase review and a closed test return for inspection. It restores
temporary branding, module selections and the temporary collection. No external
SMS, real payment, shipment or refund is performed.

## API acceptance matrix

| Area | Assertions | Result |
| --- | --- | --- |
| Public catalog | At least 25 reference fixtures; images and font served locally; fixed frontend routes serve HTML | Passed 2026-11-23 |
| Authentication | Returned demo OTP; distinct customer, seller and admin identities; missing CSRF rejected | Passed 2026-11-23 |
| Role boundaries | Seller/customer admin reads and writes forbidden; customer seller reads forbidden; legacy seller settings cannot change modules or Gapchi | Passed 2026-11-23 |
| Credential isolation | Public/seller/admin reads omit stored gateway, Torob and marketplace tokens | Passed 2026-11-23 |
| Customer data | Profile update; saved address persistence; another customer cannot list the saved address | Passed 2026-11-23 |
| Persistent wishlist | Two distinct signed-in sessions share saved IDs; other customers see an empty list; invalid IDs/user injection rejected; duplicates normalized; explicit clear; module disable enforced | Passed: unit, HTTP, PgBouncer and final deployed smoke |
| Quote | Authoritative variant price; BANI10 10% discount cap; shipping/total arithmetic; eligible sandbox labels | Passed 2026-11-23 |
| Checkout/payment | Idempotent key replay; one reservation; cross-customer order/payment access hidden; repeated demo verify settles once | Passed 2026-11-23 |
| Discount eligibility | First-paid-order BANI10 is rejected after successful payment | Passed 2026-11-23 |
| Seller operations | Shipment tracking; completed order; verified review moderation; return requested/approved/received/closed; no implicit return restock | Passed 2026-11-23 |
| Reporting | Seller analytics JSON and Persian CSV export | Passed 2026-11-23 |
| Branding | Public name/colors reflect change; stale revision rejected; original values restored | Passed 2026-11-23 |
| Collections | Create/edit/select products; public resolution; stale revision conflict; deletion | Passed 2026-11-23 |
| Optional modules | All disabled; collections absent; seller collection writes forbidden; analytics event disabled; core pages/quote still available | Passed 2026-11-23 |
| Integration readiness | Torob, SnappShop, Gapchi, Zibal, SnappPay, DigiPay and Azkivam capability states present | Passed 2026-11-23 |
| Provider feeds | Unsigned Torob and unauthorized SnappShop requests rejected | Passed 2026-11-23 |
| Zibal request | Optional real sandbox authority, trusted redirect, incorrectly bound callback rejected | Passed: real provider HTTP 201 |
| Zibal settlement | Complete official sandbox page and observe real verify result | Passed in browser: paid/processing |

## Browser acceptance matrix

| Surface | Behavior to inspect | Result |
| --- | --- | --- |
| Desktop home | RTL header, campaign strip, hero controls, amazing row, category tiles and responsive layout | Inspected at 1280×800; no pixel-difference certification |
| Mobile | Separate artwork/header, bottom navigation, category menu, portrait product gallery, fixed purchase action and account subpages | Passed at 390×844; no horizontal document overflow in inspected pages |
| Catalog/search | Sort by ascending price; maximum 500,000 Toman filter; URL persistence; empty category | Passed: four matching products, 420k/420k/420k/450k Toman; reload retained filter |
| Product | Color selection, size selection, gallery swipe/dots/zoom, favorite, add to cart and fixed mobile purchase action | Passed; gallery swipe changes image without opening zoom, separate click opens zoom, product size-guide uses recorded M/L/XL/XXL measurements |
| Account | OTP, saved address during checkout, order receipt/details, persistent wishlist and mobile account subpage | Passed in browser; profile/review/return writes separately covered by API smoke |
| Basket/checkout | Quantity increment/decrement and totals, BANI10, address, shipping dates, gateway selection, demo payment and official Zibal sandbox | Passed on desktop and mobile; mobile delivery dates use Persian calendar and action stays visible |
| Seller | Dashboard, orders table, mobile section navigation, products table and branding/banner editor | Browser inspected; commerce mutations covered by deployed API smoke |
| Admin | Disable/restore optional modules, integration readiness, blank credential fields and Gapchi setup form | Passed; five original modules restored and support remains disabled |
| Empty configuration | All optional modules disabled; no favorite controls; automatic hero layout; empty bags/shoes category | Browser passed for disabled modules and empty category; entirely empty catalog not visually exercised |

## Seed coverage

Current fixture groups are `لباس مردانه`, `لباس زنانه`,
`محصولات بچه گانه`, and `لوازم خانه`. Category graphics for bags/shoes,
sport/travel, beauty and watches are available for visual comparison, but no
invented products are inserted into those categories. An empty category must
show a clean empty state. The `amazing` collection explicitly preserves the first
ten live reference offer IDs and order. Stock is deliberately synthetic demo
stock, and all money is stored as integer IRR.

## Latest execution

The final deployed API smoke completed successfully on **2026-11-23 at
13:10:31 Asia/Tehran** (09:40:31 UTC) against `http://bmidemo.localhost`, after
the persistent-wishlist migration, merchandising banners and popularity ranking
release. All **11 assertion groups passed**, including independent signed-in
session wishlist persistence and disabled-module enforcement. The final run did
not create another Zibal request because provider acceptance had already passed.

The checked-in machine-readable result is
[`banimode-qa-result.json`](banimode-qa-result.json); the original runtime report
is `/tmp/storefront-banimode-qa-final.json`. Reports contain check names and test
order IDs, with no customer phone, address, password, OTP, session or payment
credentials. The normal demo-gateway order from the final run is
`34e612c6-3ee9-4357-a160-49e596d19b82` (paid and completed).

Temporary branding, module selections and the temporary collection were
restored in the smoke's `finally` block. An independent public API read after
the run confirmed the original name `بانی‌مد`, theme colors `#00bf6f` and
`#ff5f55`, and original module choices: attachments, discounts, wishlist,
analytics and collections enabled; support disabled. No `qa-*` temporary
collection remained. The checked-in result includes this restoration evidence.

Earlier provider request acceptance created Zibal sandbox order
`f65386af-c912-485e-9e39-e6f9e7e0bc23`, received HTTP 201, a provider-issued
authority and the expected `https://gateway.zibal.ir/start/...` destination.
An incorrectly bound callback was rejected with HTTP 400 and did not mark that
order paid.

Browser acceptance separately completed the **official Zibal sandbox success
flow** for order `a9f984b5-6a4e-4e19-86ef-bf6156235c92`, track ID
`4929084639`, amount **5,050,000 IRR**. The official sandbox success link
redirected to the local callback and the storefront confirmed payment state
`paid` and order state `processing`. This was a sandbox transaction; no real
bank payment was made.

No product defects were observed in the completed API run. The static asset
cache-version change subsequent to this API run does not change its backend
contracts. Browser visual acceptance is recorded separately in the table above.

## Browser evidence and limits

The official sandbox receipt was observed as `TEST-ZIBAL-4929084639` in the
customer order detail. The browser also confirmed the separately completed demo
payment order `839b5b7a-dbfa-47c2-af71-861e201e4559`.

UI checks additionally found and corrected stale runtime caching between
releases, the amazing-section button contrast, the mobile account sidebar
layout, the mobile product header and fixed purchase action, and native image
dragging that prevented gallery swipes. Runtime script/style URLs now carry a
content-derived release version. Server-side integration and authorization
checks remain independent of these visual checks.

Screenshots are local artifacts under
`/home/admin1/.codex-pk/visualizations/2026/11/23/01a207a8-9cda-7823-8ce0-265fa385de3b/`:
`storefront-mobile.jpg`,
`storefront-product-mobile.jpg`, `storefront-cart-mobile.jpg`,
`storefront-account-mobile.jpg`, `storefront-modules-off.jpg`,
`storefront-empty-category.jpg`, `storefront-seller.jpg`, and
`storefront-admin.jpg`.

This evidence covers the inspected templates and commerce flows. It does not
certify every Banimode URL or pixel-identical rendering across all devices.
The account reference had no orders; populated order and fulfillment screens
follow its observed visual language. SnappShop automatic order synchronization
still requires the approved partner API contract. Live installment acceptance
and Gapchi account activation require the merchant configuration shown in the
admin panel; no live service is represented as connected.

Final visible runtime: `storefront-api:banimode-sizeguide-1795427701`, asset version `9df2f2486dd187c1`. The final mobile homepage screenshot shows this runtime. The desktop page was inspected at 1280×800, but the final desktop screenshot API captured a clipped pane; that invalid artifact is excluded from the deliverable. The final browser console check reported no errors or warnings.
