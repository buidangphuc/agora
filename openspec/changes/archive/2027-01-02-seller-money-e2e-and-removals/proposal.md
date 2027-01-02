## Why

After the other changes of step M8 three things are left. No test goes through the browser and the edge for the new flows, and the older scenarios press buttons that are gone. Two ways lead to the figures of an order, and the contract still has three fields that nobody fills. The plan, the ADR and the document for legal describe a payout that ends with one click.

initiative: money-flows

The e2e part and the docs go into the one PR of changes 1 to 8, because a merge runs the scenarios on `dev` at once. Only the removals are the last PR.

## What Changes

- e2e: a payout is approved and then paid with the transfer code of the system; the bank returns a paid one and the money is back once; a banned seller is released at the approval; a correction opens a debt and a write-off closes it; the statement of a cash order. The commission is read from the statement.
- **BREAKING** `PaymentService.GetOrderSettlement` goes, with its two messages and its code in `payment` and `gateway`. `GetOrderStatement` has every figure of it.
- **BREAKING** `PayoutQueueRow.can_complete`, `ResolvePayoutRequest.reason` and `PayoutRequest.resolution_reason` go. Their numbers and names are reserved.
- The two exceptions for typed payout reasons in the test of fixed sets and the admin text of `PAYOUT_NOT_PENDING` go.
- The plan, the record of the wave, ADR-0029 and the document for legal say what was built.

## Capabilities

### New Capabilities
- `seller-money-journeys`: what staff and sellers do from end to end on the pages.

### Modified Capabilities
- `seller-money-contract`: what is gone.
- `monetization-contract`: without the older lookup.
- `seller-commission`, `xu-settlement`, `xu-refunds`: the figures are read from the statement.
- `undo-contract`: the contract test no longer names the older answer.

## Impact

`e2e/**`; `contracts/platform/payment/v1` and contract tests; `contexts/payment/payment`, `edge/gateway`, `apps/admin` (deletions only); `plans/money-flows`, `docs/adr/0029`, `docs/legal`. No migration: `payout-states` drops the column. No topic, no setting. `tools/seed` makes no payout and does not change.

## Non-goals

- New behaviour of a service or a page. A fault that a scenario finds is fixed in the part that owns the file.
- e2e for money that fits no order, for a released order and for each refusal: lower tests prove them.
- The text of `UndoRefusal`, `GetSellerWallet` and other older calls of `payment`.
- What becomes of money without an owner (settled Q2 of `seller-money-contract`).

## Non-functional requirements

- No code of `apps`, `contexts`, `edge`, `packages`, `e2e` and `tools/seed` names what is gone; a test holds it.
- `buf breaking` passes without a new exception.
- At most one more scenario waits for the return window than today.
- Each scenario makes its own people, orders and payouts, and finds its rows also when others are in the lists.

## Data classification

personal data: none new. The scenarios use made-up account numbers and check that neither these nor the transfer codes reach the audit log. The document for legal gets what remains of an erased seller.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Contract | Tampering: a removed number is used again with another meaning | Numbers and names are reserved, and the descriptor test reads them |
| What a seller earns | Information disclosure: the older call stays open beside the new rule of access | It is gone from the contract, so the edge cannot forward it |
| Agora's money | Repudiation: the flow is proved only in parts, and a page skips the approval | One scenario goes through approval, transfer and return, and reads wallet and audit log after them |

## Rollout and rollback

1. Sections 2 (e2e) and 4 (docs) of the tasks are built when changes 1 to 8 are in the branch, and go to `main` in the same PR. The merge releases to `dev` and runs the scenarios of the released services, the changed and the new ones among them.
2. Section 3 (removals) is the last PR of the step, opened when those scenarios are green on `dev`. By then no released code reads or sends what goes, so `payment`, `gateway` and `apps/admin` can be released in any order. The change is archived with it.

Nothing is stored, so a fault of either part is fixed forward.
