# Runbook: reconciliation

Every night at 02:30 Vietnam time `payment` compares its books with the orders, and `order` compares its stock reservations with `listing`. Both only report. A difference is open when two runs at least 15 minutes apart saw it; the second run starts by itself. Item and run tables: `reconciliation_items` and `reconciliation_runs` in `payment_db` and `order_db`.

| Alert | Fires when |
|---|---|
| `ReconciliationOpenItems` | a rule has an open item for 5 minutes |
| `ReconciliationNotRunning` | no nightly run succeeded for 26 hours |

The series exist only for a service with `OTEL_ENABLED=true`.

## Read the items

```sql
SELECT rule, subject_id, ours, theirs, first_seen, last_seen
FROM reconciliation_items WHERE resolved_at IS NULL ORDER BY rule, first_seen;
```

`ours` is the side of the service that owns the table, `theirs` the other one. A row whose `last_seen` is less than 15 minutes after `first_seen` is not confirmed yet.

## Check again, or check another period

`/server reconcile -from 2026-01-01 -to 2026-01-31`, in the container of `payment` or `order`. Both days are included, in Vietnam time. The login of the service is enough: the command only reads and writes rows. It prints every difference it sees, confirmed or not, closes the items that are gone, and does not replace the nightly run. After a restore, run it in both services from the day before the backup.

## Rules of payment

An order counts as paid online when it has a `paid_at`, whatever its payment method. The other orders are held to `cod_share` only. The value of a payment is its money plus its xu.

### `order_payment`: an order has no payment, or one with another amount
`subject_id` is the order. Likely cause: the status of the order was changed by hand, or an event was applied to the wrong order. Compare `payment_transactions` of that order with `orders`. No tool repairs this; correct the side that is wrong after a second person looked at it.

### `payment_order`: the money was taken and the order did not follow
`subject_id` is the order. `not paid online` in `theirs` means that the order never saw the payment. Likely cause: the `PaymentSettled` or `OrderCancelled` event is stuck.
1. Look for the order in the outbox of `payment` and `order`: `go run ./packages/go/cmd/outbox-requeue -table payment_outbox_events -all` lists parked rows, see `docs/runbooks/alerts.md`.
2. Look for it in the dead-letter topic of the consumer and send it again with `packages/go/cmd/dlq-redrive`.
3. If the order is cancelled and no event is left, refund the payment as an admin.

### `return_refund`: a refunded return has no refund
`subject_id` is `<order>/<return>`. Likely cause: `order` has a decided return paid online (an `order_undos` row with channel `provider`) and its `UndoDecided` or `ReturnRefunded` event is stuck in the outbox of `order` or in the dead-letter topic of `payment.settlement`. Same steps as above.

### `settlement_entry`: the seller was credited wrongly or not at all
`subject_id` is the payment. No credit: the `OrderPaidEvent` is stuck, same steps as above. A wrong amount, seller or commission is a bug: keep the item, open a bug, and correct the balance with finance.

### `refund_entry`: the refunds of a payment do not add up, or an entry of the seller is wrong
`subject_id` is the payment. `ours` is what is stored, `theirs` what follows from the refunded value:
- the refunded money and xu against the sum of `payment_refunds`, and the xu against `undocalc.Share` of `packages/go/pkg/undocalc`;
- `wrong entries` names the refunds whose `REFUND_DEDUCTION` (money) or `XU_CLAWBACK` (xu) is missing or has another amount;
- `commission back` and `voucher back` are the sums of `COMMISSION_REVERSAL` and `PLATFORM_VOUCHER_CLAWBACK`. What is expected follows the refunds of the payment in their order: by goods for a refund booked from `UndoDecided` (`undo_goods_undone` of `undo_goods_paid`, and `undo_voucher_undone`; what is refunded above `undo_value_undone`, at most the sum of the `SELLER_OR_ADMIN` refunds so far, counts to the goods when goods were paid, and the voucher is then at least the share of those goods), by the refunded value for the others, and all of both once the payment is refunded in full. A refund of value 0 expects no entry unless it is the cancel of a free order.

All parts are written in one transaction, so this is a bug or a change by hand. Whether the xu came back to the buyer is not checked here: look for the refund key in the dead-letter topic `payment.events.promotion.dlq`.

### `payout_entry`: a payout has no debit, or a rejected one no reversal
`subject_id` is the payout. As `refund_entry`. Do not pay the payout before it is explained.

### `cod_share`: the platform share of a cash order is wrong
`subject_id` is the order, or `<order>/<return>`.
- An order without a stored sale: the `OrderCompleted` event is stuck in the outbox of `order` or in the dead-letter topic of `payment.settlement`. Same steps as `payment_order`.
- A return without a reversal, or without its entry: the same for `CodPlatformShareReversed`.
- A sale for an order that is not completed, or another amount: a bug. Keep the item, and correct the balance with finance.

## Rules of order

### `cancelled_order_stock`: a cancelled order still holds stock
`subject_id` is `<order>/<reservation>`. Likely cause: the release failed and the sweep of `order` cannot reach `listing`. Read the log of `order` for `reservation sweep`. When `listing` answers again, the sweep releases it.

### `live_order_stock`: the stock of an order was given back
The unit may be sold twice. Compare the stock of the listing with what the shop has, and tell the seller. No tool takes the unit back; the seller lowers the stock.

## `ReconciliationNotRunning`

Read the log of the service for `reconcile:`. The usual reason is that the other service does not answer: the run then changes nothing and is tried every 5 minutes.
