## Context

Paths are relative to `contexts/ordering/order/internal` unless they start with another folder. Today:

- Cancel: `order/cancel.go:58` -> `store/order_status.go:89` `updateStatusTx` -> `writeCancelled` (`:176`). No amounts are computed in `order`.
- Online return: `store/return.go:411` `TransitionReturn` moves APPROVED to REFUNDED and writes `ReturnRefunded` (`:514`).
- Cash return: the same function moves APPROVED to SETTLED_OUTSIDE, values the return (`store/cod_return.go:44`) and raises the seller flag (`store/return.go:498`). A sweep values
  approved returns after 3 days (`order/cod_return.go:28`), a ruling through `ValueReturn` (`events/dispute.go:139-172`).
- Release: `store/returns_closed.go:22-26`. Direct refunds: `store/direct_refund.go:46`, cap `takenAmount` (`:106`).

## Migration `contexts/ordering/migrations/order/0006_order_undos.up.sql`

The next free number is 0006 (0005 is `ship_from`). New sets are stored as `enumtext` words (`plans/typed-codes` rule 2). SQL in Go binds them from constants.

```sql
ALTER TABLE orders
    ADD COLUMN goods_paid      BIGINT NOT NULL GENERATED ALWAYS AS (total_amount + xu_amount - LEAST(shipping_fee, total_amount + xu_amount)) STORED,
    ADD COLUMN shipping_paid   BIGINT NOT NULL GENERATED ALWAYS AS (LEAST(shipping_fee, total_amount + xu_amount)) STORED,
    ADD COLUMN undone_goods    BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN undone_shipping BIGINT NOT NULL DEFAULT 0;
ALTER TABLE orders ADD CONSTRAINT orders_undone_check CHECK (
    undone_goods BETWEEN 0 AND goods_paid AND undone_shipping BETWEEN 0 AND shipping_paid);

ALTER TABLE order_returns
    DROP CONSTRAINT order_returns_parts_check,
    DROP CONSTRAINT order_returns_valued_status_check;
DROP INDEX order_returns_settled_outside_idx;
DROP INDEX order_returns_unvalued_approved_idx;
DROP INDEX order_returns_xu_return_owed_idx;
ALTER TABLE order_returns
    DROP COLUMN cash_part, DROP COLUMN xu_part, DROP COLUMN voucher_part, DROP COLUMN valued_at, DROP COLUMN xu_return_owed,
    ADD COLUMN reason_code     TEXT   NOT NULL DEFAULT '',
    ADD COLUMN goods_amount    BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN shipping_amount BIGINT NOT NULL DEFAULT 0;
UPDATE order_returns SET goods_amount = refund_amount, status = CASE WHEN status IN (4, 5) THEN 6 ELSE status END;
ALTER TABLE order_returns ADD CONSTRAINT order_returns_amounts_check CHECK (
    goods_amount >= 0 AND shipping_amount >= 0 AND goods_amount + shipping_amount = refund_amount);

CREATE TABLE order_undos (
    id               TEXT PRIMARY KEY,
    order_id         TEXT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    seq              INT NOT NULL,
    kind             TEXT NOT NULL,
    return_id        TEXT UNIQUE REFERENCES order_returns (id) ON DELETE CASCADE,
    actor            TEXT NOT NULL,
    channel          TEXT NOT NULL,
    before_value     BIGINT NOT NULL,
    value            BIGINT NOT NULL,
    goods_value      BIGINT NOT NULL,
    shipping_value   BIGINT NOT NULL,
    money            BIGINT NOT NULL,
    xu               BIGINT NOT NULL,
    platform_voucher BIGINT NOT NULL,
    all_goods_undone BOOLEAN NOT NULL,
    money_state      TEXT NOT NULL,
    money_state_at   TIMESTAMPTZ NOT NULL,
    dispute_from     TIMESTAMPTZ,
    cash_reported_at TIMESTAMPTZ,
    cash_close_note  TEXT NOT NULL DEFAULT '',
    xu_owed          BOOLEAN NOT NULL DEFAULT false,
    decided_at       TIMESTAMPTZ NOT NULL,
    CONSTRAINT order_undos_order_seq_key UNIQUE (order_id, seq),
    CONSTRAINT order_undos_kind_check CHECK (
        (kind = 'cancel' AND return_id IS NULL AND id = 'cancel:' || order_id)
        OR (kind = 'return' AND return_id IS NOT NULL AND id = 'return:' || return_id)),
    CONSTRAINT order_undos_actor_check CHECK (actor IN ('buyer', 'seller', 'staff', 'system', 'dispute', 'enforcement')),
    CONSTRAINT order_undos_channel_check CHECK (channel IN ('provider', 'none') OR (channel = 'seller_cash' AND return_id IS NOT NULL)),
    CONSTRAINT order_undos_parts_check CHECK (
        LEAST(before_value, goods_value, shipping_value, money, xu, platform_voucher) >= 0
        AND value = money + xu AND value = goods_value + shipping_value),
    CONSTRAINT order_undos_money_state_check CHECK (
        money_state = 'nothing_to_send'
        OR (channel = 'provider' AND money_state = 'to_send')
        OR (channel = 'none' AND money_state = 'not_collected')
        OR (channel = 'seller_cash' AND money_state IN ('seller_owes', 'seller_says_paid', 'seller_owes_ruled', 'cash_done', 'cash_closed')))
);
CREATE INDEX order_undos_reported_idx ON order_undos (money_state_at, id) WHERE money_state = 'seller_says_paid';
CREATE INDEX order_undos_xu_owed_idx ON order_undos (id) WHERE xu_owed;
```

