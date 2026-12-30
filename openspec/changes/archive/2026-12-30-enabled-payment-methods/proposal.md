## Why

The checkout page offers cash on delivery and three mock online methods from a constant in the app. No call tells which methods
`payment` can serve. Without `MOCK_DATA=payment-provider`, which is every cluster, a buyer can place a MoMo order that nobody can
pay, and the order expires (gap G6 of `docs/frontend/gaps.md`).

`CreatePayment` also stores the method that the request names. A buyer can open an online payment for a cash-on-delivery order and
pay it.

## What Changes

- New RPC `PaymentService.ListPaymentMethods`. The active provider adapter names its online methods; cash on delivery is always
  first. The gateway forwards it as a read, open to visitors.
- `CreatePayment` reads the method from the order. It refuses cash on delivery and every method the active adapter does not list,
  with `FAILED_PRECONDITION` and the reason `PAYMENT_METHOD_DISABLED`. An existing transaction is still returned.
  **BREAKING**: `CreatePaymentRequest.method` is ignored.
- The buyer checkout offers only the listed methods. A `?pay=` that is not offered becomes cash on delivery, and the confirm step
  says so. When the list cannot be read, the checkout offers cash on delivery only and says that online payment is not available.
- The pay page shows the refusal instead of the error page.
- The template checkout of `packages/web` builds its options from the same call. Gap G6 is closed.
- The e2e helpers place an order that is paid online with an online method.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `payment-service-runtime`: lists the methods it can serve; a payment takes its method from the order.
- `edge-route-policy`: the list is open to visitors.
- `ui-cart-checkout`: the payment step offers the listed methods.
- `checkout-coherence-ui`: the pay page shows a refused method.

## Impact

`contracts/platform/payment/v1` (additive), `contracts/testdata/refusal-reasons.json`, `contexts/payment/payment`, `edge/gateway`,
`apps/buyer` (checkout and pay page), `packages/web/template`, `e2e`. No migration, no new setting, no new call between services.

## Non-goals

- `order` does not check the method in `CreateOrder`: `payment` already calls `order`, and a call back would make a circle. A
  direct API caller can still place an order with a method that is not listed; the order cannot be paid and expires.
- No switch per method. The list follows the adapter; a separate setting would be an enable flag.
- The enum names `MOCK_*` stay until a real adapter exists.

## Non-functional requirements

- The checkout page makes one more read, in parallel with the cart and the addresses. The call reads no database.
- A failed list never blocks a checkout: cash on delivery stays available.

## Data classification

public: the names of the payment methods. No personal data is collected, stored, logged or sent.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Payment of an order | Tampering: the caller names another method than the order has | `CreatePayment` ignores the request method and reads the order |
| Order state | Tampering: a cash-on-delivery order is paid online | Refused with `PAYMENT_METHOD_DISABLED`, nothing is stored |
| Method list | Information disclosure: a visitor reads it | The list is public by design and names no buyer, seller or provider account |
| Checkout | Denial of service: `payment` is down | The checkout falls back to cash on delivery |

## Rollout and rollback

`payment` and the gateway go out before the buyer app. An older service answers `unimplemented`, and the checkout then offers cash on
delivery only. The rollback is the previous version; no data changes.
