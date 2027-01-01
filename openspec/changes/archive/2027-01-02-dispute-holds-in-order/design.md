## Context

Checked against `main` at `d87e2b595` on 2027-01-01. `O` = `contexts/ordering/order/internal`, `G` = `edge/gateway/internal/edge`. The RPCs, the table, the stages, the table "ruling or action x state of claim and cash", the transactions T1 to T5, the words and the numbers are fixed in the design of `dispute-contract`; this file says how `order` builds them.

Today:

| Fact | Where |
|---|---|
| The release looks at claims, cash and bookings, not at disputes | `O/store/returns_closed.go:23` |
| The sweep of day 7 lists reported cash by its age, with the state as a parameter, which can turn the partial index off | `O/store/cash_claim.go:66` |
| `moveCash` checks the state and nothing else | `O/store/cash_claim.go:85` |
| The consumer drops everything but RESOLVED with BUYER_FAVOUR, and a ruling on a decided refund | `O/events/dispute.go:72`, `:102` |
| `ErrUndoImpossible` falls into the branch that is retried without an end | `O/events/dispute.go:143` |
| `RuleReturn` is one transaction and knows no amount | `O/store/return.go:585` |
| Every rejected claim of a cash order is kept from goodwill for ever | `O/store/goodwill.go:46` |
| A newer answer BOOKED clears the planned question to `payment` | `O/store/undo_answer.go:62` |
| The flag counts reports only, so a seller who never reports is never flagged | `O/store/cod_flag.go:98` |

## Lanes and files

| Lane | Starts from | Tasks |
|---|---|---|
| base | the commit of `dispute-contract` | 1 to 3: migration, types, the rule, the reads, T1, T2, T4, T5, release, sweep |
| rulings | the last commit of base | 4 to 6: what a claim reserves, T3, award, second question, COD flag, consumer |
| queue | the last commit of base | 7 and 8: RPCs, list, actions, queue, gauge, accounts, gateway |
| one builder after both | both lanes merged | 9 to 11: manifests, proof, and M6 when it is merged |

No lane waits for M6: all stand on `main` as it is. What M6 changes is task 10.
New code is in new files; a shared file gets a call or a condition.

| File | What | Lane | Also changed by M6 |
|---|---|---|---|
| `contexts/ordering/migrations/order/0014_dispute_holds.{up,down}.sql` | the DDL of the contract | base | M6 has 0013; the next free number at the merge |
| `O/store/dispute_hold.go` (new) | types, `CanEscalate`, `AwardLimit`, `MayDispute`, `readHolds`, T1, T2, T4 | base | no |
| `O/store/returns_closed.go`, `cash_claim.go`, `stage.go` | the conditions below; `writeCash` taken out of `moveCash` | base | no |
| `O/store/undo.go` | two columns (base); the award in `PlanUndo` (rulings) | base, then rulings | yes |
| `O/store/undo_input.go` | the query of the holds (base); `reserved` (rulings) | base, then rulings | yes |
| `O/store/undo_work.go` | the holds in `ReadUndoInputs` (base); one queue (queue) | base, then queue | yes |
| `O/store/undo_actions.go` | `CanEscalate` leaves (base); DISPUTE, CLOSE_CASH, CLOSE_DISPUTE_HOLD (queue) | base, then queue | RECORD_GOODS_BACK, REQUEST_RETURN |
| `O/store/return.go` | the interface gets `DisputeHoldRepository`, `RuleReturn` gets its new signature (base) and leaves (rulings) | base, then rulings | yes |
| `O/store/fake/dispute.go` (new) | the twins of T1, T2, T4 (base) and T3 (rulings) | base, then rulings | no |
| `O/store/dispute_ruling.go` (new) | `RuleReturn` and the award | rulings | M6 changes the body in `return.go` |
| `O/store/goodwill.go`, `fake/return.go` | `goodwillReserves` goes; `reserved` | rulings | `fake/return.go` |
| `O/store/undo_answer.go`, `undo_ask.go`, `cod_flag.go` | the hold under the lock, the second question, lost rulings | rulings | no |
| `O/events/dispute.go`, the line for `order` in `contracts/event_types_contract_test.go` | reads `DisputeChanged` | rulings | no |
| `O/store/dispute_metrics.go` (new), `user_erasure.go`, `O/app/app.go` | gauge, obligations, note | queue | its own gauge in `app.go` |
| `O/order/{dispute_hold,undo_list}.go`, `O/rpc/{dispute_hold,undo_list,undo_work,errors}.go`, three rows of `refusal-reasons.json` | service, handlers, fields, reader, refusals | queue | `undo_list.go`, `errors.go` |
| `G/{policy,order}.go` and tests | route of `CloseDisputeHold` | queue | an entry of its own |

