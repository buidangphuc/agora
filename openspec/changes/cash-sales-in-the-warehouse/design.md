## Context

`O` = `contexts/ordering/order/internal`, `W` = `contexts/analytics/analytics/internal`. Read on `main` at `7143d3909` and on M5 at `6f71828a1`.

- `writeCompleted` (`O/store/order_status.go`) runs in the transaction of the won move to COMPLETED. The order row in it holds `goods_paid` and `undone_goods`, and every undo updates these columns under the lock of the row.
- `UndoDecided.sale_paid_at` is unset for a cash order, and `undoFacts` (`W/events/order.go`) then writes nothing.
- A return needs `delivered_at`, not COMPLETED. So goods of a cash order can be undone before there is a sale.

## Goals / Non-Goals

Goals: one rule for the amounts of both kinds of sale; no row that stands below zero while it waits for its sale.
Non-goals: see the proposal.

## Decisions

**D1. The sale of a cash order is its completion.** Decision of the owner. It is the moment in which `order` counts the sold units too.

**D2. What was undone before is taken off in the same event.** An undo before the completion writes nothing, as today. `OrderCompleted` carries the running sum, and `analytics` writes the sale and its correction together.
Alternative: write the early undo and let the sale follow. Rejected: the correction would need a day of sale that does not exist yet, and the forecast reads the raw rows.

**D3. Fields**

| Message | Field |
|---|---|
| `OrderCompleted` | `repeated OrderLineItemFact items = 12` (only when `paid_online` is false), `int64 goods_paid = 13`, `int64 goods_undone = 14`, `bool goods_closed = 15` (an undo before the completion closed the goods), `google.protobuf.Timestamp placed_at = 16` |
| `UndoDecided` | `google.protobuf.Timestamp cash_sale_at = 40`: the completion of an order that was not paid online; unset before it and for an online order |

M5 takes `UndoDecided` 32 to 39. `goods_closed` is true when an earlier undo of the order had `closes_goods`; `goods_paid` and `goods_undone` cannot say it when vouchers paid all goods.

**D4. Rows of a cash completion.** For each line `i`:

| Row | Event id | Status | Quantity | Amount |
|---|---|---|---|---|
| sale | `<envelope id>-<i>` | PAID | q | q x unit price |
| undone before, when it changes something | `<envelope id>-undone-<i>` | REFUNDED | -q when `goods_undone` = `goods_paid` > 0, or `goods_closed` with `goods_paid` 0; else 0 | -target(`goods_undone`), or the whole line in the second case |

`target` is the function of the requirement "Each undo of an online sale is a set of compensating facts". All rows have `occurred_at` and `recorded_at` at the completion.

**D5. An undo after the completion** uses `undoFacts` as it is, with the sale time `sale_paid_at`, else `cash_sale_at`. Because `goods_undone` runs over the whole order, the steps add up: target(before completion) + the later differences = target(all).

**D6. PAID means sold.** The feature store reads only PAID rows, and the cash was collected. A status of its own would hide these sales from it. Nobody asks the warehouse for the kind of payment yet.

**D7. Order of the locks.** The completion is an UPDATE of the order row and returns the sums, so an undo is before it (in `goods_undone`, without `cash_sale_at`) or after it (not in `goods_undone`, with `cash_sale_at`), never both and never neither.

**D8. Two times of a cash order.** Decision of the owner (2027-01-01), after the review: the sale counts on the completion, but what led to the order, and the consent, are judged by its placement. Else a click after the order would get the purchase, an order before an experiment would convert, and an order placed while the buyer refused personalisation would enter his features.
`OrderCompleted.placed_at` = 16, the column `ordered_at` of `order_facts` (last, NULL but on the PAID rows of a cash sale) and `ordered_at` of `order_facts_net` = COALESCE(min(ordered_at), min(occurred_at)).

| Reader | Time |
|---|---|
| revenue by day, best sellers, platform summary, recent orders, stock report, forecast, repeat purchase of cohorts | `occurred_at`, as before |
| recommendation and search performance | order after the click: `ordered_at`; known at the end of the report: `occurred_at` |
| experiment readout | `ordered_at` |
| `user_activity` of the feature store | 30 days and `AS_OF`: `occurred_at`; after the last refusal: COALESCE(`ordered_at`, `occurred_at`) |

A cash order is completed days after the click, so these reports see it only when the buyer confirms the receipt within the window of the report, at most 7 days after the click. An order that the timer completes, 7 days after its delivery, never appears in them, and the conversion rate leaves it out. Accepted: no cash order appeared there before. A longer window is a change of its own.
The SQL of `user_activity` changes, so it becomes version 4 and version 3 goes, as the registry asks. An export without the column is read as NULL.

## Files

- `[MOD]` `contracts/platform/order/v1/order.proto`, `lifecycle_compat_test.go` (`orderCompletedF`), `undo_contract_test.go`
- `[MOD]` `O/events/order_completed.go`, one line in `O/events/undo.go`, `O/store/order_status.go` (`goods_closed` before the builder)
- `[MOD]` `W/events/order.go`; `[NEW]` `W/events/cash_facts_test.go`
- `[MOD]` `W/warehouse/{warehouse.go,duckdb/schema.go,duckdb/facts.go}`, `W/query/{duckdb,reports}.go`, `W/export/testdata/export_schemas.json`
- `[MOD]` `contexts/ai/featurestore` (`user_activity@v4`), the name of the view in `contexts/ai/recsys`
- `[MOD]` `e2e/tests/e2e/features/analytics/net_order_facts.feature`, READMEs, `FEATURES.yaml`

## Risks / Trade-offs

- M5 moves while this is written. Task 1.1 compares the text of the block, the field numbers and `undoFacts` again and comes before any code of `order`.
- Stock falls at the checkout and the cash sale is dated days later. A single day can look odd; over 30 days it evens out.
- An order that the older `order` completed has no sale, and a later undo of it carries `cash_sale_at`. Its negative rows are not in `order_facts_net`, and the forecast takes no unit below 0. It ends with the return window of these orders.
- Cash revenue jumps into the reports with the release. The note of the release says so.

## Migration Plan

No migration. Release `analytics`, then `ordering`; the proposal says what happens in between and after a rollback.

## Open Questions

None.
