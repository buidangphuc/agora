# kyc-documents Specification

## Purpose
Lets a seller upload identity documents and submit them for verification, and lets an admin list and review the submissions.

## Requirements

### Requirement: Presigned upload of KYC documents

`VerificationService.CreateKycUploadUrl` SHALL, for a USER principal, return a presigned PUT URL valid 15 minutes for the private
`kyc-documents` bucket, with the content type and length bound in the signature, a `doc_ref` of the form `kyc/<caller id>/<uuid>`,
and SHALL record the grant for the caller. It SHALL accept only `image/jpeg`, `image/png` and `application/pdf` with `size_bytes`
from 1 to 5 MiB, and SHALL allow at most 10 open grants per user.

#### Scenario: Seller receives an upload URL
- **WHEN** a signed-in seller calls `CreateKycUploadUrl` with `image/jpeg` and `size_bytes` 1048576
- **THEN** the response has a `doc_ref` matching `kyc/<own id>/<uuid>`, an `expires_at` 15 minutes (+-30 s) ahead, and a PUT of exactly 1048576 bytes of `image/jpeg` to `upload_url` returns 2xx
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestCreateKycUploadUrlIssuesGrantForCaller_SellerReceivesUploadUrl`

#### Scenario: Upload that differs from the signature is refused by storage
- **WHEN** the seller PUTs a body of a different content type or length than the one requested to `upload_url`
- **THEN** the storage endpoint refuses the request with 403 and no object exists under `doc_ref`
- **VERIFIED BY**: `contexts/identity/verification/internal/objects/objects_test.go` `TestMinioStorageBehaviour`; `contexts/identity/verification/internal/objects/objects_test.go` `TestPresignPutSignsContentTypeAndLength`

#### Scenario: Invalid type or size is rejected
- **WHEN** a seller calls `CreateKycUploadUrl` with `image/gif`, or with `size_bytes` 0, or with `size_bytes` 5242881
- **THEN** each call fails `INVALID_ARGUMENT` and no grant row is created
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestCreateKycUploadUrlInvalidTypeOrSizeRejected`

#### Scenario: Maximum size is accepted
- **WHEN** a seller calls `CreateKycUploadUrl` with `application/pdf` and `size_bytes` 5242880
- **THEN** the call succeeds and returns a `doc_ref`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestCreateKycUploadUrlIssuesGrantForCaller_SellerReceivesUploadUrl`

#### Scenario: Open grants are capped
- **WHEN** a seller who holds 10 unused unexpired grants calls `CreateKycUploadUrl` again
- **THEN** the call fails `RESOURCE_EXHAUSTED` and the 11th grant does not exist
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestCreateKycUploadUrlOpenGrantsAreCapped`, `contexts/identity/verification/internal/store/documents_test.go` `TestOpenGrantsAreCapped`

#### Scenario: Anonymous and service callers cannot request an upload URL
- **WHEN** an anonymous caller, or a service principal, calls `CreateKycUploadUrl`
- **THEN** the anonymous call fails `UNAUTHENTICATED` and the service call fails `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestCreateKycUploadUrlAnonymousAndServiceDenied`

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
latest submission; it SHALL return `reject_reason` only to the owner or a member of staff with `kyc.view`; it SHALL allow a SERVICE principal with scope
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

### Requirement: Admin queue lists submissions oldest first

`ListKycSubmissions` SHALL require the staff permission `kyc.view`, return submissions ordered by `created_at` ascending then id, filter on `status`
when set (`UNSPECIFIED` returns all), and page with default 20 and maximum 100. It SHALL NOT return document keys.

#### Scenario: Pending queue is paged oldest first
- **WHEN** an admin lists status `PENDING` with `page_size` 10 over 25 pending submissions, following `next_cursor`
- **THEN** pages hold 10, 10 and 5 submissions in ascending `created_at` order with no duplicates, and the last page has an empty `next_cursor`
- **VERIFIED BY**: `contexts/identity/verification/internal/store/kyc_list_paging_test.go` `TestPendingQueueIsPagedOldestFirstWithoutGaps`

