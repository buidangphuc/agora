## ADDED Requirements

### Requirement: The erasure deletes the saved vouchers

On `UserErased` `promotion` SHALL delete the voucher saves of the user in the erasure transaction. A save with a token that is still valid SHALL get `NOT_FOUND` with `user not found` and store nothing. The saved vouchers themselves and the saves of other users SHALL stay.

#### Scenario: PRO-23 The saves of an erased user are gone
- **WHEN** two users save the same voucher, one of them is erased, and that user saves the voucher again
- **THEN** the late save is refused, only the save of the other user exists, and the voucher is unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_save_pg_test.go` `TestTheErasureDeletesTheSaves`
