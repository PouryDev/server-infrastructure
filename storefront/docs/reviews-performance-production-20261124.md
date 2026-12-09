# Customer reviews and page loading

Every signed-in customer can now submit a review of an active product. Purchase
history determines the **خریدار محصول** badge instead of preventing submission.
The badge requires a paid order in processing, shipped or completed status and
is computed by the backend. A migration backfills older reviews from real orders.
Identity, author, moderation state and the purchase badge cannot be supplied by
the client. New and edited reviews remain pending until a manager publishes them;
editing keeps the original review ID. Guests still sign in and CSRF is enforced.

The review dialog explains moderation, preserves its in-memory draft through
failed submissions and sign-in, prevents duplicate submission, and shows a clear
pending-review confirmation. Guest sign-in returns directly to the dialog.
Published reviews escape author/content and show a buyer badge only for a real
boolean supplied by the server. Persian title/body limits now count characters
instead of UTF-8 bytes, matching the form's 200/4000-character limits.

Cold page loads now request one versioned stylesheet and one deferred script
instead of 14 stylesheets and 13 scripts. Dependency/cascade order is preserved;
bundles use immutable cache headers only for the matching content version, and
ETags support conditional requests. Both home templates hydrate their actual
catalog rails from SSR, removing three browser catalog requests in Iliyw and two
in Jemeh. Product controls and SPA navigation no longer wait for recommendations
or reviews; these load independently and ignore detached page containers.

Validation passed: Go tests, vet/format, real PostgreSQL integration tests and
207 frontend tests. Local HTTP end-to-end tests covered guest/session/CSRF
boundaries, spoofed badges, invalid inputs, non-buyer submission, publication,
editing and moderation in both stores. Native browser QA covered actual bundled
assets, guest sign-in/resumption, form submission and customer-account logout.
Four temporary local accounts and their two reviews were removed afterward.

Both stores were deployed through Manager with source tag
`storefront-reviews-performance-20261124-v3`:

| Store | Successful job | Destination image |
| --- | --- | --- |
| https://iliywstore.ir | `TQBD5NMU66DR` | `manager-shipped/iliywstore:5775767f83d7f224c37d1f4e` |
| https://jemehshop.ir | `OWP46H5ZYXJD` | `manager-shipped/jemehshop:5775767f83d7f224c37d1f4e` |

Production checks confirmed healthy APIs, unchanged env files, migration
20261124000004 applied, complete review badge metadata, no test accounts,
matching origin bundles and current public CDN content. Existing server resource
overrides were retained, including Jemeh's 2 GiB memory limit. Public templates,
search prefixes, account/panel shells and product/review routes passed checks.
Native browser QA confirmed the live Jemeh mobile home hydrates 16 cards using
exactly two runtime assets.

After-deployment network samples returned HTML first bytes in 219–277 ms for
the two home/product pages. CDN server timings were 20/26 ms; these are response
measurements, not full visual-load measurements. The concrete frontend changes
remove repeated/serial requests rather than attributing network latency to the
database. Baseline and final samples are kept separately for this reason.

Private reports are under
`/home/admin1/infra-local/migrations/reviews-performance-20261124/`;
pre-deployment database/env/compose backups are under
`/root/storefront-reviews-performance-20261124/`. No local database replaced
production data. To resolve local disk exhaustion, only obsolete build cache
and two reproducible image-transfer archives were removed; database/media
backups, released images and volumes were retained.
