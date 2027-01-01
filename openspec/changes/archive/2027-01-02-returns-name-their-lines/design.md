## Context

`O` = `contexts/ordering/order/internal`, read on `main` at `d87e2b595`. The contract, the rules of the calculation with numbers, the tables of reasons, stock and actions and the deviations from the plan are in the design of `return-lines-contract`. This file says how `order` does it.

What is there and stays:
- One lock order: seller flag, order, return, undo. `PlanDecision` is the one calculation for quote, estimate, approval and decision.
- `undocalc` computes values by lines since M1. `order` hands it one invented line (`O/store/undo.go`, `sale()`), and fakes its unit when the amounts say that all goods are undone.
- `loadOrderItems` has no ORDER BY, and the ids of lines are random. The value of a line depends on the order of the lines, so it must be stored and not computed twice.

## Migration `0013_return_lines`

`main` ends at 0012. Before the merge the number is compared with `main` again.

```sql
ALTER TABLE order_items
    ADD COLUMN position       INT    NOT NULL DEFAULT 0,
    ADD COLUMN goods_value    BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN reservation_id TEXT   NOT NULL DEFAULT '',
    ADD CONSTRAINT order_items_goods_value_check CHECK (goods_value >= 0);

WITH net AS (
    SELECT i.id, o.goods_paid,
           row_number() OVER w AS n,
           i.unit_price * i.quantity - i.bundle_discount AS own,
           sum(i.unit_price * i.quantity - i.bundle_discount) OVER w AS upto,
           sum(i.unit_price * i.quantity - i.bundle_discount) OVER (PARTITION BY i.order_id) AS whole
    FROM order_items i JOIN orders o ON o.id = i.order_id
    WINDOW w AS (PARTITION BY i.order_id ORDER BY i.id))
UPDATE order_items i SET position = net.n,
    goods_value = CASE WHEN net.whole > 0
        THEN div(net.goods_paid * net.upto, net.whole) - div(net.goods_paid * (net.upto - net.own), net.whole) ELSE 0 END
FROM net WHERE net.id = i.id;

WITH line AS (
    SELECT id, order_id, listing_id, variant_id, quantity,
           row_number() OVER (PARTITION BY order_id, listing_id, variant_id, quantity ORDER BY id) AS n
    FROM order_items),
held AS (
    SELECT id, order_id, listing_id, variant_id, quantity,
           row_number() OVER (PARTITION BY order_id, listing_id, variant_id, quantity ORDER BY id) AS n
    FROM order_reservations WHERE order_id IS NOT NULL)
UPDATE order_items i SET reservation_id = held.id
FROM line JOIN held USING (order_id, listing_id, variant_id, quantity, n)
WHERE line.id = i.id;

ALTER TABLE order_items
    ALTER COLUMN position DROP DEFAULT,
    ALTER COLUMN goods_value DROP DEFAULT,
    ADD CONSTRAINT order_items_order_position_key UNIQUE (order_id, position);
CREATE UNIQUE INDEX order_items_reservation_key ON order_items (reservation_id) WHERE reservation_id <> '';

ALTER TABLE order_returns ADD COLUMN request_key TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX order_returns_request_key ON order_returns (order_id, request_key) WHERE request_key <> '';
UPDATE order_returns SET kind = 'refund_only' WHERE kind = 'goods';

CREATE TABLE order_return_lines (
    return_id     TEXT NOT NULL REFERENCES order_returns (id) ON DELETE CASCADE,
    order_item_id TEXT NOT NULL REFERENCES order_items (id) ON DELETE CASCADE,
    quantity      INT  NOT NULL,
    PRIMARY KEY (return_id, order_item_id),
    CONSTRAINT order_return_lines_quantity_check CHECK (quantity > 0)
);

ALTER TABLE order_undos
    ADD COLUMN asked_value    BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN stock_state    TEXT        NOT NULL DEFAULT 'none',
    ADD COLUMN stock_state_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD CONSTRAINT order_undos_asked_check CHECK (asked_value >= 0),
    ADD CONSTRAINT order_undos_stock_state_check CHECK (
        stock_state = 'none' OR (kind = 'return' AND stock_state IN ('waiting_seller', 'owed', 'returned', 'written_off')));
UPDATE order_undos u SET asked_value = r.refund_amount FROM order_returns r WHERE r.id = u.return_id AND u.kind = 'return';
CREATE INDEX order_undos_stock_owed_idx ON order_undos (id) WHERE stock_state = 'owed';

CREATE TABLE order_undo_lines (
    undo_id          TEXT    NOT NULL REFERENCES order_undos (id) ON DELETE CASCADE,
    order_item_id    TEXT    NOT NULL REFERENCES order_items (id) ON DELETE CASCADE,
    quantity         INT     NOT NULL,
    goods_value      BIGINT  NOT NULL,
    counts_as_undone BOOLEAN NOT NULL,
    restock_quantity INT,
    PRIMARY KEY (undo_id, order_item_id),
    CONSTRAINT order_undo_lines_quantity_check CHECK (quantity > 0 AND goods_value >= 0),
    CONSTRAINT order_undo_lines_restock_check CHECK (restock_quantity BETWEEN 0 AND quantity)
);
```

