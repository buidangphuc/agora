## REMOVED Requirements

### Requirement: Nothing is stored for an erased account

**Reason**: `RequestPasswordReset` looks nothing up, so an erasure cannot overlap it. The write of its worker is the reset mail.

**Migration**: Replaced by "No call stores data for an erased account" in this capability.

## ADDED Requirements

### Requirement: No call stores data for an erased account

Every call that stores data for an existing user SHALL lock the user row before any other row of that user and SHALL store nothing when the status is `deleted`: `CreateAddress`, `UpdateAddress` and `SetDefaultAddress` when they change the default, `RecordConsent`, `CreateHandoffCode`, `RequestAccountDeletion`, `ChangePassword`, the login history and the reset mails. The caller SHALL get `NOT_FOUND`, except that a reset request of the worker SHALL end like one for an unknown username and a login whose history entry is not stored SHALL keep its own answer.

#### Scenario: A write that waits for the erasure stores nothing
- **WHEN** an address, a consent, a hand-off code, a password reset mail, a login history entry or a new deletion request of a user is written while the erasure of that user commits
- **THEN** the write is refused as not found and no row or deletion date is stored for the erased account
- **VERIFIED BY**: `contexts/identity/identity/internal/store/erased_user_writes_pg_test.go` `TestAWriteThatWaitsForTheErasureStoresNothing_Postgres`

#### Scenario: A consent for an erased account is not found
- **WHEN** a session that is still accepted calls `RecordConsent` after the erasure
- **THEN** the call returns `NOT_FOUND`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_erased_consent_test.go` `TestRecordConsentOfAnErasedAccountIsNotFound`

#### Scenario: A password change that overlaps the erasure stores no hash
- **WHEN** an erasure commits between the password check of `ChangePassword` and its update
- **THEN** the call returns `NOT_FOUND` and the password hash of the account stays empty
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/change_password_race_pg_test.go` `TestChangePasswordOfAnAccountErasedMeanwhileStoresNoHash_Postgres`
