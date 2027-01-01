## Why

`payment` still speaks in ways that a screen cannot use: a person who pays an expired order reads a generic error, staff read the raw word of the provider beside a failed transfer, one response holds Vietnamese sentences, and "Đã hoàn tiền" is the word for a refund that was only booked.
These are the payment findings 5 to 8 of `plans/money-flows/plan.md` section 12, without the erased payout account (M8).

initiative: money-flows

## What Changes

- Every refusal of `payment` that a person or a caller can meet carries a reason: an expired deadline, an order that no longer waits for a payment, orders of different checkouts, a bank that is not supported, a payout key that was used, a payout without a booking.
- `ProviderRefund.last_error`: why a transfer failed, as an enum. The refund page shows its word. The code of the provider stays in the database and the log.
- `ListProviderRefunds` can be asked for the transfers of one order, so that a stuck refund links to its transfer.
- The words of `PaymentStatus` say what was accepted and not that it arrived.
- `PaymentRefund.reason` and `ProcessMockPaymentResponse.message` are marked as going; `feedback-removals` takes them out.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `payment-service-runtime`: reasons of refusals, the error of a transfer.
- `admin-payout-queue-ui`: the words of a failed transfer, the filter by order.

## Impact

`contracts/platform/payment/v1/payment.proto`, `contracts/testdata/refusal-reasons.json`, `contexts/payment/payment`, `packages/web/contract/src/views/payment.ts` with a label set, `apps/admin` (refund and payout pages), `apps/buyer/src/features/order/refusals.ts`, `apps/seller/src/features/seller/actions.ts`. One migration, an index. No event, no change of an amount.

## Non-goals

- The erased payout account that is recognised by its text (M8).
- Reasons for malformed requests: `INVALID_ARGUMENT` without a reason stays right for what no person typed.
- `CalculateShippingFeeResponse.message` and `ForceFailSagaResponse.message` of `order`. They are not in the findings.
- Moving the refund page into the new staff area (`feedback-in-apps`).

## Non-functional requirements

- `buf breaking` against `main` passes without a new exception.
- The filter by order reads `payment_undos_order_idx` and `unmatched_money_transaction_idx` (migration `0011_unmatched_transaction_index`).

## Data classification

internal: codes and counts. No personal data is added. The raw code of a provider never leaves the service.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Provider account | Information disclosure: a provider puts an account or a name into its error code and staff or a screenshot see it | The wire has an enum; a test sends such a code and searches the response |
| Orders of other people | Information disclosure: a refusal tells whether a foreign order is paid | The buyer is checked before the state, as today; the reasons are sent only after it |

## Rollout and rollback

Needs nothing of the step and can be built and merged before logistics step L3. The apps read an unknown reason as the generic text, so the order of release does not matter. A fault is fixed forward.