- `sum` over a BIGINT is NUMERIC, so the products cannot overflow.
- A claim from before has no lines. As `refund_only` it keeps its stored amounts and its way to the end, gives the goods part of them, and blocks a return of goods like every claim without goods.
- `reservation_id` is empty only for an order that did not come from a checkout, which only tests write. `listing` refuses an empty id, the mark stays and the alert names it. No code works around it.
- Down: drop the two tables, the indexes and the columns in reverse order. The kind of the older claims does not come back; nothing reads it then.

## Placement

- `reserveGroup` (`O/order/checkout.go`) sets `OrderItem.ReservationID` beside the reservation that it makes for the same cart line.
- `PrepareOrder` (`O/store/placer.go`) numbers the lines from 1 and fills `GoodsValue` with `undocalc.Spread(o.GoodsPaid, nets)`. It serves `PlaceOrders` and `CreateOrder`.
- `insertOrderTx` writes the three columns and fails when the sum of `GoodsValue` is not the `goods_paid` that Postgres returns. Two calculations of one number then cannot drift apart in silence.
- `loadOrderItems` reads them and orders by `position`.

## `undocalc`

```go
func Spread(goods int64, nets []int64) ([]int64, error)                       // cumulative shares; an error when goods > 0 and every net is 0
func (c Calc) WithLines(quantities, values []int64) (Calc, error)             // the stored lines; their sum has to be GoodsPaid
func (c Calc) LineParts(done Done, units []int64, goods int64) []int64        // goods spread over the lines by what their units are worth

type Done struct { /* + */ NotCounted []int64 }   // of Units, those that do not count as undone
type Ask struct  { /* + */ GoodsAtMost *int64; NotCounted []int64 }   // of Units, the same for this undo
```

- `New` uses `Spread`. `Parts` keeps its fields, so `payment` and the vectors compile.
- `Decide` computes the goods first, cut to `GoodsAtMost`. Every unit counts when each line is full and no unit is in `NotCounted`, of this undo or an earlier one; `Done` after the undo holds the sum of both. The goods are closed by a cancel, when every unit counts and, when goods were paid, when the undone goods reach them. Shipping that is due is given when every unit counts, as today, and never because the amounts close the goods. This one rule holds for every undo, also for an award below the claim (M7). Closing by amount changes no voucher and no commission, because there every share goes by amount.
- Units that do not count are used up: they cannot be undone again, never make the shipping due and never close the goods. The amount still can.
- New vectors: stored lines with a goodwill before the last unit; goods that close by amount while a unit is left, with shipping due: no shipping; the last unit not counted, with less than its value and with all of it, both with shipping due: no shipping, and only the second closes the goods. The ten vectors of today do not change; the four that have `shipping_due` ask for every unit.

## Reading (`O/store/undo_input.go`, `O/store/undo_work.go`)

