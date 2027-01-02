## ADDED Requirements

### Requirement: A refused KYC call names its cause

Every refusal of an upload, a submission or a review for a state or a limit SHALL carry an `ErrorInfo` of the domain `verification` with one reason per cause and the limit in the metadata where one exists. The tables SHALL hold the accepted content types and sizes.

#### Scenario: Upload refusals name their cause
- **WHEN** an upload or a submission is refused
- **THEN** the reason names the type, the size, the grant, the missing or differing object or the count of documents
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/refusal_causes_test.go` `TestUploadRefusalsNameTheirCause`

#### Scenario: Review refusals name their cause
- **WHEN** a reviewer reviews the own submission, or a submission that is already reviewed
- **THEN** the reason is `OWN_SUBMISSION` or `SUBMISSION_ALREADY_REVIEWED`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/refusal_causes_test.go` `TestReviewRefusalsNameTheirCause`

#### Scenario: The upload checks follow the service
- **WHEN** the constraints of the upload tables are read and old rows are migrated
- **THEN** they hold the content types of the service, and rows outside the rules are deleted
- **VERIFIED BY**: `contexts/identity/verification/internal/store/checks_pg_test.go` `TestUploadChecksFollowTheService`