Down: drop the table, the constraints and the new columns; status 6 becomes 4 for an order with `paid_at`, else 5; recreate the five dropped columns with their defaults, the two old
constraints and the three indexes from `0001_initial.up.sql:103-122`.

Left out of the table of plan section 5, because M2 has no writer or no reader for them: `order_undo_lines`, `order_items.goods_value` and the claim columns for lines (M6), booking and answer
columns (M4), `fault`, `borne_by` and `dispute_id` (M6 to M8), `xu_returned`, `xu_expired`, `stock_state`, `version` (M3 to M6). `orders.direct_refunded_amount` and
`orders.xu_release_owed` stay until M3. Rows that were closed before the migration get no undo: development data is reset with the release.

## Types and `decideUndo` (new file `store/undo.go`)

```go
type Undo struct {
	ID, OrderID, ReturnID string
	Seq                   int32
	Kind                  orderv1.UndoKind
	Actor                 orderv1.UndoActor
	Channel               orderv1.UndoChannel
	Before, Value         int64
	Goods, Shipping       int64
	Money, Xu, Voucher    int64
	AllGoodsUndone        bool
	MoneyState            orderv1.UndoMoneyState
	MoneyStateAt          time.Time
	DisputeFrom           *time.Time // cash only: approval + approvedCashGrace
	CashReportedAt        *time.Time
	XuOwed                bool
	DecidedAt             time.Time
}

type UndoAsk struct {
	Actor  orderv1.UndoActor
	Return *OrderReturn // nil for a cancel
}

type DecidedUndo struct { // what the event needs besides the row
	Undo                                       Undo
	Order                                      Order // with items
	GoodsUndone, ShippingUndone, VoucherUndone int64
	AskedValue                                 int64
	ReturnReason                               orderv1.ReturnReason
}
type UndoOutboxBuilder func(DecidedUndo) (outbox.Row, error)

type undoWriter struct { outbox *outbox.Store; build UndoOutboxBuilder }

// decideUndo writes the undo of o. The caller holds the row lock of o and read o after taking it.
func (w undoWriter) decideUndo(ctx context.Context, tx pgx.Tx, o Order, ask UndoAsk) (DecidedUndo, error)

// PlanUndo is the calculation of decideUndo without a store. The preview, the fake and the property test use it.
func PlanUndo(o Order, ask UndoAsk, reservedGoods, reservedShipping int64) (DecidedUndo, error)
```

`Order` gets `GoodsPaid`, `ShippingPaid`, `UndoneGoods`, `UndoneShipping`, added to `orderColumns` (`store/order.go:289`) and `scanOrder`. The database derives the first two from `total_amount`, `xu_amount` and `shipping_fee`, which no statement changes after placement, so no writer can leave them empty. Options `WithUndoOutbox` (order repository) and `WithReturnUndoOutbox` (return repository) follow `WithListingSalesOutbox` and
`WithReturnListingSalesOutbox` (`store/listing_sales.go:23-29`). `events/undo.go` has `BuildUndoDecidedOutboxRow`, event id `undo-decided:<undo_id>`, aggregate `Order` / order id.

