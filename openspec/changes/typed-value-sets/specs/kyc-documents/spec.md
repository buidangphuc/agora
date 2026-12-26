## MODIFIED Requirements

### Requirement: Submission requires uploaded documents issued to the caller

`SubmitKyc` SHALL require `doc_ref` and accept 0..2 `additional_doc_refs`; every key SHALL have been issued to the caller, be
unused, unexpired and uploaded with the granted size and content type, and keys SHALL be distinct. On success it SHALL create one
`PENDING` submission with `1 + len(additional_doc_refs)` documents and mark the grants used; on any failure it SHALL create nothing.

#### Scenario: Submit with one uploaded document
- **WHEN** a seller uploads one image to a granted `doc_ref` and calls `SubmitKyc` with `document_type` `NATIONAL_ID` and that `doc_ref`
- **THEN** the call returns status `PENDING` and `GetVerificationStatus` for the seller returns `PENDING`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestSubmitKycWithOneUploadedDocument`; `contexts/identity/verification/internal/store/documents_test.go` `TestSubmitWithDocumentsHappyPath`

#### Scenario: Submit with three documents
- **WHEN** a seller uploads three granted objects and calls `SubmitKyc` with one `doc_ref` and two `additional_doc_refs`
- **THEN** the submission lists `document_count` 3 in `ListKycSubmissions`
- **VERIFIED BY**: `contexts/identity/verification/internal/store/documents_test.go` `TestListSubmissionsCountsEachSubmissionsDocuments`

#### Scenario: More than three documents are rejected
- **WHEN** a seller calls `SubmitKyc` with a `doc_ref` and 3 `additional_doc_refs`
- **THEN** the call fails `INVALID_ARGUMENT` and no submission exists
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestSubmitKycMoreThanThreeDocumentsRejected`

#### Scenario: Key issued to another user is rejected
- **WHEN** seller B calls `SubmitKyc` with a `doc_ref` that was issued to seller A
- **THEN** the call fails `INVALID_ARGUMENT` with the same message as for an unknown key and no submission exists for seller B
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestSubmitKycKeyIssuedToAnotherUserRejected`, `contexts/identity/verification/internal/store/documents_test.go` `TestKeyCannotBeSubmittedTwice`

#### Scenario: Free-text doc_ref is rejected
- **WHEN** a seller calls `SubmitKyc` with `doc_ref` `my-id-card.jpg`
- **THEN** the call fails `INVALID_ARGUMENT` and no submission exists
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestSubmitKycFreeTextDocRefRejected`

#### Scenario: Granted but not uploaded key is rejected
- **WHEN** a seller calls `SubmitKyc` with a granted `doc_ref` to which no object was uploaded
- **THEN** the call fails `FAILED_PRECONDITION` and the grant stays unused
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestSubmitKycGrantedButNotUploadedRejected`

#### Scenario: Oversize or mismatching object is rejected and removed
- **WHEN** a seller calls `SubmitKyc` for a key whose stored object size differs from the granted size
- **THEN** the call fails `FAILED_PRECONDITION` and the object no longer exists in the bucket
- **VERIFIED BY**: `contexts/identity/verification/internal/objects/objects_test.go` `TestMinioStorageBehaviour`

#### Scenario: A key cannot be submitted twice
- **WHEN** a seller calls `SubmitKyc` with a `doc_ref` already used by an earlier submission, or lists the same key twice
- **THEN** the call fails `INVALID_ARGUMENT` and the number of submissions is unchanged
- **VERIFIED BY**: `contexts/identity/verification/internal/store/documents_test.go` `TestKeyCannotBeSubmittedTwice`

#### Scenario: Concurrent submits cannot share a key
- **WHEN** two `SubmitKyc` calls with the same granted key are made concurrently
- **THEN** exactly 1 call succeeds and the other fails `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/identity/verification/internal/store/documents_test.go` `TestConcurrentSubmitsCannotShareAKey`

#### Scenario: Expired grant is rejected
- **WHEN** a seller calls `SubmitKyc` with a key whose grant is older than 15 minutes
- **THEN** the call fails `FAILED_PRECONDITION` and no submission exists
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestSubmitKycExpiredGrantRejected`, `contexts/identity/verification/internal/store/documents_test.go` `TestExpiredGrantAndVerifyFailureCreateNothing`

