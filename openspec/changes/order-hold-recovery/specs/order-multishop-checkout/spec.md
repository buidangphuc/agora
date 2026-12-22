## MODIFIED Requirements

### Requirement: The legacy voucher_code is the platform-voucher slot only

When `voucher_code` is set, the system SHALL treat it exactly as `platform_voucher_code` (one `ValidateAndReserve` with an empty `seller_id`, the selection subtotal and reservation id `platform:<checkout_id>`), with no SHOP auto-routing and no probe. A code whose echoed `scope` is not PLATFORM (a SHOP voucher, whatever seller it names, inside or outside the selection) and a code promotion does not know (it answers `valid=false`) SHALL be refused like any platform-slot refusal: `PreviewCheckout` SHALL report it `valid=false` with the reason and quote the totals without it; `CreateOrder` SHALL fail `FAILED_PRECONDITION` with the reason, place no order and leave no hold. A `ValidateAndReserve` call whose reply is lost SHALL fail `CreateOrder` with `UNAVAILABLE` and SHALL release the hold it may have taken. `voucher_code` set together with `platform_voucher_code`, or repeating a `shop_vouchers` code, is a malformed request: both RPCs SHALL fail `INVALID_ARGUMENT` before any promotion call.

#### Scenario: Multishop checkout: A legacy platform code becomes the platform voucher
- **WHEN** a client sends only voucher_code with a platform voucher on a two-shop selection
- **THEN** the discount is split across both groups as a platform voucher
- **VERIFIED BY**: team-order `internal/order` `TestLegacyVoucherCodePlatformScopeRouted`

#### Scenario: Multishop checkout: A legacy shop code is refused as a platform voucher
- **WHEN** a client sends only voucher_code with shop B's voucher on a two-shop selection, once to PreviewCheckout and once to CreateOrder, and again with the voucher of a shop that has no group in the selection
- **THEN** the preview reports the code valid=false because the echoed scope is not PLATFORM with no shop discount on any group, CreateOrder fails FAILED_PRECONDITION with no order placed and no hold left, and no second ValidateAndReserve is made for a seller group
- **VERIFIED BY**: team-order `internal/order` `TestLegacyVoucherCodeShopScopeRefused`

#### Scenario: Multishop checkout: An unknown legacy code is refused
- **WHEN** a client sends voucher_code with a code promotion does not know, once to PreviewCheckout and once to CreateOrder
- **THEN** the preview reports it valid=false with promotion's reason and the totals carry no discount, and CreateOrder fails FAILED_PRECONDITION with that reason, places no order and leaves no hold
- **VERIFIED BY**: team-order `internal/order` `TestLegacyVoucherCodeUnknownRefused`

#### Scenario: Multishop checkout: A voucher named twice is rejected
- **WHEN** a client sends the same code in voucher_code and in shop_vouchers, to PreviewCheckout and to CreateOrder
- **THEN** both calls fail INVALID_ARGUMENT and no promotion call is made
- **VERIFIED BY**: team-order `internal/rpc` `TestVoucherCodeNamedTwiceInvalidArgument`

#### Scenario: Multishop checkout: Legacy and platform voucher fields together are rejected
- **WHEN** a client sets both voucher_code and platform_voucher_code, to PreviewCheckout and to CreateOrder
- **THEN** both calls fail INVALID_ARGUMENT and no promotion call is made
- **VERIFIED BY**: team-order `internal/rpc` `TestLegacyAndPlatformVoucherTogetherInvalidArgument`

#### Scenario: Multishop checkout: Vouchers are ignored without a promotion client
- **WHEN** CreateOrder runs in a team-order started without `UPSTREAM_PROMOTION_ADDR` with vouchers in the request, and PreviewCheckout is called the same way
- **THEN** the order is placed with no discount and the preview reports every voucher valid=false with the reason "vouchers unavailable"
- **VERIFIED BY**: team-order `internal/order` `TestVouchersIgnoredWithoutPromotionClient`

#### Scenario: Multishop checkout: A promotion outage blocks a voucher checkout
- **WHEN** `ValidateAndReserve` fails with a transport error during CreateOrder or PreviewCheckout
- **THEN** the call fails UNAVAILABLE, no order is placed and every hold of the attempt is released
- **VERIFIED BY**: team-order `internal/order` `TestVoucherTransportErrorUnavailable`

#### Scenario: Multishop checkout: CreateOrder books voucher_code as the platform voucher
- **WHEN** a buyer calls CreateOrder with only `voucher_code` naming a platform voucher, for items of 6000 from one shop and 4000 from another and a discount of 1000
- **THEN** promotion is asked once with `cart_subtotal` 10000, the orders carry platform discounts of 600 and 400 with `platform_voucher_code` set, and both have an empty `voucher_code`
- **VERIFIED BY**: team-order `internal/rpc` `TestCreateOrderVoucherCodeIsThePlatformVoucher`

#### Scenario: Multishop checkout: CreateOrder refuses a shop code in voucher_code
- **WHEN** a buyer calls CreateOrder with a shop voucher in `voucher_code`
- **THEN** the call fails with `FAILED_PRECONDITION`, no order exists and no voucher hold is left
- **VERIFIED BY**: team-order `internal/rpc` `TestCreateOrderVoucherCodeRefusesAShopVoucher`

#### Scenario: Multishop checkout: A lost voucher reply leaves no hold
- **WHEN** promotion takes the hold for `voucher_code` but its reply is lost
- **THEN** CreateOrder fails with `UNAVAILABLE`, no order exists and the hold is released
- **VERIFIED BY**: team-order `internal/rpc` `TestCreateOrderVoucherCodeLostReplyReleasesTheHold`