### The sale and what is done

```go
func (o Order) sale() undocalc.Sale {
	shop := o.DiscountAmount - o.PlatformDiscountAmount
	net := o.TotalAmount + o.XuAmount + o.PlatformDiscountAmount + shop - o.ShippingFee
	return undocalc.Sale{Lines: []undocalc.Line{{Quantity: 1, Net: net}}, ShopDiscount: shop,
		ShippingFee: o.ShippingFee, PlatformVoucher: o.PlatformDiscountAmount, Xu: o.XuAmount}
}
```

- One line for the whole order. M2 has no lines, `loadOrderItems` has no order (`store/order.go:379`), and line values depend on the order of the lines. M6 replaces this line by the real ones.
- `net` is derived from what was paid, so `undocalc.New` accepts every order that exists and a cancel can never fail because of a sum. For a real order it equals `items_subtotal`.
- `Commission` stays 0: `order` does not know it. `payment` computes it from `goods_undone` and `goods_paid`.
- `Done{Goods: UndoneGoods, Shipping: UndoneShipping, GoodsClosed: closed, ShippingClosed: false}` with `closed = GoodsPaid == 0 && ShippingPaid > 0 && UndoneShipping == ShippingPaid`.

New in `packages/go/pkg/undocalc`: `func (c Calc) Undone(d Done) Parts`, the sums that belong to `d` (xu by value, voucher and commission by goods and shipping, whole parts for a closed part
without value). `Decide` keeps its result; the property test checks that the sums of its parts equal `Undone` of the last `Done`. `VoucherUndone = Undone(next).Voucher`.

### The ask

| Case | `undocalc.Ask` |
|---|---|
| Cancel | `{Cancel: true}`: all that is left, reservations ignored |
| Return | `{FreeGoods: ret.GoodsAmount, Shipping: ret.RefundAmount - goods, ReservedGoods, ReservedShipping, Units}`; reserved = sums over the *other* returns of the order that are PENDING or APPROVED |

`goods` is `ret.GoodsAmount` cut to the goods left without the reservations. The goods of a claim that are no longer left, because a direct refund used them up, are asked as shipping, so the claim is still paid up to what is left. The cut numbers are not written back to `order_returns`.

`Units` is `[]int64{1}` when the return takes the last of the goods, else nil. It does when, after both amounts are cut to what is left, `UndoneGoods + goods == GoodsPaid` for `GoodsPaid > 0`, or
`UndoneShipping + shipping == ShippingPaid` for `GoodsPaid == 0`. The same condition, or a cancel, is `all_goods_undone`. `ShippingDue` is never set in M2: shipping comes back only as part of the
asked amount, after the goods. D2 (no shipping for a change of mind) therefore starts with M6.

### What special cases hold

| Case | Value and parts | Channel, start state |
|---|---|---|
| Paid cancel | all that is left | PROVIDER, TO_SEND |
| Unpaid cancel, expired payment, COD cancel | the full parts, as if they had been paid: the money was never collected, but the caps are used up | NONE, NOT_COLLECTED |
| Paid order of 0 dong, bought with xu | value = xu, money 0 | PROVIDER, NOTHING_TO_SEND |
| Vouchers paid all (value 0) | all parts 0, the whole voucher; `all_goods_undone` | PROVIDER or NONE, NOTHING_TO_SEND |
| Return of an order of value 0 | cannot be asked for: `ErrNoReturnableRemainder`, as today | - |
| Return, paid online | see the ask | PROVIDER, TO_SEND |
| Return, never paid online | see the ask | SELLER_CASH, SELLER_OWES; actor DISPUTE: SELLER_OWES_RULED |
| Decided after direct refunds took everything | value 0, still written and sent | NOTHING_TO_SEND |

Money part 0 is always NOTHING_TO_SEND. `xu_owed` = channel SELLER_CASH and `xu > 0`. The xu of a PROVIDER undo still come back through `PaymentRefunded` and `promotion`, the xu of an unpaid cancel
through `orders.xu_release_owed` (M3 moves both).

Steps inside the transaction: `PlanUndo`; `UPDATE orders SET undone_goods = undone_goods + $2, undone_shipping = undone_shipping + $3, updated_at = now()`;
`INSERT INTO order_undos` with `seq = COALESCE(MAX(seq), 0) + 1`; enqueue `UndoDecided`. The caller then enqueues its older event.

