## ADDED Requirements

### Requirement: The deletion of a voucher never loses a reservation

The foreign key of `voucher_reservations.voucher_id` SHALL be `ON DELETE RESTRICT`. A deletion SHALL lock the voucher row before it looks for reservations, and a new reservation SHALL lock the same row before it is stored. A reservation that comes after an archive SHALL be refused as `VOUCHER_REFUSAL_INACTIVE`, and one that comes after a deletion as `VOUCHER_REFUSAL_CODE_NOT_FOUND`.

#### Scenario: Voucher delete: A used voucher cannot be removed from the table
- **WHEN** a statement deletes a voucher row that a reservation points to
- **THEN** the database refuses it and the reservation stays
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_delete_pg_test.go` `TestAReservationKeepsItsVoucherRow`

#### Scenario: Voucher delete: The archive keeps the reservations and drops the saves
- **WHEN** a voucher with a committed and a released reservation and two saves is deleted through the store
- **THEN** it has `archived_at`, both reservations are unchanged, and the saves are gone
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_delete_pg_test.go` `TestTheArchiveKeepsReservationsAndDropsSaves`

#### Scenario: Voucher delete: A reservation and a deletion at the same time
- **WHEN** a reservation and a deletion of the same voucher run at the same time, many times, for a voucher with and without a quota
- **THEN** each time either the reservation is stored and the voucher is archived, or the voucher is gone and the reservation is refused
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_delete_pg_test.go` `TestAReservationAndADeletionNeverMissEachOther`

#### Scenario: Voucher delete: A late reservation is a refusal, not an error
- **WHEN** the voucher is archived or removed between the check of a reservation and its insert
- **THEN** the caller gets `valid` false with `INACTIVE` or `CODE_NOT_FOUND`
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_delete_test.go` `TestAReservationThatLosesTheRaceIsRefused`
