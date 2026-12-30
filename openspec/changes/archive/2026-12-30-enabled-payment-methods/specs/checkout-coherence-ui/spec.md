## ADDED Requirements

### Requirement: The pay page shows a refused payment method

When the start of a payment fails with the reason `PAYMENT_METHOD_DISABLED`, the pay page SHALL show "Phương thức thanh toán của đơn hàng hiện không khả dụng." with a link to the order, and SHALL show no payment button. Every other failure SHALL show an error without the cause and refresh the page.

#### Scenario: Checkout coherence: a refused method is shown on the pay page
- **WHEN** a buyer pays their PENDING online order and the start fails with the reason `PAYMENT_METHOD_DISABLED`
- **THEN** the page SHALL show the text above, a "Xem đơn hàng" link to `/account/orders/<id>` and no payment button
- **VERIFIED BY**: `apps/buyer/src/features/payment/PayButton.test.tsx` `shows a refused payment method with a link to the order`

#### Scenario: Checkout coherence: another payment failure hides its cause
- **WHEN** the start of a payment fails with `unavailable`
- **THEN** the page shows a general error and is refreshed, and the button stays
- **VERIFIED BY**: `apps/buyer/src/features/payment/actions.test.ts` `names a refused method and hides every other cause`; `apps/buyer/src/features/payment/PayButton.test.tsx` `refreshes the page after any other failure, so that an expired order shows`
