## ADDED Requirements

### Requirement: Checkout decides a refused hold by the typed refusal

`order` SHALL decide a refused flash hold by `refusal` and SHALL NOT read `reason`.

#### Scenario: Flash refusal: Checkout reads the refusal and not the text
- **WHEN** the reserve is refused with `refusal` BUYER_LIMIT, or with PRICE_CHANGED and the text `buyer_limit`
- **THEN** the first is refused as the limit per buyer and the second as a changed price
- **VERIFIED BY**: `contexts/ordering/order/internal/order/flash_refusal_test.go` `TestTheHoldRefusalIsDecidedByTheContractValue`
