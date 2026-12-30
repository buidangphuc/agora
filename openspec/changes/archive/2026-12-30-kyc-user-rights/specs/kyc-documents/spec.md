## MODIFIED Requirements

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
