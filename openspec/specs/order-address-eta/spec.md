# order-address-eta Specification

## Purpose
Estimated delivery date on shipping quotes and fail-closed shipping address resolution on CreateOrder.

## Requirements

### Requirement: CalculateShippingFee returns an estimated delivery date

`OrderService.CalculateShippingFee` SHALL return the fee and `estimated_delivery_days` for the pair of `ship_from_province` and `province`: 20000 and 2 days when both are the same known province, 30000 and 3 days when both are known and in the same region, and 35000 and 4 days otherwise, also when the sending province is unknown. The rule SHALL compare province codes and the regions of `contracts/admin-units` only, never names. A subtotal of 500000 or more SHALL cost 0 with the same days. `estimated_delivery_at` SHALL equal the service clock now plus `estimated_delivery_days` x 24 hours. Without a known `province` it SHALL return 35000 below the free limit, `estimated_delivery_days` 0 and leave `estimated_delivery_at` unset. `message` SHALL name the rule that applied: "Phí vận chuyển cùng tỉnh (20.000 VND)", "Phí vận chuyển cùng miền (30.000 VND)", "Phí vận chuyển khác miền (35.000 VND)" or "Miễn phí vận chuyển cho đơn hàng từ 500.000 VND".

#### Scenario: Address and ETA: Hồ Chí Minh is delivered in 2 days
- **WHEN** the clock is 2026-10-16T05:00:00Z and `CalculateShippingFee` is called with `ship_from_province` Hồ Chí Minh, province Hồ Chí Minh and items_subtotal 300000
- **THEN** `estimated_delivery_days` is 2 and `estimated_delivery_at` is 2026-10-18T05:00:00Z
- **VERIFIED BY**: `order` `internal/order` `TestShippingETAHoChiMinhTwoDays`

#### Scenario: Address and ETA: Hà Nội is delivered in 2 days
- **WHEN** the clock is 2026-10-16T05:00:00Z and `CalculateShippingFee` is called with `ship_from_province` Hà Nội, province Hà Nội and items_subtotal 300000
- **THEN** `estimated_delivery_days` is 2 and `estimated_delivery_at` is 2026-10-18T05:00:00Z
- **VERIFIED BY**: `order` `internal/order` `TestShippingETAHaNoiTwoDays`

#### Scenario: Address and ETA: Any other city is delivered in 4 days
- **WHEN** the clock is 2026-10-16T05:00:00Z and `CalculateShippingFee` is called with `ship_from_province` Hà Nội, province Đà Nẵng and items_subtotal 300000
- **THEN** `estimated_delivery_days` is 4 and `estimated_delivery_at` is 2026-10-20T05:00:00Z
- **VERIFIED BY**: `order` `internal/order` `TestShippingETAOtherCityFourDays`

#### Scenario: Address and ETA: The delivery date is a calendar date in Asia/Ho_Chi_Minh
- **WHEN** the clock is 2026-10-16T18:00:00Z (already 17/10 01:00 in Asia/Ho_Chi_Minh) and `CalculateShippingFee` is called with `ship_from_province` Hà Nội and province Đà Nẵng
- **THEN** `estimated_delivery_at` formatted in Asia/Ho_Chi_Minh is the date 21/10/2026
- **VERIFIED BY**: `order` `internal/order` `TestShippingETAIsHoChiMinhCalendarDate`

#### Scenario: Address and ETA: Free shipping does not change the delivery time
- **WHEN** `CalculateShippingFee` is called with `ship_from_province` Hà Nội, province Đà Nẵng and items_subtotal 600000
- **THEN** `shipping_fee` is 0, `is_free_shipping` is true and `estimated_delivery_days` is 4
- **VERIFIED BY**: `order` `internal/order` `TestShippingETAIndependentOfFreeShipping`

#### Scenario: Address and ETA: An empty city gets no delivery date
- **WHEN** `CalculateShippingFee` is called without a province, or with a number that is no province
- **THEN** `estimated_delivery_days` is 0 and `estimated_delivery_at` is unset
- **VERIFIED BY**: `order` `internal/rpc` `TestCalculateShippingFeeWithoutProvinceNoETA`

#### Scenario: Address and ETA: Fee amounts are unchanged
- **WHEN** `CalculateShippingFee` is called with `ship_from_province` Hà Nội and province Hà Nội and items_subtotal 200000, then province Đà Nẵng and items_subtotal 200000, then province Đà Nẵng and items_subtotal 500000
- **THEN** the shipping fees are 20000, 35000 and 0 and `is_free_shipping` is false, false and true
- **VERIFIED BY**: `order` `internal/order` `TestShippingFeeAmountsUnchanged` (new; includes the Đà Nẵng 500000 free-shipping case the existing `TestOrderService_CalculateShippingFee` lacks)

