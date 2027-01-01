## MODIFIED Requirements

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
- **WHEN** the seeded admin creates a shipment on a Paid order and then queries the audit log for that order and action `shipment.admin_create`
- **THEN** exactly one event is returned, without a carrier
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

## REMOVED Requirements

### Requirement: Admin shipment creation is audited
**Reason**: a shipment has no carrier, so the event records none.
**Migration**: "A shipment made by staff is audited without a carrier".

## ADDED Requirements

### Requirement: A shipment made by staff is audited without a carrier

`OrderService.CreateShipment` SHALL, when the caller holds `order.edit`, write one `audit` event after validation and loading the order and before creating the shipment. The event SHALL have `action=shipment.admin_create`, `target_type=order`, `target_id` equal to the order id, `actor_id` equal to the caller's user id and no `metadata`. The tracking code SHALL NOT be recorded. A caller without `order.edit` (a pure seller) SHALL cause no audit call. When the audit write fails or times out on the admin path, the RPC SHALL return `Unavailable` and no shipment SHALL be created.

#### Scenario: Order audit: Admin creates a shipment
- **WHEN** an admin with `order.edit` calls CreateShipment with carrier "SPX" on a Paid order of seller "sa"
- **THEN** the call succeeds and exactly one `shipment.admin_create` event exists for the order without metadata
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestCreateShipmentAdminWritesAuditEvent`

#### Scenario: Order audit: Seller creates a shipment unaudited
- **WHEN** the seller calls CreateShipment on their own Paid order while `audit` is unreachable
- **THEN** the call succeeds and zero audit calls are made
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateShipmentSellerNotAudited`

#### Scenario: Order audit: Shipment refused while audit is down
- **WHEN** an admin calls CreateShipment on a Paid order while `audit` is unreachable
- **THEN** the call returns `Unavailable`, no shipment exists for the order and the order status is unchanged
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateShipmentAuditDownUnavailableNoChange`

#### Scenario: Order audit: Refused shipment calls write no event
- **WHEN** a buyer calls CreateShipment, an unauthenticated caller calls it, an admin passes an empty order_id, and an admin passes an unknown order id
- **THEN** the calls return `PermissionDenied`, `Unauthenticated`, `InvalidArgument` and `NotFound` and zero audit calls are made
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateShipmentRefusedWritesNoAudit`

#### Scenario: Order audit: Shipment on a Cancelled order keeps the audit row
- **WHEN** an admin creates a shipment for a Cancelled order (not shippable; a Pending order is shippable by COD hand-over) and the audit write succeeds
- **THEN** the call returns `FailedPrecondition`, no shipment exists and the audit call count is 1
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateShipmentAdminInvalidStatusAfterAudit`

#### Scenario: Order audit: Shipment refused without an audit client
- **WHEN** `order` is started without `UPSTREAM_AUDIT_ADDR`, so that no admin `CreateShipment` call could run without an audit connection
- **THEN** startup is refused with an error naming `UPSTREAM_AUDIT_ADDR` (there is no audit-less mode, so the call can never run unaudited)
- **VERIFIED BY**: `order` `internal/config` `TestUpstreamAddressesRequiredInEveryEnv`
