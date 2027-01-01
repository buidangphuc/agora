## MODIFIED Requirements

### Requirement: Only a service reads reservations

`ListingService.BatchGetReservations` SHALL answer only a service principal with scope `listing.write`, for 1 to 200 ids, and SHALL name for each reservation its status, its quantity and the units that came back.

#### Scenario: Stock reconciliation: Reservations are read by id
- **WHEN** `order` asks for an active, a committed, a released and an unknown reservation
- **THEN** it gets the first three with their status and quantity
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/batch_get_reservations_test.go` `TestReservationsAreReadByID`

#### Scenario: Stock reconciliation: Everybody else is refused
- **WHEN** a visitor, a seller and a service without the scope ask, and a service with it asks for no id and for 201 ids
- **THEN** they get `UNAUTHENTICATED`, `PERMISSION_DENIED`, `PERMISSION_DENIED` and twice `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/batch_get_reservations_test.go` `TestOnlyAServiceReadsReservations`

#### Scenario: Stock reconciliation: The units that came back are named

- **WHEN** 2 units of one committed reservation came back under two keys and none of another, and `order` asks for both
- **THEN** the first has the quantity 3 and 2 returned units, the second no returned unit
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/batch_get_reservations_test.go` `TestReservationsNameTheUnitsThatCameBack`
