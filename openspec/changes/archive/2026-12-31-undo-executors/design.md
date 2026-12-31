## Context

Paths of `payment` are relative to `contexts/payment/payment/internal`, of `promotion` to `contexts/growth/promotion/internal`. Today:

- `settlement/handler.go:228` `impossibleUndo` knows CANCEL and RETURN; everything else is "a kind and channel that do not fit". `payment/undo.go:22` `BookUndo` books every other PROVIDER undo as a return.
- `classify` (`settlement/handler.go:357`) parks `ErrNotSettled` and `ErrInvalidAmount`; every other error is retried for 25 seconds and then parked, which holds the partition for that time.
- `payment_refunds_zero_only_return_chk` (`0001_init.up.sql:111`) allows an applied 0 for `RETURN` and for the cancel of a free order only.
- `reconcile/money.go:300` builds the key of a refunded return as `return:<return_id>`.
- `store/reservation.go:319` `Release` moves `reserved` to `released` and refuses a committed hold. A voucher counts its use in `vouchers.used` and, per buyer, in the committed rows.

## Migrations

`contexts/payment/migrations/payment/0005_goodwill_refunds.up.sql` (0004 is `undo_parts`):

```sql
ALTER TABLE payment_refunds
    DROP CONSTRAINT payment_refunds_zero_only_return_chk,
    ADD CONSTRAINT payment_refunds_zero_chk CHECK (
        amount + xu_amount > 0 OR source IN ('RETURN', 'SELLER_OR_ADMIN') OR (source = 'ORDER_CANCEL' AND requested_amount = 0)
    );
```

`contexts/growth/migrations/promotion/0004_voucher_used_check.up.sql` (0003 is `shop_status`):

```sql
ALTER TABLE vouchers ADD CONSTRAINT vouchers_used_check CHECK (used >= 0);
```

Down: the old constraint back (it fails when a goodwill row of 0 exists; down files are for tests); drop `vouchers_used_check`.

## Booking a goodwill refund

| Kind, channel | Call | Mode |
|---|---|---|
| GOODWILL, PROVIDER | `ApplyRefund` key `undo_id`, source `SELLER_OR_ADMIN`, `SourceID` = the id without `rpc:`, reason `goodwill`, `Requested` = `asked_value`, `Value` = `value`, `Undo` = the sums of the event | `RefundClamp` |
| GOODWILL, SELLER_CASH | `ReverseCodShare{ReturnID, OrderID, SellerID, Xu, Voucher}`; nothing when their sum is 0 | as a cash return |

`impossibleUndo` parks a GOODWILL when the id is not `rpc:` followed by a `ValidRefundID` (`payment/refund.go:30`), `value` is 0, `value > asked_value`, the channel is NONE, `return_id` is empty for SELLER_CASH or set for PROVIDER, or
`borne_by` is AGORA. The last one can not come from the `order` of M3; without the rule the seller would pay what staff promised for Agora.

`classify` also makes `ErrRefundIDConflict` and `ErrInvalidRefund` permanent: neither heals by a repeat. `BookUndo` becomes a method of the required interface `Applier`, so a wiring mistake does not compile instead of
acknowledging every undo.

**Goods that vouchers paid.** `refundTargets` (`store/clawback.go:50`) returns the whole commission and voucher share for every refund that completes the payment. With `goods_paid = 0` the payment is only the shipping fee, so a goodwill refund of it would charge the
seller the voucher of goods that the buyer keeps. The first rule becomes

```go
case refunded >= value && (r.Undo == nil || r.Undo.GoodsPaid > 0 || r.Undo.AllGoods || min(direct, refunded-r.Undo.ValueUndone) > 0):
```

A payment that a direct refund unseen by `order` helped to complete is still closed with both: it reads REFUNDED, so no later undo writes an entry. Otherwise the rule for `GoodsPaid == 0` already gives no commission and the voucher sum of the event. `RefundEntries`, which the credit path and the reconciliation use, calls the same function, and the copy of the rule in `store/undo_agreement_test.go` follows. With
`goods_paid > 0` nothing changes: `RefundPayment` can still refund beside `order` until `one-decider-removal`.

**A goodwill refund is not a direct refund.** It has the source `SELLER_OR_ADMIN`, but `order` counted it. The sum that bounds what `order` had not seen (`sumDirectRefunds`, `RefundEntries`, the in-memory `takenBackLocked`)
leaves out the refunds with undo sums; else a parked undo booked after a goodwill refund takes voucher and commission back for goods that are not undone.

