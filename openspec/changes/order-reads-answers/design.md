## Context

`O` = `contexts/ordering/order/internal`. Messages and enums are in the design of `payment-answers-contract`. Today `O/events/payment.go:82` reads only `PaymentSettled`, `O/store/returns_closed.go:33` releases status 4 only, `O/store/undo.go:98` writes every cancel as borne by the seller, and `O/store/return.go:377-554` never looks at the status of the order.

## Migration `contexts/ordering/migrations/order/0009_undo_answers.up.sql`

```sql
ALTER TABLE order_undos
    DROP CONSTRAINT order_undos_money_state_check,
    ADD COLUMN booking_state          TEXT NOT NULL DEFAULT 'waiting',
    ADD COLUMN answer_version         INT NOT NULL DEFAULT 0,
    ADD COLUMN answer_code            TEXT NOT NULL DEFAULT '',
    ADD COLUMN commission_back        BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN seller_net             BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN late_money             BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN platform_voucher_goods BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN decided_event          BYTEA NOT NULL DEFAULT '',
    ADD COLUMN ask_count              INT NOT NULL DEFAULT 0,
    ADD COLUMN next_ask_at            TIMESTAMPTZ,
    ADD COLUMN updated_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD CONSTRAINT order_undos_booking_check CHECK (
        (booking_state IN ('waiting', 'refused') OR (booking_state = 'booked' AND answer_code = '')) AND (booking_state <> 'refused' OR answer_code <> '')),
    ADD CONSTRAINT order_undos_money_state_check CHECK (
        money_state = 'nothing_to_send'
        OR (channel = 'provider' AND money_state IN ('to_send', 'on_the_way', 'paid', 'stuck', 'paid_by_hand'))
        OR (channel = 'none' AND money_state IN ('not_collected', 'on_the_way', 'paid', 'stuck', 'paid_by_hand'))
        OR (channel = 'seller_cash' AND money_state IN ('seller_owes', 'seller_says_paid', 'seller_owes_ruled', 'cash_done', 'cash_closed')));
CREATE INDEX order_undos_next_ask_idx ON order_undos (next_ask_at, id) WHERE next_ask_at IS NOT NULL;
CREATE INDEX order_undos_unbooked_idx ON order_undos (order_id) WHERE booking_state <> 'booked';
CREATE INDEX order_undos_transfer_open_idx ON order_undos (money_state, money_state_at) WHERE money_state IN ('on_the_way', 'stuck');
CREATE INDEX order_undos_updated_idx ON order_undos (updated_at, order_id);
CREATE INDEX orders_cancelled_unreleased_idx ON orders (id) WHERE status = 5 AND returns_closed_at IS NULL;
CREATE INDEX orders_released_idx ON orders (returns_closed_at, id) WHERE returns_closed_at IS NOT NULL;
```

`borne_by` allows `agora` since 0008. Logistics adds `delivery` to `order_undos_actor_check` in its own migration.
Down: the columns, indexes and the older CHECK; it fails while a row has one of the new states (down files are for tests).

`decided_event` is the marshalled `UndoDecided` as it went into the outbox. The body of a repeat cannot be read back from the rows: the sums, the asked value and the reason are not columns, and a later undo changes the sums of the order. Storing it makes "the same body" true by construction. About 1 KB for each undo.

## Keeping the answer (`O/store/undo_answer.go`)

```go
type UndoAnswer struct {
	UndoID, OrderID                       string
	Version                               int32
	Booking                               paymentv1.UndoBookingState
	Code                                  paymentv1.UndoRefusal
	Transfer                              paymentv1.UndoTransferState
	CommissionBack, SellerNet, LateMoney  int64
	CashDone                              bool
}
var ErrUndoNotFound = errors.New("undo not found")

// ApplyUndoAnswer keeps a when it is newer than the last one. false: it was not.
func (r *PostgresOrderRepository) ApplyUndoAnswer(ctx context.Context, a UndoAnswer, now time.Time) (bool, error)
```

