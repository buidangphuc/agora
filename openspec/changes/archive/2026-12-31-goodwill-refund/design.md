## Context

Paths are relative to `contexts/ordering/order/internal` unless they start with another folder. Today:

- Direct refund: `payment` decides (`contexts/payment/payment/internal/rpc/payment.go:227`), `events/payment.go:122` reads `PaymentRefunded` with source SELLER_OR_ADMIN, `store/direct_refund.go:46` records it, without an undo.
- Xu: `orders.xu_release_owed` and `ReleaseXu` for an unpaid cancel (`store/order_status.go:111`, `order/xu.go:138`), `order_undos.xu_owed` and `ReturnXu` for a cash return (`store/undo.go:125`, `order/cod_return.go:94`), and
  `PaymentRefunded` read by `promotion` for everything else. The owed list of the second is found through the return (`store/cod_return.go:29`), so an undo without a return would never be swept.
- Voucher: `voucher_settle_state` becomes 2 only for a cancel without `paid_at` (`store/order_status.go:108`), and a sibling with `paid_at` blocks the platform voucher (`order/cancel.go:102`).

## Migration `contexts/ordering/migrations/order/0008_goodwill_refunds.up.sql`

No branch has a file 0007 today; the logistics plan reserves "0007 or later" (`plans/logistics/packages.md:52`), and its wave 1 comes after M4. `migrate.Up` stores one version and applies only files above it, so after 0008 a file 0007 would be skipped without
an error. The order migration of logistics therefore takes 0009 or later, and nobody fills the gap. Task 7.2 corrects the line in the logistics plan.

```sql
ALTER TABLE orders
    DROP COLUMN direct_refunded_amount,
    DROP COLUMN xu_release_owed;
DROP TABLE order_direct_refunds;

ALTER TABLE order_returns
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'goods',
    ADD CONSTRAINT order_returns_kind_check CHECK (kind IN ('goods', 'refund_only'));

ALTER TABLE order_undos
    DROP CONSTRAINT order_undos_kind_check,
    ADD COLUMN borne_by TEXT NOT NULL DEFAULT 'seller',
    ADD COLUMN note     TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT order_undos_borne_by_check CHECK (borne_by IN ('seller', 'agora')),
    ADD CONSTRAINT order_undos_kind_check CHECK (
        (kind = 'cancel' AND return_id IS NULL AND id = 'cancel:' || order_id)
        OR (kind = 'return' AND return_id IS NOT NULL AND id = 'return:' || return_id)
        OR (kind = 'goodwill' AND id LIKE 'rpc:_%' AND value > 0 AND note <> '' AND channel <> 'none'
            AND (channel = 'seller_cash') = (return_id IS NOT NULL)));
```

The two dropped columns take `orders_direct_refunded_amount_check` and `orders_xu_release_owed_idx` with them. Down: recreate both columns with their defaults, the check, the index and the table from
`0001_initial.up.sql:54-70,124-132`, drop the new columns, and put the constraint of 0006 back.

## Types (new file `store/goodwill.go`)

```go
type Goodwill struct {
	RefundID        string
	Goods, Shipping int64
	Note            string
	BorneBy         orderv1.UndoBearer
}

type UndoAsk struct { // store/undo.go
	Actor    orderv1.UndoActor
	Return   *OrderReturn // the claim of a return; of a goodwill refund in cash the claim written with it
	Goodwill *Goodwill    // nil for a cancel and a return
}

type Undo struct { /* as today */ ; BorneBy orderv1.UndoBearer }

// GoodwillLeft refuses a goodwill refund above what is left without the open returns.
type GoodwillLeft struct{ Goods, Shipping int64 }
func (e *GoodwillLeft) Error() string

var (
	ErrRefundIDTaken     = errors.New("refund id already used for another refund")
	ErrOrderNotRefundable = errors.New("the buyer has not paid this order")
	ErrCancelInstead     = errors.New("nothing of the order would be left; cancel it")
)

// RefundGoodwill is on ReturnRepository, which has the outbox builders and the insert of a claim.
func (r *PostgresReturnRepository) RefundGoodwill(ctx context.Context, orderID string, actor orderv1.UndoActor, g Goodwill, now time.Time) (Undo, error)

// Before is what stands in the way of an undo: the open returns, and whether an earlier undo closed the goods.
type Before struct {
	ReservedGoods, ReservedShipping int64
	GoodsClosed                     bool
}

func PlanUndo(o Order, ask UndoAsk, before Before) (DecidedUndo, error)
```

