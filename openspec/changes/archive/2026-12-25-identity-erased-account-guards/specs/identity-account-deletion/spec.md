## ADDED Requirements

### Requirement: No session starts after the erasure

The session insert of `Login` and `RedeemHandoffCode` SHALL read the status of the user under the row lock (`FOR SHARE`) and SHALL insert nothing when it is `deleted`. The caller SHALL get the answer for an unknown username or an unknown code, and `Login` SHALL NOT record the attempt in the login history.

#### Scenario: A login that overlaps the erasure gets no session
- **WHEN** an erasure commits between the password check of a `Login` and its session insert
- **THEN** the login fails with the same code and message as an unknown username, no session or token is issued and no login history is recorded
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_erased_race_test.go` `TestLoginToAnAccountErasedMeanwhileFailsLikeUnknownAndRecordsNothing`, `contexts/identity/identity/internal/store/session_erased_user_pg_test.go` `TestNoSessionIsCreatedForAnErasedUser_Postgres`

#### Scenario: A hand-off redeem that overlaps the erasure gets no session
- **WHEN** an erasure commits while a `RedeemHandoffCode` waits for the user row, or before its session insert
- **THEN** the call fails with the same code and message as an unknown code and no session or token is issued
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_erased_race_test.go` `TestRedeemForAnAccountErasedMeanwhileIsRefused`, `contexts/identity/identity/internal/identity/redeem_lock_order_pg_test.go` `TestRedeemThatWaitsForTheErasureAnswersLikeAnUnknownCode_Postgres`

### Requirement: Nothing is stored for an erased account

Every call that stores data for an existing user SHALL lock the user row before any other row of that user and SHALL store nothing when the status is `deleted`: `CreateAddress`, `UpdateAddress` and `SetDefaultAddress` when they change the default, `RecordConsent`, `CreateHandoffCode`, `RequestAccountDeletion`, `ChangePassword`, and the login history and reset tokens. The caller SHALL get `NOT_FOUND`, except that `RequestPasswordReset` SHALL answer as for an unknown username and a login whose history entry is not stored SHALL keep its own answer.

#### Scenario: A write that waits for the erasure stores nothing
- **WHEN** an address, a consent, a hand-off code, a password reset token, a login history entry or a new deletion request of a user is written while the erasure of that user commits
- **THEN** the write is refused as not found and no row or deletion date is stored for the erased account
- **VERIFIED BY**: `contexts/identity/identity/internal/store/erased_user_writes_pg_test.go` `TestAWriteThatWaitsForTheErasureStoresNothing_Postgres`

#### Scenario: A consent for an erased account is not found
- **WHEN** a session that is still accepted calls `RecordConsent` after the erasure
- **THEN** the call returns `NOT_FOUND`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_erased_consent_test.go` `TestRecordConsentOfAnErasedAccountIsNotFound`

#### Scenario: A password reset that overlaps the erasure answers like an unknown username
- **WHEN** an erasure commits between the user lookup of `RequestPasswordReset` and its token insert
- **THEN** the call succeeds with the same `expires_at` and an empty `reset_token`, as for an unknown username
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/reset_erased_test.go` `TestPasswordResetOfAnAccountErasedMeanwhileAnswersLikeUnknown`

#### Scenario: A password change that overlaps the erasure stores no hash
- **WHEN** an erasure commits between the password check of `ChangePassword` and its update
- **THEN** the call returns `NOT_FOUND` and the password hash of the account stays empty
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/change_password_race_pg_test.go` `TestChangePasswordOfAnAccountErasedMeanwhileStoresNoHash_Postgres`
