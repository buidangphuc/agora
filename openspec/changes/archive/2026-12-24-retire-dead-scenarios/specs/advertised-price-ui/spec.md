## ADDED Requirements

### Requirement: Checkout shows the shipping and total of the preview

The checkout page SHALL show the shipping fee, the discounts and the total that `OrderService.PreviewCheckout` returns, and SHALL NOT contain a local shipping rule (`computeShippingFee` and `src/features/order/shipping.ts` SHALL NOT exist). For a single-shop cart the shown total SHALL equal `total_amount` of the placed order. IF the preview fails THEN the page SHALL fail to `error.tsx` and SHALL NOT show a total.

#### Scenario: Advertised price: a failed shipping call returns no fee
- **WHEN** the gateway `CalculateShippingFee` call rejects or exceeds 2000 ms
- **THEN** `calculateShippingFee` returns `null` and not a 20000 fee
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/orders.test.ts` `calculateShippingFee returns null on error`

#### Scenario: Advertised price: shown checkout total equals the placed order total
- **WHEN** a buyer with default address city "Hà Nội" and a single-shop cart with subtotal 350000 (one flash-priced line) opens the confirm step and places the order
- **THEN** the confirm step shows shipping 20000 and total 370000, and the created order's `total_amount` is 370000
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/advertised_price_ui.feature` `Advertised price: shown checkout total equals the placed order total`

## REMOVED Requirements

### Requirement: Checkout shipping and total come from the server
**Reason**: The page no longer calls `CalculateShippingFee` or `PreviewVoucher`; `checkout-coherence-ui` has the scenarios of the preview figures.
**Migration**: Replaced by "Checkout shows the shipping and total of the preview".
