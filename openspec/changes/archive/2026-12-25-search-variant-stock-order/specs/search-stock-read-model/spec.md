## ADDED Requirements

### Requirement: Every variant keeps its newest stock

The read-model SHALL order the stock of each variant by the `occurred_at` of the events that carry that variant,
independently of the base stock, of the other variants and of the order of delivery. A `ListingStockChanged` or
`ListingChanged` that is not newer than the stored stock of a variant SHALL NOT change that stock or whether the variant
is in stock. A variant that the document does not hold SHALL NOT be created by a stock event.

#### Scenario: A late stock event of one variant is not lost behind another variant
- **GIVEN** a listing with variants V1 and V2 of stock 5 in the read-model
- **WHEN** a stock event of V2 with stock 3 is applied, and then an older stock event of V1 with stock 0
- **THEN** V1 has stock 0 and is not in stock, V2 has stock 3, and the base stock is that of the newer event
- **VERIFIED BY**: `contexts/catalog/search/internal/index/event_order_property_integration_test.go` `TestIT_Stock_LateEventNeverLosesOrRollsBackAVariantStock`, `contexts/catalog/search/internal/index/event_order_property_integration_test.go` `TestIT_Property_ReorderedEventsEndAtTheNewestStockOfEveryVariant`

#### Scenario: A late listing update does not roll back the stock of a variant
- **GIVEN** a listing whose variant V1 has stock 0 after a stock event
- **WHEN** an older ListingChanged with a new title and stock 5 for V1 is applied
- **THEN** the listing has the new title, and V1 still has stock 0 and is not in stock
- **VERIFIED BY**: `contexts/catalog/search/internal/index/event_order_property_integration_test.go` `TestIT_Stock_LateEventNeverLosesOrRollsBackAVariantStock`
