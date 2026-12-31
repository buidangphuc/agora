## Context

`P` = `contexts/payment/payment/internal`. Tables are in the design of `payment-answers-contract`, the fields of `OrderMoney` too. Today `P/reconcile/money.go` has seven rules; `return_refund` only asks whether a row exists, and `refund_entry` computes xu, voucher and commission from the sums of `payment` itself, with `RefundEntries`, `RefundSums` and `scanRefund` of `P/store`.

**Why it comes before the new writers.** `undo-answers` removes those functions, and `P/store/reconcile.go` is in the same package. The new comparison needs only the tables of migration 0007, the package `books` and the messages of the contract, so it can be built and tested before anything writes them. On this branch alone the nightly run would report every order. It is not released alone.

## Rules

`Rules` in `P/reconcile/money.go`, in this order:

| Rule | Subject | Compared | Status |
|---|---|---|---|
| `order_payment` | order | as today | stays |
| `payment_order` | order | a cancelled order with a settled payment that is not refunded in full is a difference only when every undo of the order is BOOKED | changed |
| `settlement_entry` | order | the batch `sale:<order_id>` of a paid online order has exactly the lines of `books.Sale` built from the settled payment, the platform discount and the shop discount of the order, and the rate of the batch; its seller is the one of the order. A cancelled order needs no sale | changed: the order in the place of the payment |
| `cod_share` | order | the `cod_sales` row and the batch of kind `cod_sale` of a completed cash order; none for every other order | changed: sale only |
| `undo_booking` | undo | each undo of `OrderMoney.undos` has a BOOKED row with the same parts, bearer and channel, and `order` has its version; `before_value` is the sum of the undos before it; `payment` has no undo that `order` does not name; the refunded money and xu of a payment that is settled (PAID, PARTIALLY_REFUNDED, REFUNDED) are the sums of the undos whose `payment_id` names it | new |
| `undo_transfer` | undo | the money of a PROVIDER undo, or the late money of an unpaid cancel, equals the amount of its transfer, and `transfer_state` is the one of that transfer | new |
| `undo_batch` | undo | when the order was credited (below): the batch `undo:<undo_id>` has the lines of `books.Undo.Batch(commission of the sale)`, and none when the function gives none; before the credit no batch. The compensation as below | new |
| `order_zero` | order | see below | new |
| `ledger_batch` | batch | the lines of every batch of the period sum to 0, and it has at least one | new |
| `released_order` | order | `returns_closed_at` is set exactly when `released_orders` has the order | new |
| `payout_entry` | payout | the batch `payout:<id>` of the amount, and `payout:<id>:back` exactly when it is REJECTED | changed |

**Credited** (`undo_batch`, `order_zero`). Online: the batch `sale:<order_id>` exists. Cash: `cod_sales` has the order. A cash sale without xu and voucher has no batch, and a compensation in cash or its return on such an order must be checked all the same.

**Late money** (`undo_booking`). An unpaid cancel whose payment was void before the money came has its `payment_id`, but that payment is CANCELLED and has refunded nothing: the money goes back as money that fits no order. The sums are not compared for it; `undo_transfer` compares the late money. A plain unpaid cancel has no `payment_id`. When the settlement won the race, the payment is REFUNDED and its sums are those of the undo.

**Compensation** (`undo_batch`). For an undo borne by AGORA: the compensation equals what the undo batch took, for a lost cash parcel `goods_value + platform_voucher_goods`; the cash part exists when `order` shows CASH_DONE and the order was credited. When a booked undo ends the order (`books.Undo.EndsOrder`), the goodwill undos are checked together: their compensations and what was taken back sum to 0.

**`order_zero`.** For a credited order whose booked undos take the whole value and the whole platform voucher: the sum of its SELLER entries is minus the sum of its COMPENSATION entries, and COMMISSION, BUYER_MONEY, XU_COST and VOUCHER_COST each sum to 0. So the seller ends at exactly 0, or at what Agora paid him for a parcel that it lost.
A return of all goods that leaves the shipping fee with the seller does not take the whole value, so it is not held to this rule; `undo_batch` checks each of its undos.

An undo that is WAITING or REFUSED is a difference of `undo_booking` after two runs, like every other. Its alert from `order-reads-answers` comes first; the item is the second net, for a gauge that is missing.

## Reads

| Function of `P/store/reconcile.go` | Reads |
|---|---|
| `SettledUpdated`, `SettledPayments` | `payment_transactions` with the sale batch by order id |
| `CashSales` | `cod_sales` with the sale batch; it also says which cash orders are credited |
| `Undos(ctx, orderIDs)` | `payment_undos` with its transfer |
| `Entries(ctx, orderIDs)` | batches and entries of the orders, for `undo_batch`, `settlement_entry`, `order_zero` |
| `Released(ctx, orderIDs)` | `released_orders` |
| `BatchErrors(ctx, from, to, ids)`, `PayoutErrors` | own books of the period |

