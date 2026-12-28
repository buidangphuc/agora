## MODIFIED Requirements

### Requirement: KYC reviews are audited before they are applied

`VerificationService.ReviewKyc` SHALL, after the authentication check, the check of the staff permission `kyc.decide`, loading the submission, the self-review check, decision validation and the PENDING check, write exactly one `audit` event and only then apply the review. The step order is: authenticate, `kyc.decide`, empty-id check, load submission, self-review check, decision validation, PENDING check, audit write, apply. The event SHALL have `action=kyc.review`, `target_type=kyc_submission`, `target_id` equal to the submission id, `actor_id` equal to the reviewer's user id from the verified Principal (never from the request), and `metadata` keys `decision` (normalized to `approve` or `reject`) and `user_id` (the submission's owner). No other metadata key SHALL be written. A call refused before the audit write SHALL write no event.

#### Scenario: Admin approval writes one audit event
- **WHEN** admin "adm-1" approves PENDING submission "kyc_1" owned by "u-1"
- **THEN** ReviewKyc returns VERIFIED and exactly one WriteAuditEvent call is made with actor_id "adm-1", action `kyc.review`, target_type `kyc_submission`, target_id "kyc_1" and metadata `decision`="approve", `user_id`="u-1"
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycWritesAuditEvent`

#### Scenario: Decision alias is normalized in the event
- **WHEN** an admin reviews a submission with decision " Rejected " (alias, padded, mixed case)
- **THEN** the submission becomes REJECTED and the audit metadata `decision` is exactly "reject"
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycAuditDecisionNormalized`

#### Scenario: Audit is written before the review is applied
- **WHEN** ReviewKyc runs for an admin
- **THEN** the recorded call order is audit write, then repository status update
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycAuditBeforeUpdate`

#### Scenario: Actor comes from the principal, not the request
- **WHEN** admin "adm-1" calls ReviewKyc for a submission
- **THEN** the audit event actor_id is "adm-1" and the audit metadata holds no `doc_type` or `doc_ref`
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycAuditActorAndNoDocumentData`

#### Scenario: Non-admin caller is denied without an audit write
- **WHEN** a caller without `kyc.decide` (403 at the edge, PermissionDenied at the service) calls ReviewKyc
- **THEN** the call is refused, zero audit calls are made and the submission is unchanged
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycNonAdminNoAudit`

#### Scenario: Audit call uses the service principal
- **WHEN** the audit client sends WriteAuditEvent
- **THEN** the outgoing metadata principal is id `service-verification`, type `service`, scopes `audit.write`, and the admin's own principal metadata is absent
- **VERIFIED BY**: `verification` `internal/upstream` `TestAuditClientUsesServicePrincipal`

#### Scenario: Audited approve is visible end to end
- **WHEN** an admin approves a seller's pending KYC through the gateway
- **THEN** the gateway returns 200, the seller's status is verified, and QueryAuditLog as admin for target_type `kyc_submission` and the submission id returns exactly 1 event with action `kyc.review`, the admin's user id as actor, and metadata `decision`="approve" and `user_id`=the seller's id
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/verification_audit_test.go` `TestReviewKycWritesAuditEvent`; `contexts/identity/verification/internal/upstream/audit_test.go` `TestAuditClientUsesServicePrincipal`

#### Scenario: Audited reject is visible end to end
- **WHEN** an admin rejects a seller's pending KYC through the gateway
- **THEN** the gateway returns 200, the seller's status is rejected (not verified), and QueryAuditLog for that submission returns exactly 1 `kyc.review` event with metadata `decision`="reject"
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/verification_audit_test.go` `TestReviewKycAuditDecisionNormalized`

### Requirement: Refused reviews write no audit event

ReviewKyc SHALL write no audit event when the call is refused before the audit step: unauthenticated or anonymous caller (Unauthenticated), caller without the staff permission `kyc.decide` (PermissionDenied), unknown or empty submission id (NotFound / InvalidArgument), reviewer is the submission's owner (PermissionDenied), unrecognised decision (InvalidArgument), or a submission that is no longer PENDING (FailedPrecondition). Authorization SHALL be checked before the submission is loaded.

#### Scenario: Non-admin is denied and nothing is written
- **WHEN** a buyer without `kyc.decide` calls ReviewKyc on a pending submission
- **THEN** the call returns `PermissionDenied`, zero audit calls are made and the submission stays PENDING
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycNonAdminNoAudit`

#### Scenario: Anonymous and identity-less callers are refused
- **WHEN** an anonymous principal, and separately a principal with no identity, call ReviewKyc
- **THEN** both return `Unauthenticated` and zero audit calls are made
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycAnonymousNoAudit`

#### Scenario: Admin cannot review their own submission
- **WHEN** an admin reviews a submission they submitted
- **THEN** the call returns `PermissionDenied` and zero audit calls are made
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycSelfReviewNoAudit`

#### Scenario: Unknown submission
- **WHEN** an admin reviews submission id "kyc_missing"
- **THEN** the call returns `NotFound` and zero audit calls are made
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycNotFoundNoAudit`

#### Scenario: Empty submission id is rejected
- **WHEN** an admin calls ReviewKyc with an empty submission id
- **THEN** the call returns `InvalidArgument` and zero audit calls are made
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycEmptyIDNoAudit`

#### Scenario: Invalid decision is rejected before audit
- **WHEN** an admin calls ReviewKyc with decision "maybe" and then with decision ""
- **THEN** both return `InvalidArgument`, zero audit calls are made and the submission stays PENDING
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycInvalidDecisionNoAudit`

#### Scenario: Already reviewed submission is refused before audit
- **WHEN** an admin reviews a submission that is already VERIFIED
- **THEN** the call returns `FailedPrecondition`, zero audit calls are made and the status is unchanged
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycAlreadyReviewedNoAudit`

#### Scenario: Non-admin approval writes no event end to end
- **WHEN** a buyer approves their own pending KYC through the gateway
- **THEN** the gateway returns 403 and QueryAuditLog as admin for that submission id returns 0 events
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/verification_test.go` `TestBuyerCannotReview`; `contexts/identity/verification/internal/rpc/verification_audit_test.go` `TestReviewKycNonAdminNoAudit`; `edge/gateway/internal/edge/sanitize_test.go` `TestUpstreamErrorMessagesAreSanitisedAtTheEdge`
