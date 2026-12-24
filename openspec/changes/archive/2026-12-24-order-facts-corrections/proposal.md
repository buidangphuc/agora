## Why

`order_facts` receives a row when an order is paid and nothing when the order is cancelled or its return is refunded. Seller
revenue, platform GMV, buyer reports and the demand forecast therefore count sales that no longer exist. ADR-0013 says that a
compensating fact corrects this; it was never built.

## What Changes

- `OrderCancelled` and `ReturnRefunded` carry the order lines and the sale time. `ReturnRefunded` also carries the goods value of
  the order and the refunded sum so far.
- `analytics` appends one compensating row per line, dated on the day of the sale. A cancel reverses the whole line. A refund
  reverses the share of the goods value that was refunded; the units are reversed when the goods are fully refunded.
- One view, `order_facts_net`, holds the net sales. Every report reads it.
- The forecast job sums sales and corrections. The feature store ignores corrections, because they carry the time of the sale.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `order-lifecycle-contract`: the new event fields.
- `order-facts`: the values of the fields, the compensating rows, the view and the seller's figures.
- `demand-forecast-job`: net units instead of PAID rows only.
- `analytics-experiment-reports`, `ops-cockpit`: purchases and GMV without cancelled sales.
- `feature-materialization`: PAID rows only.

## Impact

- `contracts`, `order`, `analytics`, `forecast`, `featurestore`, ADR-0013, e2e. No database migration in `order`.
- `payment`, `notification`, `referral` and `search` read none of the new fields.
- The local warehouse gets two columns. Its old rows are not converted: reset the volume.

## Non-goals

Sales paid on delivery, which never enter `order_facts`; a refund made directly with `RefundPayment`, which is no order event;
revenue days in Vietnam time (they are cut at UTC midnight); corrections for features and training data.

## Non-functional requirements

- The rows of a correction do not depend on the order in which events arrive, and a redelivered event adds no row.
- A full refund in any number of returns reverses exactly the line value, with integer arithmetic only.
- The refund reads the lines and the running sum in its own transaction, under the order row lock that it already takes.
- The three report calls keep their limit of 2 s at the 95th percentile.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `items`, `paid_at` | `OrderCancelled`, `ReturnRefunded` (`order.events`) | business record linked to an order | correct the sale | as the topic |
| `goods_amount`, `cumulative_refunded_amount` | `ReturnRefunded` (`order.events`) | business record linked to an order | share of the refund | as the topic |
| `line_amount`, `recorded_at` | `order_facts` (`analytics`) | business record linked to an order | net sales | as the order facts |

No new personal data. Correction rows keep `buyer_id` and `seller_id`, so an erasure finds them; a correction that arrives
after the erasure is stored with the pseudonym.

## Threat model

| Threat | Mitigation |
|---|---|
| Tampering: a buyer or seller lowers or raises a seller's revenue | the amounts are read from the order database, never from a request |
| Tampering: an event is delivered twice or out of order | stable event ids, and sums that do not depend on the order |
| Tampering: two refunds at the same time carry the same sum | the order row lock is held from before the status change to the commit |
| Denial of service: a goods value of 0 divides by zero | the event is a decode failure and goes to the dead-letter topic |
| Information disclosure: logs or reports show who cancelled | logs carry no raw user id, and the reports return aggregates only |

Residual risk: figures of past days go down after a cancel, which a seller may notice. If a sale event was dead-lettered, its
correction has no effect until the sale is replayed.

## Rollout and rollback

- Deploy `order` and `analytics` together. An event without lines, written by an older `order`, is skipped and counted.
- Rolling back needs no data change in `order`. The warehouse keeps two columns that older code does not read; the older
  queries would count correction rows, so reset the local warehouse.
