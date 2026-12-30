## MODIFIED Requirements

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
