## Context

Paths are relative to `contexts/payment/payment/internal` unless they start with another folder. Today:

- `settlement/handler.go:96-124` routes `OrderCancelled` (217), `ReturnRefunded` (198) and `CodPlatformShareReversed` (180).
- `payment/settlement.go:81` (cancel, remainder mode), `:101` (return, clamp mode), `:131` (void an unpaid payment), `:168` (cash share).
- `store/refund.go:214` `ApplyRefund`: payment row lock, replay by key (`:230`), `Plan` (`:124`), row, transfer (`:254`), wallet (`bookRefund`, `:354`), `PaymentRefunded` (`:277`).
- Commission and voucher go back by the refunded value: live in `bookRefund` (`:373-391`), with a later credit in `store/settlement.go:209` through `RefundEntries` (`store/clawback.go:39`).

## Migration `contexts/payment/migrations/payment/0004_undo_parts.up.sql`

The next free number is 0004 (0003 is `account_status`).

```sql
ALTER TABLE payment_refunds
    ADD COLUMN undo_goods_paid     BIGINT,
    ADD COLUMN undo_goods_undone   BIGINT,
    ADD COLUMN undo_voucher_undone BIGINT,
    ADD COLUMN undo_all_goods      BOOLEAN,
    ADD COLUMN undo_value_undone   BIGINT,
    ADD CONSTRAINT payment_refunds_undo_chk CHECK (
        num_nonnulls(undo_goods_paid, undo_goods_undone, undo_voucher_undone, undo_all_goods, undo_value_undone) IN (0, 5)
        AND (undo_goods_paid IS NULL OR (undo_goods_undone BETWEEN 0 AND undo_goods_paid AND undo_voucher_undone >= 0 AND undo_value_undone >= 0))
    );
```

Down: drop the constraint and the five columns. All five are NULL for a direct refund and for a refund booked from an older event. `payment_undos` (M4) replaces the table.

## Interfaces

```go
// store/refund.go
type UndoSums struct {
	GoodsPaid, GoodsUndone, VoucherUndone int64
	AllGoods                              bool
	ValueUndone                           int64 // before_value + value: the value undone according to order
}
type RefundRequest struct { /* as today */ ; Value int64; Undo *UndoSums }  // Value is read only when Undo is set
type Refund struct        { /* as today */ ; Undo *UndoSums }

// payment/undo.go
type Undo struct {
	ID, OrderID, SellerID, ReturnID string
	Kind                            orderv1.UndoKind
	Channel                         orderv1.UndoChannel
	Value, Money, Xu, Voucher       int64
	AskedValue                      int64
	Sums                            store.UndoSums
}
func (s *Service) BookUndo(ctx context.Context, u Undo) error

// settlement/handler.go
const UndoDecidedEventType = "platform.order.v1.UndoDecided"
type UndoBooker interface { BookUndo(ctx context.Context, u payment.Undo) error }
```

`handleUndoDecided` uses the pattern of `handleShareReversed`. It is permanent (parked) when: `undo_id`, `order_id` or `seller_id` is empty; a part is negative;
`value != money + xu` or `value != goods_value + shipping_value`; `goods_undone > goods_paid`; kind RETURN with channel PROVIDER and
`value > asked_value` (`ValidateRefundRequest` refuses it too, so that both stores agree with `payment_refunds_applied_chk`); kind RETURN without `return_id`; `undo_id` is not `cancel:<order_id>` or
`return:<return_id>`; the pair of kind and channel is not in the table below.

## What each undo does

| Kind, channel | Call | Mode |
|---|---|---|
| CANCEL, PROVIDER | `ApplyRefund` key `undo_id`, source `ORDER_CANCEL`, reason `order_cancelled` | `RefundRemainder`: all that is left, so a return whose event is parked does not stay unpaid |
| CANCEL, NONE | `VoidCancelledOrder(order_id)`, unchanged | its fallback refunds `cancel:<order_id>` when the payment was settled meanwhile |
| RETURN, PROVIDER | `ApplyRefund` key `undo_id`, source `RETURN`, `SourceID` = return id, reason `return_refunded`, `Requested` = `asked_value` | `RefundClamp` with the value of the event |
| RETURN, SELLER_CASH | `ReverseCodShare{ReturnID, OrderID, SellerID, Xu, Voucher}`; nothing when `xu + platform_voucher = 0` | `ON CONFLICT (return_id) DO NOTHING` as today |

