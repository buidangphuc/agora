# order-bundle-checkout Specification

## Purpose
Defines how a bundle becomes buyable in `order` and gateway: `CartService.AddBundleToCart`, the bundle tag on cart and order lines, the pro-rata bundle discount in checkout totals, and the guards that drop the tag when the bundle no longer holds.

## Requirements

### Requirement: A published bundle is added to the cart as tagged lines

`CartService.AddBundleToCart` SHALL read the bundle with `ListingService.GetBundle`, check every listing, and add
one cart line per listing tagged with the `bundle_id`, each with quantity `quantity`, the listing price as
`unit_price`, and a `bundle_discount` allocated pro rata to the line prices so that the line discounts sum exactly to
`(sum of unit prices - bundle price) * quantity`. Each share SHALL be floored without integer overflow for every price the
listing service accepts, and the rest SHALL go to the last line. A `bundle_discount` SHALL be neither negative nor above
`unit_price * quantity` of its line; a rest that does not fit on a line SHALL move to the line before it. The caller SHALL be authenticated and the cart SHALL be the
caller's own. The request SHALL carry only `bundle_id` and `quantity` (1..99).

#### Scenario: Adding a bundle creates one tagged line per listing

- **WHEN** a buyer calls `AddBundleToCart` for a published bundle of listings priced 100000 and 50000 with bundle price 120000 and quantity 1
- **THEN** the returned cart holds two lines tagged with the bundle id whose `bundle_discount` values are 20000 and 10000 respectively
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/bundle_cart_test.go` `TestAddBundleToCartWireCart`; `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleAddCreatesOneTaggedLinePerListing`

#### Scenario: The discount is allocated exactly with the remainder on the last line

- **WHEN** a buyer calls `AddBundleToCart` with quantity 3 for a bundle whose discount per combo is 10000 over three listings priced 10000, 10000 and 10000
- **THEN** the three `bundle_discount` values sum to exactly 30000 and `Cart.bundle_discount_total` equals 30000
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleAddAllocatesRemainderOnLastLine`

#### Scenario: Discount shares: A bundle discount never exceeds the value of its line

- **WHEN** a bundle of listings priced 100000, 100000 and 1 with bundle price 1 is added with quantity 1
- **THEN** the `bundle_discount` values are 99999, 100000 and 1, and they sum to 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/order/discount_split_test.go` `TestBundleDiscountKeepsEveryLineAtOrAboveZero`, `contexts/ordering/order/internal/order/bundle_property_test.go` `TestBundleDiscountShareNeverExceedsItsLineValue`

#### Scenario: Discount shares: A bundle discount is exact for every accepted price

- **WHEN** a bundle of 2 to 10 listings with prices up to 1000000000000 is added with a quantity from 1 to 99
- **THEN** no `bundle_discount` is negative, each differs from its exact pro-rata share by less than the number of lines, and they sum to the bundle discount
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_property_test.go` `TestBundleDiscountSharesFollowThePricesForEveryListingPrice`

#### Scenario: Adding the same bundle again increases every line

- **WHEN** a buyer who already has bundle B in the cart at quantity 1 calls `AddBundleToCart` for B with quantity 2
- **THEN** every line of B has quantity 3 and `Cart.bundle_discount_total` equals three times the per-combo discount
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleAddSameBundleAgainIncreasesEveryLine`

#### Scenario: A bundle line stays separate from a plain line of the same listing

- **WHEN** a buyer who has listing X as a plain line adds a bundle that contains X
- **THEN** the cart holds a plain line for X and a bundle-tagged line for X, and the plain line keeps its quantity and price
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleAddKeepsPlainLineSeparate`

#### Scenario: An unknown bundle is rejected

- **WHEN** a buyer calls `AddBundleToCart` with a bundle id that does not exist
- **THEN** the call fails with NOT_FOUND and the cart is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/bundle_cart_test.go` `TestAddBundleToCartUnknownBundleNotFound`

#### Scenario: A quantity out of range is rejected

- **WHEN** a buyer calls `AddBundleToCart` with quantity 0, and again with quantity 100
- **THEN** both calls fail with INVALID_ARGUMENT and the cart is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/bundle_cart_test.go` `TestAddBundleToCartQuantityOutOfRangeInvalidArgument`

