## MODIFIED Requirements

### Requirement: Admin return status updates are audited

`OrderService.DecideReturn` SHALL, when the caller holds `return.decide`, write one `audit` event after validation and loading the return request and before applying the transition. The event SHALL have `action=return.admin_status_update`, `target_type=return_request`, `target_id` equal to the return id, `actor_id` equal to the caller's user id and `metadata` keys `order_id` and `to_status` (the enum name of the status that the decision leads to: APPROVED, REJECTED or REFUND_DECIDED). A caller without `return.decide` (a pure seller) SHALL cause no audit call. When the audit write fails or times out on the admin path, the RPC SHALL return `Unavailable` and the return request SHALL be unchanged and no `ReturnRefunded` fact SHALL be emitted.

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
- **THEN** the call returns `Unavailable`, the return stays Approved and no ReturnRefunded event is enqueued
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

### Requirement: Admin order actions are visible in the audit log end to end

Through the gateway with a real `audit`, each of the four audited admin actions SHALL produce exactly one event retrievable by `AuditService.QueryAuditLog` filtered by `target_type` and `target_id`, a pure seller performing the same call SHALL produce none, and while `audit` is stopped the admin action SHALL return `Unavailable` and leave the order unchanged.

#### Scenario: Order audit: Admin force-fail appears in the audit log end to end
- **WHEN** the seeded admin force-fails a buyer's Pending order and then queries the audit log for target_type `order` and that order id
- **THEN** exactly one event has action `order.force_fail`, actor_id equal to the admin's user id and metadata `fail_step`
- **VERIFIED BY**: e2e `features/order/admin_audit.feature` "Order audit: Admin force-fail appears in the audit log end to end"

#### Scenario: Order audit: Admin status update appears in the audit log end to end
- **WHEN** the seeded admin moves a seller's Paid order to Shipped and then queries the audit log for that order
- **THEN** exactly one event has action `order.admin_status_update` with metadata `seller_id` equal to the seller's user id and `to_status`="ORDER_STATUS_SHIPPED", and the order reads as Shipped
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestUpdateOrderStatusAdminWritesAuditEvent`

#### Scenario: Order audit: Admin return update appears in the audit log end to end
- **WHEN** the seeded admin approves a buyer's Requested return and then queries the audit log for target_type `return_request` and the return id
- **THEN** exactly one event has action `return.admin_status_update` with metadata `to_status`="RETURN_STATUS_APPROVED" and `order_id`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestDecideReturnAdminWritesAuditEvent`

#### Scenario: Order audit: Admin shipment appears in the audit log end to end
- **WHEN** the seeded admin creates a shipment with carrier "SPX" on a Paid order and then queries the audit log for that order and action `shipment.admin_create`
- **THEN** exactly one event is returned with metadata `carrier`="SPX"
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestCreateShipmentAdminWritesAuditEvent`

#### Scenario: Order audit: Seller actions are not audited end to end
- **WHEN** the seller ships their own Paid order through UpdateOrderStatus and then queries the audit log for target_type `order` and that order id
- **THEN** the order reads as Shipped and zero events are returned
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestUpdateOrderStatusSellerNotAudited`

#### Scenario: Order audit: Admin action is refused while audit is down end to end
- **WHEN** the scenario (tagged `@destructive`) calls `stop_audit`, then the seeded admin calls UpdateOrderStatus to Shipped on a seller's Paid order
- **THEN** the call fails with `unavailable`; after `start_audit` the order read by the buyer is Paid and `assert_no_event` holds for the order
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestUpdateOrderStatusAuditDownUnavailableNoChange`; `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestForceFailSagaAuditDownUnavailableNoChange`; `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestDecideReturnAuditDownUnavailableNoChange`; `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestCreateShipmentAuditDownUnavailableNoChange`; `contexts/ordering/order/internal/upstream/audit_test.go` `TestAuditWriterTimeoutNoRetry`

#### Scenario: Order audit: Buyer cannot use the admin path end to end
- **WHEN** a buyer calls UpdateOrderStatus to Shipped on their own Paid order
- **THEN** the call fails with `permission_denied`, the order remains Paid and zero audit events exist for the order
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestBuyerCannotShipThroughUpdateOrderStatus`
