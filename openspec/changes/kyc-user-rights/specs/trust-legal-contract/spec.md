## MODIFIED Requirements

### Requirement: Verification gains KYC document RPCs and NOT_SUBMITTED

`VerificationStatus` in `platform/verification/v1/verification.proto` SHALL gain `VERIFICATION_STATUS_NOT_SUBMITTED = 4` with values 0-3 unchanged. `VerificationService` SHALL gain `CreateKycUploadUrl`, `ListKycSubmissions`, `GetKycDocumentUrl` and `GetPublicBadges` with `CreateKycUploadUrlRequest {string content_type=1, int64 size_bytes=2}`, `CreateKycUploadUrlResponse {string upload_url=1, string doc_ref=2, Timestamp expires_at=3}`, `ListKycSubmissionsRequest {VerificationStatus status=1, platform.common.v1.PageRequest page=2}`, `ListKycSubmissionsResponse {repeated KycSubmission submissions=1, platform.common.v1.PageResponse page=2}`, `KycSubmission {string id=1, string user_id=2, string doc_type=3, VerificationStatus status=4, int32 document_count=5, string reason_code=6, Timestamp created_at=7, Timestamp reviewed_at=8}`, `GetKycDocumentUrlRequest {string submission_id=1, int32 index=2}`, `GetKycDocumentUrlResponse {string url=1, Timestamp expires_at=2}`, `GetPublicBadgesRequest {repeated string user_ids=1}`, `PublicBadge {string user_id=1, bool verified=2}` and `GetPublicBadgesResponse {repeated PublicBadge badges=1}`. `SubmitKycRequest` SHALL gain `repeated string additional_doc_refs = 3`, `ReviewKycRequest` SHALL gain `string reason_code = 3` and `GetVerificationStatusResponse` SHALL gain `string reject_reason_code = 3`, with all existing fields unchanged. The text fields `doc_type`, `reason_code` and `reject_reason_code` SHALL be deprecated and never read or set; the enums `KycDocumentType` (`document_type`: `SubmitKycRequest` 4, `KycSubmission` 9) and `KycRejectReason` (`reject_reason`: `ReviewKycRequest` 4, `GetVerificationStatusResponse` 4, `KycSubmission` 10) SHALL carry the values. The comments SHALL state: `CreateKycUploadUrl` is USER principal only and accepts content type image/jpeg, image/png or application/pdf with size 1 to 5 MiB, else `INVALID_ARGUMENT`; `ListKycSubmissions` needs the staff permission `kyc.view` and returns oldest first; `GetKycDocumentUrl` needs the staff permission `kyc.open_document`, writes the `kyc.document_view` audit entry first and fails closed with `UNAVAILABLE` when the audit store is down, index 0 is the `doc_ref`, TTL 5 minutes; `GetPublicBadges` allows anonymous callers, takes 1 to 50 ids else `INVALID_ARGUMENT` and exposes no status other than the boolean; `SubmitKyc` requires every doc ref issued to the caller and uploaded, else `INVALID_ARGUMENT`, with 0 to 2 additional refs; `ReviewKyc` needs the staff permission `kyc.decide`, never on the own submission, and requires `reason_code` (lower_snake_case, at most 64 characters) on reject and empty on approve; a user with no submission reads `NOT_SUBMITTED`; `GetVerificationStatus` accepts a SERVICE principal with scope `verification.read` for any `user_id`, and `reject_reason_code` is shown only in the own or staff view, and a user reads the status of somebody else only with the staff permission `kyc.view`.

#### Scenario: Trust legal contract: NOT_SUBMITTED joins the status enum
- **WHEN** the descriptor test reads `VerificationStatus`
- **THEN** values 0 to 3 are unchanged and `VERIFICATION_STATUS_NOT_SUBMITTED` equals 4
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: Verification service lists four new RPCs
- **WHEN** the descriptor test reads `VerificationService`
- **THEN** the three existing RPCs are unchanged and the four new RPCs exist with the named request and response types
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: KYC messages have fixed fields
- **WHEN** the descriptor test reads the new KYC messages
- **THEN** every field has the stated name, type and number and `KycSubmission` has exactly eight fields
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: Existing KYC messages only gain fields
- **WHEN** the descriptor test reads `SubmitKycRequest`, `ReviewKycRequest` and `GetVerificationStatusResponse`
- **THEN** existing fields keep their numbers and the three new fields equal 3
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: KycSubmission round-trips with unset review time
- **WHEN** a `KycSubmission` with `document_count` 3 and unset `reviewed_at` is serialised and parsed
- **THEN** it parses back equal with `reviewed_at` unset
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: Status response round-trips NOT_SUBMITTED and a long reason code
- **WHEN** a `GetVerificationStatusResponse` with status 4 and a 64-character `reject_reason_code` is serialised and parsed
- **THEN** both parse back equal
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: Old readers skip KYC additions and tolerate status 4
- **WHEN** bytes of a `SubmitKycRequest` with three `additional_doc_refs` and a status value 4 are parsed with the pre-change schema
- **THEN** parsing succeeds, existing fields are intact, field 3 is skipped and the status is kept as the number 4
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: KYC access rules are documented
- **WHEN** a reader opens the comments of the four new RPCs and `GetVerificationStatus`
- **THEN** they contain "USER principal", "staff permission kyc.view", "staff permission kyc.open_document", "kyc.document_view", "fail closed", "anonymous", "verification.read", "INVALID_ARGUMENT" and "5 MiB"
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: Missing audit-first note is caught
- **WHEN** the comment helper runs against a fixture `GetKycDocumentUrl` comment lacking "kyc.document_view"
- **THEN** the helper reports failure (the test expects it)
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)