Both services are read at different moments. A difference counts when two runs at least 15 minutes apart saw it, as today, so an answer that is on its way is not reported. `changedOrders` also finds an order through `order_undos.updated_at`, and `settledPayments` finds the orders of `payment_undos` updated in the period.
## Files

| File | What happens |
|---|---|
| `P/store/reconcile.go`, `P/reconcile/money.go` | written new; statuses and kinds reach SQL as parameters |
| `P/reconcile/money_test.go` | one test for each rule. A helper writes the rows of an order and its batches with `books.Write`, the test then breaks one thing by SQL |
| `P/reconcile/goodwill_share_test.go` | its cases (goods that vouchers paid, a refund of shipping) become cases of `TestConsistentBooksGiveNoItem`; the file goes |
| `P/store/reconcile_snapshot_test.go` | the read of one moment, on the new queries |
| `P/store/undo_agreement_test.go` | loses its call of the comparison here, because its books come from the old writers; `undo-answers` puts it back on the new ones |
| `docs/runbooks/reconciliation.md` | a section for each rule |

Nothing outside of these files calls the old functions of `reconcile.go` except `P/app/reconcile.go`, which keeps its call of `reconcile.Money`.

## The runbook

| Rule | What to do |
|---|---|
| `undo_booking` | a missing row or an older version: call `RetryUndoBooking`. REFUSED: the table of codes in `alerts.md`. Other parts: a bug |
| `undo_transfer` | an older state in `order`: `RetryUndoBooking`. Another amount: a bug |
| `undo_batch` | when only the cash part of a compensation is missing: `RetryUndoBooking` first, the question carries the state of the cash. Everything else: keep the item, open a bug |
| `released_order`, `order` only | the `OrderReturnsClosed` was parked, and the money of the seller is held until it comes. See below |
| `released_order`, `payment` only | a bug or a change by hand |
| `order_zero`, `ledger_batch`, `settlement_entry`, `cod_share`, `payout_entry` | a missing sale: the event is stuck, as today. A wrong amount: keep the item, open a bug. Until M8 there is no legal way to correct a wallet, so the sentence "correct the balance with finance" goes |

**A release that `payment` did not get.** `order` writes `OrderReturnsClosed` once, and `RetryUndoBooking` does not repeat it.
1. `dlq-redrive -dlq-topic order.events.payment-settlement.dlq -dry-run`, then without `-dry-run`. The topic keeps a record for about 7 days, the default of the broker: `infra/gitops/platform/infra/redpanda.yaml` sets no time for this topic. The nightly run reports the item after the first night, so there is time.
2. Parked in the outbox of `order`: `outbox-requeue`.
3. After 7 days neither has it. Then a second person confirms the order, and `UPDATE orders SET returns_closed_at = NULL WHERE id = '<order>' AND returns_closed_at < now() - interval '8 days'` lets the sweep write the event again within a minute. The outbox of `order` drops a published row after 7 days, so the same event id is accepted; before that it would be dropped in silence, hence the 8 days. `payment` and `referral` store a release once.

## Worked numbers

The order of plan section 7 after a return, a goodwill refund of 20000 borne by Agora and the return of the rest with shipping:

| Account | Sale | Undos | Compensation | Taken back | Sum |
|---|---|---|---|---|---|
| SELLER | +456650 | -456650 | +21393 | -21393 | 0 |
| COMMISSION | +22350 | -22350 | | | 0 |
| VOUCHER_COST | -50000 | +50000 | | | 0 |
| XU_COST | -37000 | +37000 | | | 0 |
| BUYER_MONEY | -392000 | +392000 | | | 0 |
| COMPENSATION | | | -21393 | +21393 | 0 |

With a lost parcel in the place of the last return, COMPENSATION is -21393 - 347122 = -368515 and SELLER +368515: what the sale still gave him after the first return.

## Decisions

- The rules compare with `order` and not with a second calculation inside `payment`: since M4 `payment` copies the parts, and a copy agrees with itself.
- `settlement_entry` names the order now. The batch has the order as its key, and the runbook starts from the order in every other rule.
- The tests of the rules build their books with `books` and not through the service, so that they are red and green in this change. `undo-answers` runs `TestAnySeriesBooksTheSameInBothStores` with the comparison after every step, on books that the service wrote.
- The release has no automatic repeat in this step. The item names it after one night and the redrive heals it; a repeat needs an answer of `payment` to a release, which is a message of its own. It is an open point in `run/wave-4.md`.
