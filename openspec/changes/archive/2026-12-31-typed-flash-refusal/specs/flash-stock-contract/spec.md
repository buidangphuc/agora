## ADDED Requirements

### Requirement: A refused reserve names a typed refusal

`ReserveFlashSaleStockResponse.refusal` SHALL be set exactly when `reserved` is false, to the value whose text is `reason`.

#### Scenario: Flash refusal: A refused reserve carries the value of the contract
- **WHEN** a reserve is refused because the campaign is unknown, the price differs or the stock is short
- **THEN** the response has `refusal` NOT_ACTIVE, PRICE_CHANGED or INSUFFICIENT_STOCK
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/flashsale_refusal_test.go` `TestAReserveRefusalCarriesTheContractValue`