`OrderReturn` gets `Lines []ClaimLine{ItemID string; Quantity int32}` and `RequestKey`; `Undo` gets `Lines []UndoLine{ItemID; Quantity int32; GoodsValue int64; CountsAsUndone bool; Restock *int32}`, `Asked`, `StockState`, `StockStateAt`.
`readUndoInput` always loads items, claims, claim lines, undos and undo lines: five queries by order id. Its callers no longer have to remember the items. `ReadUndoInputs` does the same for a page with six. The lines come with

```sql
SELECT l.return_id, l.order_item_id, l.quantity FROM order_return_lines l JOIN order_returns r ON r.id = l.return_id WHERE r.order_id = $1;
SELECT l.undo_id, l.order_item_id, l.quantity, l.goods_value, l.counts_as_undone, l.restock_quantity
FROM order_undo_lines l JOIN order_undos u ON u.id = l.undo_id WHERE u.order_id = $1;
```

on `order_returns_order_idx`, `order_undos_order_seq_key` and the two primary keys. Each line is put into the order of the items.

An order without items cannot be calculated (`ErrUndoImpossible`), as `undocalc.New` says. There is no fallback to one invented line. Many tests build such orders, so the first task gives the shared builders and the raw inserts their lines.

## The claim

```go
type ClaimAsk struct {
	Kind   orderv1.ReturnKind
	Reason orderv1.ReturnReason
	Note   string
	Lines  []ClaimLine
	Amount int64
	Key    string
}
func (a ClaimAsk) CheckContent() error                           // kind, pair, lines, amount: for the quote and the request; INVALID_ARGUMENT, before anything is read
func (a ClaimAsk) CheckRequest() error                           // CheckContent, then the note and the key
func (in UndoInput) Free(except string) []int32                  // per line, without the claim `except`
func (in UndoInput) ClaimLimit() int64
func (in UndoInput) ClaimedWithoutGoods() bool                  // the block
func FullAward(in UndoInput, claim OrderReturn, actor orderv1.UndoActor) ClaimAward
func PlanClaim(in UndoInput, ask ClaimAsk, now time.Time) (OrderReturn, error)
func BuyersFault(r orderv1.ReturnReason) bool                    // CHANGED_MIND and OTHER

type AwardLine struct { ItemID string; Quantity int32; CountsAsUndone bool }
type ClaimAward struct {
	Goods, Shipping int64       // the most that the undo may give of each; Shipping is always 0 in M6
	ShippingDue     bool        // beside Shipping: all that is left of it, when every unit counts as undone after this undo
	Lines           []AwardLine // empty for a claim without goods
}
```

`PlanClaim`, in this order: `checkReturnable`; every line belongs to the order (`INVALID_ARGUMENT`); for GOODS `ClaimedWithoutGoods` (`ErrClaimedWithoutGoods`), then units at most `Free` (`ErrReturnUnitsTaken` with the line and what is left); then `PlanDecision` with `FullAward`; the goods and the shipping that it gives are the stored amounts. 0 with goods paid: `ErrNoReturnableRemainder`. For REFUND_ONLY: limit 0 is `ErrNoReturnableRemainder`, an amount above it `ErrReturnExceedsRemainder`, else the amount is the stored goods and the stored shipping is 0.

`ClaimLimit` is the goods paid less what is undone and what the open claims reserve. It takes no reason.

`ClaimedWithoutGoods` is true for a claim of kind REFUND_ONLY that is PENDING, APPROVED or REFUND_DECIDED and whose undo is not of kind GOODWILL. It reads the claims and undos that `UndoInput` has already, so the block needs no column and no query.

`FullAward` is the only place that builds an award in M6:
- GOODS: units = min(claimed, free without this claim); `Goods` = their value now; `ShippingDue` = the actor is DISPUTE or not `BuyersFault`; `CountsAsUndone` true. With no unit left the award is empty and `ShippingDue` false: a claim that returns nothing gives no fee, also when every line is full already.
- REFUND_ONLY: `Goods` = the stored goods; no shipping and no lines, whoever decides.

`PlanUndo` caps both by what is not undone and by the reserves that `before` gives it. `before` fills them for a new claim, a goodwill refund and a claim that is REJECTED, and leaves them 0 for the decision of an open claim; why, and the numbers, are in the contract design ("What an open claim reserves"). So one line decides it: whether the claim is one of the open claims in `UndoInput`.