`O/store/dispute_hold_pg_test.go` belongs to base and then to rulings; the queue lane writes `O/rpc/dispute_hold_pg_test.go`. README and `FEATURES.yaml` are written after both lanes, so they have one writer.
M8 changes nothing here but the gateway policy, for its own procedures.

**Stubs for the red tests.** The first commit of base has the types, the four signatures and bodies that compile. `OpenDisputeHold`, `ConfirmDispute` and `CloseDisputeHold` write nothing and answer no error; `RuleReturn` takes a `Ruling`, keeps the body of today for a ruling for the buyer and does nothing for the others. Its callers and the fakes change in the same commit. So the two red tests fail on what they are about: the order is released, and the sweep has ended the cash.

## Types

```go
type HoldEnd string // ruled_for_buyer, ruled_for_seller, dispute_rejected, cash_confirmed, closed_by_staff

type DisputeHold struct {
	DisputeID, ReturnID, OrderID string
	OpenedAt, AskedAt            time.Time
	AwardGoods, AwardShipping    int64 // what the hold reserves; 0 and 0 for a refund that is decided
	ConfirmedAt, ClosedAt        *time.Time
	End                          HoldEnd
	Until                        *time.Time
	Version                      int32
}

type Holds []DisputeHold                            // of one return
func (h Holds) Open() *DisputeHold                  // closed_at is empty
func (h Holds) Shown() bool                         // open and confirmed
func (h Holds) SettledSince(at time.Time) bool      // ended by a ruling or a rejected dispute, not before at
func (h Holds) RejectedAt() *time.Time              // the last end by a rejected dispute
func (h Holds) Until() *time.Time                   // the latest

type HoldAsk struct{ ReturnID, OrderID, DisputeID, BuyerID string }
type Award struct {
	Goods, Shipping int64
	Limit           int64 // Goods + Shipping, or the money part of a refund that is decided
	Fixed           bool
}
type HoldAnswer struct {
	SellerID string
	Award    Award
}
type DisputeNews struct {
	DisputeID, OrderID, ReturnID string
	Version                      int32
	At                           time.Time // changed_at of the event
}
type Ruling struct {
	DisputeNews
	End   HoldEnd // one of the first three
	Award int64   // above 0 exactly for the buyer
	Whole bool    // whole_award of the event: everything, and not a part
}

type DisputeHoldRepository interface { // embedded in ReturnRepository
	OpenDisputeHold(ctx context.Context, ask HoldAsk, now time.Time) (HoldAnswer, error)
	ConfirmDispute(ctx context.Context, n DisputeNews, now time.Time) error
	RuleReturn(ctx context.Context, r Ruling, now time.Time) (OrderReturn, bool, error) // false: claim and cash did not change
	CloseDisputeHold(ctx context.Context, returnID, note string, now time.Time) error
}
```

`OrderReturn` and `Undo` get `Holds Holds` beside the field `Disputed` of the contract commit; `Disputed` = `Holds.Shown()` and is set where the holds are attached. `Undo` also gets `AwardedValue int64` and `RuledAt *time.Time`.
The close note is written and masked, and never read.

**Who reads the holds.** One statement, `SELECT ... FROM order_dispute_holds WHERE order_id = ANY($1) ORDER BY return_id, opened_at`, on `order_dispute_holds_order_idx`:

| Reader | When |
|---|---|
| `readUndoInput`, `ReadUndoInputs` | after the undos, in the same snapshot or under the order lock |
| `attachUndos` (`GetReturn`, the lists of returns) | with the order ids of the page |
| `moveCash`, T1 to T4 | after the locks |
| `ApplyUndoAnswer`, `reopenUndo` | after the lock of the undo, as a statement of its own, and only for the channel SELLER_CASH |

The last row is the trap of the contract: a subquery inside the locking SELECT can see the time before the wait.

## When a return can be disputed

```go
func CanEscalate(ret OrderReturn, o Order, now time.Time) bool       // rows 1 to 8 of the contract, without the limit
func AwardLimit(in UndoInput, ret OrderReturn) (Award, error)
func MayDispute(in UndoInput, ret OrderReturn, now time.Time) error  // nil, ErrDisputeOpen or ErrDisputeNotAllowed
```

`CanEscalate` is this table. The first row that matches wins:

| # | State | Answer |
|---|---|---|
| 1 | a confirmed hold is open | no; `MayDispute` says `ErrDisputeOpen` |
| 2 | an unconfirmed hold is open | yes |
| 3 | `returns_closed_at` is set, or the order is CANCELLED | no |
| 4 | `Holds.Until()` is after now | yes |
| 5 | REJECTED with `SettledSince(status_changed_at)`, or SELLER_SAYS_PAID with `SettledSince(money_state_at)` | no |
| 6 | REJECTED: order SHIPPED; or COMPLETED, and the rejection is younger than 7 days, or the return window is open, or `DisputeAgainUntil` is after now | yes |
| 7 | SELLER_OWES from the later of `dispute_from` and `RejectedAt()` + `ApprovedCashGrace` (3 days) on; SELLER_SAYS_PAID for 7 days | yes |
| 8 | everything else | no |

