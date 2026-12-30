## MODIFIED Requirements

### Requirement: Admin actions and the dispute refund are audited first through the SDK gate

`order` SHALL write the audit event of `ForceFailSaga`, admin `UpdateOrderStatus`, admin `UpdateReturnStatus`, admin `CreateShipment` and of a dispute-driven return change through `auditx.Gate.Do` before the change. When the audit write fails or times out after 2 seconds, the RPC SHALL return `Unavailable` with the message `audit trail unavailable`, and the order, return or shipment SHALL be unchanged. The action's own error SHALL be returned unchanged when the audit write succeeds. Seller-path calls SHALL NOT write audit events and SHALL work while audit is down. The audit event actions, target types and metadata keys of the existing requirements SHALL be unchanged.

#### Scenario: Admin force-fail with audit down is refused and changes nothing
- **WHEN** `audit` returns `Unavailable` and an admin holding `order.force_cancel` calls `ForceFailSaga` on a Pending order
- **THEN** the call fails `Unavailable` with the message "audit trail unavailable" and the order reads Pending
- **VERIFIED BY**: `order` `internal/rpc` `TestForceFailSagaAuditDownUnavailableNoChange`

#### Scenario: An audit write that hangs is bounded
- **WHEN** `audit` does not answer and an admin calls `CreateShipment`
- **THEN** the call fails `Unavailable` within 3 seconds and no shipment exists
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateShipmentAuditTimeoutBounded`

#### Scenario: A refused transition keeps its audit row and its own error
- **WHEN** `audit` answers and an admin calls `UpdateOrderStatus` for a transition the table forbids
- **THEN** the call fails `FailedPrecondition` and exactly one audit event exists for the order
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusAdminInvalidTransitionAfterAudit`

#### Scenario: A buyer cannot trigger an admin action
- **WHEN** a buyer calls `ForceFailSaga` on the buyer's own order
- **THEN** the call fails `PermissionDenied` (permission denied for a non-admin scope) and zero audit calls are made
- **VERIFIED BY**: `order` `internal/rpc` `TestForceFailSagaDeniedWritesNoAudit`

#### Scenario: A seller is not audited and works while audit is down
- **WHEN** `audit` returns `Unavailable` and the seller of a Paid order calls `UpdateOrderStatus` to Shipped
- **THEN** the call succeeds, the order reads Shipped and zero audit calls were made
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusSellerNotAudited`
