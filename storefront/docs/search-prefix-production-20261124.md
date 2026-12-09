# Catalog search and Jemeh carousel scrolling

Public catalog search now matches the beginning of every typed word. For
example, `دستب` finds `دستبند`, and `دستب است` finds `دستبند استادار`.
The PostgreSQL adapter uses the existing normalized `simple` text-vector GIN
index. PostgreSQL parses and quotes each lexeme before adding the prefix flag;
search punctuation cannot introduce boolean operators or SQL. Multiple words
still use AND, regardless of order. Collection searches share this predicate.
Search cache keys have a new namespace so previous whole-word misses cannot
survive an upgrade. No database migration or projection rebuild is needed.

Jemeh home product rails and quick links now hide vertical overflow while
retaining native horizontal scrolling. Reveal transforms previously caused a
2-pixel nested vertical scroll area that consumed scrolling over product cards.
At a 390×844 viewport, the same vertical gesture now moves the page from 591 to
1013 pixels, with the rail's vertical offset remaining zero. Horizontal scrolling
still moves the rail to -336 pixels without moving the page. This was verified
locally and on the public Jemeh domain. The CSS override is scoped to Jemeh home.

Validation passed: Go tests, vet/format, real PostgreSQL integration tests and
202 frontend tests. The new integration test covers partial and complete words,
multiple words, Persian/Arabic keyboards, half spaces, punctuation, draft
visibility, filters, cursor pagination, collection search and GIN eligibility.
A cache regression test covers previously cached empty search results.

Both stores were deployed through Manager on 2026-11-24 using immutable source
tag `storefront-search-scroll-20261124-v1`:

| Store | Successful Manager job | Destination image |
| --- | --- | --- |
| https://iliywstore.ir | `HI5KAILI4CKV` | `manager-shipped/iliywstore:ca838ad3a7b0dcc1ec133605` |
| https://jemehshop.ir | `G6YLPAJSJSNZ` | `manager-shipped/jemehshop:ca838ad3a7b0dcc1ec133605` |

Both APIs are healthy; production env files are byte-for-byte unchanged. Each
database was backed up under `/root/storefront-search-deploy-20261124/` before
deployment. Local data did not replace production data. HTTPS checks confirmed
partial search, SSR results, existing full-word results and invalid search input.
Origin CSS matches the tested source; the public CDN's equivalent shorthand
`overflow:auto hidden` and actual browser behavior were checked separately.
Private validation reports are under
`/home/admin1/infra-local/migrations/search-prefix-deploy-20261124/`.