#### Scenario: Anonymous caller cannot submit
- **WHEN** an anonymous caller calls `SubmitKyc`
- **THEN** the call fails `UNAUTHENTICATED`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestSubmitKycAnonymousUnauthenticated`

### Requirement: Verification status reflects submissions

`GetVerificationStatus` SHALL return `NOT_SUBMITTED` with `badge=false` for a user with no submission, otherwise the status of the
latest submission; it SHALL return `reject_reason` only to the owner or an admin; it SHALL allow a SERVICE principal with scope
`verification.read` to read any `user_id`. `ReviewKyc` SHALL require a named
`reject_reason` of the enum `KycRejectReason` when rejecting and none when approving, and SHALL record its lower-case name as
`reason_code` in the `kyc.review` audit metadata.

#### Scenario: Seller who never submitted reads NOT_SUBMITTED
- **WHEN** a signed-in seller with no submission calls `GetVerificationStatus` with an empty `user_id`
- **THEN** the response has status `NOT_SUBMITTED`, `badge` false and no `reject_reason`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetVerificationStatusNotSubmitted`

#### Scenario: Rejected seller sees the reason code
- **WHEN** an admin rejects a pending submission with `reject_reason` `DOCUMENT_UNREADABLE` and the seller calls `GetVerificationStatus`
- **THEN** the response has status `REJECTED` and `reject_reason` `DOCUMENT_UNREADABLE`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetVerificationStatusRejectedShowsReasonCode`

#### Scenario: Reject without a reason code is rejected
- **WHEN** an admin calls `ReviewKyc` with decision `reject` and no `reject_reason`, or a number outside the enum
- **THEN** each call fails `INVALID_ARGUMENT` and the submission stays `PENDING`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestReviewKycRejectWithoutValidReasonCodeRejected`

#### Scenario: Approve with a reason code is rejected
- **WHEN** an admin calls `ReviewKyc` with decision `approve` and a `reject_reason`
- **THEN** the call fails `INVALID_ARGUMENT` and the submission stays `PENDING`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestReviewKycApproveWithReasonCodeRejected`

#### Scenario: Reason code is audited
- **WHEN** an admin rejects a submission with `reject_reason` `DOCUMENT_EXPIRED`
- **THEN** `audit` holds one `kyc.review` event for that submission whose metadata `reason_code` is `document_expired`
- **VERIFIED BY**: `contexts/identity/verification/internal/store/documents_test.go` `TestReviewWithReasonStoresTheRejectionOnce`, `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestReviewKycReasonCodeIsAudited`

#### Scenario: Another user cannot read a status
- **WHEN** seller A calls `GetVerificationStatus` with the `user_id` of seller B
- **THEN** the call fails `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetVerificationStatusAnotherUserDenied`

#### Scenario: Payment service reads any seller's status
- **WHEN** a service principal with scope `verification.read` calls `GetVerificationStatus` for a seller's `user_id`
- **THEN** the response carries that seller's status and no `reject_reason`
- **VERIFIED BY**: `verification` `internal/rpc` `TestGetVerificationStatusServiceWithScopeReadsAnyUser`

#### Scenario: Service principal without the scope is refused
- **WHEN** a service principal lacking `verification.read` calls `GetVerificationStatus` for another user
- **THEN** the call fails `PERMISSION_DENIED`
- **VERIFIED BY**: `verification` `internal/rpc` `TestGetVerificationStatusServiceWithoutScopeDenied`

#### Scenario: Reviewer cannot review their own submission
- **WHEN** an admin who submitted KYC calls `ReviewKyc` on their own submission
- **THEN** the call fails `PERMISSION_DENIED` and the submission stays `PENDING`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/verification_test.go` `TestAdminCannotReviewOwnSubmission`