`Plan`, clamp mode: `applied = min(req.Value, remaining)` when `req.Undo != nil`, else `min(req.Requested, remaining)` as today. `Requested` stays the asked amount, therefore:

- `ReplayOf` (`:112`) compares equal numbers for the old and the new event of one return, in both orders;
- `payment_refunds_requested_amount_check` holds when the value is 0, and an applied 0 is allowed for source `RETURN`;
- the seller page still sees "asked 300000, applied 100000".

The money and xu of a refund still come from `NewRefund` (`:310`), the value chain of `payment`. It equals the event whenever both sides saw the same earlier refunds. When they differ,
log one warning with order id, undo id and both numbers, and keep the numbers of `payment`: they are bound to its payment row by CHECK constraints. M4 refuses instead.

## Commission and voucher: one target function

Replace the two formulas of `bookRefund` and `RefundEntries` by one, in `store/clawback.go`:

```go
// refundTargets is what must have gone back once r is applied. refunded includes r, direct is the part of it that payment decided itself.
func refundTargets(t PaymentTransaction, credit, commission, refunded, direct int64, r Refund) (commissionBack, voucherBack int64)
```

with `share = credit - t.Value()`:

1. `refunded >= t.Value()`: `commission, share`. Covers the last refund of any series, the free order (value 0, `t.Closes(r)`) and an undo that met an unseen direct refund that leaves nothing.
2. `r.Undo == nil`: `undocalc.Share(commission, refunded, value)`, `undocalc.Share(share, refunded, value)`, as today.
3. `r.Undo.GoodsPaid == 0`: `commission` when `AllGoods`, else 0. Voucher: `min(VoucherUndone, share)`.
4. else: `unseen = max(0, min(direct, refunded - ValueUndone))` is what `payment` has refunded and `order` had not counted when it decided. `direct` is the sum of the refunds up to this one that
   `payment` decided itself (source `SELLER_OR_ADMIN`): only those can be unknown to `order`, and without the cap an undo booked after a later one would take the later one for a direct refund.
   `goods = min(GoodsPaid, GoodsUndone + unseen)`, because `order` counts a direct refund to the goods first (`order/internal/store`, `countDirectRefund`). Commission:
   `undocalc.Share(commission, goods, GoodsPaid)`. Voucher: `min(share, VoucherUndone)` when `unseen = 0`, else `min(share, max(VoucherUndone, undocalc.Share(share, goods, GoodsPaid)))`.

Rule 3 ignores `unseen`. Without goods paid, `order` counts every direct refund to the shipping. The commission follows `AllGoods` and is not affected. A platform voucher above the goods due has a part that is
shared by the shipping undone (`undocalc`, `shipVoucher`), so `VoucherUndone` does depend on what `order` had seen. The event does not carry the split of the voucher into its goods and its shipping
part, therefore `payment` cannot compute the missing amount and books the sum of the event. Known limit: the seller keeps at most about `shipVoucher * unseen / shipping paid` of the voucher until the next
refund of the order, at the latest the one that completes the payment, takes it back. Example: items 100000, shop discount 20000, platform voucher 100000, shipping 30000 (value 10000, no goods
paid). After a direct refund of 1000 that `order` had not seen, a return of 5000 names a voucher of 10000 and books none; an `order` that had seen it would name 12000.

A refund of value 0 that does not close books no entry at all. If no refund of a value follows, the seller keeps that part of the voucher and
is short that commission, and reconciliation does not report it. M3 or M4 closes this: `order` refunds the value or `payment_undos` books by
the undo and not by the refunded value.

An entry is `max(0, target - already)`. `already` is the sum of the entries of the earlier refunds of the payment: live from the ledger (`sumRefundEntries`, `:395`), in the credit
path a running maximum over the refunds in `(created_at, id)` order. Both give the same numbers, because refunds are booked under the payment row lock with `clock_timestamp()`.
`RefundEntries(t, credit, commission, before, r)` becomes
`RefundEntries(t PaymentTransaction, credit LedgerEntry, commission int64, sofar RefundSums, r Refund) ([]LedgerEntry, RefundSums)` with `type RefundSums struct { Value, Direct, Commission, Voucher int64 }`.
Its callers are `store/settlement.go:229` and `store/fake/settlement.go:216,273`. `bookEarlyRefunds` still skips refunds of value 0 that do not close (`:226`).

