## Context

`W` = `contexts/analytics/analytics/internal`. Lines on `main` at `7143d3909`.

| Event | Written when | Stock in it |
|---|---|---|
| `ListingStockChanged` | reserve, release, sweep (`emitStockChanges`, listing store) | base stock, and only the variants that changed |
| `ListingChanged` | every other write, an edit of stock included | the whole listing with all variants |

Both are built inside the transaction that changes the stock, carry absolute values and the key `listing_id`. `search` already orders them by `occurred_at`.

## Goals / Non-Goals

Goals: a history that is right when events come twice, late or in another order; no second consumer.
Non-goals: see the proposal.

## Decisions

**D1. A table of its own, append-only.**

```
stock_facts
  event_id      VARCHAR    "<envelope id>/<variant id>"; the variant id is empty for a listing without variants
  listing_id    VARCHAR
  variant_id    VARCHAR    '' for the stock of the listing itself
  stock         INTEGER
  full_listing  BOOLEAN    the event named every variant (ListingChanged)
  occurred_at   TIMESTAMP
  ingested_at   TIMESTAMP
```

No seller id: a seller is joined through `listing_sellers`, so the erasure has one place less to care for.
Alternative: columns on `listing_sellers`. Rejected: it keeps the last state only.

**D2. One sellable unit, one series.** A listing with variants is sold by variant, and its own `stock` says nothing. So an event of a listing with variants gives a row per variant, and no row for the listing. An event without variants gives one row with an empty `variant_id`.
`ListingStockChanged` without variants can also come from a listing that has variants; `stock_current` leaves that row out by D3.

**D3. `stock_current` follows the last full event.** The units of a listing are those in its newest row group with `full_listing`. A removed variant is not in it and so leaves the view. The stock of a unit is its newest row by `(occurred_at, event_id)`. A listing without a full event keeps all its known units.

**D4. `stock_spells` is the history in intervals.** One row per fact: `listing_id`, `variant_id`, `stock`, `started_at`, `ended_at`, with `ended_at` the start of the next fact of the unit, or the first later full event that does not name the unit if that comes first; NULL when there is neither. Without the second rule the time in which a listing was sold by variant counts for the listing itself. Readers cut it to their window. Equal neighbours are not merged, because sums do not need it.

**D5. A deleted listing adds no row.** `ListingChanged(DELETED)` is no stock change. Readers take the status from `listing_sellers`.

**D6. The same handler, two writes.** `NewListingHandler` takes a writer with `UpsertListingSellers` and `WriteStockFacts` and calls both before it returns. They are two transactions. A failure of the second returns an error, the batch comes again, and both writes are idempotent. `listing-replay` uses the handler already and needs no code.

**D7. Negative stock is an undecodable record**, as in `search`. The column never holds a number that cannot be. The same holds for a `ListingStockChanged` without a listing id and for an event without an event id, because its rows could not be told apart. Such a record gives no listing row either.

## Files

- `[NEW]` `W/warehouse/stock.go`, `W/warehouse/duckdb/stock.go` with its test, `W/events/stock.go` with its test
- `[MOD]` `W/warehouse/duckdb/schema.go` (the table and the views in `schemaSteps`), `W/events/handlers.go` (`NewListingHandler`), `W/app/seams.go`, `W/app/listing_replay_test.go`, README, `FEATURES.yaml`
- Not touched: `W/events/order.go`, which step M5 changes

## Risks / Trade-offs

- Holds of a checkout that is not finished lower the stock for at most the 15 minutes of a reservation, and may show a short time out of stock. It is true: nobody else could buy then.
- The history of a unit starts with its first event that `analytics` reads: a stock change, an edit or the resend at the release. Readers get `started_at` and must say since when they know a unit.
- Each edit of a listing writes a row per variant, also when no stock changed. Accepted: a row is small, and comparing with the last row would break on late events.

## Migration Plan

Deploy `analytics`, then run `server resend` of `listing` once: it sends a full `ListingChanged` of every listing, and the live consumer reads it. So every unit is known, also of a listing whose events the topic no longer holds. `listing-replay` (with the consumer stopped, DuckDB lock) adds the history that the topic still has; it is optional. No way back is needed for data.

## Open Questions

None.