`reserved` takes the units of the ask, none for an amount, and sums for the other open claims: per line `Share(value, u + q + o, Q) - Share(value, u + q, Q)` with the undone units `u`, the units `q` of the ask and all units `o` of open GOODS claims, the stored goods of REFUND_ONLY, and the stored shipping. Taking them after the units of the ask keeps a claim of the last unit from losing 1 dong to the rounding. For the goodwill refund of a cash order it still takes, for the goods, the larger of that sum and the largest REJECTED claim. Of a rejected claim it counts the goods that `FullAward` would give now, so a unit that came back by another claim, or is in one, holds nothing. The shipping counts the open claims only; why, says the contract design.

### `CreateReturnCapped`

One transaction:

1. `SELECT ... FROM orders WHERE id = $1 FOR UPDATE`.
2. `readUndoInput`.
3. A claim of this order with the same `request_key`: equal kind, reason, lines and amount: commit nothing and answer it. Else `ErrRequestKeyTaken`. The note is not compared.
4. `PlanClaim` under the lock.
5. Insert the claim and its lines, `ReturnChanged`, commit.

`OrderService.CreateReturnRequest` checks only the shape and the buyer before it. Its check of the window outside the transaction goes, because a repeat after the window has to get its answer. Two requests with one key at once queue on the order row; the unique index is the second line of defence.

### What a request fails with

| Reason | Code | Metadata | Audience |
|---|---|---|---|
| `CLAIMED_WITHOUT_GOODS` (new) | FAILED_PRECONDITION | | buyer |
| `RETURN_UNITS_TAKEN` (new) | FAILED_PRECONDITION | `order_item_id`, `quantity_left` of the first such line | buyer |
| `REQUEST_KEY_TAKEN` (new) | ALREADY_EXISTS | | buyer |
| `GOODS_BACK_RECORDED` (new) | FAILED_PRECONDITION | | seller |
| `NOTHING_TO_RETURN`, `REFUND_AMOUNT_INVALID`, `ORDER_NOT_DELIVERED`, `ORDER_NOT_RETURNABLE`, `RETURN_WINDOW_CLOSED` | as today | | buyer |

Without a reason, `INVALID_ARGUMENT`: no or an unknown kind, a pair that is not in `return-asks.json`, a GOODS claim with an amount or without lines, a REFUND_ONLY claim with lines or an amount below 1, more than 200 lines, a line twice, a quantity below 1, a line of another order, a note above 500 characters or missing for OTHER, a key that is empty, longer than 64 or has another character.

## The decision

```go
type RefundDecision struct {
	Order Order
	Claim OrderReturn // as it was before the decision
	By    By
	Award ClaimAward
}
func (r *PostgresReturnRepository) decideRefund(ctx context.Context, tx pgx.Tx, d RefundDecision) (OrderReturn, error)
```

- One function writes the undo of a claim, whoever decides: `RefundReturn` (seller, staff, timer) and `RuleReturn` call it with `FullAward`. This is the seam for M7.
- `UndoAsk` gets `Award *ClaimAward`, set for a return. `PlanUndo` builds the calculation from the order's total as today, then `WithLines` with the stored lines, and passes the units, `Award.Goods` as the limit of the goods, `Award.Shipping` as `Ask.Shipping`, `ShippingDue` and `NotCounted`: for this undo the units of the lines with `CountsAsUndone` false, for the earlier ones their stored units. `AllGoodsUndone` = `next.GoodsClosed`; `undocalc` closes goods by amount only when goods were paid, so a goodwill refund never closes goods that vouchers paid, and once every unit is back it keeps the flag. The comparison of amounts and the faked unit go.
- An open return that finds nothing left is decided with the value 0. A claim without goods always finds its amount, because nothing was accepted beside it that could take it. The state is NOTHING_TO_SEND, as for every undo without money.
- `Before` gets the undone units per line and those that do not count. `in.before(UndoAsk{})` keeps its signature, because `writeCompleted` (`O/store/order_status.go`) asks it whether the goods of a cash order are closed. That read calculates nothing, so the completion of an order without lines still works.
- `asked_value` is set by `PlanUndo` before the caps: for GOODS the value of the units of the award and, when every unit counts after this undo and `ShippingDue` is set, all of `SH`; for REFUND_ONLY the stored amount. So a fee that another undo took since the approval still counts as asked, and the buyer is told.
- `writeUndo` also writes `asked_value`, `stock_state` (WAITING_SELLER for an undo with lines, else NONE) and one row per line, with `counts_as_undone` from the award line and the value from `LineParts`. It does so before the event is built, in the same transaction.
- The approval plans with the same award and puts the parts into `ReturnChanged`, as today.

