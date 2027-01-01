## Why

`listing` announces every stock change on `listing.events`, and `analytics` reads that topic, but it keeps only the seller, category, price and status. So nobody can say how long a product was sold out, and a day without stock looks like a day without demand.

initiative: warehouse-stock

## What Changes

- A table `stock_facts` in the warehouse: the stock of a listing or variant after each change, append-only.
- It is filled from `ListingStockChanged` (a hold, a release, an expired hold) and from `ListingChanged` (an edit of the seller). Neither alone is complete.
- Two views: `stock_current`, one row per sellable unit, and `stock_spells`, how long each stock value lasted.
- `listing-replay` fills the table for the past as far as the topic reaches.

## Capabilities

### New Capabilities
- `stock-facts`: how stock changes reach the warehouse and how they are read.

### Modified Capabilities

None.

## Impact

`contexts/analytics/analytics` only. No contract, topic, consumer group, setting or call between services changes.

## Non-goals

- A report or an RPC (`seller-stock-report`).
- An export to Parquet and a change of the forecast.
- Warehouses, goods receipts and purchase orders. Agora has one stock number per unit.
- Deleting old stock facts.

## Non-functional requirements

- An event that is delivered twice adds nothing.
- The listing consumer keeps its group, its dead-letter topic and its retry budget of 25 s.
- A batch is committed only after both the listing rows and the stock facts are stored.

## Data classification

internal: listing ids, variant ids, stock numbers and times. No person is named. The seller is found through `listing_sellers`, which the erasure already covers.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Stock history | Tampering: an event is delivered twice or late | The event id is the key of a row; order is by the time of the event and not of arrival |
| Listing consumer | Denial of service: one broken record stops the topic | It goes to the dead-letter topic, the rest of its batch is stored |
| Stock of a seller | Information disclosure | No reader is added here; logs carry the fingerprint of the key only |

## Rollout and rollback

One release of `analytics`, then `server resend` of `listing` once, so that every listing is known. Rollback is the previous version; the table stays and is not read.
