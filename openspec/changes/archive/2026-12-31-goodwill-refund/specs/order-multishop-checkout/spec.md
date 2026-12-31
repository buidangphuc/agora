## ADDED Requirements

### Requirement: The platform voucher is released when every order of the checkout is cancelled

After a cancel claim, on every cancel path (buyer `CancelOrder` and the system cancel of the unpaid-order expiry sweeper, through the same helper keyed by `checkout_id`), the system SHALL release the platform hold `platform:<checkout_id>` when every order of the checkout is Cancelled, whether they were paid or not; otherwise it SHALL release nothing and SHALL NOT re-price any sibling. A release failure SHALL be logged and SHALL NOT fail the cancel. Shop voucher release by order id is unchanged.

#### Scenario: Multishop checkout: Cancelling one order keeps the platform voucher and sibling prices
- **WHEN** a buyer cancels one of two unpaid orders of a checkout that used a platform voucher
- **THEN** no platform release call is made and the other order's total_amount and platform_discount_amount are unchanged
- **VERIFIED BY**: e2e `features/order/multishop_checkout.feature` "Multishop checkout: Cancelling one order keeps the platform voucher and sibling prices"

#### Scenario: Multishop checkout: Cancelling the last unpaid order releases the platform voucher
- **WHEN** the second and last unpaid order of the checkout is cancelled after the first
- **THEN** ReleaseReservation is called once with platform:<checkout_id>
- **VERIFIED BY**: `order` `internal/order` `TestCancelLastOrderReleasesPlatformVoucher`

#### Scenario: Multishop checkout: A living sibling blocks the platform release
- **WHEN** one order of the checkout is paid, shipped or completed and the other is cancelled
- **THEN** no platform release call is made
- **VERIFIED BY**: `order` `internal/order` `TestCancelWithPaidSiblingKeepsPlatformVoucher`

#### Scenario: Multishop checkout: The system cancel of an expired order follows the same rule
- **WHEN** the unpaid-order expiry sweeper cancels the last unpaid order of a checkout whose siblings are all cancelled
- **THEN** ReleaseReservation is called once with platform:<checkout_id>
- **VERIFIED BY**: `order` `internal/order` `TestSystemCancelReleasesPlatformVoucherWhenAllCancelled`

#### Scenario: Multishop checkout: A platform release failure never fails the cancel
- **WHEN** ReleaseReservation for the platform voucher fails while the last order is cancelled
- **THEN** the cancel succeeds with the order Cancelled
- **VERIFIED BY**: `order` `internal/order` `TestCancelPlatformReleaseErrorNeverFailsCancel`

#### Scenario: Multishop checkout: Cancelling an order without a platform voucher makes no platform call
- **WHEN** an order without a platform_voucher_code or checkout_id is cancelled
- **THEN** no ListOrdersByCheckout and no platform release call is made
- **VERIFIED BY**: `order` `internal/order` `TestCancelWithoutPlatformVoucherNoPlatformCalls`

#### Scenario: Multishop checkout: A used platform voucher comes back with the last cancel
- **WHEN** both orders of a checkout with a platform voucher of quota 1 were paid, and the buyer cancels one and then the other
- **THEN** after the first the voucher stays used, and after the second the buyer can use it again
- **VERIFIED BY**: `contexts/ordering/order/internal/order/platform_release_siblings_test.go` `TestAUsedPlatformVoucherComesBackWithTheLastCancel`; `e2e/tests/e2e/features/order/multishop_checkout.feature` `Multishop checkout: A used platform voucher comes back with the last cancel`

#### Scenario: Multishop checkout: Two cancels at once release the platform voucher
- **WHEN** the two paid orders of a checkout are cancelled at the same moment, repeated 50 times on a real store
- **THEN** in every run the platform hold ends released, and no order owes a voucher call
- **VERIFIED BY**: `contexts/ordering/order/internal/order/platform_release_siblings_test.go` `TestTwoCancelsAtOnceReleaseThePlatformVoucher`

## REMOVED Requirements

### Requirement: The platform voucher is released only when the whole checkout is cancelled unpaid

**Reason**: A paid order of the checkout no longer keeps the voucher once it is cancelled (decision D1).

**Migration**: "The platform voucher is released when every order of the checkout is cancelled" of this capability.
