## MODIFIED Requirements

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
- **VERIFIED BY**: `e2e/tests/e2e/features/order/bundle_checkout.feature` `Adding a bundle creates one tagged line per listing`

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
