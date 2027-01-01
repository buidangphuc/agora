## Context

`N` = `contexts/messaging/notification/internal`. Lines on `main` at `d87e2b595`. Codes, parameters, links, words in both languages and the table event -> notice are in the design of `dispute-contract`, which is binding. This file says how `notification` builds them.

What is there:

| Fact | Where |
|---|---|
| One handler reads `order.events` and builds from three events: `returnNotices`, `undoNotices`, `progressNotices` | `N/events/order.go:31`, `N/events/undo_notices.go:90,136,207` |
| `tell` drops the party that acted and one that is erased, and warns of an empty id | `N/events/undo_notices.go:27` |
| Type and link need nothing: every code from 100 on is MONEY and links to the tab "returns" | `kindOf` :56, `linkOf` :67 |
| The reader comes from the end of the name. 137 ends with `_BUYER_SELLER` and is for the seller | `audienceOf`, `N/events/order.go:78` |
| SELLER_OWES_RULED is in no builder, so a ruling on a cash return tells nobody today | `undoNotices`, `progressNotices` |
| A ruling on an order paid online is told as 106 and 107 | `undoNotices` |

## Who reads what

| Consumer | Topic, group | Change |
|---|---|---|
| `notification.order` | `order.events`, `notification.order` | reads the same three events; new rows |
| every other of the service | - | none |
| for `engagement.events` | - | not created. `DisputeChanged` names no party and no amount, and a ruling is told only when `order` has applied it |

So no topic, no dead-letter topic, no access rule and no line of `contracts/event_types_contract_test.go` changes here.

## The builder (`N/events/dispute_notices.go`, new)

```go
func disputeOfClaim(e *orderv1.ReturnChanged) (buyer, seller *notice, mine bool)
func rulingOnClaim(e *orderv1.UndoDecided) (buyer, seller *notice, mine bool)
func disputeOfCash(e *orderv1.UndoProgressed) (buyer, seller *notice, mine bool)
```

`mine` says that the event belongs to the table below, also when its row tells nobody. Then the builder of M5 is not asked. Each of the three builders in `undo_notices.go` calls its function first, which is all that changes there; `undoNotices` does so after its check of the stage and before the kind.
They are pure functions. They read stage, previous stage and actor. Amounts, the deadline, the state of the cash and `order_money_held` are taken as `order` sent them; the payment method is not read.

The first row that matches wins:

| # | Event | Condition | Buyer | Seller |
|---|---|---|---|---|
| 1 | `ReturnChanged` | `stage` IN_DISPUTE | - | 130: amount `refund_amount` (left out when 0), `order_money_held` when the event says true |
| 2 | | `previous_stage` IN_DISPUTE, `stage` RETURN_REJECTED | 135 | 136 |
| 3 | `UndoDecided` | `actor` DISPUTE, `stage` REFUND_BOOKING, `money` or `xu` above 0 | 131: amount `money` and xu `xu`, each only above 0 | 132: amount `money + xu` |
| 4 | | `actor` DISPUTE, `stage` SELLER_OWES_RULED | 133: amount `money`, xu only above 0 | 134: amount `money` |
| 5 | `UndoProgressed` | `stage` IN_DISPUTE | - | 130: amount `money` |
| 6 | | `stage` SELLER_OWES_RULED | 133: amount `money` | 134: amount `money` |
| 7 | | `actor` DISPUTE, `stage` UNDO_DONE | 135 | 136 |
| 8 | | `actor` DISPUTE, `stage` SELLER_OWES_CASH or CASH_CLOSED | 135: amount `money`, cash_state `money_state` | 136: the same |
| 9 | | `actor` DISPUTE, `stage` SELLER_SAYS_PAID | 135: amount `money`, cash_state `money_state`, deadline `deadline_at` | 136: amount `money`, cash_state `money_state` |
| 10 | | `previous_stage` IN_DISPUTE, `actor` BUYER, `stage` UNDO_DONE | - | 137: amount `money` |
| 11 | | `previous_stage` IN_DISPUTE, every other | - | - |
| - | every other | not `mine` | table of M5 | table of M5 |