#### Scenario: Address and ETA: The delivery date is quoted through the gateway
- **WHEN** a signed-in buyer calls `CalculateShippingFee` through the gateway with `ship_from_province` Hà Nội, province Đà Nẵng and items_subtotal 300000
- **THEN** the response has `shipping_fee` 35000 and an `estimated_delivery_at` that is 4 calendar days after today in Asia/Ho_Chi_Minh
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_test.go` `TestCalculateShippingFeeETAOnTheWire`; `contexts/ordering/order/internal/order/order_test.go` `TestShippingFeeAmountsUnchanged`; `edge/gateway/internal/edge/order_test.go` `TestOrderForwarderCalculateShippingFee`

#### Scenario: Address and ETA: Every province has its fee
- **WHEN** the fee of a subtotal of 499999 is calculated for each of the 34 x 34 pairs of a sending province and a province of the data
- **THEN** the 34 pairs of one province cost 20000 with 2 days, the 376 other pairs inside one region cost 30000 with 3 days, and the remaining 746 cost 35000 with 4 days
- **VERIFIED BY**: `contexts/ordering/order/internal/order/province_fee_test.go` `TestShippingFeeOfEveryProvince`

#### Scenario: Address and ETA: The same region is delivered in 3 days
- **WHEN** the clock is 2026-10-16T05:00:00Z and `CalculateShippingFee` is called with `ship_from_province` Hà Nội, province Hải Phòng and items_subtotal 300000
- **THEN** the fee is 30000, `estimated_delivery_days` is 3 and `estimated_delivery_at` is 2026-10-19T05:00:00Z
- **VERIFIED BY**: `contexts/ordering/order/internal/order/province_fee_test.go` `TestShippingETASameRegionThreeDays`

#### Scenario: Address and ETA: An unknown sending province costs the highest fee
- **WHEN** `CalculateShippingFee` is called without `ship_from_province`, or with a number that is no province, for province Hà Nội and items_subtotal 200000
- **THEN** the call succeeds with a fee of 35000 and 4 days
- **VERIFIED BY**: `contexts/ordering/order/internal/order/province_fee_test.go` `TestShippingFeeWithoutAKnownOrigin`

### Requirement: CreateOrder resolves the shipping address fail closed

`OrderService.CreateOrder` SHALL resolve the shipping address from the calling buyer's own addresses (`AddressService.ListAddresses` with the forwarded principal) before reserving anything: the address whose id equals `address_id`, or the buyer's default address when `address_id` is empty. It SHALL fail with `FAILED_PRECONDITION` "address not found" when no such address exists, the buyer has none, or the resolved address has no known province or no ward code, and with `UNAVAILABLE` when the address service errors. In every failure case it SHALL NOT reserve stock, hold a voucher, create a saga or change the cart. The order SHALL store the resolved address as its delivery snapshot.

#### Scenario: Address and ETA: The picked address is the order's address
- **WHEN** a buyer with addresses A (default) and B calls `CreateOrder` with `address_id` = B's id
- **THEN** the placed order's shipping address id and street are B's
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderUsesPickedAddress`

#### Scenario: Address and ETA: An empty address id uses the default address
- **WHEN** a buyer with addresses A and B (B is the default) calls `CreateOrder` with an empty `address_id`
- **THEN** the placed order's shipping address id is B's
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderEmptyAddressIDUsesDefault`

#### Scenario: Address and ETA: An unknown address id is refused and nothing is reserved
- **WHEN** a buyer calls `CreateOrder` with an `address_id` that is not in the buyer's address list
- **THEN** the call fails `FAILED_PRECONDITION` with message "address not found", zero stock reservations exist and the cart still holds all its lines
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderUnknownAddressRefused`

#### Scenario: Address and ETA: A buyer without any address is refused
- **WHEN** a buyer with no saved address calls `CreateOrder` with an empty `address_id`
- **THEN** the call fails `FAILED_PRECONDITION` with message "address not found" and zero stock reservations exist
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderNoAddressRefused`

#### Scenario: Address and ETA: Without a default address an empty address id is refused
- **WHEN** a buyer whose addresses are all non-default calls `CreateOrder` with an empty `address_id`
- **THEN** the call fails `FAILED_PRECONDITION` with message "address not found" and zero stock reservations exist
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderNoDefaultAddressRefused`

