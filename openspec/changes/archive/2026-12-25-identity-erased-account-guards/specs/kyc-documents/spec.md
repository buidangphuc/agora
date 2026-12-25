## ADDED Requirements

### Requirement: One current submission per user

`SubmitKyc` calls of one user SHALL take effect one after another, whatever documents they use. The last one SHALL be the only submission without `superseded_at` and the latest submission of the user.

#### Scenario: Concurrent submissions leave one current submission
- **WHEN** three `SubmitKyc` calls of one user with different documents overlap
- **THEN** all succeed, exactly one submission has no `superseded_at`, and 91 days later only its document is still in storage
- **VERIFIED BY**: `contexts/identity/verification/internal/store/submit_supersede_race_pg_test.go` `TestConcurrentSubmitsOfOneUserLeaveOneCurrentSubmission`

#### Scenario: The submission that finishes last is the latest
- **WHEN** a submission that started first commits after a second submission of the same user
- **THEN** it is the current submission and the one that `GetVerificationStatus` reads
- **VERIFIED BY**: `contexts/identity/verification/internal/store/submit_supersede_race_pg_test.go` `TestTheSubmissionThatFinishesLastIsTheLatestAndTheCurrentOne`

#### Scenario: A failed submission supersedes nothing
- **WHEN** a user has one submission and a second `SubmitKyc` fails at any step of its transaction
- **THEN** no submission or document is stored, the grants stay unused and the first submission stays the current one
- **VERIFIED BY**: `contexts/identity/verification/internal/store/submit_test.go` `TestSubmitWithDocumentsFailureAtEachStepStoresNothing`

## MODIFIED Requirements

### Requirement: Retention and erasure of KYC documents

`verification` SHALL delete the stored documents of a REJECTED submission 90 days after its rejection and of a superseded
submission 90 days after its supersession, keep VERIFIED unsuperseded documents while the account exists, and on
`identity.events/UserErased` SHALL delete all objects and rows of that user idempotently, with own consumer group and DLQ
`identity.events.verification.dlq`. The upload grants of that user SHALL lose their owner and count as unused instead of being
deleted at once, so that the sweep of abandoned grants also deletes an object uploaded later through a URL that was still valid.

#### Scenario: Rejected documents are deleted after 90 days
- **WHEN** the sweeper runs on a submission rejected 91 days ago
- **THEN** its objects no longer exist in the bucket, `GetKycDocumentUrl` for it fails `NOT_FOUND`, and its status remains `REJECTED`
- **VERIFIED BY**: e2e/tests/e2e/features/verification/kyc_documents.feature::Rejected documents are deleted after 90 days

#### Scenario: Documents inside the window are kept
- **WHEN** the sweeper runs on a submission rejected 89 days ago, and on a verified unsuperseded submission
- **THEN** all their objects still exist
- **VERIFIED BY**: `contexts/identity/verification/internal/app/consumer_options_test.go` `TestKycDocumentRetentionIsNinetyDays`, `contexts/identity/verification/internal/retention/sweeper_test.go` `TestScenarioDocumentsInsideTheWindowAreKept`

#### Scenario: Superseded documents are deleted after 90 days
- **WHEN** a seller submitted again 91 days ago and the sweeper runs on the earlier submission
- **THEN** the earlier submission's objects no longer exist and the newer submission's objects still exist
- **VERIFIED BY**: `contexts/identity/verification/internal/app/consumer_options_test.go` `TestKycDocumentRetentionIsNinetyDays`, `contexts/identity/verification/internal/retention/sweeper_test.go` `TestScenarioSupersededDocumentsAreDeletedAfter90Days`

#### Scenario: Object delete failure is retried
- **WHEN** the sweeper cannot delete an object from storage
- **THEN** the row is not marked deleted and the next run deletes it
- **VERIFIED BY**: `verification` `internal/retention` `TestSweeperRetriesFailedObjectDelete`

#### Scenario: UserErased removes the user's KYC data
- **WHEN** `UserErased` for a seller with a verified and a rejected submission is consumed
- **THEN** within 1 hour no object under `kyc/<user>/` exists, `ListKycSubmissions` holds no row of that user, and `GetVerificationStatus` returns `NOT_SUBMITTED`
- **VERIFIED BY**: e2e/tests/e2e/features/verification/kyc_documents.feature::UserErased removes the user's KYC data

#### Scenario: Duplicate UserErased is harmless
- **WHEN** the same `UserErased` event is delivered twice
- **THEN** the second delivery succeeds without error and the DLQ `identity.events.verification.dlq` has 0 messages
- **VERIFIED BY**: `contexts/identity/verification/internal/app/app_test.go` `TestRunAppliesDuplicateUserErasedWithoutDeadLettering`, `contexts/identity/verification/internal/events/user_erased_test.go` `TestScenarioDuplicateUserErasedIsHarmless`

#### Scenario: Erasure of one user leaves others untouched
- **WHEN** `UserErased` for seller A is consumed
- **THEN** seller B's submissions and objects are unchanged
- **VERIFIED BY**: `e2e/tests/e2e/features/verification/kyc_documents.feature` `UserErased removes the user's KYC data`

#### Scenario: Storage outage sends the event to retry then DLQ
- **WHEN** MinIO is unavailable while `UserErased` is consumed and stays unavailable past the retry limit
- **THEN** the event lands on `identity.events.verification.dlq` and no database row of that user was deleted before the object delete succeeded
- **VERIFIED BY**: `verification` `internal/events` `TestUserErasedStorageOutageRetriesThenDLQ`

#### Scenario: An upload after the erasure is swept
- **WHEN** `UserErased` was consumed twice, a document is then uploaded through a URL issued before the erasure, for a grant that was submitted and for one that was not, and the sweeper runs 2 hours after the grant expired
- **THEN** the document is no longer in storage, no row is left, and a submission with that grant was refused
- **VERIFIED BY**: `contexts/identity/verification/internal/events/user_erased_late_upload_pg_test.go` `TestDocumentUploadedAfterErasureWithAStillValidURLIsSwept`
