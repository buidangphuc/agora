## Why

`order` pays the seller out, ends reported cash on day 7 and lets goodwill refunds use the value of an order without knowing that the buyer disputes one of its returns. A ruling then comes too late, or is dropped: for cash that is already decided the consumer reads it and does nothing.
This is the part of step M7 of `plans/money-flows/plan.md` (sections 6.1, 6.2, 6.4, 6.5, 7, 8 and 10) that belongs to `order`. The shared parts are in the design of `dispute-contract`.

initiative: money-flows

## What Changes

- `OpenDisputeHold` checks a return and holds its money in one transaction, before `engagement` stores the dispute. The order is not released, the seven days of reported cash stand still, and what a ruling could give stays reserved until the dispute ends. A second dispute about the same goods is limited to the rest.
- `DisputeChanged` confirms the hold and ends it. Only a confirmed hold shows the stage IN_DISPUTE.
- A ruling is one transaction: claim or cash, undo, hold, events and the COD flag. It gives everything that the claim can get, or the part that staff awarded. It moves cash that is owed or said to be paid, also after day 7.
- **BREAKING** `order` reads `DisputeChanged` and no longer `DisputeResolved`.
- A ruling for the seller and a rejected dispute end what the dispute held. Until now `order` dropped both.
- A rejection and a report of paid cash can each be disputed once, cash that is still owed again 3 days after a rejected dispute. DISPUTE is offered by the function that `OpenDisputeHold` checks.
- The value of a rejected cash return can be given as goodwill again when the dispute is lost or the time to dispute is over. Until now it was kept for ever.
- `CloseDisputeHold` lets staff end a hold for which no dispute was announced in 24 hours. It is audited and gives the lost time back to the buyer.
- Staff get the queue IN_DISPUTE by age, and a gauge feeds two alerts.
- An open hold stops the deletion of both accounts. A lost ruling counts for the COD flag of the seller.
- A ruling for the buyer waits while open claims or earlier disputes have all that is left: the hold stays open, the record is in the DLQ, and sent again it gives what is left.
- One ruling that cannot be calculated goes to the DLQ. Until now it was retried for ever and stopped every dispute behind it.

## Capabilities

### New Capabilities
- `dispute-holds`: the hold, who opens, confirms and closes it, when a return can be disputed, and the gauge.

### Modified Capabilities
- `order-dispute-refund`: what each ruling does, the award, the audit, repeats.
- `cash-refund-claims`: cash during a dispute and the seven days.
- `order-receipt-completion`: the release waits for the hold; `can_escalate` follows the one rule.
- `undo-stages`: IN_DISPUTE in the stage, the list, the actions, the queues and the events.
- `undo-record`: the events of a dispute about a rejection.
- `undo-follow-up`: a ruling on cash is told a second time.
- `goodwill-refunds`, `return-refund-settlement`: what a rejected and a held claim reserve. With M6 a disputed claim without goods also blocks a return of goods.
- `seller-cod-flags`: lost rulings count.
- `order-user-obligations`, `order-user-erasure`: holds and their note.
- `order-staff-access`, `order-service-runtime`: who reads and closes a hold, and the audited calls.
- `edge-route-policy`: the route of `CloseDisputeHold`.

## Impact

`contexts/ordering/order`, `contexts/ordering/migrations/order/0014_dispute_holds`, `edge/gateway`, one line of `contracts/event_types_contract_test.go` and three rows of `contracts/testdata/refusal-reasons.json`. No new topic, consumer, group or setting. One call more between services: `engagement` to `order`, in place of two.

## Non-goals

- The dispute itself, the form of staff and the check of the award (`disputes-hold-first`, `disputes-in-apps`).
- Holding the seller's wallet for cash (`cash-debts`), notices (`notices-of-disputes`), the alert rules and the e2e scenarios (`disputes-in-apps`).
- Removing `can_escalate` and the service branch of `GetReturnRequest` (`disputes-removals`).
- Returns by line, restock and reasons (M6), payouts (M8).
- Holds on a cancelled order: its release looks only at the undos, as before.

## Non-functional requirements

- `OpenDisputeHold` answers in less than 200 ms at p95. Its caller waits 2 seconds at most, and a hold that was written although the caller gave up is taken over by the next try.
- `ListOrderUndos` and the staff queues make one query more, whatever the number of returns.
- The two sweeps, the queue and the gauge keep their partial indexes with a generic plan, with 100000 closed undos and 10000 closed holds.
- 100 held cash claims do not fill the batch of the sweep.
- No transaction waits for another service. Only a ruling for the buyer waits for `audit`.
- The same event any number of times, and late events, give the same state.

## Data classification

personal data: the new table holds ids of order, return and dispute, and the note of staff, which can name a person. It holds no buyer, no seller and no text of the buyer. `EraseUser` masks the note. No log line, metric, audit entry or event has the note or the id of a person.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| The seller's money | Spoofing: somebody holds the orders of a competitor | Only a service with the scope `order.dispute_hold`; the gateway has no route; `order` compares the buyer with its own row |
| The seller's money | Denial of service: a buyer disputes the same return again and again | A rejection and a report once, owed cash 3 days after each rejected dispute, by one function under the lock of the order; the seller ends the last by paying |
| The seller's money | Denial of service: a lost message holds the money for ever | Staff close a hold without a dispute after 24 hours; the gauge counts each old hold, also one whose ruling could not be applied |
| The buyer's claim | Tampering: the sweep or staff end the cash while he waits for a ruling | The hold is read under the same lock that the move takes |
| The buyer's claim | Elevation of privilege: staff with `return.decide` get around a dispute | `CloseCashClaim` is refused while a hold is open; `CloseDisputeHold` needs `dispute.decide` and refuses a confirmed hold |
| The refund | Tampering: an award above the claim, or a ruling applied twice | The award is cut to the limit that the opening used too; version and hold are written in the transaction of the ruling |
| The ruling | Repudiation: nobody knows who awarded what | `return.dispute_refund` with resolver and award before the change; `return.dispute_hold_close` for the close |
| The dispute | Information disclosure: a party reads internal marks | Dispute id, time of the hold and the missing confirmation go to staff only |

## Rollout and rollback

In the one release of the step: after `payment` and `notification`, before `engagement`. Until `engagement` is new, nobody calls `OpenDisputeHold`, so no hold exists while an old pod of `order` still sweeps without looking at holds. Staff do not rule during the release, because `DisputeResolved` has no reader any more.
The migration adds one table and two columns and rewrites nothing. Returns that are rejected today can be disputed by the new rule; a ruling works without a hold. Faults are fixed forward; there is no production and no real data.
Needs `dispute-contract` and nothing else. No lane waits for M6; when it is merged, task 10 takes it in, as "After M6" in the design says.
