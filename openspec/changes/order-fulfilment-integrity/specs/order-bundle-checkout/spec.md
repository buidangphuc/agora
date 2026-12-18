## MODIFIED Requirements

### Requirement: Checkout prices a valid bundle at its combo price

`PreviewCheckout` and `CreateOrder` SHALL re-read every bundle present in the selected cart lines. WHEN the bundle is
valid, all its lines are selected with equal quantities and the stored discount matches the recomputed one, the
quote and the order SHALL use the allocated line prices, `Order.total_amount` SHALL reflect the bundle price, and the
order items SHALL carry `bundle_id` and `bundle_discount`. OTHERWISE the bundle tag SHALL be dropped from its cart
lines and the call SHALL fail with the existing price-changed error before any stock, voucher or payment is touched.
A bundle whose lines are absent from the second cart read (removed by a concurrent change) SHALL count as not holding:
its tag is dropped and the same error returned, and the check SHALL NOT index into an empty line list.

#### Scenario: The order total reflects the bundle price

- **WHEN** a buyer checks out a cart holding only a valid two-listing bundle (prices 100000 and 50000, bundle price 120000, quantity 1) with a shipping fee of 0
- **THEN** the order `total_amount` is 120000 and `PreviewCheckout` returned the same items subtotal of 120000
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/order/bundle_checkout.feature` `The order total reflects the bundle price`

#### Scenario: The seller's order shows the bundle on its lines

- **WHEN** the seller of a bundle order calls `GetOrder` for that order
- **THEN** every item carries the bundle id and a `bundle_discount` summing to 30000
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/order/bundle_checkout.feature` `The seller's order shows the bundle on its lines`

#### Scenario: A bundle that became invalid is untagged before payment

- **WHEN** a listing of the bundle is unpublished after the buyer added it and the buyer calls `PreviewCheckout`
- **THEN** the call fails with the price-changed error, the cart lines of the bundle are plain at regular prices, and no stock or voucher reservation exists
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/order/bundle_checkout.feature` `A bundle that became invalid is untagged before payment`

#### Scenario: A changed bundle price is untagged at checkout

- **WHEN** the seller changes the listing prices so the recomputed discount differs from the stored one and the buyer calls `CreateOrder`
- **THEN** the call fails with the price-changed error and no order is created
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/order/bundle_checkout.feature` `A changed bundle price is untagged at checkout`

#### Scenario: Checking out only part of a bundle drops the discount

- **WHEN** a buyer selects only one line of a two-line bundle for `CreateOrder`
- **THEN** the call fails with the price-changed error and both lines of the bundle are plain lines at regular prices
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/order/bundle_checkout.feature` `Checking out only part of a bundle drops the discount`

#### Scenario: A seller cannot check out their own bundle

- **WHEN** the seller of a bundle adds it to their own cart and calls `CreateOrder`
- **THEN** the call fails with the existing self-purchase error and no order is created
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/order/bundle_checkout.feature` `A seller cannot check out their own bundle`

#### Scenario: A return refunds the allocated bundle price

- **WHEN** the buyer requests a return without an amount on a paid bundle order with `total_amount` 120000
- **THEN** the return `refund_amount` is 120000 and a request above 120000 fails with INVALID_ARGUMENT
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/order/bundle_checkout.feature` `A return refunds the allocated bundle price`

#### Scenario: Fulfilment: A bundle whose lines vanished at the second read is reported dropped
- **WHEN** every cart line of a bundle is removed between the first and the second cart read of `CreateOrder`
- **THEN** the call fails with the price-changed error, the process does not panic, and no stock or voucher reservation exists
- **VERIFIED BY**: team-order `internal/order` `TestBundleLinesGoneAtSecondReadIsDropped`
