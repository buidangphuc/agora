## MODIFIED Requirements

### Requirement: No audit event for refused dispute resolutions

`EngagementService.ResolveDispute` SHALL write no audit event when the caller is unauthenticated or not a user with `dispute.decide`, when `dispute_id` is empty, when the status is invalid, when the dispute does not exist, or when the dispute is already closed. Authorization SHALL be checked before validation and before any audit call, and `audit` availability SHALL NOT change the result of these refusals.

#### Scenario: Dispute audit: Anonymous caller is unauthenticated
- **WHEN** an anonymous caller calls ResolveDispute
- **THEN** the call returns `Unauthenticated` and no audit event is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeAnonymousNoAudit`

#### Scenario: Dispute audit: Non-admin is denied
- **WHEN** a buyer, a seller and a service principal without `dispute.decide` each call ResolveDispute
- **THEN** each call returns `PermissionDenied`, no audit event is written and the dispute is unchanged
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeNonAdminDeniedNoAudit`

#### Scenario: Dispute audit: Authorization precedes validation
- **WHEN** a non-admin calls ResolveDispute with an empty dispute id and `audit` is down
- **THEN** the call returns `PermissionDenied`, not `InvalidArgument` or `Unavailable`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeAuthBeforeValidationAndAudit`

#### Scenario: Dispute audit: Empty dispute id is rejected
- **WHEN** an admin calls ResolveDispute with an empty dispute id
- **THEN** the call returns `InvalidArgument` and no audit event is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeEmptyIDNoAudit`

#### Scenario: Dispute audit: Invalid status is rejected
- **WHEN** an admin calls ResolveDispute with an unspecified or open status
- **THEN** the call returns `InvalidArgument` and no audit event is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeInvalidStatusNoAudit`

#### Scenario: Dispute audit: Unknown dispute
- **WHEN** an admin calls ResolveDispute with an id that does not exist
- **THEN** the call returns `NotFound` and no audit event is written, also when `audit` is down
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeNotFoundNoAudit`

#### Scenario: Dispute audit: Already closed dispute is not re-audited
- **WHEN** an admin calls ResolveDispute on a dispute already resolved or rejected
- **THEN** the call returns `FailedPrecondition` and no audit event is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeClosedNoAudit`
