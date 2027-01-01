## ADDED Requirements

### Requirement: The audited admin order actions are visible in the audit log end to end

Through the gateway with a real `audit`, each of the three audited admin actions SHALL produce exactly one event retrievable by `AuditService.QueryAuditLog` filtered by `target_type` and `target_id`, a pure seller performing the same call SHALL produce none, and while `audit` is stopped the admin action SHALL return `Unavailable` and leave the order unchanged.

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

#### Scenario: Order audit: Seller actions are not audited end to end
- **WHEN** the seller ships their own Paid order through UpdateOrderStatus and then queries the audit log for target_type `order` and that order id
- **THEN** the order reads as Shipped and zero events are returned
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestUpdateOrderStatusSellerNotAudited`

#### Scenario: Order audit: Admin action is refused while audit is down end to end
- **WHEN** the scenario (tagged `@destructive`) calls `stop_audit`, then the seeded admin calls UpdateOrderStatus to Shipped on a seller's Paid order
- **THEN** the call fails with `unavailable`; after `start_audit` the order read by the buyer is Paid and `assert_no_event` holds for the order
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestUpdateOrderStatusAuditDownUnavailableNoChange`; `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestForceFailSagaAuditDownUnavailableNoChange`; `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestDecideReturnAuditDownUnavailableNoChange`; `contexts/ordering/order/internal/upstream/audit_test.go` `TestAuditWriterTimeoutNoRetry`

#### Scenario: Order audit: Buyer cannot use the admin path end to end
- **WHEN** a buyer calls UpdateOrderStatus to Shipped on their own Paid order
- **THEN** the call fails with `permission_denied`, the order remains Paid and zero audit events exist for the order
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_audit_test.go` `TestBuyerCannotShipThroughUpdateOrderStatus`

## REMOVED Requirements

### Requirement: Admin order actions are visible in the audit log end to end

**Reason**: One of its four actions, the shipment made by staff, is gone.

**Migration**: `order.admin_status_update` records a hand-over by staff.

### Requirement: A shipment made by staff is audited without a carrier

**Reason**: `CreateShipment` is gone. Nothing writes `shipment.admin_create` any more; rows of older versions keep the name.

**Migration**: Staff hand an order over with `UpdateOrderStatus`, audited as `order.admin_status_update`.