- It keeps its signature, so `GetReturnRequest` goes on answering `can_escalate` until `disputes-removals`.
- `MayDispute` = `CanEscalate`, and for a return without an undo, in every row that says yes, a limit of at least 1. An undo that cannot be calculated is `ErrDisputeNotAllowed`.
- `AwardLimit` of a return with an undo: its `Money`, fixed, both parts 0. Without one: the claim is split again over what is left beside the open claims and the holds that were opened before its own, and `PlanDecision` with the actor DISPUTE gives goods and shipping. A return without a hold stands behind every open hold. Equal times go by return id. Nothing left gives 0. So do goods of 0 while goods that were paid are not undone: open claims or earlier holds have them all, and the shipping alone is no award.
- `extendDisputes` in `dispute_hold.go` sets `dispute_again_until` as the contract says (Q9). Every transaction that ends a claim without an undo calls it with the `UndoInput` read under the lock, before its status changes: `DecideReturn` with a rejection, and any other that the code of M6 has. It compares `AwardLimit` with and without the claim. `CloseDisputeHold` does the same for a hold that it closes, with `ExtendedDisputesByClose`.
- `RuleReturn` of a REJECTED return calls the same function. So a later hold never takes from an earlier one, whichever is ruled first. The stored `refund_amount` is only what the split starts from; it is no cap of its own, and with M6 the limit of a return of goods can be above it.

| Reader | Uses |
|---|---|
| `OpenDisputeHold` | `MayDispute` under the lock of the order |
| `UndoActions`, DISPUTE | `MayDispute`, and not within 1 minute of `asked_at` of an unconfirmed hold |
| `OrderReturn.can_escalate` | `CanEscalate` |
| `UndoInput.reserved`, for goodwill | `CanEscalate`; a claim that could give nothing reserves nothing that is left |
| `StageDeadline` | the same holds, as below |

`UndoActions` gets what `MayDispute` says from `OrderService.Actions`, which has the `UndoInput` of the row.

| Stage | `StageDeadline`, the stored end |
|---|---|
| IN_DISPUTE | none |
| RETURN_REJECTED | none when `SettledSince(status_changed_at)`; else the latest of today's time, `DisputeAgainUntil` and `Until` |
| SELLER_OWES_CASH | `dispute_from`, or `RejectedAt()` + 3 days when it is later |
| SELLER_SAYS_PAID | 7 days after the report, or `Until` when it is later |

`ShownDeadline(stage, ret, u, o, now)` is what `ListOrderUndos`, the queues and the staff list answer: `StageDeadline`, but none while an unconfirmed hold is open and that time has passed, and none for RETURN_REJECTED when it has passed. The time stands still then and the button works, so a date in the past would be false. Only this function takes `now`. T4 takes `StageDeadline`, because it needs the end that the card no longer shows. The events take `StageDeadline` too: each is written when its stage begins, so its end is ahead. Two cases have no date for RETURN_REJECTED although the end is ahead: `OrderService.ShownDeadline` answers none while `MayDispute` refuses, and `ReturnChanged` of a rejection carries none when the return was disputed (`WasDisputed`) or nothing is left for it to dispute (`ReturnChange.NothingLeft`, from `NothingLeftToDispute`).

Constants in `dispute_hold.go`: `DisputeLate` 5 days, `HoldUnconfirmedLate` 24 hours, `DisputeAgainAfter` 1 minute. `HoldClosable(h, now)` = open, not confirmed and opened `HoldUnconfirmedLate` ago or more; the action, the handler and T4 use it.

## T1 `OpenDisputeHold`

`lockReturnOrder`, `lockReturn`, `readUndoInput`, then in this order:

| Check | Error |
|---|---|
| no such return, `order_id` of another order, `buyer_id` of another buyer | `ErrReturnNotFound` |
| `dispute_id` stands for a closed hold or for one of another return | `ErrDisputeIDTaken` |
| a confirmed hold is open | `ErrDisputeOpen` |
| `MayDispute` | `ErrDisputeNotAllowed` |

Then one write: no open hold → `INSERT` with `opened_at = asked_at = now` and both parts of the award; an unconfirmed one → `UPDATE ... SET dispute_id = $2, asked_at = $3, award_goods = $4, award_shipping = $5 WHERE dispute_id = $1`. The same dispute id again is the second case and answers the same. No event, no `updated_at`.

## T2 `ConfirmDispute`

Locks order, return and undo. A return of another order is a permanent error. The first row that matches:

| Rows of the return | What happens | Event |
|---|---|---|
| the row of this dispute has this version or a higher one, or was ended by a ruling, a rejected dispute or the confirmed cash | nothing | - |
| the open hold is confirmed and of this dispute (INVESTIGATING) | version | - |
| the open hold is confirmed and of another dispute | `ErrDisputeOther`, permanent | - |
| claim not REJECTED and cash neither SELLER_OWES nor SELLER_SAYS_PAID, or the order is cancelled | nothing is held | - |
| staff closed the hold of this dispute | that row is opened again: `closed_at`, reason, note and `dispute_until` empty, confirmed, its award calculated again; an unconfirmed hold of a later try is deleted | yes |
| an unconfirmed hold is open | it gets this dispute id, `confirmed_at = now`, version; its award stays | yes |
| no row | `INSERT` confirmed, `opened_at = asked_at = changed_at`, its award calculated now | yes |

- The first row also takes an event with a higher version: the dispute is over, and its id is a primary key.
- The fifth row comes before the sixth, because the dispute id is the primary key: renaming the later hold would hit the closed row.
- The fourth row leaves a row that staff closed as it is, with its note. T3 ends it.
- T2 opens a hold also on a released order and also when the limit is 0: the award is then 0 and 0. The ruling calculates the limit again. It waits while open claims or earlier holds have what is left, and finds nothing when nothing is left.
- The event is `ReturnChanged` with the status unchanged for a claim without an undo, else `UndoProgressed`. Actor BUYER, time `now`.

## T3 `RuleReturn`

1. For the buyer, and when the COD rule is on: `lockSellerOfReturn`. Before the locks nobody knows whether the cash moves, and taking it later would cross `ReportCashPaid`.
2. Lock order, return and undo; `readUndoInput`.
3. The row of this dispute has this version or a higher one, or was ended by a ruling or a rejected dispute already: done, `false`. A confirmed open hold of another dispute: `ErrDisputeOther`.
4. The row of the contract's table for claim and cash. The change of the claim is `decideRefund`, the change of the cash `writeCash`.
5. The hold, by the table below.
6. One event, only when the stage changed: `ReturnChanged` with the id `...:closed` for a claim that stays REJECTED, was shown as disputed **and was lost by the buyer**, else what `decideRefund` or `writeStageChange` writes, with `Disputed` true before and false after. A ruling for the buyer that finds nothing left writes no event, also when the hold was confirmed: `notification` would read the end of a lost dispute and tell the winner 135.
7. `codFlagRule.raise` when the cash is now owed by ruling.

**Step 5.** The dispute id is the primary key, so a row is inserted only when none has it. The first row that matches:

| Row of the return | What is written |
|---|---|
| a closed row of this dispute, `cash_confirmed` | the version; reason and `closed_at` stay |
| a closed row of this dispute, `closed_by_staff` | reason of the ruling, version, `close_note = ''`, because the CHECK allows a note only beside `closed_by_staff`. The audit entry `return.dispute_hold_close` keeps who closed it. An unconfirmed hold of a later try is deleted |
| the open hold, confirmed or not | the id of this dispute, `closed_at`, reason, version |
| none | `INSERT` closed, `opened_at = asked_at = changed_at`, reason, version, both parts of the award 0 |

Then `dispute_until` of every row of the return becomes empty.
It is set again on this row only, to now + 7 days, in one case: staff rejected the dispute, the cash is SELLER_SAYS_PAID, and `cash_reported_at` is after the `asked_at` that the row had before the change. The report is newer than what staff looked at. The cash stays, and the event is `UndoProgressed` with the actor DISPUTE, the stage SELLER_SAYS_PAID and that time as its deadline.

| A rejected dispute about | Result | Event |
|---|---|---|
| a rejection | stays REJECTED, its value is free | `ReturnChanged ...:closed` when it was shown |
| cash reported before the last try | CASH_DONE | `UndoProgressed` |
| cash reported after the last try | stays; `dispute_until` = now + 7 days | `UndoProgressed` when it was shown |
| owed cash | stays SELLER_OWES; DISPUTE again after 3 days | `UndoProgressed` when it was shown |

| Case | What the caller gets |
|---|---|
| cancelled order | the hold is closed; `ErrOrderCancelled` after the commit, which the consumer logs and acknowledges |
| the limit is 0, also without the open claims and the earlier holds: nothing is left | the hold is closed as `ruled_for_buyer`, the claim stays REJECTED, no event; `ErrNoReturnableRemainder` after the commit |
| the limit is 0 only because of open claims or earlier holds | `ErrRulingWaits`, rollback: the hold stays open with its old version and is counted by the gauge; without a hold no row is written |
| `ErrUndoImpossible` | rollback: the hold stays open and is counted by the gauge |

