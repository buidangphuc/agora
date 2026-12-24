## Why

Every screen that shows listing cards from ids (search, recommendations, favourites, a shop page, the seller's ads) called
`GetListing` once per card: a search page of 24 hits made 24 calls. `ListListings` ordered by id, which is random, so the home
feed described as new products showed any products. The personal row, the block most likely to interest a returning buyer, sat
below the whole feed.

## What Changes

- New RPC `ListingService.BatchGetListings`: up to 100 ids in one call, with the visibility rules of `GetListing`. The answer
  keeps the order of the request and has no descriptions. The gateway forwards it as a public read.
- `buyer`, `seller` and the web template read their cards with it instead of one call per card.
- `ListListings` returns the newest listing first, for every caller. Its cursor carries the creation time and the id.
  Migration `0002_newest_first_index` adds the index for it. `ListMyListings` keeps its order and cursor.
- Home page: the personal row follows the flash sale, and the feed is titled "Sản phẩm mới" with the link "Xem thêm sản phẩm".
- Gaps G2 and G7 of `docs/frontend/gaps.md` are closed.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `listing-read-visibility`: batch read of listings, newest-first list.
- `domain-go-sdk`: cursor format of `ListListings`, second migration.
- `ui-discovery`: order of the home page, title of the feed, one call for the cards of a screen.

## Impact

- `contracts`: one RPC and two messages, additive.
- `listing`: `internal/rpc`, `internal/listing`, `internal/store`, one migration, README, FEATURES.yaml.
- `gateway`: one forwarder.
- `buyer`, `seller`, `web`: gateway modules, the screens that read cards, the home page, FEATURES.yaml.
- `e2e`: one new scenario.
- A `ListListings` cursor issued before this change is refused with `InvalidArgument`. Pages hold no cursor for longer than a
  visit, and there is no production.

## Non-goals

A sort parameter for `ListListings`; title and price in `SearchHit`; batch reads between services; an experiment on the
order of the home page.

Follow-up, not in this change: limit the number of variants, the length of a variant name and SKU, and the number and length
of image keys when a listing is created or updated.

## Non-functional requirements

- A page of cards makes one listing call for up to 100 ids, and one more for each further 100.
- A batch read makes at most two database queries, whatever the number of ids.
- One batch has at most 100 ids and no descriptions. This removes the largest usual field but does not bound the size of an
  answer: variant names, SKUs, the number of variants and image keys have no limit, so listings with very large values can
  pass the gRPC message limit and fail the whole batch.
- One failed batch loses all cards of the block where one failed call used to lose one card. Each screen keeps the failure
  behaviour it had: the block is hidden, the title falls back to the id, or the error page is shown.
- `ListListings` reads a page from the index `(status, created_at DESC, id DESC)`.

## Rollout and rollback

Run the migration, then deploy `listing`, `gateway` and the web apps in this order: an app older than the gateway keeps
working, a newer one needs the RPC. The down migration drops the index; the query works without it.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| listing ids | request of `BatchGetListings` | opaque ids, not logged | choose the cards | none |
| listing card (title, price, stock, images, seller id) | answer of `BatchGetListings` | public while the listing is published | show the cards | none |
| creation time of a listing | cursor of `ListListings` | public | continue the page | none |

No new personal data is stored, sent or logged.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Drafts, rejected, held and banned listings | A stranger reads them through the batch | The rule of `GetListing` is applied to each row |
| Existence of an unpublished listing | The answer tells a hidden id from an unknown one | Both are left out in the same way |
| Moderation note and screen flags | They leak through the batch | Each row is mapped for its reader as in `GetListing` |
| Database and gateway | One anonymous call asks for a very large set | At most 100 ids, checked before any query; the gateway rate limit applies |
| List query | A forged cursor changes the filter or breaks the query | The cursor holds only a time and an id, sent as query parameters; anything else is `InvalidArgument` |