One UPDATE with `WHERE id = $1 AND order_id = $2 AND answer_version < $3`. No order lock and no change of `orders`. 0 rows: a read tells a missing undo (`ErrUndoNotFound`) from an old answer.

| Channel | `transfer_state` of the answer | `money_state` |
|---|---|---|
| provider | NOTHING_TO_SEND, ON_THE_WAY, PAID, STUCK, PAID_BY_HAND | the same word |
| provider, REFUSED | - | stays TO_SEND |
| none | NOT_COLLECTED, NOTHING_TO_SEND | unchanged |
| none | ON_THE_WAY, PAID, STUCK, PAID_BY_HAND | the same word |
| seller_cash | anything | unchanged: the cash belongs to `order` |

`moneyStateAfter(channel, current, transfer)` is one pure function; its test walks every value of both enums. `money_state_at` moves only when the state changes. A BOOKED undo never becomes REFUSED: `payment` does not send it, and the UPDATE keeps `booked`.
`next_ask_at` after an answer, computed in the same UPDATE from the row as it is then:

| Answer and row | `next_ask_at` |
|---|---|
| BOOKED, money ON_THE_WAY or STUCK | now + 24 h |
| BOOKED, borne by AGORA, the row reads CASH_DONE and the answer has no `cash_done` | now + 10 minutes |
| everything else | NULL |

`O/events/payment.go` handles the second type: decode, undo id and order id and version above 0 or `permanent`; `ErrUndoNotFound` and an unknown booking state are `permanent`; old answers are acknowledged. It does not write `processed_events`: the version is the mark. `PaymentSettled` does not change. Both types share the consumer and its budget of 25 seconds; an answer that is parked is healed by the next repeat or by staff.
No event of `order` follows an answer in M4: the notices come with the stages (M5).

## Asking again

- `decideUndo` sets `booking_state` waiting and `next_ask_at` = now + 10 minutes with the insert. The body holds the `seq` that the insert returns, so `decided_event` is written right after the event was built, in the same transaction. `UndoOutboxBuilder` returns the row and the marshalled `UndoDecided`.
- `moveCash` sets `next_ask_at` = now + 10 minutes in its transaction when it writes CASH_DONE on a BOOKED undo that AGORA bears. The cash part of the compensation hangs on this one `UndoProgressed`; a parked one would cost the seller money that he paid out for Agora. In the normal case the answer with `cash_done` arrives in seconds and clears it, so no question is sent. A WAITING undo is asked about anyway, and a REFUSED one takes the state with the call of staff.
- `AskUndosAgain(ctx, now)` is one more pass of `SweepLifecycle`, after the vouchers, at most 100 undos: `SELECT ... WHERE next_ask_at <= $1 AND decided_event <> '' ORDER BY next_ask_at, id LIMIT 100 FOR UPDATE SKIP LOCKED` in one transaction for each undo, which writes the outbox row `undo-money-repeated:<undo_id>:<ask>` and sets `ask_count + 1` and `next_ask_at`.

| State when it asks | Next |
|---|---|
| WAITING | + 1 hour |
| BOOKED, borne by AGORA, CASH_DONE without a confirmation | + 1 hour |
| ON_THE_WAY, STUCK | + 24 hours |

The plan names 10 minutes and 24 hours for money on its way, and says nothing about a second question to an undo that got no answer. An outage of `payment` longer than 25 seconds parks the events, and one of an hour also the first question; so WAITING is asked every hour. REFUSED is never asked again without a person.
The id of the event holds the number of the ask, or the outbox would drop the second one (`ON CONFLICT (event_id) DO NOTHING`).

`money_state` in the question is read in the same transaction as the outbox row, so it is in order with `UndoProgressed` of the same undo.

## `RetryUndoBooking`