A record that is sent again from the DLQ meets step 3 in the first two cases and is done. In the last two nothing was written, neither the version nor the event id, so step 3 lets it pass and the ruling is tried anew. After `ErrRulingWaits` it then gives what is left, as a whole or as the part of the event; too early, it goes to the DLQ again.
`RuleReturn` tells the second case from the third with `AwardLimit` on a copy of the input without the other open claims and without the earlier holds.
A hold with the award 0 and 0 reserves no amount. What a new claim or a goodwill refund takes before the record is sent again is gone for the ruling.
Each try that would change the claim writes its audit entry first, as every retry does.

**Cash.** `moveCash` is cut in two: lock and check, and `writeCash(ctx, tx, o, ret, before, cashWrite)`, which updates the undo, touches the return and writes the change of stage. `RuleReturn` calls the second with SELLER_OWES_RULED, CASH_DONE or CASH_CLOSED. So a lost dispute about cash that Agora bears is asked about like every other CASH_DONE. `CashMoves` stays the list of what people can do.
`money_state_at` and `cash_reported_at` become `clock_timestamp()`, read after the locks, in place of `now()`. A report that waited for a try or for the end of a dispute would else look older than it and could not be disputed.

**Award.** `UndoAsk` gets `Award int64` and `Part bool`; every decision but a ruling leaves both empty.

| `Whole` of the ruling | `PlanUndo` for the return | `Undo.AwardedValue` |
|---|---|---|
| true | nothing changes: goods and shipping are all that the claim can get now, also when that is more than `Award` | the larger of `Award` and the value of the undo |
| false | `Part`: first the same cut to what the claim can get now, then `goods = min(Award, goods)` and `shipping = min(Award - goods, shipping)` | `Award`, also when the undo gives less |

`order` does not compare the award with its own limit. The limit can have moved since staff saw it. A part would then be taken for everything and get the fee, or a whole award for a part.
`RuledAt` is `decided_at` when the undo starts in SELLER_OWES_RULED. For cash that is decided already the amounts stay, whatever the event says.
`AllGoodsUndone` and `closes_goods` stay as `PlanUndo` computes them for every undo, by the undone goods and the goods paid. A part has no rule of its own there.

| Ruling on the return of 429000 of 392000 dong and 37000 xu, 397000 of it goods | Goods, shipping | Money, xu, voucher | `all_goods_undone` |
|---|---|---|---|
| 100000, a part | 100000, 0 | 91376, 8624, 12594 | false |
| 397000, a part | 397000, 0 | 362760, 34240, 50000 | true, and the 32000 stay paid |
| 400000, a part | 397000, 3000 | 365502, 34498, 50000 | true, and 29000 stay paid |
| 429000, whole | 397000, 32000 | 392000, 37000, 50000 | true |

The row of 400000 by section 7 of the plan: xu = floor(37000 x 400000 / 429000) = 34498, money = 400000 - 34498, and the voucher paid goods only (PS = 0), so all 50000 go with the goods. The 3000 are awarded and not due: no other shipping follows.

## T4 `CloseDisputeHold`, and the time that is given back

Lock order and return, read the input. Not `HoldClosable`: `ErrHoldNotClosable`. Else `closed_at = now`, reason `closed_by_staff`, the note, and

```
held          = now - later(opened_at, start of the state)
dispute_until = later(StageDeadline, opened_at) + held              REJECTED, SELLER_SAYS_PAID
              = empty                                                every other state
```

`StageDeadline` is the stored end; `ShownDeadline` is none by then.
Rejected on day 0, tried on day 5, closed on day 9: 7 + 4 = day 11. Tried again on day 10 and closed on day 12: 11 + 2 = day 13.
A closed hold can leave room to the other rejected returns of the order: each that could get nothing with the hold open and can get something without it may be disputed again for 7 days (`ExtendedDisputesByClose`, written to `dispute_again_until` in the same transaction).
The time belongs to the state: `moveCash` and `RuleReturn` empty `dispute_until` of every hold of the return when they end it. Else an order whose buyer confirmed his cash would wait for a dispute that he can no longer open.

## T5 the cash during a dispute

| Call | Without a hold | Hold open, confirmed or not |
|---|---|---|
| `ReportCashPaid` | as today | moves; no event while IN_DISPUTE is shown. The report counts as newer than the dispute (T3) |
| `ConfirmCashReceived` | as today | moves; closes the hold as `cash_confirmed` in the same transaction |
| `CloseCashClaim` | as today | `ErrReturnStatusConflict` |
| sweep | as today | `ErrReturnStatusConflict`, which it passes over |

The sweep also refuses while `Until` is after now. The check in SQL keeps held rows out of the batch, the check under the lock decides.

## What a claim reserves

```go
func (in UndoInput) reserved(except string, held Holds, disputableAt *time.Time) (goods, shipping int64)
```

| Caller | `held` | `disputableAt` |
|---|---|---|
| `PlanClaim` | every open hold | nil |
| `before` with a goodwill refund | every open hold, goods and shipping | `UndoAsk.At` for an order without `paid_at`, else nil |
| `before` with a PENDING or APPROVED return | none: the limit of the hold left room for it, or it found the value reserved | nil |
| `AwardLimit`, and through it `RuleReturn` of a REJECTED return | the open holds that were opened before its own | nil |

