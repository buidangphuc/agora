## ADDED Requirements

### Requirement: The pay page shows a refused payment method

When `CreatePayment` fails with the reason `PAYMENT_METHOD_DISABLED`, the pay page SHALL show "Phương thức thanh toán của đơn hàng hiện không khả dụng." with a link to the order, and SHALL show no payment button. Every other failure SHALL reach the error page as before.

#### Scenario: Checkout coherence: a refused method is shown on the pay page
- **WHEN** a buyer opens the pay page of their PENDING online order without a transaction and `CreatePayment` fails with the reason `PAYMENT_METHOD_DISABLED`
- **THEN** the page SHALL show the text above, a "Xem đơn hàng" link to `/account/orders/<id>` and no payment button
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `shows a refused payment method with a link to the order`

#### Scenario: Checkout coherence: another payment failure still reaches the error page
- **WHEN** `CreatePayment` fails with `unavailable`
- **THEN** the page render fails with that error
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `leaves every other payment failure to the error page`
