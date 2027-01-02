## MODIFIED Requirements

### Requirement: Shared listing grid and card are the single product tile

`ListingGrid` and `ListingCard` SHALL render every product tile on the discovery routes. A card SHALL use
`Image` with `aspect="square"`, show title (14px, two-line clamp), `PriceTag` (brand colour) with the real price only, a Freeship `Tag`
when the listing is actually free-ship, rating (12px) only when the gateway returns a review aggregate with
count > 0, and a favorite button whose state follows what the buyer saved. A card SHALL NOT show a sold count unless the gateway returns one, and SHALL
NOT show a strike-through price, a discount badge or a MALL badge. The first 6 cards of a
page SHALL load their image eagerly; all later cards SHALL use `loading="lazy"`. `ListingGrid` SHALL render
2 columns at 375px, 3 at `sm`, 4 at `md`, 6 at `lg`, and an `Empty` when `listings` is empty. Public props of
both components SHALL remain backward compatible so other phases can keep using them.

#### Scenario: Card reserves its image box

- **WHEN** a `ListingCard` is rendered before its image has loaded
- **THEN** the image container already has a 1:1 box and the card's height does not change when the image loads
- **VERIFIED BY**: `apps/buyer/src/features/listing/ListingCard.test.tsx` `reserves a 1:1 image box`; `e2e/tests/e2e/features/frontend/discovery_ui.feature` `Card reserves its image box`

#### Scenario: Image fallback keeps the layout

- **WHEN** a listing has no image or the image fails to load
- **THEN** a placeholder is shown inside the same 1:1 box
- **VERIFIED BY**: `packages/web/ui/src/adapters/Image.test.tsx` `the box is square before and after a failed load and the fallback shows`

#### Scenario: Below-the-fold images are lazy

- **WHEN** a grid of 24 cards is rendered
- **THEN** images of cards 1-6 are not `loading="lazy"` and images of cards 7-24 have `loading="lazy"`
- **VERIFIED BY**: `apps/buyer/src/features/listing/ListingCard.test.tsx` `loads the first 6 images eagerly and the rest lazily`

#### Scenario: Empty grid offers a way out

- **WHEN** `ListingGrid` receives an empty list with an `empty` message
- **THEN** an `Empty` block shows that message and a suggestion to change keywords or filters
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBlocks.test.tsx` `shows Empty with a clear-filters action on zero results`

#### Scenario: Listing without reviews shows no rating or sold count

- **WHEN** a `ListingCard` is rendered for a listing with no review aggregate
- **THEN** no rating stars, no rating number and no sold count are rendered
- **VERIFIED BY**: `apps/buyer/src/features/listing/ListingCard.test.tsx` `renders no rating, no sold count and no fabricated promo without reviews`

#### Scenario: Card shows only the real price

- **WHEN** a `ListingCard` is rendered for a listing priced 1,250,000, including one above 5,000,000 or with a
  brand keyword in its title
- **THEN** exactly one price is shown, there is no strike-through price, no discount badge and no MALL badge
- **VERIFIED BY**: `apps/buyer/src/features/listing/ListingCard.test.tsx` `shows only the real price and never a MALL badge`

#### Scenario: Card layout works at 375px

- **WHEN** a grid is rendered in a 375px wide viewport
- **THEN** it shows 2 columns, no horizontal page scroll, and no text smaller than 12px

## ADDED Requirements

### Requirement: A favorite heart shows what is saved and answers honestly

A favorite button SHALL show whether the signed-in buyer saved the listing. The app SHALL read the saved ids once after a
page is shown, up to 500, and make no call per card and none for a guest. It SHALL tell success only after the server
answered, and SHALL put the heart back when the call fails. The button SHALL be at least 44 px to touch and carry the
state in `aria-pressed`, with the name "Yêu thích" or "Bỏ thích".

#### Scenario: A saved listing has a full heart

- **WHEN** a signed-in buyer opens a page with cards of a listing that he saved and of one that he did not
- **THEN** the saved ids are read once after the page is shown, the heart of the saved one is full with `aria-pressed="true"` and the name "Bỏ thích", and the other one is empty with the name "Yêu thích"
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `fills the hearts of saved listings with one read for the page`; `e2e/tests/e2e/features/engagement/favourite_hearts.feature` `A saved listing has a full heart and a click empties it`

#### Scenario: The read of saved ids stops at 500

- **WHEN** a buyer has saved more than 500 listings
- **THEN** the ids are read in pages of 100 and the reading stops at 500
- **VERIFIED BY**: `apps/buyer/src/features/engagement/actions.test.ts` `walks the cursor in pages of 100 until the last one`; `apps/buyer/src/features/engagement/actions.test.ts` `stops at 500 ids`

#### Scenario: A heart works before the ids are known

- **WHEN** a buyer clicks a heart while the saved ids are not yet read
- **THEN** the heart carries no `aria-pressed` before the click and the listing is saved
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `is neutral until the ids are known and still saves on a click`

#### Scenario: A failed read leaves the hearts empty

- **WHEN** the read of the saved ids fails
- **THEN** the hearts are empty and no error is shown
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `leaves hearts empty and says nothing when the read fails`

#### Scenario: A guest who clicks a heart goes to the login

- **WHEN** a guest clicks a heart
- **THEN** he goes to the login with the current page as return address, no toast is shown, and no read or write of favorites is made
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `sends a guest to the login, without a read, a call or a toast`; `e2e/tests/e2e/features/engagement/favourite_hearts.feature` `A guest who clicks a heart signs in and comes back`

#### Scenario: All hearts of a listing change at once

- **WHEN** a buyer clicks one of two hearts of one listing
- **THEN** both change at once and take no second click, and the success toast appears only after the answer
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `changes all hearts of a listing at once and tells success after the answer`

#### Scenario: A failed save puts the hearts back

- **WHEN** the call of a heart fails
- **THEN** every heart of the listing goes back, an error toast is shown and no success toast
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `goes back in every heart when the call fails`; `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `puts back what the heart was, so that later ids still decide`

#### Scenario: The product page starts from its server value

- **WHEN** the product page renders a listing that the server says is saved
- **THEN** its heart is full, and the other hearts of that listing are full too; when the server cannot read it, the saved ids decide
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `starts the product page from its server value and shares it`; `apps/buyer/src/lib/gateway/engagement.test.ts` `isFavorite says nothing when the call fails`

#### Scenario: The favourites page starts full

- **WHEN** the buyer opens `/favorites`, or one of its collections
- **THEN** every heart of `/favorites` is full at once, and a heart of a collection item that is not saved is empty
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/favorites/page.hearts.test.tsx` `starts every heart full`; `apps/buyer/src/app/(shop)/favorites/page.hearts.test.tsx` `does not claim a heart for an item of a collection`; `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `starts full every heart of a listing the page names as saved`

#### Scenario: Another account sees none of the hearts

- **WHEN** the session of one buyer ends in a tab that showed his hearts
- **THEN** the hearts are empty, and a late answer for that buyer changes no heart of the next one
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `forgets the hearts of one account when another signs in`; `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `drops a late answer of the account that left`

#### Scenario: A heart is large enough to touch

- **WHEN** a heart is rendered
- **THEN** its button is at least 44 px high and wide
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `is at least 44 px to touch`