`PlanUndo` gets the third form. With `ask.Goodwill`: id `rpc:<refund_id>`, kind GOODWILL, `asked_value = Goods + Shipping`,
`undocalc.Ask{FreeGoods: Goods, Shipping: Shipping, ReservedGoods, ReservedShipping, Units}`. `Return` alone still means a return. The channel follows `paid_at`: PROVIDER, else SELLER_CASH.
`DisputeFrom = now + ApprovedCashGrace` for SELLER_CASH, since there was no approval. `BorneBy` is SELLER for every other kind. `reservedAmounts` runs with an empty exception for a goodwill, so every open return counts. Without `paid_at` the reserved amount is, for goods and for shipping, the greater of the open returns together and the largest rejected one: a buyer who was rejected can ask for the same goods again, and returns name an amount and no lines, so claims of the same goods must not add up.

**When the goods are undone.** `AllGoodsUndone`, and with it `Units`, is true for a goodwill refund only when `goods_paid > 0` and the undone goods reach it. When vouchers paid all goods (`goods_paid = 0`), the buyer keeps them after a refund of the shipping, so
no goodwill refund closes them; only a cancel does, or a return that takes the rest of the shipping (plan section 7). `PlanUndo` no longer reads `GoodsClosed` from "all shipping is undone", which a goodwill refund can now cause. `decideUndo` reads it with the
reserved amounts: `EXISTS (SELECT 1 FROM order_undos WHERE order_id = $1 AND all_goods_undone)`. The preview in `order/cod_return.go:32` and the fake take it from their undos.

## The transaction

| Step | What |
|---|---|
| 1 | Order row `FOR UPDATE` with its items; unknown: `ErrOrderNotFound` |
| 2 | `order_undos` by `rpc:<refund_id>`. Found with the same order, goods, shipping and bearer: return it, write nothing. Found otherwise: `ErrRefundIDTaken`. This comes before every other check, so a repeat of the refund that emptied the order still succeeds. The note is not compared |
| 3 | The buyer has paid: `paid_at` is set and the status is PAID, SHIPPED or COMPLETED, or `paid_at` is empty and the status is COMPLETED. Else `ErrOrderNotRefundable` |
| 4 | `goods <= goods_paid - undone_goods - reserved goods` and `shipping <= shipping_paid - undone_shipping - reserved shipping`, reserved being the PENDING and APPROVED returns together and, without `paid_at`, at least the largest REJECTED one, else `*GoodwillLeft` with both rests, never below 0 |
| 5 | `paid_at` empty: insert the claim. `order_returns` with a new id, `kind = refund_only`, status 6, `refund_amount`, `goods_amount`, `shipping_amount` as asked, `reason = ''`, no `auto_approve_at` and no `auto_refund_at`. No `ReturnChanged`: nobody asked for a return |
| 6 | `decideUndo`, which also writes `UndoDecided` with the return id of step 5 |
| 7 | Status PAID and either `AllGoodsUndone`, or `goods_paid = 0` and all shipping undone: `ErrCancelInstead`, and the transaction rolls back |
| 8 | `AllGoodsUndone`: the sold count as in `decideRefund` (`store/return.go:597-605`), with `excludeUncountedSales` for an order without `paid_at` |

A unique violation on `order_undos_pkey` in step 6 is the same refund id on another order at the same moment: `ErrRefundIDTaken`.

