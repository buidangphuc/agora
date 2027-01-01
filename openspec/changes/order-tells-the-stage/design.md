## Context

`O` = `contexts/ordering/order/internal`, lines on `main` at `8a8abd10d`, with L3, L5 and L6. The table of stages, deadlines and actions is in the design of `undo-feedback-contract`; this file says how `order` keeps it. What L3 left there and this lane has to keep:
- `delivered_at`: a return (`checkReturnable`), a goodwill refund of a cash order (`CheckGoodwill`), the receipt and the timer need it, for a COMPLETED order too.
- A delivered order cannot be cancelled. A SHIPPED one only by the delivery, or by staff 14 days after the hand-over (`HangsAfter`, in the UPDATE of `updateStatusTx`).
- Every cancel closes the PENDING and APPROVED claims before it decides its undo (`closeClaims`, `O/store/parcel.go:30`, called at `O/store/order_status.go:178`), in the **order** repository, which has a builder of its own for `ReturnChanged` (`closedClaimOutbox`).
- A cancel for PARCEL_LOST or PARCEL_DAMAGED is borne by AGORA and writes the stock off. Its role is DELIVERY.

New files hold what is new: `O/store/{stage,stage_change,undo_input,undo_actions,undo_work}.go`, `O/rpc/{undo_list,undo_quote,undo_work}.go`, `O/order/{undo_list,undo_quote}.go`.

## Migration `0011_undo_stages.up.sql`

0010 (`0010_parcel`) is the highest on `main`. 0007 stays unused.

```sql
ALTER TABLE order_undos
    ADD COLUMN version          INT NOT NULL DEFAULT 1,
    ADD COLUMN booking_state_at TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE order_returns
    ADD COLUMN reject_code TEXT NOT NULL DEFAULT '';
ALTER TABLE orders
    ADD COLUMN buyer_erased  BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN seller_erased BOOLEAN NOT NULL DEFAULT false;
CREATE INDEX order_undos_booking_open_idx ON order_undos (booking_state, booking_state_at, id) WHERE booking_state <> 'booked';
CREATE INDEX order_undos_owed_idx ON order_undos (money_state, money_state_at, id) WHERE money_state IN ('seller_owes', 'seller_owes_ruled');
```

`version` counts the stages of an undo, from 1 at the decision. It is not `answer_version`: a report of cash and a repeat by staff change the stage without an answer, and many answers change no stage. Down: drop them in reverse order.
`order_undos_unbooked_idx` stays, the release rule reads by order.
`EraseUser` sets `buyer_erased` in its UPDATE of the orders of the buyer, and `seller_erased` with one more UPDATE by `seller_id` (`orders_seller_idx`), both in its transaction.

## The stage (`O/store/stage.go`, new)

```go
func StageOfClaim(s ReturnStatus) orderv1.UndoStage
func StageOfUndo(u Undo) orderv1.UndoStage                                  // the rows 2 to 8 of the table, first match wins
func StageDeadline(stage orderv1.UndoStage, ret *OrderReturn, u *Undo, o Order) *time.Time
const CashAnswerWindow = 7 * 24 * time.Hour                                 // moves here from O/order/return.go:137
```

- All three are pure. They need no clock: whether a deadline has passed is a question of the actions.
- `Undo` gets `Version`, `Booking`, `BookingAt`, `Refusal`, `LateMoney`, `SellerNet`, `Note`, `CloseNote`; `undoColumns` and `scanUndo` read them. `PlanUndo` sets `Booking` to WAITING, so the stage of a decision is known before the insert.
- `Undo.MoneyBack()`: `LateMoney` for the channel NONE, else `Money`. No reader gets `Money` of an unpaid order: it is what was never collected.
- The one table test walks every claim status, and every kind x channel x money state x booking x code x (value 0 or above) x (before_value 0 or above) that the CHECKs of the table allow. It compares with a table written out in the test, and fails for a combination that gives UNSPECIFIED and for a stage that no combination gives.

## Writing a change of stage (`O/store/stage_change.go`, new)