#### Scenario: A bundle with an unavailable listing is refused

- **WHEN** a buyer calls `AddBundleToCart` for a bundle in which one listing is unpublished, or out of stock for the requested quantity, or not owned by the bundle seller
- **THEN** each call fails with FAILED_PRECONDITION and no line is added to the cart
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/bundle_cart_test.go` `TestAddBundleToCartRefusalsAreFailedPrecondition`, `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleAddUnavailableListingRefusedAllOrNone`

#### Scenario: A bundle with a variant listing is refused

- **WHEN** a buyer calls `AddBundleToCart` for an existing bundle that contains a listing with variants
- **THEN** the call fails with FAILED_PRECONDITION and no line is added to the cart
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/bundle_cart_test.go` `TestAddBundleToCartRefusalsAreFailedPrecondition`

#### Scenario: A bundle priced at or above the sum of its listings is refused

- **WHEN** a buyer calls `AddBundleToCart` for a bundle whose price is not below the sum of its current listing prices
- **THEN** the call fails with FAILED_PRECONDITION and no line is added to the cart
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/bundle_cart_test.go` `TestAddBundleToCartRefusalsAreFailedPrecondition`

#### Scenario: An unauthenticated caller is rejected

- **WHEN** a caller without a session calls `AddBundleToCart` through the gateway
- **THEN** the call fails with UNAUTHENTICATED and no cart is read or written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/bundle_cart_test.go` `TestAddBundleToCartAnonymousUnauthenticated`

#### Scenario: The cart of another buyer is never touched

- **WHEN** buyer A adds a bundle and buyer B then calls `GetCart`
- **THEN** buyer B's cart holds no line tagged with that bundle id
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/bundle_cart_test.go` `TestAddBundleToCartOtherBuyerCartUntouched`

### Requirement: Changing a bundle line drops the bundle from the cart

`UpdateCartItem` (any quantity change) and `RemoveFromCart` on a bundle line SHALL remove the `bundle_id` and
`bundle_discount` from every line of that bundle in the caller's cart, so regular prices apply, and the cart
`subtotal` SHALL be net of the remaining bundle discounts.

#### Scenario: Changing one line quantity drops the tag from all lines

- **WHEN** a buyer with bundle B in the cart calls `UpdateCartItem` on one of its lines with a different quantity
- **THEN** no line of B keeps a `bundle_id` or `bundle_discount` and `Cart.bundle_discount_total` is 0
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleUpdateQuantityDropsTagFromAllLines`

#### Scenario: Removing one line drops the tag from the others

- **WHEN** a buyer with bundle B in the cart calls `RemoveFromCart` on one of its lines
- **THEN** the removed line is gone, the remaining lines of B are plain lines at regular prices and `Cart.bundle_discount_total` is 0
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleRemoveLineDropsTagFromOthers`

#### Scenario: A dropped line merges into the plain line of the same listing

- **WHEN** a buyer has a plain line of listing X at quantity 1 and a bundle line of X at quantity 2, then changes the quantity of another line of that bundle
- **THEN** the cart holds one line for X with quantity 3 and no bundle tag
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleDroppedLineMergesIntoPlainLine`

#### Scenario: Another buyer's bundle line cannot be changed

- **WHEN** buyer B calls `UpdateCartItem` or `RemoveFromCart` with the id of a bundle line in buyer A's cart
- **THEN** the call fails with NOT_FOUND and buyer A's bundle tag is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/bundle_cart_test.go` `TestCartBundleLineOfAnotherBuyerNotFound`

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
- **VERIFIED BY**: `e2e/tests/e2e/features/order/bundle_checkout.feature` `The order total reflects the bundle price`

#### Scenario: The seller's order shows the bundle on its lines

