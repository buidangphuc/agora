## Why

`payment` can take a buyer to a provider and back (`payment-provider-flow`), but the buyer app still tells it the result with
`ProcessMockPayment` and asks a buyer with two shops to pay twice ("Thanh toán đơn tiếp theo"). Many buyers stop after the first.

## What Changes

- The pay page has one button "Thanh toán". It starts one payment for all unpaid orders of the checkout and follows the address that
  `payment` returns.
- The simulator moves to `/checkout/pay/mock/[attemptId]` and plays the page of the provider.
- `/checkout/pay/return` shows the result. It reads the attempt from the server, waits while the money is being confirmed, and never
  uses another parameter of its address.
- The step "Thanh toán đơn tiếp theo" disappears, with the server action and the gateway calls for `ProcessMockPayment` and
  `CreatePayment` in the buyer app.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `checkout-coherence-ui`: one payment covers the checkout.
- `ui-cart-checkout`: the page of the mock provider and the return page.
- `order-lifecycle-ui`: the pay page offers a payment and starts it only on a press.

## Impact

`apps/buyer` (pay pages, `features/payment`, `lib/gateway/payment.ts`) and the e2e helpers. No contract change, no setting. The open change
`enabled-payment-methods` describes the pay page too; its delta follows the new page.

## Non-goals

- No page of a real provider.
- The order pages and the checkout steps do not change.

## Non-functional requirements

- The return page asks every 2 seconds and at most 45 times, so an open tab stops after 90 seconds.
- The pay page makes two more reads (the buyer's orders, the last payment), in parallel.

## Data classification

public and pii (indirect): attempt and order ids in the address, order codes and amounts on the page of their own buyer. Nothing new is
collected, stored or logged.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Result of a payment | Spoofing: a link says that an order is paid | The page shows only what `GetPaymentAttempt` returns |
| Buyer | Tampering: the app is led to a foreign address | Only a path of the shop or https; `payment` allows only hosts that the adapter names |
| Attempt | Information disclosure: another buyer opens it | `PERMISSION_DENIED` reads as not found; guests go to login |

## Rollout and rollback

After `payment` and the gateway of `payment-provider-flow`. The rollback is the previous buyer app, which still works with them.
