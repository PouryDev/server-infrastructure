# Iran address selectors

The storefront bundles 31 provinces and the city-name projection of all 1,672 city records from the official administrative workbook through the end of 1404, as published by [sajaddp/list-of-cities-in-Iran v3.1.2](https://github.com/sajaddp/list-of-cities-in-Iran/tree/a5e784cf9a815f8127fe18114add01d89dcdcd9c). No third-party service is contacted at runtime.

Data files: `dist/json/provinces.json` and `dist/json/cities.json`. All 211 numbered urban zones were verified to have exactly one unnumbered parent city in the same province and county; the selector exposes that parent city once. Two same-named city pairs within a province share a dropdown entry (گلوگاه in مازندران and کشکوییه in کرمان), resulting in 1,459 unique province/city name pairs. The upstream filtered dataset still includes 20 of these numbered zones, so this projection uses the complete source instead. Full street addresses and postcodes identify the destination.

The bundled data retains GPL-3.0 attribution and the upstream license in `assets/iran-locations.LICENSE.txt`; application source was not copied from the upstream project.

Source SHA-256 checksums:

- `provinces.json`: `01964b1c357eb21b0152382475357b40d3ca08057f08bba1a09b41161ac31a41`
- `cities.json`: `74cada3e81024bd9d253ba1e5c9d62a1b2310368c3dc6c615239c077b6efcd83`

Checkout and customer address forms share searchable province and city selectors. A city cannot be chosen before a province; changing the province clears the city. Existing saved addresses with historical spellings are retained in their own editor, without adding those spellings to the global catalogue or changing stored orders.

To refresh the data, verify a newer official source year, fetch both JSON files from a pinned upstream commit, update the grouped data in `assets/iran-locations.js`, update the counts/checksums here and in `tests/iran-locations.test.cjs`, and run the frontend tests. The asset is included in the storefront version hash.
