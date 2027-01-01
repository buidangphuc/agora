## Why

`engagement` asks `order` whether a return may be disputed and then stores the dispute. Between the two, and long after, the seller's money can be paid out. The dispute is stored without an event, so `order` learns of it only when it is ruled, and a ruling can give only everything or nothing.
This is the part of step M7 "Disputes" of `plans/money-flows/plan.md` that belongs to `engagement`: sections 5, 6.4 and 8. The design of the whole step is `dispute-contract/design.md`.

initiative: money-flows

## What Changes

- `CreateDispute` holds the seller's money first, with one call `OpenDisputeHold`, and stores the dispute only after `order` held it. The call replaces `GetOrder` and `GetReturnRequest`.
- **BREAKING** `CreateDispute` needs a `return_id`. The seller comes from `order`, and `defendant_id` is not read.
- A try that stopped half-way can be repeated. All input is checked before the hold, so that no text can leave money held without a dispute.
- Every dispute that is opened and every change of its status writes one `DisputeChanged` in the same transaction, with a version and the key order id. **BREAKING** `engagement` writes no `DisputeResolved` any more.
- `ResolveDispute` takes the awarded value and refuses one outside the limit that `order` gave when the dispute was opened, before the audit entry.
- Migration `0002_dispute_awards`. It deletes the disputes of the development data that have no return or are still open, because they have no hold and no limit.
- Three refusal reasons: DISPUTE_OPEN, DISPUTE_NOT_ALLOWED, AWARD_INVALID.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `dispute-escalation`: the hold before the dispute, the repeat after a stop, the checks of the input, the award, the event of every change.
- `dispute-and-qa-access`: the seller is not named by the buyer.
- `engagement-sdk-runtime`: the error table, the scope of the hold, the outbox row of a dispute.
- `engagement-user-erasure`: the event after an erasure.
- `dispute-audit`: the awarded value in the audit entry.

## Impact

`contexts/community/engagement`, `contexts/community/migrations/engagement/0002_dispute_awards`, three rows in `contracts/testdata/refusal-reasons.json`. No new topic, setting, consumer, permission, or call between services that did not exist.
`GetReturnRequest` loses its only caller among the services; the RPC stays for the gateway and e2e.

## Non-goals

- Deciding whether a return can be disputed, holding, confirming and ending a hold, applying a ruling (`dispute-holds-in-order`).
- A queue by age, a count or a metric of disputes in `engagement`. `order` has both for the open holds; the design of the step says why.
- Removing `DisputeResolved`, `can_escalate` and `defendant_id` from the contract (`disputes-removals`).
- The pages and the e2e scenarios (`disputes-in-apps`).
- Evidence, conversation, an internal note of staff and an end date for stored disputes (N-43).

## Non-functional requirements

- `CreateDispute` waits for `order` once and at most 2 seconds; the gateway gives up after 5. Today it can wait twice 2 seconds.
- Opening a dispute is one transaction with two inserts, and a change of status one with an update and an insert.
- The lookup of an open dispute uses `uq_disputes_open_return` also with a generic plan.
- `ResolveDispute` calls only `audit`. With `order` down, disputes can be ruled, listed by staff and read; opening one fails.

## Data classification

personal data: the ids of claimant and defendant, the typed reason and the links, as today. New are amounts of a claim and a version. The payload of `DisputeChanged` has the ids of dispute, order and return and of the member of staff who ruled, no party and no typed text. The envelope names the caller, as for every event of `engagement`. Log lines name return and dispute, never the buyer or the text.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller's money | Denial of service: a buyer sends a text that the database refuses, so that each try holds money and stores nothing | Every limit of the database is checked before the hold, and a property test stores what passes |
| Seller's money | Denial of service: another call of `engagement` or a stolen scope holds money | `OpenDisputeHold` alone carries `order.dispute_hold`; every other call carries `order.read` |
| Somebody else's order | Information disclosure: ids are probed through the refusals | Unknown return, other order and other buyer give one `NOT_FOUND`; the lookup of an open dispute asks for the caller's own |
| Agora's ruling | Tampering: an award above the claim is announced and cannot be applied | The limit of `order` is stored with the dispute and checked before the audit entry, and again by a CHECK |
| Agora's ruling | Repudiation: nobody knows who awarded how much | `dispute.resolve` is written first with the member and the award |
| Ruling in `order` | Tampering: a late or repeated event overtakes a newer one | One key per order, a version that rises in the transaction of the change, and an event id made of both |
| Erased person | Information disclosure: an event after an erasure names him | The payload has no party |

## Rollout and rollback

One release with the step: after `order`, which has the new call and reads `DisputeChanged`, and before `gateway` and the apps. An `engagement` that runs before `order` gets `UNIMPLEMENTED` and refuses new disputes with `UNAVAILABLE`. Staff do not rule during the release, because nobody would read the `DisputeResolved` of an old instance; a dispute that an old instance stores after the migration has limit 0 and can only be rejected or ruled for the seller.
The migration is not undone for its deleted rows. A fault is fixed forward; there is no production and no real data.
