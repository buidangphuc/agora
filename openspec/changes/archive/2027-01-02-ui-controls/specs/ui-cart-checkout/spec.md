## MODIFIED Requirements

### Requirement: Order summary is consistent across steps

An `OrderSummary` SHALL be visible in every step (right column on desktop, bottom bar plus `Drawer` on
mobile) with rows: items subtotal, voucher discount (`data-testid="voucher-discount"`, shows "-" when none),
shipping fee, and total (`data-testid="order-total"`, brand-coloured `PriceTag`). Total SHALL equal
`max(0, subtotal - discount + shipping)`. Numbers SHALL use `formatMoney`. The summary SHALL render the same
rows in the same positions in every step so changing a selection does not shift the layout.

#### Scenario: Total reflects discount and shipping

- **WHEN** the subtotal is 300000, the applied discount is 30000 and shipping is 20000
- **THEN** the summary shows subtotal 300000, discount 30000, shipping 20000 and total 290000
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `Checkout coherence: the frontend adds nothing up: summary shows the response totals unchanged at step %s`, `apps/buyer/src/lib/gateway/orders.test.ts` `Checkout coherence: two shops show two groups with their own shipping`, `contexts/ordering/order/internal/order/order_test.go` `TestShippingFeeAmountsUnchanged`, `contexts/ordering/order/internal/order/checkoutquote_test.go` `TestQuoteCheckoutTableTotalsInvariant`, `contexts/ordering/order/internal/order/preview_test.go` `TestPreviewCheckoutReservesNothing_MultishopCheckout`, `contexts/growth/promotion/internal/voucher/voucher_test.go` `TestComputeDiscount`

#### Scenario: Mobile summary bar and drawer

- **WHEN** the buyer views any checkout step at 375px width
- **THEN** a sticky bottom bar shows the total and the primary action, and tapping "Chi tiết" opens a
  `Drawer` with the full breakdown without horizontal scroll