`O/rpc/undo_retry.go`, in this order: principal; `requireStaff(refund.decide)`; undo id not empty (`INVALID_ARGUMENT`); the undo (`NOT_FOUND`); `gate.Do` with the action `order.undo_retry`, target `order`/order id, metadata `undo_id`, `booking_state` and `answer_code` of before; then `RetryUndo` in one transaction: `SELECT ... FOR UPDATE`, REFUSED to waiting with an empty code, `answer_version` untouched, one question as above, `next_ask_at` = now + 10 minutes for a waiting undo and unchanged for a booked one.
An undo without a stored body answers `FAILED_PRECONDITION`, reason `UNDO_NOT_REPEATABLE`.

It is open for every state on purpose. An undo that is BOOKED may still miss an answer about late money, which no repeat asks for. One question heals it, and `payment` books nothing twice.

Gateway: forwarder in `edge/order.go` with `callWrite`, its path in `moneyAndStockWrites` and in `adminProcedures` with `staffperm.RefundDecide`, out of `internalRPCs`. The new action goes into the four places of the audit catalogue ("Yêu cầu ghi sổ lại phiếu hoàn").

## The release

`noOpenReturnSQL` gets one more line: `AND NOT EXISTS (SELECT 1 FROM order_undos u WHERE u.order_id = o.id AND u.booking_state <> $5)` with `enumtext.Of(BOOKED)`. A transfer that is on its way or stuck does not hold the seller's money: his books are closed.

A CANCELLED order has its own two statements and its own batch of 100, in the same pass:

```sql
SELECT o.id FROM orders o
WHERE o.status = $1 AND o.returns_closed_at IS NULL
  AND EXISTS (SELECT 1 FROM order_undos u WHERE u.order_id = o.id)
  AND NOT EXISTS (SELECT 1 FROM order_undos u WHERE u.order_id = o.id AND u.booking_state <> $2)
ORDER BY o.id LIMIT $3
```

It looks at no claim, no cash state and no window: nothing of such an order can move any more, and a left-over claim must not hold a compensation. `CloseReturns` locks the order row, then runs the UPDATE for the status it finds. The event is the same `OrderReturnsClosed`; `all_goods_undone` is true.
Every cancelled order gets one, also an unpaid one: `order` cannot know what `payment` holds. `referral` stores one row for it and changes a reward only when one exists for the order, which needs a completed order (`contexts/growth/referral/internal/store/attribution_pg.go:275`); a test holds that.
The release follows the answer with the next sweep, within a minute. It is not written with the answer, so that an answer never needs the order row.

## A cancelled order

| Path | Now |
|---|---|
| `RefundReturn` | after the order lock: status CANCELLED gives `ErrOrderCancelled` |
| `TransitionReturn` to APPROVED | the UPDATE gets `AND EXISTS (SELECT 1 FROM orders o WHERE o.id = order_id AND o.status <> $n)` with the order row locked before, else `ErrOrderCancelled`. Rejecting stays possible: it is the only way out until logistics closes such returns |
| `ListAutoApprovable`, `ListAutoRefundable` | join `orders` and leave cancelled ones out. A filter in the write alone would list the same 100 rows with every tick and starve the others |
| `RuleReturn` | `ErrOrderCancelled` under the lock. The consumer reads `OrderCancelledOf(returnID)` before the audit entry; cancelled: acknowledged with a WARN line, recorded as processed, no audit entry. The buyer has everything back through the cancel. The same after the entry, when the cancel wins the race: then the entry stays and names a ruling without effect |
| `CreateReturnRequest`, `CreateGoodwillRefund` | refuse a cancelled order already |

`ErrOrderCancelled` is `FAILED_PRECONDITION` with the reason `RETURN_STATUS_NOT_ALLOWED`, which the apps know. Today a cancel is only possible before shipping and a return only after, so none of this is reachable before the cancel by delivery.

## The bearer