## Callers, transactions and locks

Order of locks everywhere: seller advisory lock (only for the flag), order row, return row, undo row, `listing_sales` rows.

| Caller | Transaction |
|---|---|
| Cancel by buyer, expiry, staff, ban | `updateStatusTx`: the status UPDATE takes the order row and returns it, then in `writeCancelled`: `decideUndo`, `OrderCancelled`, `reverseOrderSales`. Actor from the reason: PAYMENT_EXPIRED SYSTEM, ADMIN_FORCE_FAIL STAFF, SELLER_UNAVAILABLE ENFORCEMENT, every other BUYER |
| `RefundReturn(ctx, id, actor)`: refund now, sweep | order row `FOR UPDATE` through the return id (as `lockReturnOrder`, `store/return.go:547`, but the whole `Order` with items); return row `FOR UPDATE`; status must be APPROVED, else `ErrReturnStatusConflict`; status 6, `decideUndo`, older event, sales |
| `RuleReturn(ctx, id) (OrderReturn, bool, error)`: ruling for the buyer | the same locks. REFUND_DECIDED: returns false, nothing written. REJECTED: the amount must fit the remainder, else `ErrReturnExceedsRemainder`, and its split is computed again. Then as `RefundReturn` with actor DISPUTE |
| `TransitionReturn(ctx, id, from, to)`: approve, reject | as today, only PENDING to APPROVED or REJECTED and APPROVED to REJECTED; every other pair is refused. No order lock: its compare-and-set on the return row meets the row lock above |
| `CreateReturnCapped` (`store/return.go:264`) | order row, as today. Remainder = `(goods_paid - undone_goods) + (shipping_paid - undone_shipping)` minus the reserved amounts of open returns, at least 0. Split: `goods = min(amount, goods left)`, `shipping = amount - goods`. A rejected return reserves nothing, as today |
| `RecordDirectRefund` (`store/direct_refund.go:46`) | as today, plus `undone_goods += min(amount, goods left)` and `undone_shipping += min(rest, shipping left)`. A rest above that is logged with the order id and dropped: `payment` refunded it and `order` must not block its queue. No `order_undos` row; M3 decides these refunds in `order` |
| `CloseReturns` | as today with the new condition below |
| `MoveCash`, `ReportCashPaid` | order row through the return, then the undo row; the report first takes `lockSeller` (`store/cod_flag.go:68`), as `TransitionReturn` does today at `:422` |

The older events, second in the same transaction: `ReturnRefunded` with the amount of the claim as today (`payment` meets a replay); `CodPlatformShareReversed` with xu and voucher of the undo when
their sum is above 0. `cumulative_refunded_amount` stays the sum of `refund_amount` over decided returns plus `direct_refunded_amount` (`settledReturns`, `:93`, status 6 only).

**Sold count.** `refunded >= goods` (`store/return.go:481`, `store/direct_refund.go:81`) becomes `all_goods_undone`. With goods first both give the same answer. A cash return runs
`excludeUncountedSales` before `reverseOrderSales`, as today, but at the decision and no longer when the seller reports the cash.

**Deleted:** `ValueReturn`, `valueReturn`, `ListValuable`, `PartsOf`, `splitReturn`, `HasPlatformShare`, `returnedSale`, `ReapproveReturn`, `ErrReturnEndingNotAllowed`, `ErrNotPaidOnline` with
the reason `ORDER_NOT_PAID_ONLINE` (`rpc/errors.go:94`, `contracts/testdata/refusal-reasons.json:34`, `apps/seller/src/features/order/refusals.ts:14`), `ValueCodReturns`.

## The sweep (`order/lifecycle.go:27`)

- `moveReturnSQL` (`store/return.go:399`) sets `auto_refund_at` for every approval. `ListAutoRefundable` (`:374`) loses its condition on `paid_at`. `AutoRefundReturns` calls `RefundReturn` with actor
  SYSTEM and then `returnXuInline`. `RETURN_AUTO_REFUND_AFTER` (72 h) keeps its name and now covers cash.
