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

An order counts as paid online when it has a `paid_at`, whatever its payment method. The other orders are held to `cod_share` for their sale. The value of a payment is its money plus its xu. The subject of a rule about an undo is `<order>/<undo>`. The books are `ledger_batches` with `ledger_entries` and `payment_undos`. No entry is changed or deleted. A wrong wallet is put right by a new batch, see [Correct a wallet](#correct-a-wallet); every other item stays open until the bug behind it is fixed.

### `order_payment`: an order has no payment, or one with another amount
`subject_id` is the order. Likely cause: the status of the order was changed by hand, or an event was applied to the wrong order. Compare `payment_transactions` of that order with `orders`. No tool repairs this; correct the side that is wrong after a second person looked at it.

### `payment_order`: the money was taken and the order did not follow
`subject_id` is the order. `not paid online` in `theirs` means that the order never saw the payment. Likely cause: the `PaymentSettled` or `UndoDecided` event is stuck.
1. Look for the order in the outbox of `payment` and `order`: `go run ./packages/go/cmd/outbox-requeue -table payment_outbox_events -all` lists parked rows, see `docs/runbooks/alerts.md`.
2. Look for it in the dead-letter topic of the consumer and send it again with `packages/go/cmd/dlq-redrive`.
3. If the order is cancelled, send the `UndoDecided` record again: `outbox-requeue` for a parked row of `order`, `dlq-redrive` for a dead letter. When neither has it, keep the item and open a bug.

### `settlement_entry`: the sale of an order is missing or wrong
`subject_id` is the order. `no batch`: the `OrderPaidEvent` is stuck, same steps as `payment_order`. A wrong amount, seller or commission is a bug: open a bug, then correct the wallet. For a wrong seller see [A sale that was booked for the wrong seller](#a-sale-that-was-booked-for-the-wrong-seller).

### `cod_share`: the sale of a cash order is wrong
`subject_id` is the order. Without a stored sale: the `OrderCompleted` event is stuck in the outbox of `order` or in the dead-letter topic of `payment.settlement`, same steps as `payment_order`. A sale for an order that is not completed, or another amount: a bug. Open it, then correct the wallet when the item has an amount.

The button "Ghi sổ lại" is shown only for a refused undo, one that has waited 15 minutes or more, or a transfer on its way for 3 days or more. For any other undo, staff with `refund.decide` call `OrderService.RetryUndoBooking` with the `undo_id`, the part of `subject_id` after the slash. "Ask again" below means the button where it is shown and this call otherwise.

### `undo_booking`: an undo of `order` and the one of `payment` differ
`subject_id` is `<order>/<undo>`, or the order when its refunded money fits no undo.
- No booking, or a version that `order` does not have: ask again.
- A refused undo: the table of codes in `docs/runbooks/alerts.md`.
- Other parts, a value before it that is not the sum of the earlier undos, an undo that `order` does not name, or a refunded amount that is not the sum of the undos: a bug. Keep the item.

### `undo_transfer`: the transfer of an undo does not fit
`subject_id` is `<order>/<undo>`. An older state in `order`: ask again. Another amount, another state in `payment` or no transfer: a bug.

### `undo_batch`: the ledger of an undo is wrong
`subject_id` is `<order>/<undo>`. When only the cash part of a compensation is missing: ask again first, the question carries the state of the cash. Everything else is a bug: open it, then correct the wallet. One item holds all faults of one undo, and one correction carries their sum.

### `cash_debt`: the wallet of a seller is held for a ruling and should not be, or the other way round
`subject_id` is `<order>/<undo>`. An open debt must exist exactly for the cash that `order` calls `SELLER_OWES_RULED`, and for the cash it calls `SELLER_SAYS_PAID` with `cash_ruled` (a ruling made the seller owe it, and he reported it as paid). Ask again: the question carries the state of the cash. Another amount, or an undo that `order` does not name: a bug. Keep the item.

### `released_order`: only one service released the order
`subject_id` is the order. Released in `payment` only is a bug or a change by hand. Released in `order` only means that the `OrderReturnsClosed` was parked, and the money of the seller is held until it comes:
1. `go run ./packages/go/cmd/dlq-redrive -dlq-topic order.events.payment-settlement.dlq -dry-run`, then without `-dry-run`. The topic keeps a record for about 7 days, the default of the broker: `infra/gitops/platform/infra/redpanda.yaml` sets no time for this topic. The nightly run reports the item after the first night, so there is time.
2. Parked in the outbox of `order`: `outbox-requeue`.
3. After 7 days neither has it. Then a second person confirms the order, and `UPDATE orders SET returns_closed_at = NULL WHERE id = '<order>' AND returns_closed_at < now() - interval '8 days'` lets the sweep write the event again within a minute. The outbox of `order` drops a published row after 7 days, so the same event id is accepted; before that it would be dropped in silence, hence the 8 days. `payment` and `referral` store a release once.

### `order_zero`: an order whose goods are all undone leaves its seller a wrong amount
`subject_id` is the order. He should have the shipping that was not undone, with the part of the platform voucher that paid it, plus what Agora compensates; for a cash order only the xu and voucher part of it. A bug: open it. Correct the other open items of the order first and run the comparison, `order_zero` mostly goes by itself. Correct it through its own item only when no other item of the order needs money. It also speaks when an order with a corrected commission is undone later: the undo took back the wrong commission, so the correction has to go back as well.

### `ledger_batch`: a batch does not sum to 0, or has no entry
`subject_id` is the batch. A bug: keep the item and open a bug.

### `payout_entry`: the batch of a payout, its way back or its transfer code is missing or wrong
`subject_id` is the payout. Each payout needs the batch of its amount. A `REJECTED` or `FAILED` one also needs a way back of the same amount: to the seller, or to Agora when his account is erased. A `PENDING`, `PROCESSING` or `COMPLETED` one has no way back, and a `COMPLETED` one has a transfer code. The text names each wrong part and never the status, which still moves. A wrong amount or a missing part is a bug: open it, then correct the wallet. Do not approve or pay a payout before it is explained. A payout whose own batch is missing ("no batch") is not corrected in the wallet while it is `PENDING` or `PROCESSING`: its way back would answer `PAYOUT_NOT_BOOKED` and the payout could not end. Open a bug for it. After a correction the item stays away when the payout is paid and comes back when its way back is wrong too.

### `adjustment_entry`: a correction has no batch or another amount, or a batch no correction
`subject_id` is the correction. A bug: keep the item and open a bug.

### `seller_debt`: the stored debt does not fit the wallet
`subject_id` is the debt, or the last batch of the wallet when there is no debt. A bug: open it. A missing row follows with the next entry of the seller.

### `erased_wallet`: the wallet of an erased account is not 0
`subject_id` is a batch. Take the balance out with a correction below 0 that names this batch; when that batch was corrected before, name the batch of that correction (`adjustment:<id>`). The form opens with the amount of the batch: change it to the balance.

### Find the seller
The items of `settlement_entry`, `cod_share`, `undo_batch`, `order_zero` and `payout_entry` show their seller in the list of the admin app. For the others, run in `payment_db`:

| Subject | Query |
|---|---|
| a batch (`erased_wallet`, `seller_debt` without a debt, `ledger_batch`) | `SELECT seller_id FROM ledger_batches WHERE batch_id = '<subject>'` |
| a payout (`payout_entry`) | `SELECT seller_id FROM payout_requests WHERE id = '<subject>'` |
| a debt (`seller_debt`) | `SELECT seller_id FROM seller_debts WHERE id = '<subject>'` |
| a correction (`adjustment_entry`) | `SELECT seller_id FROM wallet_adjustments WHERE id = '<subject>'` |
| an order, or an undo by the part before `/` | `SELECT DISTINCT seller_id FROM ledger_batches WHERE order_id = '<order>'`, and the same for `cod_sales`, `released_orders`, `payment_undos` |

## Correct a wallet

Staff with `wallet.adjust`, never in the own wallet.

1. First send a missing event again: a wallet is never corrected for a booking that its event would still write, and the call refuses it. A cash part is asked for again. Find the bug.
2. Before you correct a line that has no item, run the comparison for the period of the order. An item names the exact amount, a line only its whole batch, and an item can be named after two runs at least 15 minutes apart. When the line was corrected first, the next run takes that into account: it reports nothing when the amount was right, and otherwise an item with the rest. Correct the line that is wrong and not another line of the order, because only its own item knows of the correction.
3. The form opens with the amount: what the seller should have less what he has, earlier corrections included. Check it against the order and change it when it is wrong. An item without a proposed amount has a right wallet: open a bug. "Chạy đối soát trước" means that the order was corrected since the last run; the call refuses such an item too.
4. Name the item in `/admin/adjustments` or `/admin/wallets`. Take a line of the wallet only when no item names the fault, for example for the wrong seller of a sale: the form then opens with the whole batch taken back. Only the named item is settled. Tick a further item of the same order only when it is the same fault under another rule.
5. Each batch and each item is corrected once. To change a correction, correct its own batch `adjustment:<id>` from its line in the wallet. An item of `order_zero` can be named again after the next run, and only when no other item of the order needs money.
6. The item closes at the next run, and `ReconciliationOpenItems` fires until then. `/server reconcile` for the period closes it at once.
7. "Người bán đã xóa tài khoản" at an item: his wallet lacks money, but nobody can withdraw it, so nothing is booked and the money stays with Agora. Write the item and its amount into a ticket. The item stays open, in the list and in the gauge, until the owner decides about such money.

### A sale that was booked for the wrong seller

Two corrections, one right after the other and before the next nightly run. First the right seller, through the item `settlement_entry`: he needs a batch, a cash sale, a release or an undo of this order with his id. Then the wrong one, through the batch `sale:<order>`. In the other order the item can close before the right seller has his money, and then nothing names him. "Once" counts for each seller. Without anything of the order with the right seller, wait for its release or open a bug, and correct nobody yet.

## A seller pays a debt back

Look for the transfer and book all of it, also when it is more than the debt or when sales have covered the debt since; the rest stays in his wallet. Only for an erased seller book at most the debt and send the rest back from the bank account.

Before you confirm, read the corrections of this seller and look for the same amount and day: the form asks for no reference of the bank, and nothing else shows that a colleague has booked this transfer. "Số dư ví đã đổi" means that something was booked since the form opened; the form then shows the latest corrections. After that it books what you confirm, also the same transfer a second time.

A transfer that was booked twice is corrected through the batch `adjustment:<id>` of the second by minus its amount. A repayment with a wrong amount is never booked again: correct its own batch `adjustment:<id>` by the difference.

## Write off a debt

Decide the open payouts of the seller first. When the bank returns a payout after a write-off, the returned money is his to withdraw although Agora gave up the debt for it: correct the batch `adjustment:<id>` of the write-off by minus the smaller of both amounts.

## A transfer was made for a payout that failed

"Completed" answers `PAYOUT_MONEY_IS_BACK`: the payout was recorded as not sent, and its money is back in the wallet. Search the statement of the bank for the transfer code of the payout.

When the money left, open the line of the way back in the wallet. The form holds the batch `payout:<id>:back` and minus the amount: confirm it. The batch names the payout and the payout its code, so nothing else has to be written down.

- When an item of `payout_entry` of this payout was corrected before, the batch is refused with `ADJUSTMENT_ALREADY_MADE`: correct the batch `adjustment:<id>` of that correction by minus the amount.
- When the payout is in the list "Tiền trả về không có chủ", its money went to Agora and no wallet is corrected. The payout stays in that list, and a ticket holds the fact.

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
