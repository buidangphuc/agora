## MODIFIED Requirements

### Requirement: Mutations on discovery routes give feedback

Every mutation initiated from the discovery routes (save search, create voucher) SHALL
show a pending state (`isLoading`, width preserved), a disabled state while pending or when the action is
already done, and a success toast or a message in place. Server Actions SHALL return `{ ok, error?, data? }` and call
`revalidatePath` for the route they change.

#### Scenario: Save search shows pending then toast

- **WHEN** a buyer activates "Lưu tìm kiếm" for query "ao"
- **THEN** the button shows a spinner and is disabled until the action settles, then a success toast appears
  and the saved list contains "ao"
- **VERIFIED BY**: `apps/buyer/src/features/search/SavedSearches.test.tsx` `shows pending, then a success toast and the saved item`

#### Scenario: Save search with empty query is rejected

- **WHEN** the buyer activates "Lưu tìm kiếm" with an empty query
- **THEN** the action returns `ok: false` with an `error`, a message in place is shown, and nothing is saved
- **VERIFIED BY**: `apps/buyer/src/features/search/SavedSearches.test.tsx` `disables saving without a keyword`

#### Scenario: Server action failure shows an error toast

- **WHEN** `saveSearchAction` returns `{ ok: false, error: "..." }`
- **THEN** a message in place with that message is shown and the button is enabled again
- **VERIFIED BY**: `apps/buyer/src/features/search/SavedSearches.test.tsx` `shows an error toast with the action error and re-enables the button`, `apps/buyer/src/features/search/actions.test.ts` `returns { ok: false, error } when the gateway fails`

### Requirement: Search bar suggests, submits and degrades

`SearchBar` SHALL submit to `/search?q=<term>` on Enter or button, SHALL debounce suggestion requests to
`/api/suggest` by 200ms, SHALL support keyboard navigation of suggestions (ArrowUp/ArrowDown/Enter/Escape)
with `role="combobox"`/`listbox`, and SHALL show trending keywords when the input is empty and focused. A
failed suggestion request SHALL hide suggestions without a message in place. An empty submit SHALL NOT navigate.
When the gateway call fails, `/api/suggest` SHALL answer 502 and log the kind of the error without the typed query.

#### Scenario: Submit navigates to search

- **WHEN** a visitor types "ao khoac" and presses Enter
- **THEN** the browser navigates to `/search?q=ao%20khoac`
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `submits the typed query to /search?q=`

#### Scenario: Empty submit is ignored

- **WHEN** the input is empty and the visitor presses Enter
- **THEN** no navigation happens
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `ignores an empty submit`

#### Scenario: Suggestion failure is silent

- **WHEN** `/api/suggest` returns an error
- **THEN** the suggestion list is hidden and the input keeps working
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `hides suggestions silently when the request fails`

#### Scenario: Keyboard selects a suggestion

- **WHEN** suggestions are open and the visitor presses ArrowDown then Enter
- **THEN** the first suggestion is submitted as the query
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `selects the first suggestion with ArrowDown then Enter`

#### Scenario: A failed suggestion call is visible to operators

- **WHEN** the gateway call behind `/api/suggest?q=ao` fails
- **THEN** the route answers 502 with an empty list and logs the kind of the error, and the log line does not hold the query
- **VERIFIED BY**: `apps/buyer/src/app/api/suggest/route.test.ts` `answers 502 and logs the kind of the error without the query`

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
- **THEN** every heart of the listing goes back, a message in place is shown and no success toast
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
