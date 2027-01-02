## MODIFIED Requirements

### Requirement: PDP shipping row shows real figures and no invented text

The PDP SHALL render one "Vận chuyển" row stating the free-shipping threshold that `CalculateShippingFee` answers. For a signed-in buyer with a default address the row SHALL also state the below-threshold fee returned by `CalculateShippingFee` for the sending province of the listing and the province of that address; for an anonymous visitor or a buyer without a default address it SHALL state the fee range that `CalculateShippingFee` answers, and when the call fails it SHALL name no amount. When the listing has a sending province the row SHALL name it as "Gửi từ", for every visitor; without one it SHALL leave that text out. The PDP SHALL NOT render "Miễn phí vận chuyển cho đơn hàng từ 0Đ", "(1-2 ngày)" or "Bảo hiểm thiết bị và bảo vệ người mua", and those texts SHALL be members of `FABRICATED_PDP_TEXT`.

#### Scenario: Advertised price: PDP shows the buyer's city fee
- **WHEN** a signed-in buyer whose default address is in Hà Nội opens a PDP and the server returns `shipping_fee = 20000` for `ship_from_province` `PROVINCE_HA_NOI`, `province` `PROVINCE_HA_NOI` and a subtotal of 0
- **THEN** the shipping row contains "500.000" and "Hà Nội" and "20.000" and does not contain "35.000"
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShippingInfo.test.tsx` `shows the fee of the province of the default address`

#### Scenario: Advertised price: anonymous visitor sees the threshold and the range
- **WHEN** an anonymous visitor opens a PDP
- **THEN** the shipping row contains "500.000", "20.000" and "35.000" and the only `CalculateShippingFee` call names no province
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShippingInfo.test.tsx` `anonymous gets the range without reading addresses`

#### Scenario: Advertised price: no default address falls back to the range
- **WHEN** a signed-in buyer with no saved address opens a PDP
- **THEN** the shipping row shows the range 20.000đ to 35.000đ and the only `CalculateShippingFee` call names no province
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShippingInfo.test.tsx` `no default address shows the range`

#### Scenario: Advertised price: a failed fee call degrades to the range
- **WHEN** `CalculateShippingFee` fails with an error for a signed-in buyer with a default address
- **THEN** the PDP still renders with status 200 and the shipping row names no amount
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShippingInfo.test.tsx` `server failure names no amount`

#### Scenario: Advertised price: removed shipping and insurance texts are never rendered
- **WHEN** any PDP is rendered for a listing with no data behind shipping provider or insurance
- **THEN** none of "Miễn phí vận chuyển cho đơn hàng từ 0Đ", "(1-2 ngày)" and "Bảo hiểm thiết bị và bảo vệ người mua" appears, and all three are in `FABRICATED_PDP_TEXT`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `shows no invented numbers for a listing with no reviews and no sale`

#### Scenario: Advertised price: PDP never exposes another buyer's city
- **WHEN** two different signed-in buyers with default addresses in Hà Nội and Đà Nẵng open the same PDP
- **THEN** each page names only that buyer's own province, and an anonymous request names no province
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/advertised_price_ui.feature` `Advertised price: PDP never exposes another buyer's city`

#### Scenario: Advertised price: displayed shipping figures match the server rule
- **WHEN** the real `CalculateShippingFee` is called with subtotal 500000, with subtotal 499999 for "Hà Nội" and for "Cần Thơ", and with subtotal 0 for "Hà Nội" (the subtotal the PDP sends)
- **THEN** it returns free at 500000, a fee of 20000 for "Hà Nội" at 499999 and at 0, and 35000 for "Cần Thơ" at 499999, and the PDP shows the `min_fee`, `max_fee` and `free_shipping_from` of the answer
- **VERIFIED BY**: `contexts/ordering/order/internal/order/order_test.go` `TestShippingFeeAmountsUnchanged`
