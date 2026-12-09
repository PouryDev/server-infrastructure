# Gapchi commerce connection

The storefront implements the platform-independent Gapchi commerce contract v1 at
`/api/integrations/gapchi/v1`. Gapchi pulls the catalog and owns its daily refresh
schedule. Price, variant ownership and inventory are checked against authoritative
storefront records whenever the assistant quotes a cart or creates a checkout link.

Set `GAPCHI_COMMERCE_TOKEN` to a private random value of at least 32 characters in
the target instance's environment. Configure the same value in Gapchi's protected
commerce connection. The token is independent of `GAPCHI_IDENTITY_SECRET`, which
signs logged-in customers' widget identities. An empty commerce token disables the
connector. Tokens are never returned by the storefront's public configuration API.

Gapchi's server may address the service directly, for example
`http://iliywstore-api:8080/api/integrations/gapchi/v1`. A valid connector Bearer
token permits this internal Host value on connector routes only. Public product,
image and checkout URLs always use `STORE_ORIGIN`. Normal storefront routes retain
their exact Host and same-origin request checks.

| Method | Relative path | Response |
|---|---|---|
| GET | `/manifest` | Version, store name, IRR currency, capabilities and namespaced extensions |
| GET | `/catalog?limit=100&cursor=...` | Stable ID keyset page, product/variant details, images and next cursor |
| GET | `/products/{id}` | Current active product and authoritative price/stock |
| GET | `/products/{id}/complements` | Available, merchant-curated complementary products |
| POST | `/cart/quote` | Validated guest merchandise quote, with checkout caveats |
| POST | `/checkout` | Signed cart handoff URL, 30-minute expiration and current quote |

Catalog cursors are opaque and bound to the storefront catalog revision. The
revision and each page are read in one PostgreSQL statement snapshot. If products,
prices or inventory change between pages, the connector returns HTTP 409 so Gapchi
keeps its previous complete snapshot and retries from the first page. Clients must
not manufacture cursors or replace their stored catalog before the final page.

All connector requests require `Authorization: Bearer <token>`. POST bodies use:

```json
{
  "customer_ref": "opaque-conversation-reference",
  "idempotency_key": "opaque-operation-reference",
  "lines": [{"product_id": "product-id", "variant_id": "variant-id", "quantity": 1}]
}
```

Money is integer IRR. A quote covers merchandise only. Shipping, address-dependent
eligibility and discounts are calculated by the existing checkout. Quote and
checkout-link calls do not reserve stock, create orders or charge customers.

The checkout URL stores its signed handoff in a fragment, so the bearer handoff
does not enter HTTP access logs or referrer URLs. The browser redeems it through
same-origin `POST /api/support/cart`, revalidates live price/stock, and installs it
into the normal browser cart. It works before login. If the shopper is anonymous,
the existing checkout asks them to sign in while preserving that cart. Address,
required attachments and payment continue through the normal purchase workflow.
A failed or expired handoff leaves an existing browser cart intact. Rotating the
commerce token invalidates outstanding handoffs.

The seller product editor accepts up to twelve `complementProductIds`. The
connector returns only configured, active and in-stock products. It does not
invent compatibility from a shared category. Product-specific extensions use
namespaced keys, including `ir.storefront.attachments` for custom-order upload
requirements. Clients may preserve unknown extensions without changing core v1
fields.

For local testing, both the storefront and Gapchi origins may use HTTP with exact
`localhost` or `.localhost` hosts. Public stores still require HTTPS for the
Gapchi iframe. Enable the support module and configure its Gapchi channel and
origin in the existing admin integration settings.

Focused coverage includes real PgBouncer pagination beyond 500 products, live
price/stock changes, variant ownership, connector authentication, token expiry and
tampering, anonymous handoff, cart preservation and local guest embedding.
