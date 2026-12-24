## ADDED Requirements

### Requirement: No session starts after the erasure

The session insert of `Login` and `RedeemHandoffCode` SHALL read the status of the user under the row lock (`FOR SHARE`) and SHALL insert nothing when it is `deleted`. The caller SHALL get the answer for an unknown username or an unknown code, and `Login` SHALL NOT record the attempt in the login history.

#### Scenario: A login that overlaps the erasure gets no session
- **WHEN** an erasure commits between the password check of a `Login` and its session insert
- **THEN** the login fails with the same code and message as an unknown username, no session or token is issued and no login history is recorded
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_erased_race_test.go` `TestLoginToAnAccountErasedMeanwhileFailsLikeUnknownAndRecordsNothing`, `contexts/identity/identity/internal/store/session_erased_user_pg_test.go` `TestNoSessionIsCreatedForAnErasedUser_Postgres`

#### Scenario: A hand-off redeem that overlaps the erasure gets no session
- **WHEN** an erasure commits between the account check of a `RedeemHandoffCode` and its session insert
- **THEN** the call fails with the same code and message as an unknown code and no session or token is issued
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_erased_race_test.go` `TestRedeemForAnAccountErasedMeanwhileIsRefused`