#### Scenario: Page size is clamped and bad cursor rejected
- **WHEN** an admin lists with `page_size` 500, and separately with cursor `garbage`
- **THEN** the first call returns at most 100 submissions and the second fails `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/identity/verification/internal/store/kyc_list_paging_test.go` `TestPendingQueueIsPagedOldestFirstWithoutGaps`, `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestListKycSubmissionsPageSizeClampedAndBadCursorRejected`

#### Scenario: Filtering by NOT_SUBMITTED is rejected
- **WHEN** an admin lists with status `NOT_SUBMITTED`
- **THEN** the call fails `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestListKycSubmissionsFilterNotSubmittedRejected`

#### Scenario: Non-admin cannot list
- **WHEN** a seller without `kyc.view`, or an anonymous caller, calls `ListKycSubmissions`
- **THEN** the seller call fails `PERMISSION_DENIED` and the anonymous call fails `UNAUTHENTICATED`, at the gateway and at the service
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestListKycSubmissionsNonAdminDenied`

### Requirement: Admin document access is audited and fail closed

`GetKycDocumentUrl` SHALL require the staff permission `kyc.open_document`, write a `kyc.document_view` audit event (metadata submission id and index, never the key)
before presigning, and return a presigned GET valid 5 minutes only when the audit write succeeded. `index` 0 is `doc_ref`.

#### Scenario: Admin opens a document
- **WHEN** an admin calls `GetKycDocumentUrl` with a pending submission id and index 0
- **THEN** the response `expires_at` is 5 minutes (+-30 s) ahead, a GET of `url` returns the uploaded bytes, and `audit` holds exactly one `kyc.document_view` event by that admin for that submission
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/kyc_queue.feature` `KYC queue: Viewing a document reveals a 5-minute link and writes the audit entry`; `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetKycDocumentUrlAdminOpensDocument`; `contexts/identity/verification/internal/objects/objects_test.go` `TestMinioStorageBehaviour`

#### Scenario: Audit outage blocks the document
- **WHEN** `audit` is unavailable and an admin calls `GetKycDocumentUrl`
- **THEN** the call fails `UNAVAILABLE` and the response contains no `url`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetKycDocumentUrlAuditOutageBlocksDocument`

#### Scenario: Index out of range or unknown submission
- **WHEN** an admin calls `GetKycDocumentUrl` with index 3 on a submission with 3 documents, or with an unknown submission id
- **THEN** the first call fails `INVALID_ARGUMENT` and the second fails `NOT_FOUND`, and neither writes an audit event
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetKycDocumentUrlIndexOutOfRangeOrUnknownSubmission`

#### Scenario: Expired link stops working
- **WHEN** a presigned GET is used more than 5 minutes after issue
- **THEN** the storage endpoint refuses it with 403
- **VERIFIED BY**: `contexts/identity/verification/internal/verification/verification_test.go` `TestDocumentURLIsSignedForFiveMinutes`

#### Scenario: Non-admin cannot obtain a document URL
- **WHEN** the submission owner, another seller, or an anonymous caller calls `GetKycDocumentUrl`
- **THEN** the seller calls fail `PERMISSION_DENIED`, the anonymous call fails `UNAUTHENTICATED`, and no `kyc.document_view` event is written
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetKycDocumentUrlNonAdminDenied`

#### Scenario: Bucket is not publicly readable
- **WHEN** an anonymous client requests an object in `kyc-documents` without a signature
- **THEN** the storage endpoint refuses the request with 403 and the bucket is configured with default server-side encryption
- **VERIFIED BY**: `contexts/identity/verification/internal/objects/objects_test.go` `TestMinioStorageBehaviour`; `contexts/identity/verification/internal/objects/compose_init_test.go` `TestComposeInitMakesPrivateEncryptedBucket`

### Requirement: Public badge exposes only a boolean

`GetPublicBadges` SHALL accept 1..50 user ids from any caller including anonymous, and SHALL return one entry per distinct id with
`verified` true only when that user's latest submission is `VERIFIED`; it SHALL NOT expose any other status, reason or timestamp.

#### Scenario: Verified seller shows a badge
- **WHEN** an anonymous caller calls `GetPublicBadges` with a verified seller, a pending seller, a rejected seller and an unknown id
- **THEN** the response has 4 entries with `verified` true only for the verified seller
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetPublicBadgesVerifiedSellerShowsBadge`

