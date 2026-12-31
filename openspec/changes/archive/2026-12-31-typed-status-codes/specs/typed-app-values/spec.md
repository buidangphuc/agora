## ADDED Requirements

### Requirement: Identity, verification and referral answer with codes

`identity` SHALL fill `ConsentRecord.consent_source`. `verification` SHALL take the decision of a review from `review_decision` only and SHALL answer `INTERNAL` for a stored status that it does not know. Every `ErrorInfo` reason of `identity`, `promotion`, `referral` and `verification` SHALL be listed in `contracts/testdata/refusal-reasons.json`; a reason that no app shows names the audience `none`.

#### Scenario: Status codes: The source of a consent is typed
- **WHEN** a user lists a consent recorded from the banner
- **THEN** `consent_source` is BANNER
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_test.go` `TestPrivacyRecordConsentBannerStoresOneRowPerPurpose`

#### Scenario: Status codes: The text decision is not read
- **WHEN** `ReviewKyc` is called with the text `decision` and no `review_decision`
- **THEN** the call is `INVALID_ARGUMENT`, nothing is audited and the submission stays pending
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/verification_audit_test.go` `TestReviewKycIgnoresTheTextDecision`

#### Scenario: Status codes: An unknown stored KYC status is an error
- **WHEN** a user whose stored submission has an unknown status asks for it
- **THEN** the call is `INTERNAL` and never answers PENDING
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/verification_audit_test.go` `TestAnUnknownStoredStatusIsAnErrorAndNeverPending`

#### Scenario: Status codes: Every refusal reason is in the table
- **WHEN** a service sends a reason that the table does not list, or the table lists one that no service sends
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/refusal_reasons_contract_test.go` `TestEveryEmittedRefusalReasonIsInTheTableTheAppsRead`
