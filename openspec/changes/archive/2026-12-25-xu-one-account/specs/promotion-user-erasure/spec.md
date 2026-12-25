## ADDED Requirements

### Requirement: The erasure deletes the xu account

On `UserErased` `promotion` SHALL delete the xu account, lots and entries of the user in the erasure transaction. A check-in with a token that is still valid SHALL get `NOT_FOUND` with `user not found`, and a released reward that arrives later SHALL count as handled; neither SHALL create an account.

#### Scenario: PRO-20 Nothing brings an erased xu account back
- **WHEN** a user with a check-in and a reward is erased, and then a new reward event and a check-in of that user arrive
- **THEN** no account, lot or entry of the user exists, the event is not dead-lettered and the check-in answers `NOT_FOUND`
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/xu_reward_test.go` `TestNothingBringsAnErasedXuAccountBack`

#### Scenario: PRO-21 The accounts of other users stay
- **WHEN** a user is erased while another user has xu
- **THEN** the balance and the entries of the other user are unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/xu_reward_test.go` `TestNothingBringsAnErasedXuAccountBack`
