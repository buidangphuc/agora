## Decisions

### D1. Contract

`BatchUpdateOffers(idempotency_key, updates)`. An `OfferUpdate` names a listing and optionally a variant and has a `PriceChange{price,
expected_price}`, a `StockChange{delta, expected_stock}` or both. The expected value is in the same message as the change, so neither can
be sent alone. The answer has one `OfferResult` per update, in the order of the request, with the stored price and stock.

### D2. One transaction per listing

The row of the listing is locked first, as reservations do. Then every update of the listing is checked against the locked rows. If one
is refused, nothing of that listing is written: the refused update has its reason and the others `NOT_APPLIED`. Else price and stock are
written with one `ListingChanged`. Another listing is not affected.

`expected_stock` decides nothing. A sale in between is not a conflict, because the delta still gives the right stock.

### D3. A save that is sent twice

`offer_update_results` has one row per seller, key and listing with the results, written in the transaction of D2. A save that broke off after
some listings can be sent again: the finished ones answer from the table, the others are applied. The row also has a hash of the updates;
the same key with other updates of that listing is `INVALID`. `ReservationSweeper` deletes rows older than one day. The rows go away with
their listing, so an erasure removes them too.

### D4. Rules that stay

Price limits are the ones of `UpdateListing`. A price change starts no review. Banned and held listings are `LOCKED`. An admin follows the
owner rule here and can change only own listings.

### D5. The screen

| Data / State | Owner | Type | Lifecycle |
|---|---|---|---|
| listings of the page | server component | props | refreshed after a save |
| typed values per row | `QuickEditTable` | React state, text | until saved or discarded |
| results per row | `QuickEditTable` | React state | until the row is edited or saved again |
| key and payload of a save without an answer | `QuickEditTable` | ref | until an answer arrives |

- The product table stays a server component. The client component shows it, or the editor in its place.
- While a save has no answer the inputs are locked and the only action is to send the same save again.
- The filter is hidden while editing. Links ask before they leave with changes, and so does closing the tab. The back button of the
  browser cannot be intercepted by the router and does not ask.