**Why step 7 asks for all goods and not for the whole rest.** The plan refuses "the whole rest of an order not yet shipped". Refusing only an amount equal to the rest lets somebody give back all goods and keep the shipping fee, or do it in two
refunds, and the order stays PAID and shippable, which is finding 10. `AllGoodsUndone` covers the last of several refunds.
With `goods_paid = 0` the refund of the last shipping is refused too: the cancel after it would have the value 0, `RefundRemainder` books nothing for a payment that is refunded in full, and the seller would keep the voucher. So a cancel always has a value
or belongs to an order of value 0.

After the commit the xu go back as for every undo.

## A ruling after a goodwill refund

A rejected return is not reserved, so a goodwill refund can take a part of what it asked for. Today `RuleReturn` (`store/return.go:556`) then refuses the whole ruling, the event is parked, and a seller could stop a ruling with a refund of 1 dong. The branch for
REJECTED now cuts: it calls `ReturnRemainder(0, left, reserved)`, which fails only with `ErrNoReturnableRemainder`, then splits the stored `refund_amount` with `SplitClaim`. `PlanUndo` takes goods and shipping up to what is left, as for an open claim, and
`asked_value` keeps the claim. `ErrReturnExceedsRemainder` leaves the case in `events/dispute.go:126`. With nothing left the buyer has everything already, or an open return holds it, and the event is parked as today. That is true only if no unpaid cash counts as given back, so for an order without `paid_at` a goodwill refund also
reserves the largest REJECTED return (step 4): a goodwill claim counts as undone before the seller has handed any cash over. `order` has no dispute hold until M7 and cannot tell which rejected returns are disputed, so the age of the rejection does not free them.

## Xu of every undo

- `PlanUndo`: `XuOwed = Xu > 0`, whatever the channel. The refund key is `Undo.ID`: `cancel:`, `return:` and `rpc:`, the keys that `payment` uses. While `promotion` still reads `PaymentRefunded`, the second of the two calls gives 0.
- `OrderRepository` loses `ListXuReleaseOwed` and `ClearXuReleaseOwed`, `CodReturnRepository` loses `ListXuReturnOwed` and `ClearXuReturnOwed`. New: `ListXuOwed(ctx, afterID string, limit int) ([]Undo, error)`
  (`WHERE xu_owed AND id > $1 ORDER BY id LIMIT $2`, index `order_undos_xu_owed_idx`) and `ClearXuOwed(ctx, undoID string) error`.
- `order/xu.go`: `returnXu(ctx, Undo) error` calls `ReturnXu{OrderId, RefundKey: Undo.ID, AmountXu: Undo.Xu}` and takes its deadline from the caller; it neither detaches nor sets one. The cancel calls it with its present context, whose 2 seconds
  (`releaseCfg.inlineTimeout`) it shares with stock and voucher. `returnXuInline(ctx, *Undo)` serves the other calls when the mark is set, on `context.WithTimeout(context.WithoutCancel(ctx), releaseCfg.inlineTimeout)`. Only the sweep gives each call
  `releaseCfg.timeout` (30 seconds). The gateway gives a call 5 seconds, so a `promotion` that hangs must not hold a caller longer than 2. `releaseOrderXu`,
  `sweepOwedXuReleases` and the second sweep go; `SweepOwedReleases` runs the flash releases and then one xu sweep with the cursor `owedXu string`.
- Inline calls: the cancel (`order/cancel.go:44`), `DecideReturn`, the automatic refund, `CreateGoodwillRefund`. A ban and a ruling leave it to the sweep, as today. `ReportCashPaid` does not repeat it any more.
- `updateStatusTx` hands the undo of a cancel out as `Order.CancelUndo`, which is set by the write and not stored, as `CompletedBy` is.
- `ReleaseXu` by checkout stays for a checkout that placed no order. Its target `order_id` has no caller left; removing it is not part of this step.
- `ReturnXu` answers NOT_FOUND for an order without a hold, where `ReleaseXu` answered success. For an order with xu that is a defect, so the mark stays and the alert fires. The development data is reset with the release.
- Gauge `order.xu_owed`: `SELECT kind, count(*) FROM order_undos WHERE xu_owed AND decided_at < now() - interval '1 hour' GROUP BY kind`, with a 0 for a kind without a row. The label `kind` has the values `cancel`, `return` and `goodwill`; the
  expression of `XuReturnOwed` does not change.