## Order of events

| Situation | Result |
|---|---|
| Undo, then the old event | the row exists: replay, nothing written. This is the normal order: `order` writes `UndoDecided` first into its outbox and both have the key `order_id` |
| Old event, then the undo (the undo was parked and sent again) | the row of the old event stays, split by value. A later undo or the cancel closes the difference, because targets are sums |
| Undo before the seller's credit | row with its sums; the credit books the entries. No entry and no debt before |
| Undo after a direct refund that `order` had recorded | the event counts it in its sums; the entry is target minus what the direct refund took |
| Undo after a direct refund that `order` had not seen | value cut to what is left. The refund that `order` missed counts to the goods (rule 4), so commission and voucher end as if `order` had seen it. If the payment is empty, rule 1 gives everything back |
| Undo booked after a later undo of the same order (parked and sent again) | without a direct refund the value above its sums is not taken as unseen, so it books no entry beyond what the later undo took. Known limit until M4: with a direct refund as well, up to the value of that direct refund of the later undo counts to the goods twice; the sums never pass the shares and are exact once the payment is refunded in full |
| Undo that follows a parked one, after a direct refund that `order` had not seen | the parked value hides as much of the unseen refund in `refunded - ValueUndone`. Booking the parked undo late does not close the difference: its sums are older than the later undo, so it can add the direct part only. The difference stays until an undo that `order` decides after both, or the refund that completes the payment; reconciliation uses the same rule and reports nothing. Known limit until M4 |
| Direct refund after an undo | rule 2 can be below what is back already: entry 0. It catches up with the next refund, at the latest with rule 1 |
| Undo and no settled payment | `ErrNotSettled`: parked, as `ReturnRefunded` today (`classify`, handler `:291`) |
| Cash undo before or after completion | unchanged: `cod_share_reversals` waits for the credit (`store/cod_share.go:40-83`) |

Worked example, order of plan section 7 (T 392000, X 37000, P 50000, A 397000, SH 32000, C 22350, credit 479000):

| Step | Value | Money | Xu | Voucher entry | Commission entry | Sums in the event (goods, voucher) |
|---|---|---|---|---|---|---|
| return | 82396 | 75290 | 7106 | -10377 | +4638 | 82396, 10377 |
| return of the rest | 346604 | 316710 | 29894 | -39623 | +17712 | 397000, 50000 |
| or: direct refund first | 100000 | 91376 | 8624 | -11655 | +5209 | no event |
| then return | 82396 | 75289 | 7107 | -11316 | +5059 | 182396, 22971 |
| then cancel | 246604 | 225335 | 21269 | -27029 | +12082 | 397000, 50000 |

The same direct refund of 100000 that `order` had not seen: the return names goods 82396 and voucher 10377 with 82396 of value undone, `payment` has refunded 182396, and the entries are again -11316 and +5059.

By value the first return took a voucher of 9603 and gave a commission of 4292.

## Reconciliation

- `RefundErrors` (`store/reconcile.go:138`) keeps its query for the sums and for `Missing`. The expected commission and voucher come from a second read of the refunds of these payments
  (`refundColumns ... ORDER BY payment_id, created_at, id`) in the same read-only `REPEATABLE READ` transaction, folded through `RefundEntries`. `RefundedPayment.check` (`:176`) takes the two expected sums as arguments. The xu check stays.
- `return_refund` and `cod_share` (`reconcile/money.go:210,278`) compare what `order` lists in `refunded_returns` and `valued_returns`. The fields stay; `undo-record` fills them from
  its undos. No code change here.
- `settlement_entry`, `payment_order` and `payout_entry` are not touched. Holds (`store/ledger.go:283`), `OrderSettlement` and the xu income name entry types and not amounts: no change.

## Decisions

- Only direct refunds can be unseen, so the live path, the credit path and reconciliation also sum them (`RefundSums.Direct`).
- The value undone according to `order` is stored with the refund, because the credit path and reconciliation have to find the same unseen part as the live path.
- Sums instead of the plain parts of the event. The plain parts leave a rest with the seller as soon as one direct refund was split by value; the difference to a sum closes itself and equals
  the plain part in every other case.
- `RefundedPart` (`store/commission.go:31`) stays for rule 2 and its tests.
- The in-memory ledger in `store/fake` calls the same `Plan`, `NewRefund` and `RefundEntries`, so it needs no rule of its own.