```go
type By struct {               // who acted
	Role orderv1.UndoActor
	ID   string                // the principal; "" for the system, a ruling, a ban and a parcel. Never logged, never sent
}
type StageChange struct {
	Undo                 Undo  // after the change, with its new version
	Order                Order // ids, payment method and the two marks of an erased party
	Previous             orderv1.UndoStage
	PreviousMoneyState   orderv1.UndoMoneyState
	By                   By
	At                   time.Time
}
type StageOutboxBuilder func(StageChange) (outbox.Row, error)
```

`writeStageChange(ctx, tx, before, after Undo, o Order, by By, at)` compares `StageOfUndo(before)` with `StageOfUndo(after)`. Equal: it does nothing. Different: `UPDATE order_undos SET version = version + 1 ... RETURNING version` and one `UndoProgressed` with the id `undo-progressed:<undo_id>:<version>`. It is the only code that writes this event, and its callers hold the lock of the undo row.

| Caller | Transaction and locks | By |
|---|---|---|
| `moveCash` (report, confirm, close, 7 days) | as today: the flag of the seller for a report, then order, return, undo. Every move changes the stage, so `payment` gets every CASH_DONE and CASH_CLOSED as today | SELLER, BUYER, STAFF, SYSTEM |
| `ApplyUndoAnswer` | new: one transaction, see below | SYSTEM |
| `RetryUndo` | as today: undo | STAFF |

### `ApplyUndoAnswer`

Today it is one UPDATE on the pool (`O/store/undo_answer.go:58-93`). It becomes:

1. `SELECT <undoColumns>, answer_version ... WHERE id = $1 AND order_id = $2 FOR UPDATE`. No row: `ErrUndoNotFound`. Version not above the stored one: commit nothing, answer false.
2. `AnswerUndo(u, a, now)`, a pure function with the rules that are SQL today: BOOKED stays BOOKED, `MoneyStateAfter`, `next_ask_at` (also for a cash that Agora bears and `payment` has not confirmed, `CashDone`). The state words leave the SQL.
3. One UPDATE of the undo with the result.
4. `SELECT buyer_id, seller_id, payment_method, buyer_erased, seller_erased FROM orders WHERE id = $1`, without a lock, and `writeStageChange`.

It locks the undo and nothing after it, so it cannot meet `moveCash`, which locks order, return and undo in this order. It never writes to `orders`. Two answers at once queue on the undo row, and the older one ends in step 1.

### `RetryUndo`

REFUSED becomes WAITING as today (`O/store/undo_ask.go`, where the UPDATE sets `answer_code = ''`), and `booking_state_at` moves. `answer_code` is **kept** until the next answer: the stage of an unpaid cancel whose late money was refused must not fall back to CANCELLED_NOT_COLLECTED while `payment` is asked (row 3 of the table). The CHECK allows a code on a waiting undo.

### Who acted

`TransitionReturn`, `RefundReturn`, `RefundGoodwill`, `ReportCashPaid`, `ConfirmCash` and `CloseCash` take a `By` instead of an actor; a cancel gets the option `WithCancelBy(id)` beside `WithCancelReason`, and its role stays the one that the reason gives (`CancelActor`); `StatusSettings` in `O/store/options.go` shows it to the fake. `ForceFailSaga` passes the member, `EndByParcel`, the expiry and the ban pass nothing. `closeClaims` gets the same `By` as the undo of its cancel. The handlers pass `principal.ID`. The builders of the three events write `actor_is_buyer = by.ID == o.BuyerID` and the same for the seller; a role BUYER or SELLER sets it too.

### Erased parties

The builders of the three events copy `buyer_erased` and `seller_erased` from the order. An account can be erased while a refund still moves: `UserObligations` holds back a seller for open cash, but not its buyer, and a buyer not for an approved claim in cash (`UserObligations`, `O/store/user_erasure.go:18`); a seller can get a claim on a completed order later. The mark in `notification` lives 14 days, this one as long as the order. The ids stay in the events: `payment` books by them, and the body of `UndoMoneyRepeated` is read by `payment` alone.
An event that was written before `EraseUser` ran has no mark. It is read within the 14 days of the mark in `notification`, which stays.

### `ReturnChanged`

