## Why

A refund is split in three places with two rounding rules. The xu of every refund and the voucher share of a cash-on-delivery return are rounded down
(`packages/go/pkg/refundsplit`), the commission and the voucher share of an online refund are rounded half up (`ReversalTarget` in `payment`). The same
partial return can take 1 VND more or less from the seller depending on how the buyer paid. No package knows lines, shipping or an order that vouchers paid
in full. This is step M1 of `plans/money-flows/plan.md` (ADR-0029).

## What Changes

- New pure package `packages/go/pkg/undocalc`: the whole calculation of section 7 of the plan, with golden vectors in `contracts/testdata/undo-vectors.json`.
  Nothing calls its `Decide` yet; step M2 does.
- One rounding rule: `payment` takes the commission and the voucher share that go back from the same cumulative share, rounded down.
- `refundsplit` goes; `payment` and `order` use `undocalc`.

## Capabilities

### New Capabilities
- `undo-calculation`: one function computes every part of an undo of a sale.

### Modified Capabilities
- `seller-commission`: the commission that a refund returns is rounded down cumulatively.
- `seller-refund-deduction`: the platform voucher share that a refund takes back is rounded down cumulatively.

## Impact

`packages/go/pkg/undocalc` (new), `packages/go/pkg/refundsplit` (deleted), `contracts/testdata`, `contexts/payment/payment`, `contexts/ordering/order`.
No migration, no contract message, no setting, no new call between services.

## Non-goals

- The basis of voucher and commission stays the whole value of the order. `payment` does not store which part was goods; `UndoDecided` brings it in step M2.
- The commission of the sale itself keeps its half-up rounding.

## Non-functional requirements

- Integer arithmetic only; no overflow for amounts up to the maximum of int64.
- Any series of refunds ends at exactly the whole commission and the whole voucher share.
- A single amount changes by at most 1 VND.

## Data classification

personal data: none. Amounts and quantities only.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller wallet | Tampering: many tiny refunds collect rounding differences | Every amount is the difference of two cumulative shares, so the sum is fixed |
| Platform money | Tampering: an order paid by vouchers alone gives nothing back | The closing undo takes the whole part when there is no value to measure by |

## Rollout and rollback

`payment` and `order` in any order. Nothing is in production; rows written before keep their amounts, and the next refund of such a payment closes the difference.
A redelivered credit leaves a refund that is already booked as it is. Until the next refund the nightly reconciliation can report a payment partly
refunded under half-up rounding as a wrong `refund_entry`; reset the dev payment data to avoid it.
