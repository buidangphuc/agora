## MODIFIED Requirements

### Requirement: Admin return status updates are audited

`OrderService.DecideReturn` SHALL, when the caller holds `return.decide`, write one `audit` event after validation and loading the return request and before applying the transition. The event SHALL have `action=return.admin_status_update`, `target_type=return_request`, `target_id` equal to the return id, `actor_id` equal to the caller's user id and `metadata` keys `order_id` and `to_status` (the enum name of the status that the decision leads to: APPROVED, REJECTED or REFUND_DECIDED). A caller without `return.decide` (a pure seller) SHALL cause no audit call. When the audit write fails or times out on the admin path, the RPC SHALL return `Unavailable` and the return request SHALL be unchanged and no `UndoDecided` SHALL be emitted.

#### Scenario: Order audit: Admin approves a return
- **WHEN** an admin with `return.decide` calls DecideReturn to approve a Requested return of order "o-1"
- **THEN** the call succeeds, the return is Approved, and exactly one `return.admin_status_update` event exists with target_type `return_request`, metadata `order_id`="o-1" and `to_status`="RETURN_STATUS_APPROVED"
- **VERIFIED BY**: `order` `internal/rpc` `TestDecideReturnAdminWritesAuditEvent`

#### Scenario: Order audit: Seller updates their own return unaudited
- **WHEN** the seller calls DecideReturn to approve a return of their own order while `audit` is unreachable
- **THEN** the call succeeds and zero audit calls are made
- **VERIFIED BY**: `order` `internal/rpc` `TestDecideReturnSellerNotAudited`

#### Scenario: Order audit: Return update refused while audit is down
- **WHEN** an admin calls DecideReturn to refund now an Approved return while `audit` is unreachable
- **THEN** the call returns `Unavailable`, the return stays Approved and no `UndoDecided` is enqueued
- **VERIFIED BY**: `order` `internal/rpc` `TestDecideReturnAuditDownUnavailableNoChange`

#### Scenario: Order audit: Refused return calls write no event
- **WHEN** a buyer calls DecideReturn, an unauthenticated caller calls it, an admin passes an empty id, an admin passes no decision, and an admin passes an unknown id
- **THEN** the calls return `PermissionDenied`, `Unauthenticated`, `InvalidArgument`, `InvalidArgument` and `NotFound` and zero audit calls are made
- **VERIFIED BY**: `order` `internal/rpc` `TestDecideReturnRefusedWritesNoAudit`

#### Scenario: Order audit: Invalid return transition by an admin keeps the audit row
- **WHEN** an admin requests Refunded on a Requested return and the audit write succeeds
- **THEN** the call returns `FailedPrecondition`, the return stays Requested and the audit call count is 1
- **VERIFIED BY**: `order` `internal/rpc` `TestDecideReturnAdminInvalidTransitionAfterAudit`

#### Scenario: Order audit: Return update refused without an audit client
- **WHEN** `order` is started without `UPSTREAM_AUDIT_ADDR`, so that no admin `DecideReturn` call could run without an audit connection
- **THEN** startup is refused with an error naming `UPSTREAM_AUDIT_ADDR` (there is no audit-less mode, so the call can never run unaudited)
- **VERIFIED BY**: `order` `internal/config` `TestUpstreamAddressesRequiredInEveryEnv`
