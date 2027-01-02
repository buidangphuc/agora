## Why

The money screens of the seller ask for confirmation in different ways, approving a return has none, the seller sees no record of a dispute and types the bank account again for every payout.

initiative: ui-system (round R3, SELLER-MONEY)

## What Changes

- Approve, reject, refund, cash paid, deactivate voucher, cancel flash sale, close shop and plan changes use the shared confirm dialog. The local copy is deleted.
- Approve and refund show `RefundQuote` in the words of the seller.
- The returns tab shows state, opening date, ruling and reason of a dispute, next to the card of its return.
- The cash sentence after a ruling says to report the payment and how the hold ends; a reported cash names the date on which it ends by itself.
- The payout form offers the account of the last payout.
- A refused money action stays where it was decided, with no error toast.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `dispute-screens`, `seller-return-refund-ui`, `seller-marketing-hub`, `seller-plan-ui`, `ui-seller`.

## Impact

`apps/seller`, `packages/web/ui` (`RefundQuote` takes `reader`), `packages/web/contract` (the cash sentences of the seller), `e2e`. No service, no contract.

## Non-goals

- Forms of products and marketing (SELLER-FORMS).

## Non-functional requirements

- The returns tab reads the disputes beside the refunds, so no extra round of waiting.
- Every dialog is reachable by keyboard and passes axe.
- No new dependency.

## Data classification

personal data: the words of a buyer in a dispute, the masked account number and the account holder name of the seller.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Evidence and staff note of a dispute | Information disclosure to the seller | the service answers them empty and the seller app drops the fields |
| Bank account of the seller | Information disclosure | only the masked number reaches the browser |
| Payout to a saved account | Tampering with the payout id | `payment` accepts only a payout of the same seller |
| Money actions | Repudiation, double submit | one confirm dialog that blocks while it runs; payout keeps its idempotency key |

## Rollout and rollback

The seller app alone. A fault is fixed forward.
