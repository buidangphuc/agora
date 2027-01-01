## Context

`N` = `contexts/messaging/notification/internal`. The table of notices and all words are in the design of `return-lines-contract`. Read on `main` at `d87e2b595`.

`returnNotices` and `undoNotices` (`N/events/undo_notices.go`) choose by the stage. 103 and 106 name the money and the xu when they are above 0; with both 0 the text in the app lacks its amount and reads as an unknown notice.

## What changes

```go
func unitsOf(quantities iter.Seq[int32]) *int32   // the sum; nil for no line
```

| Function | Change |
|---|---|
| `returnNotices`, RETURN_WAITING_SELLER | kind REFUND_ONLY: 120 with order_id, amount, undo_kind RETURN, return_reason and deadline. Every other kind, UNSPECIFIED too: 9 with units |
| `returnNotices`, REFUND_SCHEDULED | money and xu both 0: 121 for the buyer instead of 103, for both kinds. 104 stays with the amount 0, for which the text has a sentence without money |
| `undoNotices`, RETURN in REFUND_BOOKING | 107 gets units. Value 0: 121 for the buyer when the actor is DISPUTE or `asked_value` is above 0, and no notice otherwise, because the approval has told him |
| `undoNotices`, SELLER_OWES_CASH | 109 gets units |

- A claim is approved before it is decided, except by a ruling. So each buyer of a return of goods that vouchers paid gets 121 exactly once, without a mark in the database.
- `asked_value` above 0 with the value 0 means that other refunds took the value. Only a return of goods can meet that, after a goodwill refund: a claim without goods is always decided with its amount. Mostly it happened after the approval, whose 103 named an amount, so the buyer has to hear it. This holds for a shipping fee too: it stays in the asked value of a return when another refund took it. When it had happened before, he reads 121 at the approval and once more at the decision; both are true.
- A claim of value 0 whose shipping became due between approval and decision gives 121 and then 106 with the money. Both are true when they are sent.
- 120 and 121 are above 100, so `kindOf` gives them the type MONEY and `linkOf` the returns tab. Their suffixes give the reader.
- `units` is set for a claim with lines and left out otherwise. It counts the lines of the event: the claim in `ReturnChanged`, the undo in `UndoDecided`. After a ruling that found fewer free units the two can differ.

## Tests

The table test of every stage gets the axis of the kind and the value 0. `audience_test.go` loses the two names that the contract change skips. The golden files of `order` for a decided return carry lines; their rows in `order_golden_test.go` also compare the units. Two golden files of `ReturnChanged` are new and close an open point of wave 5. Both need the merge of lane O and are the last task.