- `ValueCodReturns` is replaced by `FinishReportedCash`: `ListReportedCash(before = now - 7 days, limit 100)`, then per undo CASH_DONE under the locks above. It runs before `CloseReturnWindows`.
- `ListXuReturnOwed` and `ClearXuReturnOwed` read `order_undos.xu_owed` and carry `Undo`; the key stays `return:<return_id>`. `store/xu_metrics.go:22` counts `order_undos` with `xu_owed` older than an hour.

## Cash states (new file `store/cash_claim.go`)

| Call | From | To | Also |
|---|---|---|---|
| `ReportCashPaid(ctx, returnID)` | SELLER_OWES | SELLER_SAYS_PAID | `cash_reported_at = now()`, `ReturnSettledOutside`, the seller flag |
| `ConfirmCash(ctx, returnID)` | SELLER_OWES, SELLER_SAYS_PAID, SELLER_OWES_RULED | CASH_DONE | - |
| `CloseCash(ctx, returnID, note)` | SELLER_OWES, SELLER_OWES_RULED | CASH_CLOSED | `cash_close_note` |
| `FinishReportedCash` | SELLER_SAYS_PAID with `money_state_at <= now - 7 days` | CASH_DONE | - |

Each sets `money_state_at = now()` and `order_returns.updated_at`. A call whose target is already reached returns the return without a write. Every other state, a return without an undo and a PROVIDER undo give
`ErrInvalidReturnStatus` (`RETURN_STATUS_NOT_ALLOWED`).

- **`SETTLED_OUTSIDE` splits in two.** What it said about money ("the seller says he paid") is the report: `ReturnSettledOutside`, whose notice reads "Người bán báo đã hoàn tiền"
  (`contexts/messaging/notification/internal/events/order.go:171`), and the flag move there. What it did to the books (parts, share, sold count) is the decision.
- `CodFlagRule.raise` (`store/cod_flag.go:87-118`): settled = distinct orders of the seller with `order_undos.cash_reported_at > w.start`. `addSettledReturns` (`:164`) reads the same rows with `value` and
  `cash_reported_at`. A refund that only the system decided does not count, as today.
- `noOpenReturnSQL` (`store/returns_closed.go:22`): no return PENDING or APPROVED, none REJECTED for less than 7 days, and
  `NOT EXISTS (SELECT 1 FROM order_undos u WHERE u.order_id = o.id AND u.money_state = ANY($4))` with the three open states. The rule about `booking_state` is M4.
- `CanEscalate` (`order/return.go:142`): REJECTED as today; SELLER_OWES when `now >= dispute_from`; SELLER_SAYS_PAID when `now < money_state_at + 7 days`; else false. An approved cash return that is not
  decided can no longer be disputed; it is decided after 72 h at the latest.
- `ListAutoCompletable` (`store/lifecycle.go:105`) does not change.
- `UserObligations` (`store/user_erasure.go:14`), third count: `r.status = PENDING`, or `APPROVED AND (r.seller_id = $1 OR o.paid_at IS NOT NULL)`, or
  `r.seller_id = $1 AND EXISTS (undo of r with an open cash state)`. `EraseUser` masks `cash_close_note` where it is not empty and the user is buyer or seller of the order.
- Known limit until M7: an open dispute does not stop the 7 days, and a ruling on cash that is already decided changes nothing.

## Service and RPC

- `OrderReturn` (store) loses the five part fields and gets `ReasonCode`, `GoodsAmount`, `ShippingAmount`, `Undo *Undo`. `attachUndos(ctx, q, []OrderReturn)` fills `Undo` with one query
  `WHERE return_id = ANY($1)`; every read method and every write that returns a return calls it.
- `PartsOfReturn(ret, o, all)` (`order/cod_return.go:12`): from `ret.Undo` when set and SELLER_CASH; zeros for an order paid online; else `PlanUndo` as a preview. The wire fields `cash_part`, `xu_part`,
  `voucher_part` stay; `valued_at` = `decided_at` of a SELLER_CASH undo; `money_state` (17) only for channel SELLER_CASH.
- `DecideReturn(ctx, id, decision, actor)` in `order/return.go` replaces `UpdateReturnStatus`: APPROVE and REJECT through `CheckReturnTransition` and `TransitionReturn`, REFUND_NOW through `RefundReturn`, then
  `returnXuInline`. The RPC `UpdateReturnStatus` stays until the last task as a thin path to APPROVE and REJECT; any other target is `RETURN_STATUS_NOT_ALLOWED`. In `returnTransitions` (`order/transitions.go:97`) the rows to REFUNDED, SETTLED_OUTSIDE and REJECTED to APPROVED go; APPROVED to REFUND_DECIDED comes, for seller and system.