#### Scenario: Address and ETA: An address with an empty city is refused
- **WHEN** a buyer whose only address is the default and has no province, or no ward code, calls `CreateOrder` with an empty `address_id`
- **THEN** the call fails `FAILED_PRECONDITION` with message "address not found", zero stock reservations exist, no order is placed and no shipping fee is charged
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderAddressWithoutUnitsRefused`

#### Scenario: Address and ETA: Another buyer's address id is refused
- **WHEN** buyer 1 calls `CreateOrder` with the `address_id` of an address owned by buyer 2
- **THEN** the call fails `FAILED_PRECONDITION` with the same message "address not found" as an unknown id and no order exists
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/address_test.go` `TestListAddressesReturnsOnlyTheCallersOwn`; `contexts/ordering/order/internal/rpc/address_test.go` `TestCreateOrderUnknownAddressRefused`

#### Scenario: Address and ETA: An identity outage never places an order
- **WHEN** a buyer calls `CreateOrder` while `ListAddresses` returns an error
- **THEN** the call fails `UNAVAILABLE`, zero stock reservations exist and the cart still holds all its lines
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderIdentityUnavailableRefused`

#### Scenario: Address and ETA: A missing address client refuses the order
- **WHEN** the order handler is built without an address client
- **THEN** the constructor returns an error that names the address client and no handler, so `order` never serves `CreateOrder` without one
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/errors_test.go` `TestNewOrderHandlerRefusesNilDependencies`

#### Scenario: Address and ETA: A non-user principal is refused before any identity call
- **WHEN** a service principal calls `CreateOrder`
- **THEN** the call fails `PERMISSION_DENIED` and `ListAddresses` is called 0 times
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderNonUserNoAddressLookup`

### Requirement: CreateOrder refuses an address changed since confirm

When `CreateOrderRequest.confirmed_address` is set, `CreateOrder` SHALL compare its `recipient_name`, `phone`, `street`, `province` and `ward_code` for exact equality with the resolved address and, when any differs, SHALL fail with `FAILED_PRECONDITION` "address changed" before reserving anything, and SHALL log the refusal with the address id only. When `confirmed_address` is unset it SHALL skip the comparison. It SHALL NOT compare `id`, `user_id`, `is_default` or the names of the units, and it SHALL NOT write recipient, phone or street to any log line.

#### Scenario: Address and ETA: An unchanged confirmed address places the order
- **WHEN** a buyer calls `CreateOrder` with `confirmed_address` equal to identity's copy of the address in the five delivery fields
- **THEN** the order is placed with that address as its shipping snapshot
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderConfirmedAddressMatches`

#### Scenario: Address and ETA: An address edited after confirm is refused
- **WHEN** a buyer calls `CreateOrder` with a `confirmed_address` whose province is Hà Nội while identity's copy has Đà Nẵng
- **THEN** the call fails `FAILED_PRECONDITION` with message "address changed", zero stock reservations exist and the cart still holds all its lines
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderEditedAddressRefused`

#### Scenario: Address and ETA: Each delivery field counts as a change
- **WHEN** a buyer calls `CreateOrder` five times, each with a `confirmed_address` that differs from identity's copy in exactly one of recipient_name, phone, street, province, ward_code
- **THEN** all five calls fail `FAILED_PRECONDITION` with message "address changed" and no order is placed
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderEachAddressFieldChangeRefused`

#### Scenario: Address and ETA: Metadata differences are not a change
- **WHEN** a buyer calls `CreateOrder` with a `confirmed_address` equal in the five delivery fields but with a different `is_default`, an empty `user_id` and other names of the units
- **THEN** the order is placed
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderConfirmedAddressIgnoresMetadata`

#### Scenario: Address and ETA: A request without a confirmed address is not compared
- **WHEN** a buyer calls `CreateOrder` without `confirmed_address`
- **THEN** the order is placed with identity's copy of the address
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderNoConfirmedAddressSkipsCompare`

#### Scenario: Address and ETA: Address details are never logged
- **WHEN** a buyer calls `CreateOrder` with a changed `confirmed_address` and the handler logs the refusal
- **THEN** the captured log output contains the address id and contains none of the recipient name, phone and street values
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderAddressRefusalLogsIDOnly`

#### Scenario: Address and ETA: An edited address is refused end to end and a retry succeeds
- **WHEN** a buyer confirms address X, edits X through `AddressService`, places the order with the old `confirmed_address`, then places it again with the refreshed address
- **THEN** the first call fails `FAILED_PRECONDITION` "address changed" with no order created, and the second creates the order with the edited address as its snapshot
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/address_test.go` `TestCreateOrderEditedAddressRefused`; `contexts/ordering/order/internal/rpc/address_test.go` `TestCreateOrderConfirmedAddressMatches`