The sum is the stored amounts of the PENDING and APPROVED claims, plus `award_goods` and `award_shipping` of each hold in `held`. Never the stored amounts of a held claim: the limit that staff see can be less, and with M6 more. With `disputableAt` the goods of the largest REJECTED claim for which `CanEscalate` is true count when they are above the sum. Its shipping never counts: this is the rule of M6, built here at once, so that goodwill can give the fee until a dispute holds it. `UndoAsk.At` is set by `PlanGoodwill` and by the reader of `Left`; no other decision depends on the time.

The base lane builds `AwardLimit` with its own sum of the earlier holds; the rulings lane moves it into `reserved`.

## Queries

```sql
-- noOpenReturnSQL, in the list and in the mark; $1 is now in both
AND NOT EXISTS (SELECT 1 FROM order_dispute_holds h WHERE h.order_id = o.id AND (h.closed_at IS NULL OR h.dispute_until > $1))

-- ListReportedCash; $1 is now, $2 the limit
SELECT u.return_id FROM order_undos u
WHERE u.money_state = 'seller_says_paid' AND u.money_state_at <= $1::timestamptz - interval '604800 seconds'
  AND NOT EXISTS (SELECT 1 FROM order_dispute_holds h
      WHERE h.order_id = u.order_id AND h.return_id = u.return_id AND (h.closed_at IS NULL OR h.dispute_until > $1))
ORDER BY u.money_state_at, u.id LIMIT $2

-- obligations, third count
WHERE (r.buyer_id = $1 OR r.seller_id = $1) AND (o.status <> $8 AND (... as today ...)
   OR EXISTS (SELECT 1 FROM order_dispute_holds h WHERE h.return_id = r.id AND h.closed_at IS NULL))

-- flag: settled orders
WHERE r.seller_id = $1 AND (u.cash_reported_at > w.start AND (u.kind = $3 OR u.kind = $4 AND u.actor = $5) OR u.ruled_at > w.start)

-- gauge, one row always
SELECT count(*) FILTER (WHERE opened_at <= now() - interval '432000 seconds'),
       count(*) FILTER (WHERE confirmed_at IS NULL AND opened_at <= now() - interval '86400 seconds')
FROM order_dispute_holds WHERE closed_at IS NULL
```

- `ListReportedCash` gets `now` in place of `before`, so that one time serves both conditions. Its text is exported for `TestTheSweepsWithALiteralUseTheirPartialIndex`.
- The list of evidence of a flag takes `GREATEST(u.cash_reported_at, u.ruled_at)` as its time and order, with the same condition.
- Queue IN_DISPUTE: `workQueue` gets the name of its id column, `id` for all others and `return_id` here. `table` is `order_dispute_holds`, `where` is `closed_at IS NULL`, `since` is `opened_at`, `late` is the expression of the gauge, both states joined by OR, with `$1` as the time. `undoViews` finds the row by the id of the claim.
- `EraseUser`: `UPDATE order_dispute_holds h SET close_note = $2 FROM orders o WHERE o.id = h.order_id AND (o.buyer_id = $1 OR o.seller_id = $1) AND h.close_note <> ''`.

## The second question to `payment`

- `writeCash` sets `next_ask_at = now + 10 minutes` when the state before or after is SELLER_OWES_RULED and the booking is not REFUSED. The rule for CASH_DONE of Agora stays beside it.
- `answerUndo` reads `next_ask_at` and `ruled_at` too. It keeps a planned question when all of this is true, and clears it as today otherwise: the undo is BOOKED, the answer has no `cash_done`, and either the cash is SELLER_OWES_RULED with `ruled_at` after `decided_at`, or it is CASH_DONE or CASH_CLOSED with a `ruled_at`.
- An undo that the ruling itself wrote has `ruled_at = decided_at`. Its first answer proves that `payment` read the ruling, so nothing is kept.
- `askAfter` needs no change: for such a state it plans no further question.

## Consumer

`order.dispute` on `engagement.events`, as today: `Processed`, change, `Seen`.

| Event | What the handler does |
|---|---|
| another type, `DisputeResolved` included | nil, no row |
| no event id, no `return_id`, no `dispute_id`, a version below 1, no `changed_at`, an unknown status | permanent |
| OPEN, INVESTIGATING | `ConfirmDispute` |
| RESOLVED with BUYER_FAVOUR | needs `resolver_id` and an award above 0, else permanent. `whole_award` becomes `Ruling.Whole`. Reads the return; when the ruling would change it, `gate.Do` with `RuleReturn`, else `RuleReturn` alone |
| RESOLVED with SELLER_FAVOUR; REJECTED | `RuleReturn` without an audit |
| RESOLVED without a ruling | permanent |

