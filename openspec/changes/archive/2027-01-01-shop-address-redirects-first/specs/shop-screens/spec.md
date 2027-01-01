## MODIFIED Requirements

### Requirement: A shop page has one address

`/shop/<value>` SHALL accept a shop id, an owner id and a slug. A shop id SHALL draw the page; the other two SHALL lead to the address with the shop id and keep the query, with an HTTP redirect before anything of the page is sent. The canonical address, the sitemap and links from screens that know the shop SHALL use the shop id. WHEN no shop is found, the page SHALL treat the value as an owner id and draw as today. WHEN `shop` does not answer, the page SHALL say so and offer to try again. Products, follow button, chat, rating, badges and bundles SHALL keep using the owner id.

#### Scenario: Shop address: An old share link
- **WHEN** a visitor opens `/shop/<owner id>?sort=price_asc` and then `/shop/<slug>`
- **THEN** both land on `/shop/<shop id>`, the first with its query, and the page shows the name and the products of the shop
- **VERIFIED BY**: `e2e/tests/e2e/features/shop/shop_everywhere.feature` `Shop address: An old share link`

#### Scenario: Shop address: Unknown value
- **WHEN** the value belongs to a seller without a shop
- **THEN** the page shows the label from the id and the products, without a redirect
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `draws a seller without a shop as before`

#### Scenario: Shop address: No answer
- **WHEN** `shop` does not answer
- **THEN** the page shows a message with a way to try again and does not search with a wrong id
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `offers to try again when the shop cannot be read`

#### Scenario: Shop address: The redirect comes before the page
- **WHEN** a visitor opens `/shop/<owner id>` or `/shop/<slug>`
- **THEN** the server answers 307 with the address of the shop id, and the page is loaded once
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/layout.test.tsx` `leads an owner id to the shop id and keeps the query`, `leads a slug to the shop id, also without the path header`, `no loading boundary above the layout sends a page before the redirect`
