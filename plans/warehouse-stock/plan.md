# Stock in the analytics warehouse

Status: approved by the owner and built on 2027-01-01, in one branch and one pull request for all four changes. Step M5 of `plans/money-flows` was merged the same day, before this branch.

## Why

- `analytics` reads `listing.events` but drops the stock in it, so nobody can say how long a product was sold out.
- Cash orders (COD) never enter `order_facts`, so revenue and demand of sellers with many cash orders are too low.
- The seller sees a reorder point and not the stock beside it.

The retail flow of `tunguyenn99/zero-cost-enterprise-dwh` was read for ideas. Taken: a stock report per product and reports that add up. Not taken: its stack (Doris, Flink, Spark, Airflow, dbt), because DuckDB and the events already do that work.

## Decisions of the owner (2027-01-01)

| Question | Answer |
|---|---|
| On which day does a cash order count as sold? | The day it is completed, as the sold count of a listing does |
| When does the seller see the report? | In two steps: stock and time out of stock first, the columns that need sales after the cash sales |
| Comparison of the warehouse with its sources | A change of its own after M5. The shared job needs Postgres, which `analytics` has not, so it belongs to `order` |
| By which time is a cash order credited to a click, an experiment and the consent of the buyer? (asked after the review) | The time at which it was placed. Revenue stays on the completion |
| Where is the report? | A card on `/seller/analytics`, no new menu entry |

## Changes

| # | Change | Units | Starts | Merges |
|---|---|---|---|---|
| 1 | `stock-history` | analytics | now | any time |
| 2 | `seller-stock-report` | contracts, analytics, gateway, seller app | now, on the branch of 1 | after 1 |
| 3 | `cash-sales-in-the-warehouse` | contracts, order, analytics | tests and the analytics part now, on the branch of M5; the order part when `order-tells-the-stage` is built | after `order-tells-the-stage` of M5 is on `main` |
| 4 | `seller-stock-sales` | contracts, analytics, seller app | after 2 | after 2 and 3 |

Later, in `BACKLOG.md`: N-50 comparison with the sources, N-51 a forecast without the time out of stock, N-52 a longer window for cash orders.

## Where this meets other work

Read on 2027-01-01: `main` at `7143d3909`, M5 at `6f71828a1` (`feat/refund-feedback`).

| Place | Other work | Rule |
|---|---|---|
| `contexts/analytics/analytics/internal/events/order.go` (`undoFacts`), `undo_facts_test.go` | M5 changes one condition to `closes_goods` | Only change 3 touches them, on top of M5. Change 1 writes new files and `events/{listing,handlers}.go` |
| Spec `order-facts`, block "Each undo of an online sale is a set of compensating facts" | M5 changes the same block | The delta of change 3 is written on the text of M5. It is archived after M5; before that, task 1.1 compares the text again |
| `order.proto` | M5 uses `UndoDecided` 32 to 39; package R1 of `plans/logistics` removes the shipment messages | Change 3 takes `UndoDecided` 40 and `OrderCompleted` 12 to 15. Task 1.1 checks that they are still free |
| `contexts/ordering/order` | M5 rewrites the undo code, R1 removes `CreateShipment` | Change 3 touches `writeCompleted`, `events/order_completed.go` and one line of `events/undo.go`. It has no migration, so no migration number can collide |
| `edge/gateway/internal/edge/write_once_test.go` | M5 adds its three reads | Change 2 adds one line in the block of `analytics`; keep both sides |
| `apps/seller` | M5 changes the shell, the order page and the inbox | Change 2 touches only `/seller/analytics`, `StockCard.tsx` and `lib/gateway/analytics.ts` |
| `packages/web/**` | M5 owns it during the step | No change here writes to it |
| `FEATURES.yaml` of analytics, order, contracts, gateway, seller | M5 adds entries | Merge by entry id, never by taking one side; then `python tools/ci/parts.py repo` |
| `dev` | one release at a time | No deploy and no e2e on `dev` while another session releases |

Before every merge: take `origin/main` into the branch, run the tests of the touched units again, then open the pull request.
