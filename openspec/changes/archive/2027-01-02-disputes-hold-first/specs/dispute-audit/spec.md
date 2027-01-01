## MODIFIED Requirements

### Requirement: Dispute resolution is audited before it is applied

`EngagementService.ResolveDispute` SHALL, after authorization, validation, loading the dispute and the closed check have passed, write exactly one `audit` event and only then update the dispute. The event SHALL have `action=dispute.resolve`, `target_type=dispute`, `target_id` equal to the dispute id, `actor_id` equal to the admin's user id from the verified Principal, and `metadata` holding `resolution` (trimmed request note), `order_id` (the dispute's order), `status` (the requested status), `ruling`, `return_id` and `awarded_value` (empty without a ruling for the buyer). The audit write SHALL use the `engagement` service principal with scope `audit.write`. A call refused before the audit step SHALL write no event.

#### Scenario: Dispute audit: Admin resolves a dispute and one event is written
- **WHEN** an admin with user id "adm-1" calls ResolveDispute for investigating dispute "d-1" of order "o-1" with status resolved, a ruling for the buyer, an award of 200000 and resolution "refund buyer"
- **THEN** the dispute status becomes resolved and exactly one WriteAuditEvent call is made with action `dispute.resolve`, target_type `dispute`, target_id "d-1", actor_id "adm-1", and metadata `resolution`="refund buyer", `order_id`="o-1", `status`="resolved", `ruling`="buyer_favour", `awarded_value`="200000"
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeWritesAuditEvent`

#### Scenario: Dispute audit: Investigating dispute can be updated again with one event each
- **WHEN** an admin calls ResolveDispute with status investigating twice on the same dispute (an investigating dispute is not closed, so the current service allows it)
- **THEN** each call returns OK and writes exactly one `dispute.resolve` event, 2 in total
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeInvestigatingRepeatAudited`

#### Scenario: Dispute audit: Any permitted target status is audited
- **WHEN** an admin moves an open dispute to rejected, and another open dispute to investigating
- **THEN** each call writes exactly one `dispute.resolve` event whose metadata `status` equals the requested status
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeAuditsEveryStatus`

#### Scenario: Dispute audit: Audit is written before the update
- **WHEN** ResolveDispute runs for an open dispute
- **THEN** the recorded call order is the audit write, then the repository update
- **VERIFIED BY**: `engagement` `internal/engagement` `TestResolveDisputeAuditBeforeUpdateAndEvent`

#### Scenario: Dispute audit: written as the service principal
- **WHEN** the audit client sends the `dispute.resolve` event through the generic write method
- **THEN** the outgoing principal is `service-engagement`, type `service`, scopes `audit.write`, and the admin's own principal metadata is absent
- **VERIFIED BY**: `engagement` `internal/upstream` `TestAuditClientWriteEventUsesServicePrincipal`

#### Scenario: Dispute audit: Hide-review audit behaviour is unchanged
- **WHEN** an admin hides a review after the generic write method is introduced
- **THEN** the event still has action `review.hide`, target_type `review` and metadata `reason` and `listing_id`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_hide_test.go` `TestHideReviewAuditEventFields`; `contexts/community/engagement/internal/engagement/gates_test.go` `TestGateWritesAuditBeforeStateChange`

#### Scenario: Dispute audit: Resolution note is trimmed in the event
- **WHEN** an admin resolves a dispute with resolution "  refund  "
- **THEN** the audit metadata `resolution` equals "refund" and the stored dispute resolution equals "refund"
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeAuditResolutionTrimmed`

#### Scenario: Dispute audit: Empty resolution is audited as empty
- **WHEN** an admin moves a dispute to investigating with an empty resolution
- **THEN** the event is written with metadata `resolution`="" and the call returns OK
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeEmptyResolutionAudited`
