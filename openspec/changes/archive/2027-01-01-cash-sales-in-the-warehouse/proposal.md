## Why

Only an online payment writes a sale into `order_facts`. A cash order (COD) never appears, so the revenue, the best sellers and the demand forecast of a seller leave out what the courier collected. The README of `analytics` lists it as a known gap.

initiative: warehouse-stock

## What Changes

- `OrderCompleted` of a cash order carries its lines, what was paid for goods and what was undone before.
- `UndoDecided` says when a cash order was completed, so that an undo after it can be dated on the sale.
- `OrderCompleted` also says when the order was placed: clicks, experiments and the consent of the buyer are judged by that time.
- `analytics` writes the sale of a cash order on the day it is completed, less what was undone before, and corrects it with every later undo.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `order-facts`: cash orders are sales, and their undos correct them; the time of the order is kept beside that of the sale.
- `recsys-online-evaluation`, `analytics-experiment-reports`: a cash order is credited by its placement.
- `feature-materialization`, `recommendations`: `user_activity@v4`; the consent cut uses the placement.
- `ops-cockpit`: what a sale is.
- `ml-stores-erasure`: the name of the view.

## Impact

`contracts/platform/order/v1`, `contexts/ordering/order` (no migration), `contexts/analytics/analytics`. It stands on the change `order-tells-the-stage` of step M5 of `plans/money-flows`, which rewrites the same function and the same block of the spec.
`contexts/ai/featurestore` and `contexts/ai/recsys` (the version of one view). The other reports and the forecast get the cash sales without a change of their own.

## Non-goals

- Cash sales of orders completed before this release. There is no production; the demo data can be made again.
- The GA4 relay. It keeps sending online purchases only.
- The sold count of a listing. It counts cash orders at completion already.
- The time of delivery as the day of the sale. The owner chose the completion.
- A change of the attribution window. A cash order appears in the reports of recommendations and search only when it is completed.

## Non-functional requirements

- An order is counted once, as an online or as a cash sale.
- For an order whose sale is in the warehouse and any mix of undos before and after the completion the net rows of a line are never below 0 and end at 0 when all goods are undone.
- No new topic, consumer, setting or call between services.

## Data classification

personal, the same kinds as for an online order:

- What: the buyer id with the lines of a cash order (listing, variant, quantity, price) in `OrderCompleted`, and one row per line in `order_facts`.
- Who gets it: every consumer of `order.events` receives the record, and a dead-letter topic can hold a copy for 7 days; only `analytics` reads the lines. From the warehouse: the Parquet export, the feature store and the recommendations, and sums without ids in the reports. Not GA4.
- Erasure: the rows are re-keyed to the pseudonym, also for an event that comes later. An account with an open order cannot be erased.
- Retention: none for rows of orders, as today; question DL-10 of the DPO list.
- Basis: the open questions DL-1 and DL-2 of the DPO list cover the use of order rows; this change widens it from online to cash orders.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Revenue of a seller | Tampering: a completion and an undo at the same moment count twice or not at all | Both take the lock of the order row; the completion reads the sums under it |
| Sales figures | Repudiation: a sale without its correction | Every undo after the completion carries the time of the sale |
| Buyer | Information disclosure: the id of an erased buyer comes back with a late event | `WriteOrderFacts` looks up the tombstone, a test covers it |

## Rollout and rollback

`analytics` first, then `order`. The new `analytics` skips a cash completion of the older `order`, which has no lines, and counts it as a decode failure; an undo of the older `order` has no `cash_sale_at` and corrects nothing. `featurestore` writes `user_activity@v4` before the next run of `recsys`; the nightly jobs run in that order. The other order of `analytics` and `order` works too: completions that the older `analytics` reads in between give no sale.

An undo can therefore name a sale that the warehouse never got: of an order completed before the release, or while `analytics` was rolled back. Its rows are negative without a PAID row, and `order_facts_net` shows no such order, so no report falls below its sales. The forecast reads the raw rows: the units of that listing on that day can be too low, never below 0.

Rollback of `order` alone: later undos of cash sales are not corrected, so these sales stay too high. Rollback of `analytics` alone: the sales and corrections of that time are missing. After either one reset the demo data of both contexts together.
