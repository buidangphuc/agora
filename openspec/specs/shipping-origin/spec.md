# shipping-origin Specification

## Purpose
From which province a product is sent, what the parcel of each shop costs and how long it takes, and what the order keeps of it.

## Requirements

### Requirement: Every province belongs to one region

`contracts/admin-units/units.json` SHALL name the region of each of the 34 provinces, one of `north`, `central` and `south`: `north` for the codes 01, 04, 08, 11, 12, 14, 15, 19, 20, 22, 24, 25, 31, 33 and 37; `central` for 38, 40, 42, 44, 46, 48, 51, 52, 56, 66 and 68; `south` for 75, 79, 80, 82, 86, 91, 92 and 96. The Go package SHALL refuse data with a missing or unknown region.

#### Scenario: Shipping origin: the 34 provinces are split 15, 11 and 8
- **WHEN** the regions of the provinces of `units.json` are read
- **THEN** `north` has the 15 codes, `central` the 11 codes and `south` the 8 codes of the requirement, and no province is without a region
- **VERIFIED BY**: `tools/asdlc/tests/test_admin_units.py` `test_every_province_has_its_region`; `contracts/admin-units/units_test.go` `TestRegionOfEveryProvince`

#### Scenario: Shipping origin: data without a region is refused
- **WHEN** the Go package reads units data in which one province has no region, or the region `west`
- **THEN** it returns an error that names the code of that province
- **VERIFIED BY**: `contracts/admin-units/units_test.go` `TestDataWithoutAKnownRegionIsRefused`

### Requirement: A listing names the sending province of its shop

`listing` SHALL fill `Listing.ship_from_province` in every response that carries a `Listing`, from its copy of the shop of the listing at the time of the read. It SHALL leave the field `PROVINCE_UNSPECIFIED` when it has no copy of that shop, SHALL ignore the field on writes, and SHALL NOT set it in `ListingChanged`.

#### Scenario: Shipping origin: a listing shows the province of its shop
- **WHEN** a listing of a shop in Đà Nẵng is read with `GetListing` and in a list
- **THEN** both responses have `ship_from_province` `PROVINCE_DA_NANG`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/ship_from_pg_test.go` `TestAListingNamesTheProvinceOfItsShop`

#### Scenario: Shipping origin: a shop that moves changes its listings at once
- **WHEN** the copy of the shop goes from Đà Nẵng to Hà Nội and the listing is read again
- **THEN** `ship_from_province` is `PROVINCE_HA_NOI` and no `ListingChanged` was needed for it
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/ship_from_pg_test.go` `TestAMovedShopMovesItsListings`

#### Scenario: Shipping origin: a seller cannot choose the province
- **WHEN** the seller of a shop in Đà Nẵng creates and updates a listing with `ship_from_province` `PROVINCE_HA_NOI`
- **THEN** both responses have `PROVINCE_DA_NANG`, and the `ListingChanged` events have no sending province
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/ship_from_pg_test.go` `TestASentProvinceIsIgnored`

#### Scenario: Shipping origin: a listing without a shop copy has no province
- **WHEN** a listing is read whose shop has no copy in `listing`
- **THEN** the read succeeds and `ship_from_province` is `PROVINCE_UNSPECIFIED`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/ship_from_pg_test.go` `TestAListingWithoutAShopCopyHasNoProvince`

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

### Requirement: The order keeps the sending province and the promised day

`order` SHALL store with each new order the sending province used for its fee and the delivery time quoted when it was placed, and SHALL return them as `Order.ship_from_province`, `Order.ship_from_name` and `Order.estimated_delivery_at` wherever it returns an `Order`. They SHALL NOT change after the order is placed. An order placed before this change SHALL return them unset.

#### Scenario: Shipping origin: a placed order keeps its province and day
- **WHEN** a buyer in Hải Phòng places an order at a shop in Hà Nội at 2026-10-16T05:00:00Z and reads it after the shop moved to Đà Nẵng
- **THEN** the order has `PROVINCE_HA_NOI`, the name "Hà Nội", a fee of 30000 and `estimated_delivery_at` 2026-10-19T05:00:00Z
- **VERIFIED BY**: `contexts/ordering/order/internal/store/ship_from_pg_test.go` `TestAnOrderKeepsItsOriginAndPromisedDay`; `contexts/ordering/order/internal/rpc/ship_from_test.go` `TestAnOrderReturnsItsOriginAndPromisedDay`

#### Scenario: Shipping origin: an older order has no province and no day
- **WHEN** an order from before migration `0005` is read
- **THEN** the read succeeds, `ship_from_province` is `PROVINCE_UNSPECIFIED`, `ship_from_name` is empty and `estimated_delivery_at` is unset
- **VERIFIED BY**: `contexts/ordering/order/internal/store/ship_from_pg_test.go` `TestAnOlderOrderHasNoOrigin`

### Requirement: The order pages show the sending province and the promised day

The order detail pages of the buyer, the seller and the admin SHALL show "Gửi từ" with the name of the sending province and "Dự kiến giao" with the promised day as a date in Asia/Ho_Chi_Minh. Each line SHALL be left out when its value is missing. For a cancelled order the pages SHALL NOT show the promised day.

#### Scenario: Shipping origin: the three order pages show both lines
- **WHEN** the buyer, the seller and a member of staff with `order.view` open an order sent from Hà Nội and promised for 19/10/2026
- **THEN** each page shows "Gửi từ" with "Hà Nội" and "Dự kiến giao" with "19/10/2026"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.shipFrom.test.tsx` `shows the sending province and the promised day`; `apps/seller/src/features/seller/OrderDetailView.shipFrom.test.tsx` `shows the sending province and the promised day`; `apps/admin/src/features/orders/OrderDetailView.shipFrom.test.tsx` `shows the sending province and the promised day`; `e2e/tests/e2e/features/order/shipping_from_shop.feature` `The order pages name the sending province and the promised day`

#### Scenario: Shipping origin: an older or cancelled order leaves lines out
- **WHEN** an order without a sending province and a promised day is opened, and then a cancelled order that has both
- **THEN** the first page has neither line, and the second has "Gửi từ" and no "Dự kiến giao"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.shipFrom.test.tsx` `leaves out what is missing or no longer promised`; `apps/seller/src/features/seller/OrderDetailView.shipFrom.test.tsx` `leaves out what is missing or no longer promised`; `apps/admin/src/features/orders/OrderDetailView.shipFrom.test.tsx` `leaves out what is missing or no longer promised`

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