## Vouchers (D1)

- `voucher_settle_state` in `updateStatusTx`: `WHEN $2 = 5 THEN 2`, without the test on `paid_at`. The same line in `store/fake/order.go:285`. An owed commit (1) becomes an owed release (2), which is right because `promotion` now releases a hold
  in either state.
- `releasePlatformVoucherIfCheckoutCancelled` (`order/cancel.go:93`) loses the test on `PaidAt`: it releases when every order of the checkout is Cancelled. It keeps reading the siblings after its own commit. When two cancels run at once, the later reader
  sees both, and two releases of `platform:<checkout_id>` are one. Asking inside the transaction would let each side see the other alive, and nobody would release.
- The mark stays on the order and not on the undo: a voucher follows the end of an order or of a checkout, not an amount. A return or a goodwill refund never gives one back.
- `settleVoucher` returns its error, and `settleVouchers` stops its pass when `isPromotionDown` and keeps its cursor past the failed row, as `SweepOwedReleases` does, so that one row cannot stop the others. D1 adds every paid cancel to this list, and each row can wait 2 seconds.
- `events/payment.go:181` still commits after a settlement. On an order that was cancelled meanwhile the hold is released already and the commit answers false.

## Events

| Event | Written by | When |
|---|---|---|
| `ReturnChanged` | `CreateReturnCapped`, `TransitionReturn`, `decideRefund` | last in the transaction, after the older event. `TransitionReturn` gets the actor: from `DecideReturn` SELLER or STAFF, from the sweep SYSTEM; a new return BUYER |
| `UndoProgressed` | `moveCash`, for every move | after `ReturnSettledOutside`. Its actor is not in the event |
| `OrderReturnsClosed` | `CloseReturns` | `all_goods_undone` from `RETURNING o.seller_id, EXISTS (SELECT 1 FROM order_undos u WHERE u.order_id = o.id AND u.all_goods_undone)`; `ReturnsClosedOutboxBuilder` gets the flag. `undone_goods = goods_paid` would be true for an order whose goods were paid by vouchers |
| `UndoDecided` | `decideUndo` | gets `borne_by`; `return_id` also for a goodwill refund in cash |

New builders in `events/return_changed.go` and `events/undo_progressed.go`, options `WithReturnChangedOutbox` and `WithUndoProgressedOutbox`.
`OrderCancelled` loses the values of `goods_amount` and `refunded_amount`, whose source goes; its one reader takes `UndoDecided` in the same release. `ReturnRefunded.cumulative_refunded_amount` is `undone_goods + undone_shipping` after the undo until the
event goes.

The golden files `undo_decided_{cancel_provider,cancel_none,return_provider,return_cash}` from `one-decider-contract` get `borne_by`, and `undo_decided_{goodwill_provider,goodwill_cash}.golden.json` join them.

## Service and RPC

- `order/goodwill.go`: `CreateGoodwillRefund(ctx, orderID string, actor, g store.Goodwill) (store.Undo, error)`: the transaction, then `returnXuInline`.
- `rpc/goodwill.go`, in this order: principal; order id; `refund_id` by `validRefundID` (the rule of `contexts/payment/payment/internal/payment/refund.go:30`, copied, because a service does not import another); amounts not negative and their sum
  above 0; the note 1 to 200 characters after trimming; a known bearer. Then the order (`NOT_FOUND`), then the right: a user with `payment.refund` is staff, also on an own order; a user who is the seller is the owner; everybody else, a service included,
  `PERMISSION_DENIED`. AGORA: `PERMISSION_DENIED` for the seller, `BEARER_NOT_AVAILABLE` for staff. Staff go through `gate.Do`.
- Audit action `order.goodwill_refund`, target `order`/order id, metadata `refund_id`, `goods_amount`, `shipping_amount`, `borne_by`; never the note. In `packages/go/pkg/auditx/catalogue.go`, `contracts/testdata/audit-catalogue.json`,
  the comment of `audit.proto` and `apps/admin/src/features/admin/domain/auditCatalogue.ts` ("Hoàn tiền thiện chí"). The target can no longer be the payment: `order` does not know its id and never calls `payment`.