- Every row sets `order_id`. Only 135 of row 9 sets a deadline, and none a currency or a reason.
- `order_money_held` is set to true or left out, never false. An order paid online that was released before the announcement arrives has false in the event, so its notice does not speak of held money. Row 5 never sets it: the event has no such field.
- `amount` and `cash_state` stand together or not at all. Row 7 has neither: nothing is owed any more.
- Row 3 with both amounts 0 cannot happen, because a claim with a limit of 0 cannot be disputed. Such an event is not `mine`.
- Row 6 has no xu: they came back with the decision and were told then (108).
- Rows 7 to 9 do not look at the previous stage: a ruling can also end a cash whose hold was never confirmed.
- An `UndoProgressed` with the actor DISPUTE is always a move by the ruling. Answers of `payment` have the actor SYSTEM (`O/store/undo_answer.go:124`), so a refund by ruling whose booking later ends in UNDO_DONE does not tell 135.

What stays as it is:

| Event | Notices |
|---|---|
| a refund by ruling is delayed, arrives or is paid by hand | 111, 112, 117 |
| staff close a cash that is owed by ruling | 114, 115 |
| the buyer confirms a cash that is owed by ruling | none, as for every cash today |
| the seller reports the cash while a confirmed dispute is open | none: the stage stays IN_DISPUTE and `order` writes no event. 135 tells it with 7 days if staff reject the dispute |
| a ruling for the buyer finds nothing left | none: `order` writes no event, and the record in its dead-letter topic tells staff |
| a ruling for the buyer waits, because open claims or earlier disputes have what is left | none until staff send the record again; then 131 to 134 as for every ruling |
| the `ReturnChanged` REFUND_DECIDED of a ruling | none: its stage is unset, `UndoDecided` tells it |

## Duplicates

| Case | What stops a second notice |
|---|---|
| the same event twice | the event id in `processed_events`, in the transaction of the notices |
| opening and end of a dispute about a claim, status unchanged | two event ids, `return-disputed:<return>:<dispute>:opened` and `:closed`, both unlike the one of the rejection |
| the end is a return to RETURN_REJECTED, SELLER_SAYS_PAID or a closed cash | rows 2, 8 and 9 come before the table of M5, so 105, 110, 114 and 115 are not told |
| INVESTIGATING after OPEN | `order` writes no event: the stage is the same |
| a second dispute about the same return, after a later report of the cash | none: it is another dispute, and 130 is right |

None of the codes hangs on an undo, so `onceOf` gets no row.

What each party has read at the end, each event delivered twice. A course starts with the last event before the dispute, which is an act of the seller, so he has no notice of it:

| Course | Buyer | Seller |
|---|---|---|
| rejected, disputed, refund through the provider by ruling | 105, 131 | 130, 132 |
| rejected, disputed, cash by ruling | 105, 133 | 130, 134 |
| rejected, disputed, lost | 105, 135 | 130, 136 |
| cash reported, disputed, paid by ruling | 110, 133 | 130, 134 |
| cash reported, disputed, lost | 110, 135 | 130, 136 |
| cash owed, disputed, lost | 108, 135 with amount and CASH_CLOSED | 130, 136 with the same |
| cash owed, disputed, dispute rejected by staff | 108, 135 with amount and SELLER_OWES | 130, 136 with the same |
| cash owed, disputed, reported during the dispute, dispute rejected by staff | 108, 135 with amount, SELLER_SAYS_PAID and deadline | 130, 136 with amount and SELLER_SAYS_PAID |
| cash owed, disputed, buyer confirms | 108 | 130, 137 |

## Transaction, locks and queries

As today (`apply`): duplicate mark, lock and erasure check of each reader with the smaller id first, one insert per notice, commit. Nothing is added, so there is no migration, index or query of its own. The amounts are integers of VND; nothing is computed but the sum in row 3.

## Failures

| Case | What happens |
|---|---|
| a reader without an id | one warning without an id, the other reader is told, the event is acknowledged |
| storing the second notice fails | neither is stored, the event is retried for 25 s, then it goes to `order.events.dlq` |
| a notice is lost | pages and money do not depend on it. There is no alert on that topic today, and this change adds none |

## Shared files

| File | Who else | How the conflict stays small |
|---|---|---|
| `N/events/undo_notices.go` | M6 (codes 120 to 129) | one call at the start of each of the three builders |
| `N/events/undo_notices_test.go`, `audience_test.go`, `order_golden_test.go` | M6, M8, and `dispute-contract` in its commit | tests of a dispute stand in `dispute_notices_test.go` and `dispute_notices_pg_test.go`; the shared tables get one case each |
| `N/events/undo_notices.go`, the value 0 and the units of a ruling | M6 | "After M6" below, a task of its own at the merge |
| `README.md`, `FEATURES.yaml` | M6, M8 | one paragraph, one block at the end |
| delta block "Each stage tells the people it concerns" | M6 | whoever archives second merges both texts: the three designs are named, that of `dispute-contract` first |