- **WHEN** the seller of a bundle order calls `GetOrder` for that order
- **THEN** every item carries the bundle id and a `bundle_discount` summing to 30000
- **VERIFIED BY**: `e2e/tests/e2e/features/order/bundle_checkout.feature` `The order total reflects the bundle price`

#### Scenario: A bundle that became invalid is untagged before payment

- **WHEN** a listing of the bundle is unpublished after the buyer added it and the buyer calls `PreviewCheckout`
- **THEN** the call fails with the price-changed error, the cart lines of the bundle are plain at regular prices, and no stock or voucher reservation exists
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleInvalidAtPreviewIsUntaggedBeforePayment`; `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleUnpublishedListingHiddenByDomainIsUntaggedAtPreview`; `contexts/ordering/order/internal/order/bundle_regular_price_test.go` `TestBundleUntaggedLinesKeepRegularPrices`; `contexts/ordering/order/internal/rpc/flashprice_test.go` `TestCreateOrderPriceChangedFailedPrecondition`

#### Scenario: A changed bundle price is untagged at checkout

- **WHEN** the seller changes the listing prices so the recomputed discount differs from the stored one and the buyer calls `CreateOrder`
- **THEN** the call fails with the price-changed error and no order is created
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleChangedPriceIsUntaggedAtCheckout`

#### Scenario: Checking out only part of a bundle drops the discount

- **WHEN** a buyer selects only one line of a two-line bundle for `CreateOrder`
- **THEN** the call fails with the price-changed error and both lines of the bundle are plain lines at regular prices
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestBundlePartialSelectionDropsDiscount`

#### Scenario: A seller cannot check out their own bundle

- **WHEN** the seller of a bundle adds it to their own cart and calls `CreateOrder`
- **THEN** the call fails with the existing self-purchase error and no order is created
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestBundleSellerCannotCheckOutOwnBundle`

#### Scenario: A return refunds the allocated bundle price

- **WHEN** the buyer of a delivered bundle order with `total_amount` 120000 returns the listing of 50000 of the two-listing bundle, and then the other one
- **THEN** the returns are worth 40000 and 80000, the prices less the share of each line in the discount, and a claim without goods above what is left fails with INVALID_ARGUMENT
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestAPartOfABundleIsReturnedAtItsShare`, `contexts/ordering/order/internal/rpc/return_window_test.go` `TestCreateReturnRequestAboveCapIsInvalidArgument`

#### Scenario: Fulfilment: A bundle whose lines vanished at the second read is reported dropped
- **WHEN** every cart line of a bundle is removed between the first and the second cart read of `CreateOrder`
- **THEN** the call fails with the price-changed error, the process does not panic, and no stock or voucher reservation exists
- **VERIFIED BY**: `order` `internal/order` `TestBundleLinesGoneAtSecondReadIsDropped`

### Requirement: Lines without a bundle are plain lines

Cart and order rows written without bundle data SHALL have `bundle_id` empty and `bundle_discount` 0, and
the plain `AddToCart`, `GetCart`, `PreviewCheckout` and `CreateOrder` paths SHALL price lines exactly as before.

#### Scenario: A plain cart is priced as before

- **WHEN** a buyer with no bundle lines adds a listing with `AddToCart` and calls `PreviewCheckout`
- **THEN** `Cart.bundle_discount_total` is 0, the subtotal equals `unit_price * quantity` and the preview totals equal those of the previous release
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/bundle_cart_test.go` `TestCartBundleTagDropOverWire`, `contexts/ordering/order/internal/order/preview_test.go` `TestPreviewCheckoutSelectsItemIDs_MultishopCheckout`

#### Scenario: Rows written without bundle data are plain lines

- **WHEN** a cart row and an order item row are inserted without `bundle_id` and `bundle_discount`
- **THEN** both rows read `bundle_id` empty and `bundle_discount` 0
- **VERIFIED BY**: `contexts/ordering/order/internal/store/migration_test.go` `TestBundleLinesDefaultToPlain`
