## MODIFIED Requirements

### Requirement: A shop voucher discounts only its own group

For each entry of `shop_vouchers`, the system SHALL call `ValidateAndReserve` once with that entry's `seller_id` and the group's `items_subtotal` and SHALL apply the returned discount to that group only (`shop_voucher_code`, `shop_discount_amount`). At `CreateOrder` the reservation id SHALL be that group's order id. A shop voucher refused by promotion (including a voucher of another shop), a code whose echoed `scope` is not SHOP or whose echoed `seller_id` differs from the slot's, and a `seller_id` naming no group of the selection SHALL be refused: `PreviewCheckout` SHALL report the voucher with `valid=false` and the refusal and quote the totals without it; `CreateOrder` SHALL abort the whole checkout with `FAILED_PRECONDITION` and the refusal, place no order and leave no hold. A second `shop_vouchers` entry for one `seller_id` is a malformed request, not a refused voucher: both `PreviewCheckout` and `CreateOrder` SHALL fail `INVALID_ARGUMENT` before any promotion call.

#### Scenario: Multishop checkout: Each shop voucher discounts its own group
- **WHEN** a buyer applies shop A's voucher (10% off) and shop B's voucher (50000 off) to a two-shop selection of 300000 each
- **THEN** group A has shop_discount_amount 30000, group B has 50000, and each placed order stores its own voucher_code and discount
- **VERIFIED BY**: `contexts/ordering/order/internal/order/preview_matches_orders_test.go` `TestPreviewTotalEqualsPlacedOrders_MultishopCheckout`; `contexts/ordering/order/internal/order/multishop_checkout_test.go` `TestRunCheckoutPlacesQuotedFigures_MultishopCheckout`; `contexts/ordering/order/internal/order/checkoutquote_test.go` `TestQuoteCheckoutStacksShopAndPlatform`

#### Scenario: Multishop checkout: A shop voucher on another shop's group is refused
- **WHEN** a buyer sends shop A's voucher code in a shop_vouchers entry for shop B's seller_id
- **THEN** the preview reports that voucher valid=false with promotion's refusal and the totals carry no shop discount for either group
- **VERIFIED BY**: `contexts/ordering/order/internal/order/preview_test.go` `TestPreviewCheckoutRefusedVoucherGivesNoDiscount_MultishopCheckout`, `contexts/growth/promotion/internal/voucher/voucher_test.go` `TestValidateAndReserveWrongSellerReportsOwnerScope`

#### Scenario: Multishop checkout: CreateOrder aborts on a refused shop voucher and holds nothing
- **WHEN** a buyer places a two-shop checkout with shop A's voucher in shop B's slot
- **THEN** the call fails FAILED_PRECONDITION with promotion's refusal, no order exists and every stock and voucher hold of the attempt is released
- **VERIFIED BY**: `order` `internal/order` `TestCreateOrderShopVoucherWrongShopAbortsAndReleases_MultishopCheckout`

#### Scenario: Multishop checkout: A platform code in a shop slot is refused
- **WHEN** a buyer sends a platform voucher code in a shop_vouchers entry
- **THEN** the voucher is refused with `VOUCHER_REFUSAL_WRONG_SLOT` because the echoed scope is not SHOP, and the preview reports valid=false
- **VERIFIED BY**: `order` `internal/order` `TestShopSlotRefusesPlatformScope_MultishopCheckout_APlatformCodeInAShopSlotIsRefused`

#### Scenario: Multishop checkout: A shop voucher for a shop outside the selection is refused
- **WHEN** a buyer sends a shop_vouchers entry whose seller_id has no group in the selection
- **THEN** the preview reports it valid=false with the refusal `VOUCHER_REFUSAL_NOT_IN_CHECKOUT` and no promotion call is made for it
- **VERIFIED BY**: `order` `internal/order` `TestShopVoucherSellerNotInSelectionRefused_MultishopCheckout`

#### Scenario: Multishop checkout: Two shop vouchers for one seller are rejected
- **WHEN** a buyer sends two shop_vouchers entries with the same seller_id, once to PreviewCheckout and once to CreateOrder
- **THEN** both calls fail INVALID_ARGUMENT, no promotion call is made and no order is placed
- **VERIFIED BY**: `order` `internal/rpc` `TestShopVouchersDuplicateSellerInvalidArgument`