The wire of the payment does not change: `PaymentRefund.source` SELLER_OR_ADMIN, `source_id` the refund id. `reason` is the fixed word `goodwill`, as `return_refunded` and `order_cancelled` are.

`PaymentRefunded` still goes out for it until `one-decider-removal`; `promotion` then returns the xu under the key that `order` uses, so the second call gives 0.

## Reconciliation

`return_refund` looks for `r.GetUndoId()` in `payment_refunds`, and `returnKey` goes. `order` fills the field for returns since `one-decider-contract`, so that change has to be released first. The subject is `<order>/<undo_id without its prefix>`: the return id as today, the refund id for a goodwill refund. `cod_share` needs no change:
`valued_returns` of a goodwill refund in cash carries its return id, which is the key of `cod_share_reversals`.

## Releasing a voucher

```go
// Release frees a hold. A hold that was committed gives its use back to the voucher.
func (r *PostgresReservationRepository) Release(ctx context.Context, reservationID string) (bool, error)
```

One transaction: `SELECT voucher_id, status FROM voucher_reservations WHERE reservation_id = $1 FOR UPDATE`. No row: false. `ReservationReleased`: true. Else `UPDATE voucher_reservations SET status = $2` with the constant as parameter, because `sqlguard` of
`origin/main` refuses a typed status in the SQL of this unit, and only for a row that was `ReservationCommitted`
`UPDATE vouchers SET used = used - 1, updated_at = now() WHERE id = $1`. Two conditional UPDATEs would not do: a commit between them makes both miss, `order` reads "refused", clears its mark and the voucher is lost.

`ends_at`, `active` and `archived_at` are not read: a returned voucher keeps its own end date and may be of no use any more (D1). The comment of `ReleaseReservation` in `promotion.proto` says so. The in-memory store does the same.

## Races

| Race | What decides |
|---|---|
| Goodwill and cancel of one order | their order in `order.events`: both have the key order id |
| Goodwill parked, the cancel booked, the goodwill sent again | the cancel took all that was left; the goodwill is recorded with 0 and nobody is charged twice |
| Goodwill before the seller's credit | the row with its sums; the credit writes the entries |
| Goodwill in cash before `OrderCompleted` is read | the reversal waits for the share, as for a return |
| Commit against release of a hold | the row lock. Commit first: the release takes the use back. Release first: the commit answers false. Both end at `released` with the use of before |
| Release twice | the second sees `released`, answers true and leaves the count |
| A late commit after a release (a repeated `PaymentSettled`) | the commit moves `reserved` rows only and answers false |
| Release against a new reservation of the last use | the reservation counts under the advisory lock of the voucher and reads `used` before or after the release, never half |

## Worked numbers

The order of plan section 7: 392000 dong and 37000 xu, goods 397000, shipping 32000, platform voucher 50000, commission 22350, credit 479000 before commission.

| Step | Value | Money | Xu | Voucher entry | Commission entry | Sums in the event (goods, voucher) |
|---|---|---|---|---|---|---|
| return | 82396 | 75290 | 7106 | -10377 | +4638 | 82396, 10377 |
| goodwill, goods 20000 | 20000 | 18275 | 1725 | -2519 | +1126 | 102396, 12896 |
| return of the rest | 326604 | 298435 | 28169 | -37104 | +16586 | 397000, 50000 |
| or: goodwill, shipping only, on the untouched order | 32000 | 29241 | 2759 | 0 | 0 | 0, 0 |
| then the cancel | 397000 | 362759 | 34241 | -50000 | +22350 | 397000, 50000 |

An order whose voucher of 100000 paid all goods, shipping 30000, commission 5000, credit 130000 before commission, `goods_paid` 0:

| Step | Value | Money | Voucher entry | Commission entry | `all_goods_undone` | Seller after it |
|---|---|---|---|---|---|---|
| goodwill, all shipping, after shipping | 30000 | 30000 | 0 | 0 | false | 95000 |
| or: goodwill 29999 before shipping | 29999 | 29999 | 0 | 0 | false | 95001 |
| then the cancel | 1 | 1 | -100000 | +5000 | true | 0 |

The seller ends at 0 in every series that closes the goods.

## Order of the build

Two parts without a common file: `payment` and `promotion`. They can be built side by side. `contracts/event_types_contract_test.go` does not change here: both units already name what they read.