"Would change it": the claim is PENDING, APPROVED or REJECTED, or the cash is SELLER_OWES or SELLER_SAYS_PAID; the order is not cancelled; no hold of this dispute has this version. A state outside this list never comes back into it, so a ruling cannot change something without an audit entry. The other way round, the buyer may confirm between the two; then there is an entry for a ruling that changed nothing, as today.

| Error | Answer |
|---|---|
| `ErrReturnNotFound`, another order, `ErrNoReturnableRemainder`, `ErrRulingWaits`, `ErrUndoImpossible`, `ErrDisputeOther`, `ErrDisputeIDTaken` (the dispute id stands for a hold of another return) | permanent, ERROR with return id, dispute id and the reason |
| `ErrOrderCancelled` | acknowledged, WARN with the return id |
| every other | retried as today |

## RPCs

| | `OpenDisputeHold` | `CloseDisputeHold` |
|---|---|---|
| Caller | `auth.RequireService(ctx, "order.dispute_hold")` | `requireStaff(ctx, staffperm.DisputeDecide)` |
| Input | four ids, each 1 to 64 characters | `return_id`; note of 1 to 500 characters after trim |
| Before the change | - | `loadReturn`, `HoldClosable`, then `gate.Do` with `return.dispute_hold_close`, the return as the target, `order_id` and `dispute_id` as metadata |
| Gateway | no route, 501 | `callWrite`, one attempt, policy `dispute.decide` |

| Error | Code, reason | Row in `refusal-reasons.json` |
|---|---|---|
| `ErrDisputeNotAllowed` | FailedPrecondition, `DISPUTE_NOT_ALLOWED` | audience none |
| `ErrDisputeOpen` | AlreadyExists, `DISPUTE_OPEN` | audience none |
| `ErrHoldNotClosable` | FailedPrecondition, `DISPUTE_HOLD_NOT_CLOSABLE` | admin |
| `ErrDisputeIDTaken` | InvalidArgument, no reason | - |
| `ErrReturnNotFound` | NotFound | - |

Fields of `OrderUndo`:

| Field | Buyer, seller | Staff | Value |
|---|---|---|---|
| `stage_at` | yes | yes | `confirmed_at` in IN_DISPUTE |
| `cash_reported` | yes | yes | IN_DISPUTE and SELLER_SAYS_PAID |
| `awarded_value` | yes | yes | of the undo |
| `order_money_held` | seller only | yes | IN_DISPUTE; the function of the contract commit that the event uses too |
| `dispute_id`, `dispute_opened_at`, `dispute_unconfirmed` | no | yes | of the open hold |

"Staff" is a user with `return.view`, `refund.view` or `dispute.view`. `undoReader.can`, which opens the note of the buyer, stays with the parties and `return.view`. The refusal of `ListUndoWork` reads "return.view, refund.view or dispute.view is required".
RETRY_BOOKING stays offered in IN_DISPUTE: `payment` can refuse the undo of cash that is disputed, and the call has nothing to do with the dispute.

## Access and accounts

- `ListOrderUndos` opens with `dispute.view` too, and `CloseDisputeHold` with `dispute.decide`. `order-staff-access` lists both, and its test `TestEachPermissionOpensItsOwnCalls` gets both permissions and both calls.
- **An erased buyer with cash owed by ruling.** The cash is no obligation of the buyer, as today: a seller who does not pay could else stop the deletion (Q8). Nobody can confirm it then. The undo stays in the queue OWES_RULED, and `CloseCashClaim` ends it: no hold is open after the ruling, so nothing refuses it. Its `UndoProgressed` has CASH_CLOSED and `buyer_erased`, which closes the debt in `payment` and ends the obligation of the seller. No code is new; a test proves it.

## After M6

M6 (`../agora-m6/openspec/changes/returns-name-their-lines`) is expected on `main` before M7 is merged. Task 10 takes it in, after the lanes and not before them. The names are those of its committed design:

| Before | After M6 |
|---|---|
| `UndoAsk.Award` and `Part` cut goods and shipping in `PlanUndo` | both go. A function beside `FullAward` sets `ClaimAward.Goods` and `Shipping` to the two parts of the award, `ShippingDue` to false and `CountsAsUndone` to false in every line. There is no flag for a part, and `PlanUndo` and `undocalc` stay as M6 leaves them. M6 passes `Award.Shipping` also when no shipping is due, which the part of 400000 needs; `TestAPartIsAwarded` checks it again |
| `decideRefund(ctx, tx, o, ret, by)` | `decideRefund(ctx, tx, RefundDecision{Order, Claim, By, Award})`. It writes the undo of every claim, that of a ruling too. M7 adds one field, `Awarded int64`, for `order_undos.awarded_value`; 0 for every other decision |
| `asked_value` is the stored amount | as M6 has it: the stored amount for a claim without goods; for a return of goods the value of its units plus the shipping that is due, before the caps. A part has no shipping due |
| the claim is split again over what is left | `FullAward` with the units that are free |
| `AwardLimit` plans with the stored claim | it plans with `FullAward` and the actor DISPUTE. A claim without goods has goods only. For a return of goods the shipping is due when every unit counts as undone after it. So the limit of a whole return out of a change of mind is 429000 where the buyer asked for 397000, and the hold reserves the 32000 too |
| `reserved` sums amounts | `Free` also counts the units of an open hold as taken: for a new claim, and for the limit of a hold that was opened later. Not for the decision of another claim |
| - | `Free` counts the units of a part as taken, as those of every undo |
| the limit takes off the open claims by amount | the same with the reserves of M6, and 0 when they leave no goods although goods are not undone. This is the refusal of `RuleReturn` in M6, asked before the hold; at the ruling it is `ErrRulingWaits`, so the scenario of M6 stays true |
| - | `ClaimedWithoutGoods` is also true for a REFUND_ONLY claim that is REJECTED and has an open hold. Quote, request and `goods_blocked` read this one function. It stops no dispute and no ruling |
| the largest REJECTED claim of a cash order counts with its stored goods | with the goods that `FullAward` would give for it now, as M6 has it |
| the decision of an open claim leaves the other open claims their amount | it does not, as M6 has it. The ruling on a rejected claim does, and leaves the earlier holds theirs |
| a limit of 0 cannot be disputed | the same: a return of goods that vouchers paid wholly has the value 0 and no shipping due |

The two golden files of a ruling, `undo_decided_ruled_provider.golden.json` and `undo_decided_ruled_cash.golden.json`, then carry lines of two units, in one of the two files with `counts_as_undone` false. `notification` compares the units ("After M6" of `notices-of-disputes`).

The blocks that both steps change are merged by hand (table "Seams" of the contract). Three sentences of M6 get an exception: a rejected return frees its units and its amount "unless a dispute holds it", a rejected claim without goods blocks no return "unless a dispute holds it", and a ruling "gives the units that are free" "or the part that staff awarded". When goods are closed stays the rule of M6.
`in.before(UndoAsk{})` keeps its signature for `writeCompleted` (`O/store/order_status.go`).

## Tests

| Kind | Where |
|---|---|
| The rule of disputes, deadlines | `O/store/dispute_hold_test.go`, `stage_test.go`, `O/order/can_escalate_test.go` |
| Holds, sweeps, release, races | `O/store/dispute_hold_pg_test.go` |
| Rulings, award | `O/store/dispute_ruling_pg_test.go` |
| Units of a hold and of a part, the block, shipping in the limit, the fee alone (after M6) | `O/store/dispute_units_pg_test.go` |
| Any order of claims, goodwill, holds and rulings keeps the caps | the property tests of `O/store`, with three more steps |
| Golden files of `engagement` | `O/events/dispute_contract_test.go` |
| Offered exactly when accepted | `O/rpc/undo_actions_pg_test.go` |
| Plans | `O/store/index_plan_pg_test.go`, `undo_work_pg_test.go` |
| Whole step on `dev` | the e2e lane of `disputes-in-apps` |

`TestAnActionIsOfferedExactlyWhenItIsAccepted` calls `OpenDisputeHold` as the service with `order.dispute_hold` and with the id of the listed caller as `buyer_id`, so that the seller, staff and a stranger are refused with `NOT_FOUND`. It names one exception by state and action: the state "unconfirmed hold, asked 1 second ago" with DISPUTE for the buyer is accepted and not offered, and it demands exactly that. The states of 2 minutes and of 24 hours are offered and accepted.

The store takes `now`, and the tests move the stored times back, as those of today do. Day 7, the 24 hours and the release can be seen only here (contract, "Red tests and e2e").

## Decisions

1. **`ShownDeadline` stands beside `StageDeadline`.** One function would need `now` in the builders of three events, which never meet the case, and T4 needs the end that is not shown.
2. **A hold that a late announcement opens keeps its place by `opened_at`.** When staff had closed it and another return was disputed in between, it stands before that one again. The later ruling then gives less than its limit, or waits for the earlier dispute. This needs a hold closed by staff for a dispute that existed, which the page of staff checks before it offers the close.
3. **`order` keeps the planned question by comparing `ruled_at` with `decided_at`**, and needs no mark of its own for it.
4. **A part that equals all goods paid closes them.** One rule for every undo keeps `order`, `referral` and `analytics` in step. The buyer has the money of all goods back; that his units do not count decides only about the fee.
5. **RETRY_BOOKING stays in IN_DISPUTE.** The table of stages in the contract shows no action for staff there and means those of the dispute.
6. **A difference between the clocks of the service and of Postgres is not corrected.** Times of holds come from the service, times of states from the database, as today for the sweeps.