### A ruling

`RuleReturn` keeps its transaction, its refusals and its answer. For a REJECTED claim:
- REFUND_ONLY: the stored goods, cut to what is left without the open claims. What is missing is no longer asked as shipping, as it is today.
- GOODS: `FullAward` takes the units that are still free, because after the rejection others may have been claimed, and a claim without goods that came in between does not block it. The value is cut to what is left without the open claims. It fails with `ErrNoReturnableRemainder`, which the consumer parks as today, when no unit is free, when the buyer paid for goods and the undo would give neither goods nor shipping, and when some of the goods paid are not undone and the undo would give none of them. In the last case open claims hold them all; the fee alone would use up the units and the ruling, and when the open claim is then rejected the buyer has lost the goods. Staff decide that claim and send the parked event again. Other open claims keep their units and their amounts.

`O/events/dispute.go` does not change. The actor DISPUTE makes the shipping due, so a ruling for a whole return gives the fee as it does today.

## Goods back

`O/store/goods_back.go`, `O/order/goods_back.go`, `O/rpc/goods_back.go`, all new.

`RecordGoodsBack`:
1. `GetReturn`, then the caller: the seller of the return as a user, else `PERMISSION_DENIED`. Staff rights do not help. A seller whose listing rights are restricted may still answer: the right comes from the order.
2. One transaction: order row FOR UPDATE, undo row by `return_id` FOR UPDATE, its lines. No undo, or NONE: `RETURN_STATUS_NOT_ALLOWED`. The lines have to name each line of the undo once, with 0 to its units, else `INVALID_ARGUMENT`.
3. WAITING_SELLER: write `restock_quantity`, then `owed` or, for a sum of 0, `written_off`, with `stock_state_at`; `orders.updated_at = now()`, so that the nightly comparison reads the order. Any other state: the same numbers answer the stored state, others fail with `GOODS_BACK_RECORDED`.
4. After the commit, for OWED, one call to `listing` within the inline limit of 2 seconds (`releaseCfg.inlineTimeout`). Its failure does not fail the call.

`returnStock(undoID, items)` calls `ReturnStock{return_key: undo id, items: reservation and restock quantity of each line above 0}`, then

```sql
UPDATE order_undos SET stock_state = 'returned', stock_state_at = now() WHERE id = $1 AND stock_state = 'owed';
```

The condition keeps a late worker from moving another state. No event is written: no stage changes, and the body of `UndoDecided` must stay as it was decided.

**Sweep.** `SweepOwedStock`, its own component beside `SweepOwedReleases`, which ends early while `promotion` is down:

```sql
SELECT u.id, i.reservation_id, l.restock_quantity
FROM (SELECT id FROM order_undos WHERE stock_state = 'owed' AND id > $1 ORDER BY id LIMIT 100) u
JOIN order_undo_lines l ON l.undo_id = u.id JOIN order_items i ON i.id = l.order_item_id
WHERE l.restock_quantity > 0 ORDER BY u.id, i.reservation_id;
```

It walks by a cursor and starts again at the end, like the sweep of xu. UNAVAILABLE and a timeout end the run. Any other refusal is logged as an ERROR with the undo id and the code, and the next row follows, so one broken row does not stop the others.

**While `listing` is down:** claims, decisions, rulings and the seller's answer work. The stock waits with its mark. The gauge `order.stock_owed` counts marks older than an hour; the alert `StockReturnOwed` (both alert files, 5 minutes, warning) leads to a paragraph in `docs/runbooks/alerts.md`.