`order.go`, `kindOf`, `linkOf` and `audienceOf` are not touched.

## After M6

M6 asks the seller in 107 and 109 how many of the returned units can be sold again. 132 and 134 replace both for a ruling, so they must ask the same; otherwise the goods of a ruling stay in WAITING_SELLER and nobody tells him. The lanes of M7 start on `main` without M6, where `UndoDecided` has no lines and `units` does not exist. So this is a task of its own at the merge with M6, after the lanes:

| Where | Before | After M6 |
|---|---|---|
| `rulingOnClaim`, rows 3 and 4 | 132: order_id, amount; 134: order_id, amount | both also `units` = `unitsOf` over `UndoDecided.lines`, left out without lines (a claim without goods) |
| `disputeOfCash`, row 6 | 134 | unchanged, without units: 109 has asked when the cash was decided |
| a part is awarded | - | units too: the goods come back whatever the award is |
| 131 and 133 to the buyer, 130, 135 to 137 | - | no units |
| `undoNotices`, RETURN in REFUND_BOOKING with value 0 | 121 when the actor is DISPUTE or the asked value is above 0 | 121 only when the asked value is above 0: a ruling of value 0 does not exist |
| comments of 132 and 134 in `notification.proto`, and `dispute_notice_contract_test.go` | order_id, amount | order_id, amount, units? |
| words of 132, in `packages/web/contract`, both languages | Đơn {orderId}: người mua sẽ được hoàn {amount} theo phán quyết. | Đơn {orderId}: người mua sẽ được hoàn {amount} theo phán quyết.{goodsBack} |
| words of 134 | Đơn {orderId}: hãy trả {amount} cho người mua. Ví của bạn bị giữ tới {amount} đến khi người mua xác nhận đã nhận. | the same with {goodsBack} at the end |
| `undo_decided_ruled_{provider,cash}.golden.json` of `order` | no lines | lines of two units, one file with `counts_as_undone` false; `order_golden_test.go` compares the units |

`{goodsBack}` is the phrase GOODS_BACK of M6: " Khi nhận lại {units} sản phẩm, hãy báo bao nhiêu sản phẩm bán lại được.", empty without units.

The delta of this change gets in the same merge:

- In the requirement "A dispute and its end are told once to the people they concern", the sentence: "The notice to the seller about a ruling that decides a return of goods SHALL name its units and ask how many can be sold again."
- In the same requirement, the scenario "Dispute notices: A ruling asks the seller for the goods". WHEN a ruling decides a rejected return of two units, once paid online, once in cash and once with a part of the value, a claim without goods, and a cash whose return was decided before. THEN the sellers of the first three have 132, 134 and 132 with 2 units, and the last two 132 and 134 without units. VERIFIED BY `contexts/messaging/notification/internal/events/dispute_notices_test.go` `TestARulingAsksTheSellerForTheGoods`.
- A MODIFIED block of "A notice of a claim says what comes back" of M6: a full copy in which the scenario "Return notices: A return that gives nothing is told once" loses the words "and another one is decided by a ruling without an approval". Its test loses the same case.

## Decisions

1. **The table of a dispute is asked before that of M5** and says itself whether an event is its own. A row that tells nobody must also stop the older builder, which would tell the rejection again.
2. **Row 6 does not ask for the actor.** Only a ruling leads to SELLER_OWES_RULED, and a silent notice about a debt is the worse fault.
3. **Held money is what `order` says, not what the payment method suggests.** An order paid online can be released before a late announcement arrives; then nothing is held, and only `order` knows it.
4. **The handler keeps no memory of a dispute.** The plan (section 8) makes `notification` a reader of `DisputeChanged`; then it would have to join two topics without an order between them.

## Owner questions

| # | Question | Default in this design | Alternative |
|---|---|---|---|
| Q1 | The seller paid cash that Agora ordered, and the buyer confirms it. Is the seller told that his wallet is free again? | No, as for every confirmed cash today; he sees it in the wallet | Yes, a notice like 137 |