- Two repositories write it: the return repository (`enqueueChanged`) and the order repository for CLOSED (`closeClaims`). Both builders get the order, for the two marks and the stage. CLOSED has RETURN_CLOSED, no deadline and no amounts.
- `stage` = `StageOfClaim`, UNSPECIFIED for REFUND_DECIDED. `deadline_at` as in the table.
- APPROVED: `TransitionReturn` already locks the order row, but reads only its status (`lockLiveOrder`). It takes `lockReturnOrder` instead, which locks and reads the whole order, and plans the refund with `PlanDecision` below; `money` and `xu` go into the event. When the plan fails (`ErrUndoImpossible`), the approval fails: a claim that cannot be refunded must not be promised.
- REJECTED: `reject_code` is written by the same UPDATE and sent as `reject_reason`. That UPDATE (`moveReturnSQL`) is shared with `closeClaims`, which leaves the code empty. The transaction also reads the status and the window of the order for the deadline, **without a lock**: a rejection holds the row of the return, and a cancel locks the order first and the returns after it.

`UndoDecided`: `stage` and `deadline_at` of the new undo, `payment_method` of the order. The stored body (`decided_event`) then holds the first stage for ever. Nobody may read a stage from `UndoMoneyRepeated`; its comment says so and `payment` does not.

### Which undo closes the goods

`UndoDecided.closes_goods` = `next.GoodsClosed && !before.GoodsClosed`. Both values exist in `PlanUndo` (`O/store/undo.go`): `before` comes from `all_goods_undone` of the earlier undos, `next` from `undocalc`. `DecidedUndo` gets `ClosesGoods`; no column, because only the event needs it.

`analytics` reads it in `undoFacts` (`contexts/analytics/analytics/internal/events/order.go:92`) for an order with `goods_paid` 0, instead of its three conditions on `order_value`, `before_value` and `platform_voucher_goods`. With `goods_paid` above 0 nothing changes there: the amounts say it.

| Order whose goods vouchers paid | `all_goods_undone` | `before_value` | `closes_goods` | Rows today | Rows now |
|---|---|---|---|---|---|
| goodwill refund of the whole shipping | false | 0 | false | none | none |
| then a cancel by the parcel, **shop** voucher | true | = `order_value` | true | **none, wrong** | the whole sale |
| then a cancel by the parcel, platform voucher | true | = `order_value` | true | the whole sale | the whole sale |
| return of the whole shipping | true | 0 | true | the whole sale | the whole sale |
| a cancel after such a return (only on data from before L3) | true | = `order_value` | false | none | none |

The sold count of `order` itself is right already: a cancel reverses its own ledger (`reverseOrderSales`). An event from before has the flag false, so `analytics` is released after `order`.

## One input for decision and quote (`O/store/undo_input.go`, new)

Today `decideUndo` reads the reservations with one SQL and the closed goods with another (`O/store/undo.go:181-194,237-251`), and `PartsOfReturn` rebuilds both from the returns alone, so it misses goods that a goodwill refund closed (`O/order/cod_return.go:25-33`).

```go
type UndoInput struct {
	Order  Order
	Claims []OrderReturn
	Undos  []Undo
}                                                                                // Order gets ReturnsClosedAt: CreateReturnCapped checks it and orderColumns does not read it
func readUndoInput(ctx context.Context, q rowQuerier, o Order) (UndoInput, error)  // two queries by order id
func (in UndoInput) before(ask UndoAsk) Before                                    // reservations and closed goods, in Go

func PlanDecision(in UndoInput, ask UndoAsk) (DecidedUndo, error)                    // before + PlanUndo
func PlanClaim(in UndoInput, amount int64, now time.Time) (OrderReturn, error)      // checkReturnable with delivered_at and returns_closed_at, rest and split of CreateReturnCapped
func PlanGoodwill(in UndoInput, actor orderv1.UndoActor, g Goodwill, now time.Time) (DecidedUndo, *OrderReturn, error) // CheckGoodwill, claim in cash, LeavesNothingToShip
```

`decideUndo`, `CreateReturnCapped`, `RefundGoodwill` and `RuleReturn` call these with the rows that they read under the order lock. `reservedAmounts` goes. The rows of one order are few: open claims are limited by what was paid.

