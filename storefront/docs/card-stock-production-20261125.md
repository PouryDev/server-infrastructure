# Sold-out catalog cards

Both storefront templates now show a distinct sold-out card state: a readable
badge over the image, a muted but recognizable photo, and a stock label in the
price area. Price, discounts, alternate hover images and size suggestions are
replaced for unavailable products. Product details and wishlist controls remain
usable. Jemeh uses its own rounded badge and warm palette; the classic storefront
uses the existing neutral card treatment.

Availability checks every variant. An empty variant list, zero stock in all
variants, or an inactive wishlist product cannot advertise availability. A
product with any available combination keeps its normal card and that
combination's price. Classic home featured picks also select an in-stock product.
Initial server-rendered cards use the same status treatment before hydration.

Go tests, vet/format and 210 frontend tests passed. Regressions cover sold-out
products with discounts, mixed variant stock, empty variants, inactive wishlist
products, accessible status text, usable wishlist/details and initial HTML in
both templates. Mobile browser QA passed in both templates; desktop badge bounds
were checked in Jemeh. No new database migration was needed.

Both stores were deployed through Manager on 2026-11-25, retaining destination
env files and server resource overrides:

| Store | Successful job | Destination image |
| --- | --- | --- |
| https://iliywstore.ir | `4BBWX6OL4BET` | `manager-shipped/iliywstore:a92f52be286e95aca85576ef` |
| https://jemehshop.ir | `GAWAN3WQD6SK` | `manager-shipped/jemehshop:a92f52be286e95aca85576ef` |

The immutable source tag is `storefront-card-stock-20261124-v1` (the task began
before midnight). Both APIs are healthy. Public HTML stock labels match the live
catalog API, sold-out details remain browsable, origin bundles match the tested
source and the public CDN serves the new styles/scripts. Native mobile browser
checks confirmed the final hydrated cards on both public domains.

Private verification reports are under
`/home/admin1/infra-local/migrations/card-stock-20261124/`; pre-deployment backups
are under `/root/storefront-card-stock-20261124/`.
