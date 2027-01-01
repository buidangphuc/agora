## Why

Only an online payment writes a sale into `order_facts`. A cash order (COD) never appears, so the revenue, the best sellers and the demand forecast of a seller leave out what the courier collected. The README of `analytics` lists it as a known gap.

initiative: warehouse-stock

## What Changes

- `OrderCompleted` of a cash order carries its lines, what was paid for goods and what was undone before.
- `UndoDecided` says when a cash order was completed, so that an undo after it can be dated on the sale.
- `analytics` writes the sale of a cash order on the day it is completed, less what was undone before, and corrects it with every later undo.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `order-facts`: cash orders are sales, and their undos correct them.

## Impact

`contracts/platform/order/v1`, `contexts/ordering/order` (no migration), `contexts/analytics/analytics`. It stands on the change `order-tells-the-stage` of step M5 of `plans/money-flows`, which rewrites the same function and the same block of the spec.
The reports, the forecast, the feature store and the recommendations read `order_facts` and get the cash sales without a change of their own.

## Non-goals

- Cash sales of orders completed before this release. There is no production; the demo data can be made again.
- The GA4 relay. It keeps sending online purchases only.
- The sold count of a listing. It counts cash orders at completion already.
- The time of delivery as the day of the sale. The owner chose the completion.
- A change of the attribution window. A cash order is completed days after the click, so it is credited to a recommendation or a search only within the present window.

## Non-functional requirements

- An order is counted once, as an online or as a cash sale.
- For any mix of undos before and after the completion the net rows of a line are never below 0 and end at 0 when all goods are undone.
- No new topic, consumer, setting or call between services.

## Data classification

personal: the buyer id of a cash order enters the warehouse, as that of an online order does. The erasure re-keys it in the same rows, also for an event that comes after it.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Revenue of a seller | Tampering: a completion and an undo at the same moment count twice or not at all | Both take the lock of the order row; the completion reads the sums under it |
| Sales figures | Repudiation: a sale without its correction | Every undo after the completion carries the time of the sale |
| Buyer | Information disclosure: the id of an erased buyer comes back with a late event | `WriteOrderFacts` looks up the tombstone, a test covers it |

## Rollout and rollback

`order` first, then `analytics`; an older `analytics` skips the new fields. A cash completion written by an older `order` has no lines and is skipped with a warning. Rollback of `analytics` stops new cash sales; rows that exist stay right, because corrections are then missing only for them: reset the demo data after such a rollback.
