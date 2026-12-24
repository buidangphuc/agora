## ADDED Requirements

### Requirement: A flash price that cannot be confirmed fails the checkout closed

When `GetActiveFlashSale` returns an error during the checkout pre-check, the line SHALL be decided without the campaign. A line whose cart unit_price is above the regular price SHALL count as a price change (refusal "price changed", re-priced to the regular price). A line whose cart unit_price equals the regular price SHALL proceed at the regular price. A line whose cart unit_price is below the regular price SHALL fail the whole checkout with `UNAVAILABLE`, hold nothing and leave the cart unchanged. When a `ReserveFlashSaleStock` call fails with a transport error, the checkout SHALL fail with `UNAVAILABLE` and release every hold of the attempt.

#### Scenario: Advertised price: Promotion outage blocks a flash-priced line
- **WHEN** a buyer checks out a line whose cart price is below the regular price while `GetActiveFlashSale` returns an error
- **THEN** CreateOrder returns `UNAVAILABLE`, no reservation exists and the cart line unit_price is unchanged
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutPromotionDownFlashLineUnavailable`

#### Scenario: Advertised price: Promotion outage does not block a regular-priced line
- **WHEN** a buyer checks out a line priced at its regular price while `GetActiveFlashSale` returns an error
- **THEN** the order is created at the regular price
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutPromotionDownRegularLineProceeds`

#### Scenario: Advertised price: Cart price above regular is a price change even when promotion is down
- **WHEN** a buyer checks out a line priced above the listing's current regular price while `GetActiveFlashSale` returns an error
- **THEN** CreateOrder returns `FAILED_PRECONDITION` "price changed" and the cart line unit_price equals the regular price
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutPromotionDownCartAboveRegularPriceChanged`

#### Scenario: Advertised price: Hold transport error releases the attempt
- **WHEN** a checkout of two flash-priced lines gets a transport error on the second `ReserveFlashSaleStock`
- **THEN** CreateOrder returns `UNAVAILABLE`, the first flash hold is released, the domain reservations are released and no order exists
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutFlashHoldTransportErrorUnavailable`

#### Scenario: Advertised price: Checkout maps promotion unavailable to UNAVAILABLE
- **WHEN** the service returns `ErrPromotionUnavailable`
- **THEN** the CreateOrder handler returns code `Unavailable`
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderPromotionUnavailableUnavailable`

## REMOVED Requirements

### Requirement: Checkout fails closed when the flash price cannot be confirmed
**Reason**: `order` does not start without a promotion client (`order-service-runtime`), so the scenario of a checkout without one is gone.
**Migration**: Replaced by "A flash price that cannot be confirmed fails the checkout closed".