- The permission keeps its name. A rename would touch staff groups and the seed of `identity` for no gain.

| Error | Code, reason | Text of the admin app |
|---|---|---|
| `ErrOrderNotRefundable` | FAILED_PRECONDITION `ORDER_NOT_REFUNDABLE` | Người mua chưa trả tiền cho đơn này, hoặc đơn đã hủy. |
| `*GoodwillLeft` | FAILED_PRECONDITION `REFUND_ABOVE_REST`, metadata `goods_left`, `shipping_left` | Chỉ còn hoàn được {tiền hàng} tiền hàng và {phí} phí vận chuyển. Phần đang có yêu cầu trả hàng (đơn tiền mặt: cả yêu cầu đã từ chối) không tính vào đây. |
| `ErrCancelInstead` | FAILED_PRECONDITION `CANCEL_ORDER_INSTEAD` | Đơn chưa gửi và sẽ không còn gì. Hãy hủy đơn. |
| AGORA by staff | FAILED_PRECONDITION `BEARER_NOT_AVAILABLE` | Chưa thể chọn Agora chịu khoản hoàn này. |
| `ErrRefundIDTaken` | ALREADY_EXISTS `REFUND_ID_TAKEN` | Yêu cầu này đã được ghi nhận với số tiền khác. Hãy đóng biểu mẫu và kiểm tra lại. |

All five go into `contracts/testdata/refusal-reasons.json` with the audience `admin`; the seller app has no button.

- `Order.direct_refunded_amount` stays on the wire. `orderColumns` gets `(SELECT COALESCE(SUM(u.value), 0)::BIGINT FROM order_undos u WHERE u.order_id = orders.id AND u.kind = 'goodwill')` in the place of the column, with the word taken from `enumtext.Of`, bound to the same field of
  `store.Order`. It is for display only: under a contested row lock a sub-select can be one write old. `ListAutoCompletable` (`store/lifecycle.go:106`) loses its alias `o`, or `orders.id` does not resolve.
- `OrderReturn.kind` from the column. `ListOrderMoney`: `refunded_returns` lists PROVIDER undos of kind return and goodwill with `undo_id`; `valued_returns` lists SELLER_CASH undos by `return_id`.
- `store/cod_flag.go:90,164`: both queries take undos of kind `return`, and of kind `goodwill` with the actor `seller`; the words are parameters from `enumtext.Of`. A refund that staff ordered must not count against the seller. His own must: he could
  otherwise answer every cash claim with a goodwill refund, report it as paid and never be flagged, and until M7 the flag is the only control on reported cash.
- `EraseUser` masks `note` in the statement that masks `cash_close_note`. A mask is not empty, so the CHECK holds.
- `UserObligations` needs no change: the claim is a return of the seller with open cash.
- `events/payment.go`: the branch for `PaymentRefunded` goes, and `store/direct_refund.go` with `RecordDirectRefund`, `DirectRefund`, `RecordedRefund` and the builder of `OrderRefundRecorded`. `Order.Value`, `GoodsAmount` and `settledReturns` move to
  the files that still use them. If the branch stayed, a goodwill refund that `payment` announces would count twice, because its duplicate mark is not `order_undos`.

## Known limits

- After a goodwill refund of the whole shipping of an order whose vouchers paid all goods, nothing is left that a return could ask for by amount. Lines (M6) bring that back. A cancel out of SHIPPED comes with logistics wave 1; it must then book an undo of
  value 0 that closes the goods.
- Until M7, the value of the largest rejected return of a cash order can never be given back as a goodwill refund, also when no dispute is open or can be opened any more.
- Rejected claims of different goods do not add up either, so a goodwill refund can take from a smaller one; a ruling on it then gives what is left. Lines (M6) tell the goods apart.
- A goodwill refund has no time limit, as today. After `OrderReturnsClosed` the money of the order is released already, so the wallet of the seller can go below 0, and the cash of a COD order holds nothing until M7.
- The payment page reads the refund only after `payment` booked it. The text after the click says "Đã chấp nhận hoàn tiền", not "Đã hoàn tiền".
- Until M4 a goodwill undo that `payment` parked is seen only in the dead-letter topic, which has no alert, and by the nightly rule `return_refund`, which has one.

