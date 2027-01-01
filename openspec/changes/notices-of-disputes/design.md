## Context

`N` = `contexts/messaging/notification/internal`. Lines on `main` at `3b676138f`. Codes, parameters, links, words in both languages and the table event -> notice are in the design of `dispute-contract`, which is binding. This file says how `notification` builds them.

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
They are pure functions. They read stage, previous stage, actor and, for 130, the payment method. An amount is taken as `order` sent it.

The first row that matches wins:

| # | Event | Condition | Buyer | Seller |
|---|---|---|---|---|
| 1 | `ReturnChanged` | `stage` IN_DISPUTE | - | 130: amount `refund_amount`, `order_money_held` by the rule below |
| 2 | | `previous_stage` IN_DISPUTE, `stage` RETURN_REJECTED | 135 | 136 |
| 3 | `UndoDecided` | `actor` DISPUTE, `stage` REFUND_BOOKING | 131: amount `money` and xu `xu`, each only above 0 | 132: amount `money + xu` |
| 4 | | `actor` DISPUTE, `stage` SELLER_OWES_RULED | 133: amount `money`, xu only above 0 | 134: amount `money` |
| 5 | `UndoProgressed` | `stage` IN_DISPUTE | - | 130: amount `money` |
| 6 | | `stage` SELLER_OWES_RULED | 133: amount `money` | 134: amount `money` |
| 7 | | `actor` DISPUTE, `stage` UNDO_DONE or CASH_CLOSED | 135 | 136 |
| 8 | | `actor` DISPUTE, `stage` SELLER_OWES_CASH | 135: amount `money` | 136: amount `money` |
| 9 | | `previous_stage` IN_DISPUTE, `actor` BUYER, `stage` UNDO_DONE | - | 137: amount `money` |
| 10 | | `previous_stage` IN_DISPUTE, every other | - | - |
| - | every other | not `mine` | table of M5 | table of M5 |

- Every row sets `order_id`. None sets a deadline, a currency or a reason.
- `order_money_held` is true for MOCK_MOMO, MOCK_BANK and MOCK_CARD. For COD, NOT_NEEDED and UNSPECIFIED the parameter stays unset, never false.
- Row 6 has no xu: they came back with the decision and were told then (108).
- Row 7 does not look at the previous stage: a ruling can also end a cash whose hold was never confirmed.
- An `UndoProgressed` with the actor DISPUTE is always a move by the ruling. Answers of `payment` have the actor SYSTEM (`O/store/undo_answer.go:124`), so a refund by ruling whose booking later ends in UNDO_DONE does not tell 135.

What stays as it is:

| Event | Notices |
|---|---|
| a refund by ruling is delayed, arrives or is paid by hand | 111, 112, 117 |
| staff close a cash that is owed by ruling | 114, 115 |
| the buyer confirms a cash that is owed by ruling | none, as for every cash today |
| the `ReturnChanged` REFUND_DECIDED of a ruling | none: its stage is unset, `UndoDecided` tells it |

## Duplicates

| Case | What stops a second notice |
|---|---|
| the same event twice | the event id in `processed_events`, in the transaction of the notices |
| opening and end of a dispute about a claim, status unchanged | two event ids, `return-disputed:<return>:<dispute>:opened` and `:closed`, both unlike the one of the rejection |
| the end is a return to RETURN_REJECTED, SELLER_OWES_CASH or a closed cash | rows 2, 7 and 8 come before the table of M5, so 105, 108, 114 and 115 are not told |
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
| cash owed, disputed, dispute rejected by staff | 108, 135 with the amount | 130, 136 with the amount |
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
| `README.md`, `FEATURES.yaml` | M6, M8 | one paragraph, one block at the end |
| delta block "Each stage tells the people it concerns" | M6 | whoever archives second copies the then present text again |

`order.go`, `kindOf`, `linkOf` and `audienceOf` are not touched.

## Decisions

1. **The table of a dispute is asked before that of M5** and says itself whether an event is its own. A row that tells nobody must also stop the older builder, which would tell the rejection again.
2. **Row 6 does not ask for the actor.** Only a ruling leads to SELLER_OWES_RULED, and a silent notice about a debt is the worse fault.
3. **An unset payment method names no held money.** `dispute-contract` leaves that case open; a promise about the wallet must not rest on a missing value.
4. **The handler keeps no memory of a dispute.** The plan (section 8) makes `notification` a reader of `DisputeChanged`; then it would have to join two topics without an order between them.

## Owner questions

| # | Question | Default in this design | Alternative |
|---|---|---|---|
| Q1 | The seller paid cash that Agora ordered, and the buyer confirms it. Is the seller told that his wallet is free again? | No, as for every confirmed cash today; he sees it in the wallet | Yes, a notice like 137 |
