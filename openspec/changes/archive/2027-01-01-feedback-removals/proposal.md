## Why

After the other changes of step M5 two ways lead to the state of a refund: the stage, and the older fields, texts and calls. Whoever adds the next screen would find both. The last change of the step takes the older one out, after a search finds no reader.

initiative: money-flows

## What Changes

- **BREAKING** `OrderService.ListOrderReturns` and the fields of `OrderReturn` and `StaffReturnRow` that `OrderUndo` replaced go.
- **BREAKING** `Notification.title` and `body`, the columns behind them and seven notification codes that nobody ever wrote go.
- **BREAKING** `PaymentRefund.reason`, `ProviderRefund.last_error_code` and `ProcessMockPaymentResponse.message` go.
- The tables of words for cash states, kinds of return and transfers of `packages/web/contract` go.
- The plan, the ADR and the record of the wave say what was built.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `undo-contract`: the words of a status, and what is gone.
- `notification-contract`: what is gone.
- `payment-service-runtime`: what is gone.
- `typed-app-values`: a notice has no stored sentence.
- `return-refund-settlement`, `order-receipt-completion`, `order-staff-access`, `order-dispute-refund`, `undo-record`, `cod-platform-share`: they no longer name the older call and fields.
- `notification-user-erasure`: a notice has no title and no body to empty.

## Impact

`contracts/platform/{order,notification,payment}/v1`, `contracts/buf.yaml` (two named exceptions), `contexts/ordering/order`, `contexts/messaging/notification` with migration `0005_drop_sentences`, `contexts/payment/payment`, `edge/gateway`, `packages/web/contract`, `plans/money-flows`, `docs/adr/0029`.

## Non-goals

- `OrderReturn.can_escalate` and `GetReturnRequest`. `engagement` reads them until M7.
- `Order.direct_refunded_amount`. The seller sees it before shipping.
- `NotificationParams.carrier_name`, the shipment messages and `COMPLETED_BY_SELLER`. Logistics takes them out.
- `CalculateShippingFeeResponse.message` and `ForceFailSagaResponse.message`.

## Non-functional requirements

- No reader of the contract names a removed field, call, code or text. Columns and other messages keep names that they share with a removed field.
- `buf breaking` passes with the two named exceptions only, and every removed number and name is reserved.

## Data classification

none: only definitions, two columns that are always empty and texts of the apps go.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Contract | Tampering: a removed number is used again with another meaning | Numbers and names are reserved; the descriptor test reads the reserved ranges |
| Reviews of a dispute | Denial of service: `engagement` loses the right to dispute | `can_escalate` stays, and a test holds it |

## Rollout and rollback

The last change of the step, in the same release. The apps and the services that still sent the fields are released together with it. There is no production; a fault is fixed forward.
