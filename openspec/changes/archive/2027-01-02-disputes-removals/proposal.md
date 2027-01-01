## Why

After the other changes of step M7 two ways lead to a dispute: the hold with `DisputeChanged` and `allowed_actions`, and the older event, field and read. Whoever adds the next screen or reader would find both. The last change of the step takes the older one out, after a search finds no reader.

initiative: money-flows

## What Changes

- **BREAKING** The message `DisputeResolved` goes. `DisputeChanged` is the only event of a dispute.
- **BREAKING** `OrderReturn.can_escalate` and `CreateDisputeRequest.defendant_id` go; their numbers and names are reserved.
- **BREAKING** `GetReturnRequest` refuses a service principal. No service reads a return any more.
- A test forbids the buyer and the seller app to decide anything by the status of a dispute.
- The plan, the ADR, the maps of the contexts and the record of the wave say what was built.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `trust-contract`, `undo-contract`, `order-lifecycle-contract`: what is gone from the contract.
- `order-receipt-completion`, `cash-refund-claims`: the rule about a dispute is said for the action and the hold, and not for the field.
- `return-read-access`, `order-staff-access`: who reads a return.
- `dispute-escalation`, `dispute-and-qa-access`, `order-dispute-refund`, `order-service-runtime`, `analytics-service-runtime`: they no longer name the older event and field.
- `undo-screens`: no app rule about the status of a dispute.

## Impact

`contracts/platform/{order,engagement}/v1`, `contracts/buf.yaml` (two named exceptions), `contexts/ordering/order`, tests and docs of `contexts/community/engagement` and `contexts/analytics/analytics`, a test of `edge/gateway`, `packages/web/contract`, a mock in `apps/seller`, `docs/architecture`, `docs/adr/0029`, `plans/money-flows`. No migration.

## Non-goals

- `Dispute.defendant_id` and the column `disputes.defendant_id`. They hold the seller that `order` named, and staff read them.
- `GetReturnRequest` itself. Buyer, seller and staff keep it, and the e2e suite reads it.
- The steps of a dispute in the admin app. They go with the service `cases` (N-43).

## Non-functional requirements

- No code names a removed message, field or accessor.
- `buf breaking` passes with the two named exceptions only, and every removed number and name is reserved.
- An answer that carries an `OrderReturn` reads the order once less than before.

## Data classification

none: only definitions, one right to read and texts go. No data is moved or deleted.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Contract | Tampering: a removed number is used again with another meaning | Numbers and names are reserved; the descriptor test reads the reserved ranges |
| Return with the note of the buyer | Information disclosure: a service with `order.read` reads any return | The right goes with its last reader |
| Right to dispute | Denial of service: a buyer loses the button with the field | DISPUTE in `allowed_actions` and `OpenDisputeHold` are one rule, and a Postgres test compares both |

## Rollout and rollback

The last change of the step, in the same release, after every reader has changed. A `DisputeResolved` that an old `engagement` wrote has no reader since `dispute-holds-in-order`; staff do not rule during the release. There is no production; a fault is fixed forward.