## Gateway and apps

| Where | Change |
|---|---|
| gateway | forwarder `CreateGoodwillRefund` in `edge/order.go` after `CloseCashClaim`, with `callWrite`; its path in `moneyAndStockWrites` (`write_once_test.go:149`) and out of `internalRPCs` (`rpc_classification_test.go`), where `one-decider-contract` put it. Not in `adminProcedures`: sellers may call it |
| admin | `features/finance/RefundPaymentForm.tsx` becomes `GoodwillRefundForm.tsx` with `orderId`: "Tiền hàng (đồng)", "Phí vận chuyển (đồng)", 0 by default, and "Lý do"; the action `goodwillActions.ts`, the call in `lib/gateway/orders.ts`. The form computes no rest: the refusal names both. The refund id lives as today, from the opening of the form until a success. Success follows the channel of the answer. PROVIDER: "Đã chấp nhận hoàn tiền. Khoản hoàn hiện ở đây khi hệ thống thanh toán ghi nhận." SELLER_CASH: "Đã chấp nhận hoàn tiền. Người bán cần trả {money} tiền mặt cho người mua; theo dõi ở yêu cầu {return_id} trên trang đơn hàng." (the clause after the semicolon only for a member with `return.view`) SELLER_CASH with no money: "Đã chấp nhận hoàn tiền. Người mua nhận lại bằng xu, không có tiền mặt phải trả." |
| admin, payment page | shows the form as today, for a paid payment with money left, and sends `payment.orderId`. Column "Lý do": the words of the reasons `goodwill`, `return_refunded` and `order_cancelled` |
| admin, order page | the same form with `payment.refund`, for an order that is PAID, SHIPPED or COMPLETED with `paid_at`, or COMPLETED without. It is the only place that can serve a cash order. "Đã hoàn trực tiếp" becomes "Đã hoàn thiện chí" |
| seller, buyer, admin | a row with `kind` REFUND_ONLY reads "Hoàn tiền thiện chí" (`getReturnKindText`) in the place of the reason and offers the steps of the cash only. The warning of the seller app before shipping shows only on an order with `paid_at` and says "Bạn hoặc Agora đã hoàn {tiền} cho đơn này. Kiểm tra trước khi gửi hàng." |

## Races

| Race | What decides |
|---|---|
| Two goodwill refunds, or one and a return, on one order | the order row lock, then `orders_undone_check` |
| Goodwill against an open return | the return is reserved in goods and shipping |
| Goodwill against a new request of the buyer | whoever takes the order row first; the request sees what is undone, the goodwill what is reserved |
| Goodwill against shipping | the order row. Shipping first: the refund may take everything. Refund first: something is left to ship |
| Goodwill against a cancel | the order row. Cancel first: `ORDER_NOT_REFUNDABLE`. Goodwill first: the cancel takes the rest |
| Goodwill against a ruling on a rejected return | the order row. Goodwill first: the ruling gives what is left, and on a cash order the goodwill cannot take from the return. Ruling first: the goodwill sees less, `REFUND_ABOVE_REST` |
| Goodwill against `CloseReturns` | the order row. A cash claim written first holds the order; written later it finds the order closed |
| The same refund id twice on one order | the order row; the second reads the first |
| The same refund id on two orders | the primary key of `order_undos` |
| Cancel against settlement | cancel first: channel NONE, the late money goes back in `payment` and the xu once under `cancel:<order_id>`. Settlement first: channel PROVIDER, the same key |
| Inline xu against the sweep | the key in `promotion` |
| A voucher commit that is still running against the release of a cancel | the row of the hold; a commit after the release answers false |
| Two orders of one checkout cancelled at once | the siblings are read after each commit; the last reader sees both |
| A sweep with an old copy of an owed commit | it may commit; the compare-and-set does not clear mark 2, and the release gives the use back |