### `QuoteUndo` (`O/rpc/undo_quote.go`, `O/order/undo_quote.go`, new)

One transaction, `REPEATABLE READ READ ONLY`: order with items, claims, undos. Then the same functions without a write.

| Case | Who | Rule | Fails with |
|---|---|---|---|
| `new_return` | buyer | `PlanClaim`, then `PlanDecision` with that claim | ORDER_NOT_RETURNABLE, ORDER_NOT_DELIVERED, RETURN_WINDOW_CLOSED, NOTHING_TO_RETURN, REFUND_AMOUNT_INVALID |
| `return_id` | seller; `return.decide` | the claim is PENDING or APPROVED and the order not cancelled (a CLOSED claim is refused like a decided one); `PlanDecision` | NOT_FOUND also for a return of another order; RETURN_STATUS_NOT_ALLOWED |
| `goodwill` | seller; `payment.refund` | `PlanGoodwill`, so a cash order on the road is refused until it is delivered; with 0 and 0 only the state of the order is checked and the parts are 0 | ORDER_NOT_REFUNDABLE, REFUND_ABOVE_REST with what is left, CANCEL_ORDER_INSTEAD |
| `cancel` | buyer | the status allows it (`AllowedFrom`), `PlanDecision` with a cancel | ORDER_STATUS_NOT_ALLOWED |

- `money` is 0 when the channel is NONE. `platform_voucher` is 0 for the buyer.
- `goods_left` and `shipping_left` are without the reservations of the other open claims, as `GoodwillLeft` computes them today.
- No case or a negative amount: `INVALID_ARGUMENT`. A caller without a right on this order: `PERMISSION_DENIED`, before any rule, so a refusal tells nothing to a stranger. A service principal gets the same.
- It is a read: no audit row, no lock. The gateway may repeat it.

A property test compares quote and decision on Postgres: random orders and series, a quote, then the call with the same amounts; the undo has exactly the parts of the quote. Where the call is refused, the quote was refused with the same reason.

## `ListOrderUndos` (`O/rpc/undo_list.go`, `O/order/undo_list.go`, new)

- The order (`NOT_FOUND`), then the caller: buyer, seller, a user with `return.view` or `refund.view`; else `PERMISSION_DENIED`. Then `readUndoInput` in one read-only snapshot with the order. Not audited, as `ListOrderReturns` is not.
- Rows: every claim with its undo, and every undo without a claim. Newest `opened_at` first, then by id.
- PENDING and APPROVED: `money` and `xu` of `PlanDecision` with `estimated` true. REJECTED and CLOSED: 0, only `asked_value`.
- A read that fails, fails the call: a half list would hide a refund. A plan that ends in `ErrUndoImpossible` (the sentinel of L3) is not a failed read. Its claim is a row like the others with `parts_unknown` true, money and xu 0, and only the actions that need no plan. The page shows the claim, the other rows and "Từ chối". It is logged as an ERROR with the return id; every sweep that cannot decide the claim logs it too. Any other error of a plan fails the call.
- `xu_returned` = xu above 0 and `xu_owed` false on a decided undo. `ClearXuOwed` runs only after `promotion` answered.
- `stage_at`: `status_changed_at` of a claim; `booking_state_at` for REFUND_BOOKING and REFUND_REFUSED; `decided_at` for CANCELLED_NOT_COLLECTED and CANCELLED_ALREADY_REFUNDED; else `money_state_at`.
- A failed read is an error of the call. Today `wireReturn` swallows a failed order read and answers no actions (`O/rpc/return.go:268`).

One function `undoFor(reader, row)` fills the message:

| Fields | Buyer | Seller | Staff |
|---|---|---|---|
| 1 to 16, 18, 19, 27, 28 | yes | yes | yes |
| `return_note` | yes | yes | only with `return.view` |
| `borne_by`, `platform_voucher`, `seller_net` | - | yes | yes |
| `actor`, `booking_state`, `refusal`, `staff_note` | - | - | yes |

`staff_note` is `cash_close_note` when staff closed the cash, else `order_undos.note` of a goodwill refund. Neither goes to a party, as today.
A person who is a party and holds a staff permission gets the fields of staff and the actions of both.

