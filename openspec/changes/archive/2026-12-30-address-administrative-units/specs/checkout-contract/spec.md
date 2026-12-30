## ADDED Requirements

### Requirement: The shipping fee request names a province

`CalculateShippingFeeRequest` SHALL have `platform.identity.v1.Province province = 3` and `int64 items_subtotal = 2`. The number 1 and the
name `city` SHALL be reserved, so no text can be sent.

#### Scenario: Checkout contract: The fee request has a province and no city
- **WHEN** the descriptor test reads `CalculateShippingFeeRequest`
- **THEN** its fields are `items_subtotal` = 2 and `province` = 3 with the enum `platform.identity.v1.Province`, and number 1 and the name `city` are not usable
- **VERIFIED BY**: `contracts/platform/order/v1/checkout_compat_test.go` `TestShippingFeeRequestNamesAProvince`

## MODIFIED Requirements

### Requirement: CreateOrder carries scoped vouchers and a confirmed address

`CreateOrderRequest` SHALL gain `repeated ShopVoucher shop_vouchers = 5`, `string platform_voucher_code = 6` and `platform.identity.v1.Address confirmed_address = 7`; fields 1-4 SHALL be unchanged and `voucher_code = 4` SHALL be documented as the platform-voucher slot only (treated like `platform_voucher_code`, no SHOP routing) and refused with `INVALID_ARGUMENT` when `platform_voucher_code` is also set or it repeats a `shop_vouchers` code. The comments SHALL document: at most one shop voucher per `seller_id`; a shop voucher discounts only its seller's group; the platform voucher is computed once on the selection subtotal, its `min_spend` is checked on the whole selection, the discount is split across groups proportionally to `items_subtotal` with integer division, the remainder to the largest group (ties: lowest `seller_id`); a shop voucher and a platform share stack on one group, whose total is clamped at 0; the platform reservation id is `platform:<checkout_id>`; a voucher in the wrong slot (a SHOP code in `voucher_code` or `platform_voucher_code`, a PLATFORM code in `shop_vouchers`) or applied to another shop's group makes `CreateOrder` fail `FAILED_PRECONDITION` with the promotion reason, and a second `shop_vouchers` entry for one `seller_id` fails `INVALID_ARGUMENT`, nothing staying held in either case; address resolution fails closed: empty `address_id` means the default address, and an unknown id, no address, or addresses with none marked default (no first-address fallback) gives `FAILED_PRECONDITION` "address not found", a `confirmed_address` that differs from identity's copy in any of recipient_name, phone, street, province, ward_code gives `FAILED_PRECONDITION` "address changed", identity unreachable gives `UNAVAILABLE`, and nothing is reserved in any of these cases. The comments SHALL also state that the new fields act only for the authenticated buyer (user principal, own cart and own addresses; the request carries no buyer id) and that a seller or service principal sending them is denied.

#### Scenario: Checkout contract: New CreateOrder fields are documented as buyer-only
- **WHEN** a reader checks the comments of `shop_vouchers`, `platform_voucher_code` and `confirmed_address` for who may send them
- **THEN** they state that only the authenticated buyer's own cart and addresses are used, that the request carries no buyer id, and that a seller or service principal is denied (`PERMISSION_DENIED`)
- **VERIFIED BY**: comment-text assertion in `checkout_compat_test.go` (tasks 2.1); enforcement is tested end to end in order-multishop-checkout

#### Scenario: Checkout contract: CreateOrderRequest fields have fixed numbers
- **WHEN** the descriptor test reads `CreateOrderRequest`
- **THEN** fields 1-4 are `address_id`, `item_ids`, `payment_method`, `voucher_code` unchanged and 5-7 are `shop_vouchers` (repeated `ShopVoucher`), `platform_voucher_code` (string) and `confirmed_address` (`platform.identity.v1.Address`)
- **VERIFIED BY**: Go descriptor test `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Old readers skip the new request fields
- **WHEN** bytes of a `CreateOrderRequest` with fields 1-7 set are parsed with a schema that knows only fields 1 to 4
- **THEN** parsing succeeds, fields 1-4 are equal and fields 5 to 7 are skipped without error
- **VERIFIED BY**: Go test `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Voucher routing is documented
- **WHEN** a reader opens the comments of `CreateOrderRequest.voucher_code`, `shop_vouchers` and `platform_voucher_code`
- **THEN** they state that `voucher_code` is the platform-voucher slot only, at most one shop voucher per `seller_id`, `min_spend` of the platform voucher on the whole selection, the integer-division split with the remainder to the largest group (ties lowest `seller_id`), stacking with a clamp at 0, the reservation id `platform:<checkout_id>`, and the codes: `FAILED_PRECONDITION` with the promotion reason for a voucher in the wrong slot or on another shop's group, `INVALID_ARGUMENT` for a duplicate `seller_id` or a `voucher_code` set with `platform_voucher_code` or repeating a `shop_vouchers` code
- **VERIFIED BY**: comment-text assertion in `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Address failures are documented as fail closed
- **WHEN** a reader opens the comments of `CreateOrderRequest.address_id` and `confirmed_address`
- **THEN** they state that an empty `address_id` means the default address, `FAILED_PRECONDITION` "address not found" for an unknown id, no address, or no default with an empty `address_id` (no first-address fallback), `FAILED_PRECONDITION` "address changed" for a differing `confirmed_address` (fields recipient_name, phone, street, province, ward_code), `UNAVAILABLE` when identity is unreachable, and that nothing is reserved in any case
- **VERIFIED BY**: comment-text assertion in `checkout_compat_test.go` (tasks 2.1); enforcement is tested end to end in order-address-eta

#### Scenario: Checkout contract: Missing address-failure note is caught
- **WHEN** the test's comment helper runs against a fixture `confirmed_address` comment lacking "address changed"
- **THEN** the helper reports failure (the test expects it), proving a missing note is caught
- **VERIFIED BY**: comment-text assertion in `checkout_compat_test.go` (tasks 2.1)