`UNIMPLEMENTED` from an older `listing` counts as a refusal of one row. The release order avoids it.

`NewServiceStockClient` (`O/upstream/domain.go`) gets its own `ReturnStock` with the principal `service-order`. Without it the embedded client would forward the seller, and `listing` would refuse every call.

## Stock comparison (`O/reconcile/stock.go`, lane G)

`OrderReservation` gets `Returned` and `Owed`, two sums that the one select of `O/store/order_stock.go` adds. It goes from the order to its undos, so it needs no index on `reservation_id` and none on `order_undo_lines (order_item_id)`:

```sql
SELECT r.id, o.id, o.status, r.quantity, r.status, o.updated_at, COALESCE(b.returned, 0), COALESCE(b.owed, 0)
FROM orders o JOIN order_reservations r ON r.order_id = o.id
LEFT JOIN LATERAL (
    SELECT sum(l.restock_quantity) FILTER (WHERE u.stock_state = 'returned') AS returned,
           sum(l.restock_quantity) FILTER (WHERE u.stock_state = 'owed') AS owed
    FROM order_undos u JOIN order_undo_lines l ON l.undo_id = u.id JOIN order_items i ON i.id = l.order_item_id
    WHERE u.order_id = o.id AND u.stock_state IN ('returned', 'owed') AND i.reservation_id = r.id) b ON true
```

Its indexes are `order_undos_order_seq_key` and the primary keys of `order_undo_lines` and `order_items`. A plan test in `O/store/order_stock_pg_test.go` explains the page and the read by id with a generic plan and refuses a sequential scan of the three tables.

New rule `returned_stock`, for every reservation that is not of a cancelled order: returned units in `listing` are at least the first sum and at most both. Between the two lies a call whose answer was lost. `live_order_stock` stays as it is, because a return changes neither status nor quantity of a reservation.

## Reads

- `undoFor` (`O/rpc/undo_list.go`) fills `return_kind` for a RETURN, `lines` (of the undo once it exists, else of the claim), and for the seller and staff `stock_state` and `restock_quantity`. `shipping_value` is the shipping of the undo or, before it, of `PlanDecision`, like money and xu; 0 when the parts are unknown. Titles and variants go to those who get the note of the buyer: the parties and staff with `return.view`. Staff with `refund.view` alone get ids and units. The same function serves the two queues.
- `asked_value`: of the undo once it exists, except for a goodwill refund, where it stays 0.
- `OrderActions`: REQUEST_RETURN when at least one unit is free and `PlanClaim` accepts all free units as DEFECTIVE, or `ClaimLimit` is above 0. So it is gone after a full return out of a change of mind and after a claim without goods for all goods, although the fee is still with the seller, and while every unit is in an open claim.
- `UndoActions`: RECORD_GOODS_BACK for the seller while WAITING_SELLER.
- `QuoteNewReturn`: an ask without lines and amount checks only `checkReturnable` and answers the units left, `claim_limit`, `goods_blocked` and parts of 0. It is not refused when a claim without goods stands: the form needs the limit for a second one. Any other ask is `CheckContent` and `PlanClaim`, so a return of goods is refused with `CLAIMED_WITHOUT_GOODS` like the request, and answers the parts of `PlanDecision` with the reserves of a new claim. It knows neither note nor key, so a quote for OTHER passes; `CheckRequest` asks for the note when the claim is sent. `QuoteReturn` uses `FullAward` with the actor of the caller.

## Events

`UndoDecided.lines` and `return_kind` stand in the one body that is stored and repeated. `ReturnChanged.lines` stands in every status of a GOODS claim, also in CLOSED, which `closeClaims` writes (`O/store/parcel.go`): it loads the lines of the claims that it closes with one query. The event ids do not change.

Golden files: `undo_decided_return_provider` and `undo_decided_return_cash` become returns by line, `undo_decided_goodwill_cash` stays. New `return_changed_pending.golden.json` and `return_changed_approved.golden.json`, which closes an open point of wave 5.

