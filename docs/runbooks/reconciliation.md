# Runbook: reconciliation

Every night at 02:30 Vietnam time `payment` compares its books with the orders, and `order` compares its stock reservations with `listing` and lists the orders that hang on the road. Both only report. A difference is open when two runs at least 15 minutes apart saw it; the second run starts by itself. Item and run tables: `reconciliation_items` and `reconciliation_runs` in `payment_db` and `order_db`.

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

An order counts as paid online when it has a `paid_at`, whatever its payment method. The other orders are held to `cod_share` for their sale. The value of a payment is its money plus its xu. The subject of a rule about an undo is `<order>/<undo>`. The books are `ledger_batches` with `ledger_entries` and `payment_undos`. No tool changes a booked amount: until M8 there is no legal way to correct a wallet, so an item stays open until the bug behind it is fixed.

### `order_payment`: an order has no payment, or one with another amount
`subject_id` is the order. Likely cause: the status of the order was changed by hand, or an event was applied to the wrong order. Compare `payment_transactions` of that order with `orders`. No tool repairs this; correct the side that is wrong after a second person looked at it.

### `payment_order`: the money was taken and the order did not follow
`subject_id` is the order. `not paid online` in `theirs` means that the order never saw the payment. Likely cause: the `PaymentSettled` or `UndoDecided` event is stuck.
1. Look for the order in the outbox of `payment` and `order`: `go run ./packages/go/cmd/outbox-requeue -table payment_outbox_events -all` lists parked rows, see `docs/runbooks/alerts.md`.
2. Look for it in the dead-letter topic of the consumer and send it again with `packages/go/cmd/dlq-redrive`.
3. If the order is cancelled, send the `UndoDecided` record again: `outbox-requeue` for a parked row of `order`, `dlq-redrive` for a dead letter. When neither has it, keep the item and open a bug.

### `settlement_entry`: the sale of an order is missing or wrong
`subject_id` is the order. `no batch`: the `OrderPaidEvent` is stuck, same steps as `payment_order`. A wrong amount, seller or commission is a bug: keep the item and open a bug.

### `cod_share`: the sale of a cash order is wrong
`subject_id` is the order. Without a stored sale: the `OrderCompleted` event is stuck in the outbox of `order` or in the dead-letter topic of `payment.settlement`, same steps as `payment_order`. A sale for an order that is not completed, or another amount: a bug. Keep the item.

The button "Ghi sổ lại" is shown only for a refused undo, one that has waited 15 minutes or more, or a transfer on its way for 3 days or more. For any other undo, staff with `refund.decide` call `OrderService.RetryUndoBooking` with the `undo_id`, the part of `subject_id` after the slash. "Ask again" below means the button where it is shown and this call otherwise.

### `undo_booking`: an undo of `order` and the one of `payment` differ
`subject_id` is `<order>/<undo>`, or the order when its refunded money fits no undo.
- No booking, or a version that `order` does not have: ask again.
- A refused undo: the table of codes in `docs/runbooks/alerts.md`.
- Other parts, a value before it that is not the sum of the earlier undos, an undo that `order` does not name, or a refunded amount that is not the sum of the undos: a bug. Keep the item.

### `undo_transfer`: the transfer of an undo does not fit
`subject_id` is `<order>/<undo>`. An older state in `order`: ask again. Another amount, another state in `payment` or no transfer: a bug.

### `undo_batch`: the ledger of an undo is wrong
`subject_id` is `<order>/<undo>`. When only the cash part of a compensation is missing: ask again first, the question carries the state of the cash. Everything else: keep the item and open a bug.

### `cash_debt`: the wallet of a seller is held for a ruling and should not be, or the other way round
`subject_id` is `<order>/<undo>`. An open debt must exist exactly for the cash that `order` calls `SELLER_OWES_RULED`. Ask again: the question carries the state of the cash. Another amount, or an undo that `order` does not name: a bug. Keep the item.

### `released_order`: only one service released the order
`subject_id` is the order. Released in `payment` only is a bug or a change by hand. Released in `order` only means that the `OrderReturnsClosed` was parked, and the money of the seller is held until it comes:
1. `go run ./packages/go/cmd/dlq-redrive -dlq-topic order.events.payment-settlement.dlq -dry-run`, then without `-dry-run`. The topic keeps a record for about 7 days, the default of the broker: `infra/gitops/platform/infra/redpanda.yaml` sets no time for this topic. The nightly run reports the item after the first night, so there is time.
2. Parked in the outbox of `order`: `outbox-requeue`.
3. After 7 days neither has it. Then a second person confirms the order, and `UPDATE orders SET returns_closed_at = NULL WHERE id = '<order>' AND returns_closed_at < now() - interval '8 days'` lets the sweep write the event again within a minute. The outbox of `order` drops a published row after 7 days, so the same event id is accepted; before that it would be dropped in silence, hence the 8 days. `payment` and `referral` store a release once.

### `order_zero`: an order that was undone as a whole does not end at 0
### `ledger_batch`: a batch does not sum to 0, or has no entry
### `payout_entry`: a payout has no batch, or a rejected one no batch that returns it
`subject_id` is the order, the batch or the payout. A wrong amount or a missing part is a bug: keep the item and open a bug. Do not pay a payout before it is explained.

## Rules of order

### `cancelled_order_stock`: a cancelled order still holds stock
`subject_id` is `<order>/<reservation>`. Likely cause: the release failed and the sweep of `order` cannot reach `listing`. Read the log of `order` for `reservation sweep`. When `listing` answers again, the sweep releases it.

### `live_order_stock`: the stock of an order was given back
The unit may be sold twice. Compare the stock of the listing with what the shop has, and tell the seller. No tool takes the unit back; the seller lowers the stock.

`written off` in `ours` means a parcel that was lost or damaged: its stock must stay committed, and `listing` released it. Do not run a release sweep for it.

### `undelivered_order`: an order hangs on the road
`subject_id` is the order. It is SHIPPED, was handed over more than 14 days ago, and neither a delivery nor an end of its parcel was heard. The rule reads every such order, whatever the period. Search in this order:
1. `ParcelNotCreated` or `ParcelHandOverWaiting`: there is no parcel.
2. `ParcelEventRefused`: `order` refused the news of the parcel.
3. `ParcelEventWaiting`: `order` has not applied it yet.
4. A parcel that really is still on its way.
5. Then the way out for staff, see `ParcelEventRefused` in `docs/runbooks/alerts.md`. The item closes when the order moves on.

### `returned_stock`: the units that came back differ
`subject_id` is `<order>/<reservation>`. `ours` names the units of the returns that `order` reads as returned and as owed, `theirs` the units that `listing` took back. `listing` may have from the returned ones to the returned and owed ones together: an owed unit whose answer was lost is already back.

- `listing` has fewer than `order` reads as returned: the shop misses stock. Compare with what the shop has on the shelf and tell the seller, who raises the stock. No tool sends the units again.
- `listing` has more: the units may be sold twice. A bug; keep the item, tell the seller to compare the stock.
- Units that stay owed are not an item. They raise `StockReturnOwed`, see `docs/runbooks/alerts.md`.
- The nightly run does not see a mark that turns from OWED to RETURNED 3 days or more after the last change of the order. Check that order by hand, see `StockReturnOwed` in `docs/runbooks/alerts.md`.

## `ReconciliationNotRunning`

Read the log of the service for `reconcile:`. The usual reason is that the other service does not answer: the run then changes nothing and is tried every 5 minutes.
