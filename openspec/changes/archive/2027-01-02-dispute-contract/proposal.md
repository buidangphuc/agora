## Why

A buyer who disputes a return gets no protection: the seller's money can be paid out while Agora still looks at the case, a ruling on cash changes nothing, and nobody is told of a dispute or a ruling.
Step M7 "Disputes" of `plans/money-flows/plan.md` ends that. This is the part that the other changes of the step share: contract, golden files and words. Its `design.md` is the one design of the whole step. It goes first, so that the others can be built side by side.

initiative: money-flows

## What Changes

- `OrderService.OpenDisputeHold` for `engagement` and `CloseDisputeHold` for staff. Both answer `UNIMPLEMENTED` until `dispute-holds-in-order`.
- The stage, the queue and the staff action of an open dispute: `UNDO_STAGE_IN_DISPUTE`, `UNDO_QUEUE_IN_DISPUTE`, `UNDO_ACTION_CLOSE_DISPUTE_HOLD`. `OrderUndo` says whether the seller reported the cash, what a ruling awarded, to staff which dispute holds the money, and to the seller whether the money of the order waits.
- `ReturnChanged` carries the stage before and whether the money of the order waits for the ruling, and may tell a dispute without a new status.
- New event `DisputeChanged` with a version, the awarded value and whether that is everything, keyed by the order and without the person who acted. The seller no longer gets the typed texts of a dispute. `Dispute` and `ResolveDisputeRequest` carry the award and its limit. `CreateDispute` requires a return.
- Notification codes 130 to 137 and the parameters `order_money_held` and `cash_state`.
- `GetWalletBalanceResponse.held_for_rulings`.
- Audit action `return.dispute_hold_close`.
- Words for the stage, facts, queue, action and notices, for every reader, in Vietnamese and English.
- Golden files of `ReturnChanged`, `UndoProgressed`, a ruling in `UndoDecided`, and `DisputeChanged`.

## Capabilities

### New Capabilities
- `dispute-contract`: the calls that hold money for a dispute, the event that announces it, the award, and what the wallet, the audit log and the golden files say about it.

### Modified Capabilities
- `undo-contract`: the stage and the queue of a dispute, and the new fields of `ReturnChanged` and `OrderUndo`.
- `notification-contract`: the codes 130 to 137 and their two parameters.
- `undo-words`: the words of a dispute and of a ruling.
- `trust-contract`: the award in the messages of a dispute, and the rules in the comments of its calls.

## Impact

`contracts/platform/{order,engagement,notification,payment,audit}/v1`, `contracts/testdata/audit-catalogue.json`, `contracts/{FEATURES.yaml,README.md}`, `packages/go/pkg/auditx`, `packages/web/contract/src/views`, `packages/web/ui/src/adapters/UndoCard.tsx`.
In this one commit also the stage function and event builders of `order`, the event builder of `engagement`, four tests of `notification`, the list of internal RPCs of the gateway, one label of the admin app and one sentence in a test of the buyer app and of the seller app; the design lists the files.
No service changes its behaviour: nothing sets the new fields yet.

## Non-goals

- Opening, confirming or closing a hold, a ruling, a debt or a notice (the other changes of the step).
- Removing `DisputeResolved`, `can_escalate` and `defendant_id` (`disputes-removals`).
- Returns by line, refund only and restock (M6); payout states, corrections and debts of a wallet (M8).
- Evidence and conversation of a dispute, and a message of the steps that staff may take (N-43).

## Non-functional requirements

- `buf breaking` against `main` passes without a new exception.
- Every number is in the range that M7 agreed with M6 and M8, or is 20 in an enum without a range.
- The suites of `order`, `engagement`, `notification`, `gateway` and the apps are green after this change alone.
- `packages/web/contract` stays free of react, next and `packages/web/ui`.

## Data classification

personal data: ids of orders, returns, disputes, buyers and sellers, as today. `DisputeChanged.resolver_id` is the id of a member of staff, which `DisputeResolved` carries today; the audit entry of `order` needs it. `CloseDisputeHoldRequest.note` is typed by staff, stays in `order` and is masked at an erasure. No event and no parameter of a notice has typed text.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller's money | Denial of service: somebody holds the money of an order that is not his | `OpenDisputeHold` is internal, needs a service with the scope `order.dispute_hold`, and names the buyer, whom `order` compares with the order |
| Seller's money | Denial of service: a buyer disputes one return again and again | A rejection and a report are disputed once; cash that is still owed again only 3 days after a rejected dispute, and the seller ends that by paying. The contract has a refusal for it |
| Seller's money | Tampering: a ruling awards more than the claim | `award_limit` comes from `order`, is stored with the dispute, and `order` cuts again |
| Trust in a ruling | Repudiation: staff end a hold and nobody knows who | `CloseDisputeHold` is audited first, only without a dispute and only after 24 hours |
| Complaint of the buyer | Information disclosure: typed text leaves `engagement` | The descriptor tests allow only ids as strings in `DisputeChanged` and in the events of `order`; its envelope has no principal; the seller gets the typed fields empty, unless he reads as staff |

## Rollout and rollback

First of the step, in one release with the others. Nothing sets or reads the new fields before them. A fault is fixed forward; there is no production and no real data.