## Actions (`O/store/undo_actions.go`, new)

```go
type Caller struct {
	Buyer, Seller bool
	Can           func(permission string) bool
}
func UndoActions(c Caller, ret *OrderReturn, u *Undo, o Order, now time.Time) []orderv1.UndoAction
func OrderActions(c Caller, in UndoInput, now time.Time) []orderv1.UndoAction
```

They repeat no rule. Each asks the function that guards the write:

| Action | Rule that exists |
|---|---|
| APPROVE, REJECT, REFUND_NOW | `returnTransitions` for the seller, order not cancelled; APPROVE and REFUND_NOW also need a plan, because the write fails without one. The table moves from `O/order` to `O/store`, where the write also reads it |
| REPORT_CASH_PAID, CONFIRM_CASH, CLOSE_CASH | the `from` states of `cashMove`, one exported table `CashMoves` |
| DISPUTE | `CanEscalate` |
| RETRY_BOOKING | the stored body exists; REFUSED, or WAITING since `UndoAnswerLate` (15 minutes), or `on_the_way` since `TransferLate` (3 days) |
| REQUEST_RETURN | `PlanClaim` with amount 0 gives a claim, and `PlanDecision` its refund: a claim that can never be refunded is not offered |
| CANCEL_ORDER | `AllowedFrom(CANCELLED, buyer)`: PENDING and PAID, never a SHIPPED order; and `PlanDecision` of the cancel |

`RetryUndoBooking` itself still accepts every undo with a stored body. The list only offers it where it helps.
The test on Postgres walks every state and every kind of caller, makes the call for each action, and checks: offered exactly when the write accepts it. Two actions are compared in one direction, offered means accepted: RETRY_BOOKING, because the call takes every undo with a stored body and the list offers it only where it helps, and DISPUTE, because `engagement` makes the call.

## A rejection needs a reason

`DecideReturn`: REJECT without a reason or with an unknown number, and a reason with another decision, are `INVALID_ARGUMENT` before anything is read. The audit metadata of staff gets `reject_reason` (the name of the enum). `order_returns.reject_code` holds `enumtext.Of(reason)`. A ruling that overturns the rejection leaves it in place.

## Queues (`O/store/undo_work.go`, `O/rpc/undo_work.go`, new)

| Queue | Rows, oldest `since` first | `since` | `late` | Index | Permission |
|---|---|---|---|---|---|
| WAITING_SELLER | claims PENDING | `created_at` | the deadline passed | `order_returns_status_created_idx` | `return.view` |
| NOT_BOOKED | booking WAITING | `booking_state_at` | 15 minutes | `order_undos_booking_open_idx` | `refund.view` |
| REFUSED | booking REFUSED | `booking_state_at` | always | the same | `refund.view` |
| STUCK | money `stuck` | `money_state_at` | always | `order_undos_transfer_open_idx` | `refund.view` |
| ON_THE_WAY | money `on_the_way` | `money_state_at` | 3 days | the same | `refund.view` |
| SELLER_OWES | money `seller_owes` | `money_state_at` | `dispute_from` passed | `order_undos_owed_idx` | `return.view` |
| OWES_RULED | money `seller_owes_ruled` | `money_state_at` | 3 days | the same | `return.view` |

- NOT_BOOKED counts from `booking_state_at`, so a repeat by staff starts the 15 minutes again, on the page and in the gauge.
- One claim that cannot be calculated does not take its page away: it is a row with `parts_unknown`, as in the list. The same holds for `ListReturnsForStaff`.
- A page: ids by `(since, id)` after the cursor, then orders, claims and undos of these orders with three queries, then the same mapping as the list. 20 rows by default, 100 at most.
- A count: `SELECT count(*), min(since) FROM (SELECT since ... ORDER BY since, id LIMIT 1000)`, one arm per queue that the caller may open, joined by UNION ALL. 1000 reads as "1000+".
- The state words stand as literals in the SQL, built once from `enumtext.Of` when the package starts. A state as a parameter switches a partial index off (lesson of M4). A test reads the plan with `plan_cache_mode = force_generic_plan` and 100000 closed rows and refuses a sequential scan.
- Without `return.view` and `refund.view`: `PERMISSION_DENIED`; the same for a queue of the other right, and for a service. An unknown queue or cursor: `INVALID_ARGUMENT`.
- `UndoAnswerLate` and `TransferLate` are constants in `undo_metrics.go`; the gauge builds its SQL from them, so page and alert use the same limits. They also use the same clock: the arm for waiting undos counts by `booking_state_at` and no more by `decided_at` (`O/store/undo_metrics.go:16`), on `order_undos_booking_open_idx`. Else a repeat of an old undo would raise `UndoNotBooked` at once, while the page shows the row as not late and offers nothing. The gauge still counts a cash that Agora bears and `payment` has not confirmed as "waiting"; that case is not in the queue, because its undo is booked, and the runbook keeps its query.
- `ListReturnsForStaff` fills `StaffReturnRow.undo` beside the older fields.

