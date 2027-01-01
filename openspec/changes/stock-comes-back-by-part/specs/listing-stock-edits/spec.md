## MODIFIED Requirements

### Requirement: Reserved units always fit when they come back

A positive stock change of a listing or of a variant SHALL be refused with `INVALID_ARGUMENT` when the new stock plus the units of its reservations that are not released, active or committed, and have not come back yet, would be above 2147483647. The check SHALL run after the update holds the row of the listing, so a reservation that commits first is counted. A release, a return of units or a sweep SHALL therefore never fail because the stock is too high.

#### Scenario: A restock that leaves no room for reserved units is refused
- **GIVEN** a listing or a variant with stock 10 and a reservation of 4 (stock 6), active or committed
- **WHEN** the owner sends a delta of 2147483638, and then one of 2147483637
- **THEN** the first call fails `INVALID_ARGUMENT` and changes nothing, the second succeeds, and the release or the sweep of the reservation then makes the stock 2147483647
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/restock_reserved_pg_test.go` `TestARestockLeavesRoomForTheUnitsThatCanComeBack_Postgres`

#### Scenario: A restock that waits for a reserve counts its units
- **WHEN** a restock starts while a reservation of the same listing is not committed yet, and only the units of that reservation make it too high
- **THEN** the restock fails `INVALID_ARGUMENT` after the reservation commits, and the units can be released
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/restock_reserved_pg_test.go` `TestARestockDuringAReserveCountsTheReservedUnits_Postgres`

#### Scenario: Stock return: A unit that is back is not counted twice

- **WHEN** 2 of 4 units of a committed reservation came back and the owner raises the stock to 2147483647 less 2, and then by 1 more
- **THEN** the first succeeds, the second fails `INVALID_ARGUMENT`, and the other 2 units can still come back
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/restock_reserved_pg_test.go` `TestAUnitThatIsBackIsNotCountedTwice_Postgres`
