## MODIFIED Requirements

### Requirement: PDP shipping row shows real figures and no invented text

The PDP SHALL render one "Vận chuyển" row stating the free-shipping threshold of 500.000đ. For a signed-in buyer with a default address the row SHALL also state the below-threshold fee returned by `CalculateShippingFee` for the sending province of the listing and the province of that address; for an anonymous visitor, a buyer without a default address, or when the server call fails, it SHALL state the range 20.000đ to 35.000đ. When the listing has a sending province the row SHALL name it as "Gửi từ", for every visitor; without one it SHALL leave that text out. The PDP SHALL NOT render "Miễn phí vận chuyển cho đơn hàng từ 0Đ", "SPX Express (1-2 ngày)" or "Bảo hiểm thiết bị và bảo vệ người mua", and those texts SHALL be members of `FABRICATED_PDP_TEXT`.

#### Scenario: Advertised price: PDP shows the buyer's city fee
- **WHEN** a signed-in buyer whose default address is in Hà Nội opens a PDP and the server returns `shipping_fee = 20000` for `ship_from_province` `PROVINCE_HA_NOI`, `province` `PROVINCE_HA_NOI` and a subtotal of 0
- **THEN** the shipping row contains "500.000" and "Hà Nội" and "20.000" and does not contain "35.000"
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShippingInfo.test.tsx` `shows the fee of the province of the default address`

#### Scenario: Advertised price: anonymous visitor sees the threshold and the range
- **WHEN** an anonymous visitor opens a PDP
- **THEN** the shipping row contains "500.000", "20.000" and "35.000" and no `CalculateShippingFee` call is made
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShippingInfo.test.tsx` `anonymous gets the range without a server call`

#### Scenario: Advertised price: no default address falls back to the range
- **WHEN** a signed-in buyer with no saved address opens a PDP
- **THEN** the shipping row shows the range 20.000đ to 35.000đ and no `CalculateShippingFee` call is made
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShippingInfo.test.tsx` `no default address shows the range`

#### Scenario: Advertised price: a failed fee call degrades to the range
- **WHEN** `CalculateShippingFee` fails with an error for a signed-in buyer with a default address
- **THEN** the PDP still renders with status 200, the shipping row shows the range, and no fabricated fee is shown
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShippingInfo.test.tsx` `server failure shows the range`

#### Scenario: Advertised price: removed shipping and insurance texts are never rendered
- **WHEN** any PDP is rendered for a listing with no data behind shipping provider or insurance
- **THEN** none of "Miễn phí vận chuyển cho đơn hàng từ 0Đ", "SPX Express (1-2 ngày)" and "Bảo hiểm thiết bị và bảo vệ người mua" appears, and all three are in `FABRICATED_PDP_TEXT`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `shows no invented numbers for a listing with no reviews and no sale`

#### Scenario: Advertised price: PDP never exposes another buyer's city
- **WHEN** two different signed-in buyers with default addresses in Hà Nội and Đà Nẵng open the same PDP
- **THEN** each page names only that buyer's own province, and an anonymous request names no province
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/advertised_price_ui.feature` `Advertised price: PDP never exposes another buyer's city`

#### Scenario: Advertised price: displayed shipping figures match the server rule
- **WHEN** the real `CalculateShippingFee` is called with subtotal 500000, with subtotal 499999 for "Hà Nội" and for "Cần Thơ", and with subtotal 0 for "Hà Nội" (the subtotal the PDP sends)
- **THEN** it returns free at 500000, a fee of 20000 for "Hà Nội" at 499999 and at 0, and 35000 for "Cần Thơ" at 499999, equal to `FREE_SHIPPING_THRESHOLD` and `SHIPPING_FEE_RANGE` in the PDP copy
- **VERIFIED BY**: `contexts/ordering/order/internal/order/order_test.go` `TestShippingFeeAmountsUnchanged`

### Requirement: The gateway routes the shipping fee quote

`gateway` SHALL forward `OrderService.CalculateShippingFee` to `order` as a read call with the caller's forwarded principal, the same way it forwards the other order reads, and SHALL return `order`'s response unchanged (Clarifications Round 2).

#### Scenario: Advertised price: the gateway forwards the shipping fee quote
- **GIVEN** `gateway` with an order client that answers `CalculateShippingFee(province Hà Nội, items_subtotal 350000)` with fee 20000, is_free false
- **WHEN** a caller sends that request to the gateway's `OrderService/CalculateShippingFee`
- **THEN** the gateway returns fee 20000 and is_free false, the order client received exactly that province and subtotal, and the call is not answered 501 Unimplemented
- **VERIFIED BY**: `edge/gateway/internal/edge/order_test.go` TestOrderForwarderCalculateShippingFee

#### Scenario: Advertised price: an order-service error on the fee quote is passed through
- **GIVEN** `gateway` with an order client whose `CalculateShippingFee` fails with gRPC `UNAVAILABLE`
- **WHEN** a caller requests a shipping fee quote
- **THEN** the gateway answers with the mapped connect error `unavailable` and no fee
- **VERIFIED BY**: `edge/gateway/internal/edge/order_test.go` TestOrderForwarderCalculateShippingFeeError

#### Scenario: Advertised price: the fee quote needs no buyer scope
- **GIVEN** `gateway` with an order client that answers a fee quote
- **WHEN** an anonymous caller (no token) requests `CalculateShippingFee(province Cần Thơ, items_subtotal 100000)`
- **THEN** the gateway forwards it with the anonymous principal and returns the quote, not 401 or 403, because the quote holds only the published shipping rule and no personal data
- **VERIFIED BY**: `edge/gateway/internal/edge/order_test.go` TestOrderForwarderCalculateShippingFeeAnonymous

#### Scenario: Advertised price: the row names the sending province
- **WHEN** an anonymous visitor opens the PDP of a listing sent from Đà Nẵng, and then of a listing without a sending province
- **THEN** the first shipping row contains "Gửi từ Đà Nẵng" and the range, and the second contains the range and no "Gửi từ"
- **VERIFIED BY**: `apps/buyer/src/features/listing/ShippingInfo.test.tsx` `names the sending province for every visitor`
