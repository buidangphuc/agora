## ADDED Requirements

### Requirement: The flash holds of an erased user lose the buyer

On `UserErased` `promotion` SHALL empty `buyer_id` in the flash holds of the user in the erasure transaction and keep the holds, because they carry the sold stock. A later reserve for that user SHALL be refused and store nothing.

#### Scenario: PRO-23 Flash holds lose the erased buyer
- **WHEN** a user with a committed and a live flash hold is erased
- **THEN** both holds have an empty `buyer_id` and the same units and status, and the holds of another user are unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/flash_buyer_limit_test.go` `TestErasureEmptiesTheBuyerOfFlashHolds`

#### Scenario: PRO-24 A late reserve for an erased user stores nothing
- **WHEN** a reserve for an erased user arrives after the erasure
- **THEN** it is refused as an erased user and no hold exists
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/flash_buyer_limit_test.go` `TestALateReserveForAnErasedUserStoresNothing`
