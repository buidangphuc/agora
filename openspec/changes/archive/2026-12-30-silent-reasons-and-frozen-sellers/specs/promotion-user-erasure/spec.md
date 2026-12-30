## ADDED Requirements

### Requirement: The account status of an erased user is deleted

On `UserErased` `promotion` SHALL delete the row of the user in `promotion_account_status` in the erasure transaction. WHEN a `UserStatusChanged` of an erased user is consumed later, THE SYSTEM SHALL store nothing.

#### Scenario: Account status: Nothing is left after the erasure
- **WHEN** a banned user is erased and another status event of the user arrives afterwards
- **THEN** `promotion_account_status` has no row of the user and the row of another user is unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/account_status_pg_test.go` `TestTheAccountStatusOfAnErasedUserIsGone`

#### Scenario: Account status: A failed erasure keeps the row
- **WHEN** the erasure of a banned user fails after the row was deleted
- **THEN** the row is still there and the ads of the user are still not served
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/account_status_pg_test.go` `TestAFailedErasureKeepsTheAccountStatus`
