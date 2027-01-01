## Why

`order` keeps every answer of `payment` since step M4, but nobody can read it. A cancel and its money are visible to no party, an online return shows no parts, and `payment` moves money from "on its way" to "stuck" to "paid" without any event of `order`. The apps join two services and repeat the rules of who may do what.
This is the part of step M5 of `plans/money-flows/plan.md` that belongs to `order`: sections 6.1, 8, 9 and 11.

initiative: money-flows

## What Changes

- One function computes the stage of a claim, a cancel or a refund. The reads, the events and the staff queues use it.
- `ListOrderUndos` answers the stage, the parts, the deadline and the allowed actions for the caller. A read that fails, fails as a whole; a claim that cannot be calculated is a marked row.
- `QuoteUndo` answers what a return, a goodwill refund or a cancel would give back, with the same input and the same calculation as the decision.
- `ListUndoWork` gives staff their queues with counts and age.
- An answer of `payment` and a repeat by staff write `UndoProgressed` when they change the stage. Until now only the cash did.
- **BREAKING** The event id of `UndoProgressed` ends in a version and not in the state, because money can get stuck twice.
- `UndoDecided`, `ReturnChanged` and `UndoProgressed` carry the stage, its deadline, whether the buyer or the seller acted, and whether the account of either was erased.
- `UndoDecided` says which undo closes the goods of an order, and `analytics` reads that instead of guessing. Until now goods that a shop voucher paid wholly stayed in the sales figures after a goodwill refund of the shipping and a cancel by the parcel.
- **BREAKING** `DecideReturn` needs a reason for a rejection.
- The gateway routes the three reads.

## Capabilities

### New Capabilities
- `undo-stages`: the stage, the list, the quote, the actions, the queues and what `order` says when a stage changes.

### Modified Capabilities
- `undo-record`: the event ids, when `UndoProgressed` is written, and the flag for the goods.
- `order-facts`: the sale of goods that vouchers paid leaves with the undo that closes them.
- `undo-follow-up`: an answer and a repeat by staff can change the stage.
- `edge-route-policy`: three more reads.
- `order-user-erasure`: an erasure marks the orders of the person.

## Impact

`contexts/ordering/order`, `contexts/ordering/migrations/order/0011_undo_stages`, `edge/gateway`, `contracts/testdata/undo-series.json`, `contracts/event_types_contract_test.go`, `contexts/payment/payment` (golden files that its test reads, no code), `contexts/analytics/analytics` (one condition in `undoFacts`), `docs/runbooks/{alerts,reconciliation}.md`. No new topic, setting, consumer or call between services.

## Non-goals

- A stage for an open dispute. `order` hears of a dispute only when it is ruled (M7). Until then the buyer app leaves out the action DISPUTE while its own list of disputes has an open one.
- Holds, `cash_debts` and notices of rulings (M7), lines and restock (M6).
- The end date of returned xu and xu that expired. `ReturnXu` would have to answer them.
- Deciding a stuck transfer. That is `payment.ResolveProviderRefund`.
- Removing the older reads and fields (`feedback-removals`).

## Non-functional requirements

- `ListOrderUndos` and `QuoteUndo` read one snapshot, with a number of queries that does not grow with the number of undos.
- `ListUndoWork` reads only partial indexes and the index of claims by status, also with 100000 closed undos. A page of 20 costs as many queries as a page of 1. A count stops at 1000.
- An answer of `payment` never locks or changes the row of the order.
- With `payment` or `notification` down every read of this change works.

## Data classification

personal data: ids of orders and parties as today, and the note that the buyer typed with a return, which `ListOrderUndos` shows to the same readers as `ListOrderReturns` does. The internal note of staff goes to staff only. The events get no typed text and no new id. Two marks on the order say that the account of a party was erased; they name nobody.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money of an order | Information disclosure: another person reads the undos or a quote | The order is read first and the caller is checked against its buyer, its seller and the staff permissions; a stranger gets `PERMISSION_DENIED`, as with `ListOrderReturns` |
| Terms of the seller, internal notes | Information disclosure: the buyer reads the bearer, the net of the seller or a staff note | One function fills the message per reader; a test compares every field for every reader |
| Queues of staff | Elevation of privilege: a member reads a queue of another right | Each queue asks for its permission in `order`; the counts name only queues that the caller may open; no permission: `PERMISSION_DENIED` |
| Decisions | Tampering: a client trusts `allowed_actions` and skips the check | The actions are advice. Every write checks again under its lock, and a test compares both on Postgres |
| Order row | Denial of service: quotes hold a lock while a person types | A quote takes no lock and runs in a read-only transaction |
| Erased person | Information disclosure: a refund that moves weeks after the erasure is told in the name of that person | The mark on the order goes into every event of a claim or an undo, without an end |
| Staff queues | Denial of service: one broken order keeps a page from loading | A claim that cannot be calculated is a row without amounts |
| Buyer | Repudiation: a seller rejects without saying why | The reason is stored, sent and audited for staff |

## Rollout and rollback

One release with the step. `notification` is released before `order`, so that no event with a stage meets a reader of the older kind, and `analytics` after `order`, because an event without the flag closes nothing. Events that are in the topic from before have no stage; the reader skips them. The migration adds five columns and two indexes. A fault is fixed forward in `dev`; there is no production and no real data.
