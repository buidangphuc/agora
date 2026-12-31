## REMOVED Requirements

### Requirement: KYC reviews are audited before they are applied

**Reason**: the decision is an enum, so no alias exists to normalize.

**Migration**: the added requirement below.

## ADDED Requirements

### Requirement: KYC reviews are audited with their typed decision before they are applied

`VerificationService.ReviewKyc` SHALL, after the authentication check, the check of the staff permission `kyc.decide`, loading the submission, the self-review check, decision validation and the PENDING check, write exactly one `audit` event and only then apply the review. The step order is: authenticate, `kyc.decide`, empty-id check, load submission, self-review check, decision validation, PENDING check, audit write, apply. The event SHALL have `action=kyc.review`, `target_type=kyc_submission`, `target_id` equal to the submission id, `actor_id` equal to the reviewer's user id from the verified Principal (never from the request), and `metadata` keys `decision` (`approve` or `reject`, from `review_decision`) and `user_id` (the submission's owner). No other metadata key SHALL be written. A call refused before the audit write SHALL write no event.

#### Scenario: Admin approval writes one audit event
- **WHEN** admin "adm-1" approves PENDING submission "kyc_1" owned by "u-1"
- **THEN** ReviewKyc returns VERIFIED and exactly one WriteAuditEvent call is made with actor_id "adm-1", action `kyc.review`, target_type `kyc_submission`, target_id "kyc_1" and metadata `decision`="approve", `user_id`="u-1"
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycWritesAuditEvent`

#### Scenario: The event names the typed decision
- **WHEN** an admin reviews a submission with `review_decision` REJECT
- **THEN** the submission becomes REJECTED and the audit metadata `decision` is exactly "reject"
- **VERIFIED BY**: `verification` `internal/rpc` `TestReviewKycAuditNamesTheDecision`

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
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/verification_audit_test.go` `TestReviewKycAuditNamesTheDecision`