#### Scenario: Empty or oversized id list is rejected
- **WHEN** a caller calls `GetPublicBadges` with 0 ids, or with 51 ids
- **THEN** each call fails `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetPublicBadgesEmptyOrOversizedListRejected`

#### Scenario: Boundary of 50 ids is accepted
- **WHEN** a caller calls `GetPublicBadges` with 50 distinct ids
- **THEN** the call succeeds with 50 entries
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetPublicBadgesBoundaryOf50IdsAccepted`

### Requirement: Retention and erasure of KYC documents

`verification` SHALL delete the stored documents of a REJECTED submission 90 days after its rejection and of a superseded
submission 90 days after its supersession, keep VERIFIED unsuperseded documents while the account exists, and on
`identity.events/UserErased` SHALL delete all objects and rows of that user idempotently, with own consumer group and DLQ
`identity.events.verification.dlq`. The upload grants of that user SHALL lose their owner and count as unused instead of being
deleted at once, so that the sweep of abandoned grants also deletes an object uploaded later through a URL that was still valid.

#### Scenario: Rejected documents are deleted after 90 days
- **WHEN** the sweeper runs on a submission rejected 91 days ago
- **THEN** its objects no longer exist in the bucket, `GetKycDocumentUrl` for it fails `NOT_FOUND`, and its status remains `REJECTED`
- **VERIFIED BY**: `contexts/identity/verification/internal/retention/sweeper_test.go` `TestScenarioRejectedDocumentsAreDeletedAfter90Days`; `contexts/identity/verification/internal/verification/verification_test.go` `TestDocumentKeyOfSweptDocumentIsNotFound`; `contexts/identity/verification/internal/app/retention_run_test.go` `TestRunSweepsRejectedDocumentsAfterRetention`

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
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/read_failure_test.go` `TestStatusWithoutASubmissionIsNotSubmitted`; `contexts/identity/verification/internal/events/user_erased_test.go` `TestScenarioUserErasedRemovesTheUsersKYCData`; `contexts/identity/verification/internal/objects/objects_test.go` `TestMinioStorageBehaviour`

#### Scenario: Duplicate UserErased is harmless
- **WHEN** the same `UserErased` event is delivered twice
- **THEN** the second delivery succeeds without error and the DLQ `identity.events.verification.dlq` has 0 messages
- **VERIFIED BY**: `contexts/identity/verification/internal/app/app_test.go` `TestRunAppliesDuplicateUserErasedWithoutDeadLettering`, `contexts/identity/verification/internal/events/user_erased_test.go` `TestScenarioDuplicateUserErasedIsHarmless`

#### Scenario: Erasure of one user leaves others untouched
- **WHEN** `UserErased` for seller A is consumed
- **THEN** seller B's submissions and objects are unchanged
- **VERIFIED BY**: `contexts/identity/verification/internal/events/user_erased_test.go` `TestScenarioErasureOfOneUserLeavesOthersUntouched`

#### Scenario: Storage outage sends the event to retry then DLQ
- **WHEN** MinIO is unavailable while `UserErased` is consumed and stays unavailable past the retry limit
- **THEN** the event lands on `identity.events.verification.dlq` and no database row of that user was deleted before the object delete succeeded
- **VERIFIED BY**: `verification` `internal/events` `TestUserErasedStorageOutageRetriesThenDLQ`