## Worked numbers

The order of plan section 7: 392000 dong and 37000 xu, goods 397000, shipping 32000, platform voucher 50000.

| Case | Asked goods, shipping | Result |
|---|---|---|
| after a return of 82396 | 20000, 0 | money 18275, xu 1725, voucher 2519; undone 102396 |
| the same by cash on delivery, COMPLETED | 20000, 0 on the untouched order | cash 18276 owed by the seller, 1724 xu back at once, voucher 2518, one claim |
| beside an open return of 300000 | 97001, 0 | refused, `goods_left` 97000, `shipping_left` 32000 |
| beside an open return of 300000, shipped | 97000, 32000 | money 117875, xu 11125, voucher 12216 |
| PAID, not shipped | 397000, 0, or 300000 and then 97000 | the refund that takes the last goods is refused with `CANCEL_ORDER_INSTEAD` |
| PAID, not shipped | 0, 32000 | allowed: money 29241, xu 2759, voucher 0 |
| goodwill of 20000 on the untouched order, then the cancel | - | the cancel gives 409000: money 373724, xu 35276, voucher 47482 |
| a return of 429000 is rejected, the seller gives 1 back, staff rule for the buyer | 1, 0 | the goodwill gives 1 dong, the ruling 428999: money 391999, xu 37000, voucher 50000; asked value 429000 |

An order whose voucher paid all goods: goods 100000, shipping 30000, platform voucher 100000, so 30000 dong, `goods_paid` 0 and `shipping_paid` 30000. The commission is 5000 and the seller was credited 125000 net.

| Case | Asked goods, shipping | Result |
|---|---|---|
| SHIPPED, the parcel was late | 0, 30000 | money 30000, voucher 0, `all_goods_undone` false; the sold count stays, the seller keeps 95000 |
| PAID | 0, 30000 | refused with `CANCEL_ORDER_INSTEAD` |
| PAID, then a cancel | 0, 29999 | the cancel gives 1 dong and the voucher of 100000; the seller ends at 0 |
| SHIPPED, then a return of the rest | 0, 10000 | the return gives 20000 and the voucher of 100000 and closes the goods; the seller ends at 0 |

## e2e

| File | Change |
|---|---|
| `support/plp_support.py:180` | `refund(w, actor, order_id, goods, note, refund_id, shipping=0)` calls `CreateGoodwillRefund`; its callers pass the order and wait for the payment in the settle window. `src/api/services/payment_service.py:40-65` and `src/constants/gateway_endpoints.py:78` go |
| `features/payment/cumulative_refunds.feature` | the seller ships the order before R2; the reason of a refund is not read any more |
| `features/payment/psc_commission.feature` | 112000 of the goods in the place of 126000: 40 % of goods of 280000 returns 5600 of 14000 |
| `features/payment/admin_refund_audit.feature` | action `order.goodwill_refund`, target the order |
| `features/order/direct_refund.feature` | the refund through the new RPC, the title of `undo-readers`; the description loses "No screen calls RefundPayment" |
| `features/admin/finance_team.feature`, `src/pages/admin_payments_page.py:43` | goods field, the success text, then the refund in the list after a reload; the audit entry by order |
| `features/order/goodwill_refund.feature` (new) | `Goodwill: Staff refund a cash order and the buyer confirms`: from the admin order page to the buyer app. No lower test sees that the claim written by one app is read by the other |
| `features/order/multishop_checkout.feature` | one more scenario: a used platform voucher comes back when both paid orders are cancelled, through the API |

## Decisions that the plan leaves open

1. `borne_by` is stored and sent now and AGORA is refused until M4 (D5). An accepted choice without a booking would cost the seller money that staff promised to pay. Leaving the field out would change the answer to a repeated refund id later.
2. A claim gets its own uuid. The `request_key` of plan section 5 comes with M6, where buyers send it: the refund id is unique already as the id of the undo.
3. The states of plan section 8 for a cash order are COMPLETED only. "Delivered" comes with logistics wave 1.
4. The cash of a goodwill refund can be disputed 3 days after the decision, the grace time that an approved return has.
