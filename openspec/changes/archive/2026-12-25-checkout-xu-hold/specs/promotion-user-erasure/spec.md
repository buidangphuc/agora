## ADDED Requirements

### Requirement: The holds of an erased user lose the user

On `UserErased` `promotion` SHALL empty `user_id` in the xu holds of the user and delete their lots in the erasure transaction. A later release of such a hold SHALL be answered as done, return 0 xu and create no account.

#### Scenario: PRO-22 A late release after the erasure books nothing
- **WHEN** a user with a bound hold is erased and the hold is released afterwards
- **THEN** the release answers success with 0 xu, the hold is closed without a user id, and no account, lot or entry exists
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_hold_pg_test.go` `TestAReleaseAfterTheErasureBooksNothing`