#### Scenario: An upload after the erasure is swept
- **WHEN** `UserErased` was consumed twice, a document is then uploaded through a URL issued before the erasure, for a grant that was submitted and for one that was not, and the sweeper runs 2 hours after the grant expired
- **THEN** the document is no longer in storage, no row is left, and a submission with that grant was refused
- **VERIFIED BY**: `contexts/identity/verification/internal/events/user_erased_late_upload_pg_test.go` `TestDocumentUploadedAfterErasureWithAStillValidURLIsSwept`

### Requirement: Gateway exposes the new RPCs with the right policy

`gateway` SHALL forward `CreateKycUploadUrl`, `ListKycSubmissions`, `GetKycDocumentUrl` and `GetPublicBadges` to `verification`,
SHALL require `kyc.view` at the edge for `ListKycSubmissions` and `kyc.open_document` for `GetKycDocumentUrl`, and SHALL allow `GetPublicBadges` without a token.

#### Scenario: Anonymous public badge call succeeds through the gateway
- **WHEN** a client without a token calls `GetPublicBadges` through the gateway with one id
- **THEN** the response status is 200 and the body holds one entry
- **VERIFIED BY**: `edge/gateway/internal/edge/verification_kyc_edge_test.go` `TestScenarioAnonymousPublicBadgeCallSucceedsThroughTheGateway`

#### Scenario: Admin-only RPCs refuse non-admins at the edge
- **WHEN** a seller token calls `ListKycSubmissions` through the gateway
- **THEN** the gateway returns 403 and `verification` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/verification_kyc_edge_test.go` `TestScenarioAdminOnlyRPCsRefuseNonAdminsAtTheEdge`

#### Scenario: Unauthenticated upload URL request is refused at the edge
- **WHEN** a client without a token calls `CreateKycUploadUrl` through the gateway
- **THEN** the gateway returns 401
- **VERIFIED BY**: `edge/gateway/internal/edge/verification_kyc_edge_test.go` `TestScenarioUnauthenticatedUploadURLRequestIsRefusedAtTheEdge`

### Requirement: Abandoned upload grants are swept

The `verification` retention sweeper SHALL, on every tick, delete every upload grant with `used_at IS NULL` whose `expires_at` is more than 1 hour in the past: the stored object first, then the grant row. An object that is already absent SHALL count as deleted. When the object delete fails the grant row SHALL be kept and retried on the next tick. A grant with `used_at` set, and a grant expired 1 hour or less ago, SHALL NOT be touched. The sweep SHALL delete the row only while `used_at IS NULL`, so a concurrent submission that uses the grant keeps it.

#### Scenario: An expired unsubmitted grant and its object are removed
- **WHEN** a grant was issued, its object uploaded, never submitted, and the sweeper runs 2 hours after its expiry
- **THEN** the object no longer exists in the bucket and the grant row is gone
- **VERIFIED BY**: `verification` `internal/retention` `TestSweepsAbandonedGrantAndObject`

#### Scenario: A grant expired less than an hour ago is kept
- **WHEN** the sweeper runs 59 minutes after the grant expired
- **THEN** the grant row and object still exist
- **VERIFIED BY**: `verification` `internal/retention` `TestAbandonedGrantInsideMarginKept`

#### Scenario: A submitted grant is never swept
- **WHEN** a grant with `used_at` set is older than 1 day and the sweeper runs
- **THEN** its row and object still exist
- **VERIFIED BY**: `verification` `internal/retention` `TestUsedGrantNeverSwept`

#### Scenario: Object delete failure keeps the row and is retried
- **WHEN** the storage delete fails for an abandoned grant
- **THEN** the grant row remains and the next sweep deletes object and row
- **VERIFIED BY**: `verification` `internal/retention` `TestAbandonedGrantRetriedAfterStorageFailure`

#### Scenario: A grant whose object was never uploaded is removed
- **WHEN** an expired unsubmitted grant has no object in the bucket
- **THEN** the sweep succeeds and the grant row is gone
- **VERIFIED BY**: `verification` `internal/retention` `TestAbandonedGrantWithoutObjectRemoved`

#### Scenario: A grant used during the sweep survives
- **WHEN** a submission marks the grant used between the sweeper's selection and its row delete
- **THEN** the grant row is not deleted
- **VERIFIED BY**: `verification` `internal/store` `TestDeleteAbandonedGrantSkipsUsed`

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

### Requirement: A review is about the files that were submitted

`SubmitKyc` SHALL store for every document the ETag that the object storage reports for it, and SHALL fail when the storage
reports none. `GetKycDocumentUrl`, after its audit event, and an approval through `ReviewKyc` SHALL read the ETag of the stored
objects again. When an object is missing or has another ETag, the call SHALL fail `FAILED_PRECONDITION` with an `ErrorInfo`
reason `DOCUMENT_CHANGED` and domain `verification`. An approval SHALL check every document before the audit event is written and
again before the decision is stored, and SHALL fail when the storage does not answer. A rejection SHALL NOT depend on the storage.

#### Scenario: A document replaced after the submission cannot be approved
- **WHEN** a seller uploads another file of the same type and size through the first upload URL after `SubmitKyc`, and an admin then opens the document and approves the submission
- **THEN** both calls fail `FAILED_PRECONDITION` with reason `DOCUMENT_CHANGED`, no URL is returned, the submission stays `PENDING`, no `kyc.review` event is written, and the admin can still reject it
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestReplacedDocumentCanOnlyBeRejected`; `contexts/identity/verification/internal/objects/compose_init_test.go` `TestETagIsStableUntilTheEncryptedObjectIsReplaced`

