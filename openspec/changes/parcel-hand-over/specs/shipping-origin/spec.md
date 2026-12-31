## MODIFIED Requirements

### Requirement: Checkout charges each shop from its own province

`PreviewCheckout` and `CreateOrder` SHALL compute the fee and the delivery time of each shop from the sending province of its listings, read in the same checkout, and the province of the delivery address. They SHALL NOT take a sending province from the request or from the stored cart line. A shop without a known province SHALL cost 35000 with 4 days in a preview; no order is placed for it. The preview and the orders placed from the same cart SHALL have the same fee per shop.

#### Scenario: Shipping origin: two shops in two provinces cost two fees
- **WHEN** a buyer in Đà Nẵng previews and then places a cart with a line of 100000 from a shop in Đà Nẵng and a line of 100000 from a shop in Hà Nội
- **THEN** the preview and the orders have a fee of 20000 for the first shop and 35000 for the second, and the total of the preview equals the sum of the two orders
- **VERIFIED BY**: `contexts/ordering/order/internal/order/ship_from_test.go` `TestTwoShopsAreChargedFromTheirProvinces`; `e2e/tests/e2e/features/order/shipping_from_shop.feature` `Two shops in two provinces cost two fees`

#### Scenario: Shipping origin: the free limit counts per shop
- **WHEN** the shop in Hà Nội has 500000 in the cart and the shop in Đà Nẵng 499999, and the buyer lives in Đà Nẵng
- **THEN** the fees are 0 and 20000
- **VERIFIED BY**: `contexts/ordering/order/internal/order/ship_from_test.go` `TestTheFreeLimitCountsPerShop`

#### Scenario: Shipping origin: an unknown sending province costs the highest fee
- **WHEN** `listing` returns the listing of the cart without a sending province
- **THEN** the preview shows a fee of 35000 and placing the order is refused with `SHIP_FROM_UNKNOWN`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/ship_from_test.go` `TestAnUnknownOriginCostsTheHighestFee`

#### Scenario: Shipping origin: a shop that moved after the preview is refused
- **WHEN** the buyer previews, the shop moves to another region, and the buyer places the order with the total of the preview as `expected_total_amount`
- **THEN** the call fails `FAILED_PRECONDITION`, no order is placed and no stock stays reserved
- **VERIFIED BY**: `contexts/ordering/order/internal/order/ship_from_test.go` `TestAMovedShopRefusesTheOldTotal`

## ADDED Requirements

### Requirement: A hand-over always knows shop and province

`CreateOrder` SHALL refuse with `FAILED_PRECONDITION` / `SHIP_FROM_UNKNOWN`, before anything is held, a cart with a line whose listing names no shop or no sending province; `PreviewCheckout` SHALL still quote it. A hand-over SHALL send an `OrderShipped` with shop and sending province: a value that the order lacks SHALL be read once from the listing of its first line, before the transaction and without changing the order. When the listing is not found, a value is still missing or the delivery address has no province, the hand-over SHALL fail with `SHIP_FROM_UNKNOWN` and write nothing. Any other failure of `listing` SHALL keep its own status.

#### Scenario: Shipping origin: a missing origin is read once from the listing
- **WHEN** staff ship an order without shop or sending province
- **THEN** the listing is read once as the service, the event holds both values and the order row is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestTheOriginIsReadOnceFromListing`

#### Scenario: Shipping origin: an unknown origin refuses the hand-over
- **WHEN** the listing is not found or lacks a value, or the delivery address has no province
- **THEN** the call fails with `SHIP_FROM_UNKNOWN` and nothing is written
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestAnUnknownOriginIsRefused`

#### Scenario: Shipping origin: a listing outage is not an unknown origin
- **WHEN** `listing` is unavailable during the hand-over
- **THEN** the call fails with the status of the outage
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestAListingOutageIsNotAnUnknownOrigin`

#### Scenario: Shipping origin: a cancelled order keeps its refusal
- **WHEN** a cancelled order without shop or province is shipped
- **THEN** the call fails with `ORDER_STATUS_NOT_ALLOWED` and no listing is read
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestACancelledOrderKeepsItsRefusal`

#### Scenario: Shipping origin: checkout refuses a cart without an origin
- **WHEN** the listing of a cart line names no shop or no sending province
- **THEN** no order is placed, nothing is reserved or held, and the same idempotency key works once the listing is complete
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestCheckoutRefusesACartWithoutAnOrigin`

#### Scenario: Shipping origin: a preview without an origin still answers
- **WHEN** the buyer previews the same cart
- **THEN** the preview gives its quote
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestAPreviewWithoutAnOriginStillAnswers`