`contracts/testdata/undo-series.json` is written again. Each sale gets its lines. New kinds with at least 5 series each, five in all: all goods back without shipping; the last return with shipping due; a return of value 0; a claim without goods for all goods; a goodwill refund by Agora and then all goods without shipping. The seam test of `payment` books them as they are.

## Gateway (lane G)

One forwarder with `callWrite` for `RecordGoodsBack` in `edge/gateway/internal/edge/order.go`, its path in `moneyAndStockWrites` of `write_once_test.go` and out of `internalRPCs`. No entry in the policy map: `order` decides, as for `DecideReturn`. `ReturnStock` joins the unrouted calls in `unrouted_test.go` and the README.

## Races

| Race | What decides |
|---|---|
| Two requests for the last unit, also eight at once | the order row; the second gets `RETURN_UNITS_TAKEN` |
| One request twice at once | the order row, then the key |
| A request against a goodwill refund | the order row; the goodwill gets at most what is not reserved, the request what is left |
| A return of goods against a claim without goods | the order row; when the return is first, the claim can ask for the rest of the goods, when the claim is first, the return gets `CLAIMED_WITHOUT_GOODS` |
| A return of goods and a claim without goods, both open, decided in either order | the order row; each gives its own amount, so the sum is the same |
| A request against a ruling on a rejected claim for the same unit | the order row; the later one finds the unit taken |
| Two decisions that together take all units | the order row; the later one counts the earlier units, so the shipping follows the last unit and the reason of its return |
| Two answers about the stock | the order row; the second compares its numbers |
| The inline call against the sweep | the key in `listing`, then the condition of the UPDATE |
| An answer about the stock against an answer of `payment` | the undo row; the second waits, and neither writes the columns of the other |

## Fakes and fixtures

- `O/store/fake/return.go` repeats the caps by amount today. It calls `PlanClaim`, `FullAward` and `PlanDecision` with its rows as `UndoInput`, and keeps no split of its own.
- `O/upstream/upstreamtest/domain.go` learns `ReturnStock` with the rules of `listing`.
- Helpers that asked for an amount become `REFUND_ONLY` with DAMAGED; where a test meant all goods, or asks for a second claim with goods, GOODS with units and DEFECTIVE. The expected amounts stay, except where an amount held shipping: those become a return of every unit.
- `cash_sale_pg_test.go`, `goodwill_test.go` and the voucher kinds of `undo_series_test.go` close goods that vouchers paid with a claim of the shipping amount. Such a claim is refused now, so they return every unit as DEFECTIVE, which gives the same amount. The golden files of `OrderCompleted` do not change.

## Order of the work

Three lanes.

| Lane | Content | Needs |
|---|---|---|
| U | `undocalc`, its vectors, and the proof in `payment` with numbers that `undocalc` gives | nothing |
| O | A: fixtures, migration, placement, reading (behaviour unchanged, all tests green). B: claim, decision, quote, reads, events, series. C: goods back, sweep, gauge | A: the contract; the calculation in A: U; C: `stock-comes-back-by-part` |
| G | the route, the alert with its test and its runbook; then the comparison | the contract; the comparison: part A of O |

Part B starts with a commit that changes no behaviour: `claimAmount`, `claimUnits` and `claimAll` in the shared test helpers of `O/store`, `O/order`, `O/rpc`, `O/events` and `O/app`, and every test that asks for a return goes through them. The change of `PlanClaim`, `UndoAsk`, `CreateReturnCapped` and `CreateReturnRequest` then touches these helpers and not 56 test files. So each of the three parts, and that commit, is a green state that another builder can take over.

## Decisions

- The reserves bind whoever can be told "no" before anything is promised: a new claim, a goodwill refund and a late ruling. The decision of an open claim is not cut at another one that may still be rejected.
- The block is computed from the claims and is no column: a rejection takes it away by itself.
- The rule for units is code under the order lock and not a constraint, because it spans two tables. The property test decides, rejects and rules in random order and compares with the tables afterwards.
- The fault is a function and no column: see the deviations in `return-lines-contract`.
- The seller's answer locks the order row although it changes no money, so that it has one place in the lock order.
- A seller who erased his account leaves WAITING_SELLER as it is. Nothing counts it, and his listings are gone.