#### Scenario: A missing document cannot be approved
- **WHEN** the stored object of a pending submission no longer exists and an admin opens it and approves the submission
- **THEN** both calls fail `FAILED_PRECONDITION` with reason `DOCUMENT_CHANGED`, and a rejection succeeds
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestMissingDocumentCanOnlyBeRejected`

#### Scenario: One changed document of three refuses the approval
- **WHEN** the third document of a submission was replaced and an admin opens all three and approves
- **THEN** the first two open, the third fails with reason `DOCUMENT_CHANGED`, and so does the approval
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestOneReplacedDocumentOfThreeRefusesTheApproval`

#### Scenario: A document replaced while the approval is running is not approved
- **WHEN** a document is replaced after the first check and before the decision is stored
- **THEN** the approval fails with reason `DOCUMENT_CHANGED` and the submission stays `PENDING`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestDocumentReplacedWhileTheAuditIsWrittenIsNotApproved`

#### Scenario: An unreachable storage refuses the approval and not the rejection
- **WHEN** the object storage does not answer and an admin approves, and then rejects, a pending submission
- **THEN** the approval fails `INTERNAL` with no `kyc.review` event, and the rejection succeeds
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestStorageOutageRefusesTheApprovalAndNotTheRejection`

#### Scenario: A document without an ETag is not accepted
- **WHEN** the storage reports no ETag for an uploaded document and the seller submits it
- **THEN** `SubmitKyc` fails, no submission exists and the uploaded document is kept
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestDocumentWithoutAnETagIsNotAccepted`

#### Scenario: The ETag of an encrypted object changes only with its content
- **WHEN** an object in the bucket that the compose init job encrypts is read several times and then replaced by one of the same type and size through the same upload URL
- **THEN** every read before the replacement reports the same non-empty ETag, and the replaced object reports another one
- **VERIFIED BY**: `contexts/identity/verification/internal/objects/compose_init_test.go` `TestETagIsStableUntilTheEncryptedObjectIsReplaced`

#### Scenario: Each document keeps its own ETag
- **WHEN** a submission with two documents is stored
- **THEN** each document row holds the ETag that was read for its object
- **VERIFIED BY**: `contexts/identity/verification/internal/store/document_etag_pg_test.go` `TestSubmitStoresTheETagOfEachDocument`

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