- `rpc/return.go`: `DecideReturn` keeps the access check, the audit action `return.admin_status_update` and its metadata `order_id`, `to_status` (`RETURN_STATUS_APPROVED`, `_REJECTED`, `_REFUND_DECIDED`).
  `ReportCashPaid`: only `ret.SellerID`. `ConfirmCashReceived`: only `ret.BuyerID`. Staff get `PERMISSION_DENIED` on both.
  `CloseCashClaim`: `requireStaff(return.decide)`, note 1 to 500 characters after trimming (as `rpc/cod_flag.go:55-68`), `gate.Do` with the new action `return.cash_close`, metadata `order_id`, `return_id`; never the note.
  The action goes into `packages/go/pkg/auditx/catalogue.go`, `contracts/testdata/audit-catalogue.json`, the comment of `audit.proto` and `apps/admin/src/features/admin/domain/auditCatalogue.ts`
  ("Đóng khoản tiền mặt của đơn COD").
- `CreateReturnRequest` stores `reason_code` and `OrderReturn` returns it. `reason` stays required. UNSPECIFIED is accepted; an unknown number is `INVALID_ARGUMENT`.
- `events/dispute.go`: `apply` acknowledges a return with an undo; else `gate.Do` around `RuleReturn`. `ErrReturnExceedsRemainder` and `ErrNoReturnableRemainder` are permanent, as at `:150`. `change`
  and both interfaces shrink to `GetReturn` and `RuleReturn`.
- Gateway: four forwarders in `edge/gateway/internal/edge/order.go` next to `ListOrderReturns` (`:269`) with `callWrite`; the four paths in `moneyAndStockWrites` (`write_once_test.go:149`).

## `ListOrderMoney` (`store/order_money.go:90`)

Returns come from `order_undos` of kind `return`: PROVIDER ones as `refunded_returns` with `value`, SELLER_CASH ones as `valued_returns` with `xu` and `platform_voucher`. So `return_refund` and `cod_share` in
`payment` compare the new amounts. The period query (`:56`) keeps working because `decideUndo` stamps `orders.updated_at`. A PROVIDER undo of value 0 has its row in `payment_refunds` too (`undo-booking`).

## Apps

| App | Change |
|---|---|
| contract | `ViewOrderReturn` and `mapReturn` (`packages/web/contract/src/views/orders.ts:212,246`): `moneyState` |
| seller | `returnActions` (`domain/returnRefund.ts:23`): PENDING approve, reject; APPROVED refund, reject; SELLER_OWES `paid`. The branch on `paidOnline` and `valued` goes; `settle` goes. `SellerReturns.tsx`: test ids `return-refund` for both ways of paying, `return-cash-paid`, `return-cash-state`; confirmation of a cash refund: "Bạn sẽ trả {cash} tiền mặt cho người mua. Agora không chuyển khoản tiền này."; of the report: "Chỉ xác nhận khi bạn đã trả {cash} cho người mua."; label "Đã trả". Date text for cash: "hệ thống sẽ tự chấp nhận hoàn vào". `refundState` (`:50`) reads REFUND_DECIDED and only for an order paid online. `actions.ts:129-175` and `lib/gateway/orders.ts:125` call `decideReturn` and `reportCashPaid` |
| buyer | `ReturnRequestSection.tsx`: the cash text, button "Đã nhận tiền" (test id `return-cash-received`) with confirmation "Chỉ xác nhận khi bạn đã nhận đủ {cash}."; action `confirmCashReceivedAction`; date text for cash "Được chấp nhận hoàn chậm nhất vào". `OrderDisputeList.tsx:10-16` `isCashReturn` = a cash state is set. `ReturnRequestModal.tsx:16,90`: `RETURN_REASONS` maps to `ReturnReason` CHANGED_MIND, DEFECTIVE, WRONG_ITEM, OTHER and is sent as `reasonCode` |
| admin | `domain/orderRules.ts:27` `returnDecisions(status)`: approve, reject, refund; no `paidOnline`, no `valued`. `domain/orderFilters.ts:44`: the tabs `refunded` and `settled` become `decided` "Đã chấp nhận hoàn". `ReturnQueueView.tsx`: the column "Trạng thái" adds the cash text; `ReturnControls.tsx`: "Đóng khoản tiền mặt" with a required note, in the way of the note dialog of `features/admin/CodFlagsView` |
| badges | `REFUND_DECIDED: "success"` in both `OrderStatusBadge.tsx:16-22`; REFUNDED and SETTLED_OUTSIDE go |

