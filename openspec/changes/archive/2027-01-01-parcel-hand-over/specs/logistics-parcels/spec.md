## MODIFIED Requirements

### Requirement: A parcel comes from a shipped order

The service SHALL make one parcel to the buyer for each shipped order that carries the fields of a parcel.

#### Scenario: Logistics parcels: A shipped order makes a parcel
- **WHEN** an `OrderShipped` with shop, provinces, amounts and currency is read
- **THEN** a parcel to the buyer is made with the tracking code as its code
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/consumers_test.go` `TestAShippedOrderMakesAParcel`

#### Scenario: Logistics parcels: One parcel for each order
- **WHEN** the event arrives twice, or a second event names the same order
- **THEN** there is one parcel, one history row and one outbox row
- **VERIFIED BY**: `contexts/logistics/logistics/internal/store/store_test.go` `TestOneParcelPerOrder`

#### Scenario: Logistics parcels: An event without parcel fields is skipped
- **WHEN** an `OrderShipped` with none of the parcel fields, or another event, is read
- **THEN** no parcel is made and the record is acknowledged
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/consumers_test.go` `TestAnEventOfTodayIsSkipped`

#### Scenario: Logistics parcels: A half-filled event goes to the dead letters
- **WHEN** an `OrderShipped` has some parcel fields but lacks the shop, a province or the currency
- **THEN** no parcel is made and it is refused without retries
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/consumers_test.go` `TestAHalfFilledShippedEventIsDeadLettered`

#### Scenario: Logistics parcels: An unreadable event goes to the dead letters
- **WHEN** a record cannot be read or has no tracking code
- **THEN** it is refused without retries
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/consumers_test.go` `TestAnUnreadableShippedEventIsDeadLettered`

#### Scenario: Logistics parcels: The new parcel is announced
- **WHEN** the running service reads a shipped order
- **THEN** one `ParcelMoved` reaches `logistics.events`
- **VERIFIED BY**: `contexts/logistics/logistics/internal/app/app_test.go` `TestAShippedOrderBecomesAParcelThatIsAnnounced`

#### Scenario: Logistics parcels: The event of order makes a parcel
- **WHEN** the `OrderShipped` events that `order` produces, cash on delivery and paid online, are read
- **THEN** each makes a parcel to the buyer with the code, parties, provinces, amounts, currency and promised time of the event
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/order_contract_test.go` `TestOrderShippedOfOrderMakesAParcel`; `contexts/ordering/order/internal/events/order_shipped_contract_test.go` `TestTheHandOverMatchesTheGoldenFile`