- `UndoAsk.BorneBy orderv1.UndoBearer`; UNSPECIFIED means SELLER. A goodwill refund takes `Goodwill.Bearer()`. `WithCancelBearer(b)` is a `StatusOption` beside `WithCancelReason`; `writeCancelled` passes it. No caller sets it in this step: it is the seam for logistics, with a store test for a cancel with AGORA, paid online and in cash.
- `O/rpc/goodwill.go`: AGORA by a seller stays `PERMISSION_DENIED`; by staff it is accepted. `errBearerNotAvailable` and the reason `BEARER_NOT_AVAILABLE` go from `errors.go`, `refusal-reasons.json`, the admin table and the comment of the RPC. UNSPECIFIED by staff stays SELLER on the wire.
- Admin form: "Ai chịu khoản hoàn này?" with "Người bán" and "Agora", required, nothing chosen before (D5: staff choose each time). The confirmation names the choice. The success text for AGORA adds "Agora bù cho người bán số tiền này."
- The seller app has no form for a goodwill refund.

## Deleting an account

`UserObligations.OpenRefunds`, field `open_refunds`:

```sql
SELECT count(*) FROM order_undos u JOIN orders o ON o.id = u.order_id
WHERE (o.buyer_id = $1 OR o.seller_id = $1) AND (u.booking_state <> $6 OR (o.buyer_id = $1 AND u.money_state = ANY($7)))
```

with BOOKED, and ON_THE_WAY and STUCK. The cash states stay in `open_returns`. An open return of a CANCELLED order is no longer counted: nobody could settle it.
`identity`: `ErrOpenRefunds`, reason `OPEN_REFUNDS` in `refusal-reasons.json`, buyer app "còn khoản hoàn tiền chưa xong".

## `ListOrderMoney`

`undos` from `order_undos` by seq, every kind and channel; `returns_closed_at`. `refunded_returns` and `valued_returns` are filled as today until `old-books-removal`. The window query gets a third branch, `SELECT order_id, updated_at FROM order_undos`, so an answer brings its order into the nightly run without a change of the order. A fourth branch, `SELECT id, returns_closed_at FROM orders`, does the same for a release, which comes days after the last change of a completed order.

## Gauges and alerts

`order.undos_open{state}` (`marketplace_order_undos_open`), as `order.xu_owed` in `O/store/undo_metrics.go`, with a 0 for a state without a row:

| `state` | Rows | Alert, severity | Summary |
|---|---|---|---|
| `waiting` | WAITING and decided more than 15 minutes ago; or BOOKED, borne by AGORA, CASH_DONE for more than 15 minutes and `next_ask_at` still set | `UndoNotBooked`, warning, for 5m | order has N undo(s) that payment has not booked, or whose cash it does not know, for more than 15 minutes |
| `refused` | REFUSED | `UndoRefused`, critical, for 0m | payment refused N undo(s) |
| `stuck` | money STUCK | `RefundStuck`, warning, for 5m | N refund(s) could not be sent to the buyer |
| `on_the_way` | ON_THE_WAY for more than 3 days | `RefundOnTheWayTooLong`, warning, for 5m | N refund(s) are on their way for more than 3 days |

Each count reads a partial index and never the table: `order_undos_unbooked_idx`, `order_undos_next_ask_idx` and `order_undos_transfer_open_idx`; the statement repeats the condition of each index. `order_undos` has a row for every expired unpaid order and is never pruned, and each replica counts with every read of the metrics. A test explains the statement with 10000 closed undos.

`LooseRefundFailed`, warning, for 5m: `max by (exported_job) (marketplace_payment_unmatched_refunds_failed) > 0`. `UndoNotBooked` also covers an `UndoDecided` that was parked or never sent, so no alert on a dead-letter topic is needed.
Both rule files get the same text. `docs/runbooks/alerts.md` gets a section for each, with the query that lists the undos, what each refusal code means and which side to repair, and the call of `RetryUndoBooking`:

```sql
SELECT id, order_id, booking_state, answer_code, money_state, decided_at FROM order_undos
WHERE booking_state <> 'booked' OR money_state IN ('stuck', 'on_the_way')
   OR (money_state = 'cash_done' AND next_ask_at IS NOT NULL) ORDER BY decided_at;
```