No new notice. The seller learns of an automatic cash decision from the returns tab only; M5 adds the notice.

Open point for M5: the buyer notice of `ReturnRefunded` names its `refund_amount`, which is the claim and not the value of the undo. For a claim that was cut it names too much (goods 397000, shipping 32000,
claim 300000 after a direct refund of 200000: the undo gives 229000, the notice says 300000). The notice has to name the value of `UndoDecided`, or `notification` has to move to that event.
`cumulative_refunded_amount` of `ReturnRefunded` and `OrderRefundRecorded` counts claims in the same way (`settledReturns` sums `refund_amount`): in the example it reads 500000 for an order worth 429000.
`analytics` caps it at the goods amount. The step that moves consumers to `UndoDecided` covers both numbers.

## Removing the old contract (last task)

After a search finds no caller in `apps`, `edge/gateway`, `contexts` and `e2e`: delete `UpdateReturnStatus` with its two messages and the values REFUNDED = 4 and SETTLED_OUTSIDE = 5; `reserved 4, 5;` and both names in
`ReturnStatus`. `contracts/buf.yaml` `ignore_only` gets `platform/order/v1/order.proto` under `RPC_NO_DELETE`, `MESSAGE_NO_DELETE` and `ENUM_VALUE_NO_DELETE`. The RPC lists in `lifecycle_compat_test.go:464`,
`trust_legal_compat_test.go:267` and `q7_contract_compat_test.go:1029` lose the name. `ReturnRefunded`, `ReturnSettledOutside` and `CodPlatformShareReversed` stay until M3.

## e2e

| File | Change |
|---|---|
| `support/prm_rma_support.py:24-61` | `REFUND_DECIDED`; `set_return_status` becomes `decide_return(w, actor, id, decision)`; its callers in `step_definitions/{prm_rma,net_order_facts,xu_refunds,cod_refund_claims,cod_platform_share}_steps.py` and `support/{dde,dispute_cases_ui,odr}_support.py`; `src/constants/gateway_endpoints.py:72` |
| `features/order/return_refund_settlement.feature`, `order/dispute_refund.feature`, `seller/return_refund_ui.feature` | the status `REFUND_DECIDED` and the text "Đã chấp nhận hoàn tiền"; scenario names stay |
| `features/order/cod_refund_claims.feature`, `payment/cod_platform_share.feature` | the shop decides the refund and then reports the cash. The expected xu does not change (`used * amount // (total + used)`) |
| `features/order/admin_audit.feature` | the RPC name in the description |
| `features/order/cash_refund.feature` (new) | `Cash refund: The seller pays and the buyer confirms`, in the two browsers. A lower test does not see that the state written by one app is read by the other through the gateway |

`e2e/compose/standing.yaml:65` sets the automatic decision to 90 s, which now also hits cash returns: the steps decide right after the approval, and the last step accepts a return that the system decided first.

## Decisions that the plan leaves open

1. The preview and the decision share `PlanUndo`; `QuoteUndo` as an RPC comes in M5.
2. The reason codes are not copied to the undo: `orders.cancel_reason` and `order_returns.reason_code` cannot change after the decision.
3. A rejected return still frees its amount (present spec and test). The plan keeps it reserved while a dispute is possible (6.1), which would refuse a second request of the buyer for 7 days; it belongs to M6 or M7 with
   the ruling that always fits.
4. The clock of a dispute on owed cash starts with the approval, as today: `dispute_from` = `status_changed_at` of the approved row, read before the decision moves it, plus `approvedCashGrace`
   (3 days). When the system decides after 72 h the buyer can dispute at once. A ruling leaves it NULL.
5. A ruling on cash that is decided already (SELLER_OWES to SELLER_OWES_RULED) stays with M7, as section 12 says. Only a ruling that itself writes the undo starts in SELLER_OWES_RULED.