## Gateway

Three forwarders in `edge/gateway/internal/edge/order.go` with `callRead`; their paths go into the repeatable reads of `write_once_test.go` and out of `internalRPCs`. No entry in `adminProcedures`: `ListOrderUndos` and `QuoteUndo` are shared with buyers and sellers, and `ListUndoWork` accepts one of two permissions, which that map cannot say. `order` decides, as for every shared call. A test sends a visitor, a buyer and a member without a right through the gateway.

The reason `UNDO_NOT_REPEATABLE` gets a reader when the call gets a button; the admin lane of `feedback-in-apps` changes its audience together with the text.

## Fakes

The fake of the order store ignores the booking of an answer and always answers WAITING (`O/store/fake/order.go:295-329`). Tests of stages, lists and queues therefore run on the pure functions or on Postgres. The fake gets the new signatures and no more.

## Runbooks

`alerts.md`: `ParcelEventRefused`, `ParcelEventWaiting` and the way out for an order that hangs stay as L3 wrote them. The SQL stays as the way without the app; before it comes "open Hoàn và trả > Việc cần xử lý, queue ..." for `UndoNotBooked`, `UndoRefused`, `RefundStuck`, `RefundOnTheWayTooLong`, and the button "Ghi sổ lại" instead of the bare RPC. `reconciliation.md` the same for its three mentions.

## Races

| Race | What decides |
|---|---|
| Answer against a report of cash | the undo row; the second one computes its stage from what the first one left |
| Answer against `RetryUndo` | the undo row. REFUSED then retry: WAITING; the late answer REFUSED with the old version is dropped |
| Two answers that skip a stage | each compares with the stored stage; one event per change that was stored |
| Quote against a decision | nothing. The call decides again; the form shows a new quote when it is refused with REFUND_ABOVE_REST or REFUND_AMOUNT_INVALID |
| List against a decision | one snapshot; the next read has it |
| Rejection against a cancel | the row of the return. The cancel waits for it or finds the claim closed; the rejection takes no lock on the order, so there is no deadlock |
| Approval against a goodwill refund | the order row. The parts in the event are what the refund would be at that moment; the texts call them expected |

## Order of the work

One change, one lane, two merges, because both halves write the same files. Part A: the migration, the stage, the change of stage, the three events, the flag for the goods with its reader, the reason of a rejection (tasks 1 and 2). Part B: the shared input, the quote, the lists, the queues, the gateway (tasks 3 to 5). Part A goes to the branch of the step as soon as it is green, so a fault in the refactor of the calculation cannot hold back the events that the notices need.

## Decisions

- `order` tells `notification`, not `payment`. One service computes the stage, so one event carries it. `notification` will read `payment.events` for payouts and balances (M8, ADR-0029 point 7).
- The version is a column of its own and part of the event id. With the present id a second STUCK would vanish in the outbox (`ON CONFLICT (event_id) DO NOTHING`, `packages/go/pkg/outbox/store.go:87`).
- An event only when the stage changed. `payment` raises its version also for amounts, and `order` asks every 24 hours while money is on its way; an event for each would tell the buyer the same thing every day.
- No event when the xu came back: no notice hangs on it, and the page reads it.
- `GetReturnRequest.can_escalate` stays: `engagement` reads it before it stores a dispute (`contexts/community/engagement/internal/rpc/disputes.go:57`), until M7.