## An undo that is wrong itself

A retry sends the stored body again. It heals a cause on the side of `payment`: a payment changed by hand, a missing receipt, an `OrderPaidEvent` that came late. It cannot heal a body that is wrong through a fault of `order`: INVALID_UNDO, or parts above what was paid.
Such an undo stays REFUSED, its order is not released, and buyer and seller cannot delete their accounts. That is right as long as the amounts are wrong, but no button ends it. The way out:

1. The runbook says how to tell the two apart: compare the parts of the undo with the order and its earlier undos (`ListOrderMoney`), not with the payment. INVALID_UNDO is always this case.
2. It is a bug of `order` and is corrected by a release. The same release brings a one-off command of `order` for the undos that it names. Under the lock of the order row, and only for an undo that is REFUSED and an order without a later undo, it plans the undo again from the values before it, corrects the row and the undone sums of the order, builds `decided_event` with the event builder, and sends one question. SQL alone cannot do it, because the body is a protobuf message.
3. `payment` books the new body under the same id, because a refused row has booked nothing.
4. When a later undo exists, its amounts were computed after the wrong ones. Then nothing is corrected without the owner, who decides who bears the difference.

The command is not built now: nobody knows yet which fault it would correct, and a general one would let staff change a decided amount. `TestNoDecisionOfOrderIsRefused` of `undo-answers` is the guard that keeps the case away. In `dev` the data is reset. The limit is an open point in `run/wave-4.md` until M8.

## Races

| Race | What decides |
|---|---|
| Two answers out of order | the version in the WHERE |
| Answer against the report of cash | both change one row; an answer never sets the cash state |
| Answer against the release | the release reads committed states; the next sweep sees a later answer. BOOKED is final, so a release is never wrong afterwards |
| New goodwill refund against the release | the order row. Release first: the refund is written on a released order, as today. Refund first: it waits, the release does too |
| Retry against an answer that is on its way | REFUSED v1 is applied; the retry keeps the version 1; `payment` answers with 2 or more; v1 again is dropped |
| CASH_DONE against an answer that was built before it | the row lock. The answer first: `moveCash` sets the question. `moveCash` first: the answer has no `cash_done`, so the question stays |
| Two replicas ask at once | `FOR UPDATE SKIP LOCKED` and the number of the ask in the event id |
| Cancel against a decision on a return | the order row. Cancel first: `ErrOrderCancelled`. Decision first: the cancel takes the rest |
| Cancel against a ruling | the same; the ruling is acknowledged |
| Late money after the release of a cancelled order | the undo moves to ON_THE_WAY; no money of the seller is involved |

## Worked example

An order of 392000 dong and 37000 xu is paid, 20000 of its goods are given back by staff with AGORA, and `payment` refuses because its payment row was changed by hand.

| Step | booking, money, version, next question |
|---|---|
| decided | waiting, to_send, 0, +10 min |
| answer REFUSED, `above_payment` | refused, to_send, 1, none; `UndoRefused` fires; the order is not released, the buyer and the seller cannot delete their accounts |
| staff repair the payment and call `RetryUndoBooking` | waiting, to_send, 1, +10 min; the question has ask 1 |
| answer BOOKED, ON_THE_WAY, commission back 1125, net 0 | booked, on_the_way, 2, +24 h |
| answer PAID | booked, paid, 3, none |

## Decisions

- No new consumer: the answers have the key of the order on the topic that `order` reads already.
- No screen for refused undos in this step. The plan puts the staff area into M5; a button before that would need a read of undos that M5 replaces.
- `UndoProgressed` is not sent for the four provider states. Its id would repeat with STUCK, ON_THE_WAY, STUCK, and nobody reads it before M5.
- `previous_status` of `OrderCancelled` is not corrected here; logistics changes it with the cancel from SHIPPED.
