## MODIFIED Requirements

### Requirement: Admin order status updates are audited

`OrderService.UpdateOrderStatus` SHALL, when the caller holds `order.edit`, write one `audit` event after validation and loading the order and before applying the transition. The event SHALL have `action=order.admin_status_update`, `target_type=order`, `target_id` equal to the order id, `actor_id` equal to the caller's user id and `metadata` keys `seller_id` (the order's seller) and `to_status` (the requested status enum name). A caller without `order.edit` (a pure seller) SHALL cause no audit call and SHALL be unaffected by `audit` availability. When the audit write fails or times out on the admin path, the RPC SHALL return `Unavailable` and the order SHALL be unchanged.

#### Scenario: Order audit: Admin ships a seller's order
- **WHEN** an admin with `order.edit` calls UpdateOrderStatus to Shipped on a Paid order owned by seller "sa"
- **THEN** the call succeeds, the order is Shipped, and exactly one `order.admin_status_update` event exists for the order with metadata `seller_id`="sa" and `to_status`="ORDER_STATUS_SHIPPED"
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusAdminWritesAuditEvent`

#### Scenario: Order audit: Seller updates their own order unaudited
- **WHEN** the seller calls UpdateOrderStatus to Shipped on their own Paid order while `audit` is unreachable
- **THEN** the call succeeds, the order is Shipped and zero audit calls are made
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusSellerNotAudited`

#### Scenario: Order audit: Order admin who is also the seller is audited
- **WHEN** a caller holding `order.edit` whose user id equals the order's seller id calls UpdateOrderStatus to Shipped on a Paid order
- **THEN** the call succeeds and exactly one `order.admin_status_update` audit call is made with actor_id equal to that user id
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusOrderAdminSellerIsAudited`

#### Scenario: Order audit: Status update refused while audit is down
- **WHEN** an admin calls UpdateOrderStatus to Shipped on a Paid order while `audit` is unreachable
- **THEN** the call returns `Unavailable` and the order status read afterwards is still Paid
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusAuditDownUnavailableNoChange`

#### Scenario: Order audit: Refused status calls write no event
- **WHEN** a buyer calls UpdateOrderStatus, an unauthenticated caller calls it, an admin passes an empty id, an admin passes an unspecified status, and an admin passes an unknown id
- **THEN** the calls return `PermissionDenied`, `Unauthenticated`, `InvalidArgument`, `InvalidArgument` and `NotFound` and zero audit calls are made
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusRefusedWritesNoAudit`

#### Scenario: Order audit: Invalid transition by an admin keeps the audit row
- **WHEN** an admin requests Completed on a Paid order and the audit write succeeds
- **THEN** the call returns `PermissionDenied`, the order stays Paid and the audit call count is 1
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusAdminInvalidTransitionAfterAudit`

#### Scenario: Order audit: Status update refused without an audit client
- **WHEN** `order` is started without `UPSTREAM_AUDIT_ADDR`, so that no admin `UpdateOrderStatus` call could run without an audit connection
- **THEN** startup is refused with an error naming `UPSTREAM_AUDIT_ADDR` (there is no audit-less mode, so the call can never run unaudited)
- **VERIFIED BY**: `order` `internal/config` `TestUpstreamAddressesRequiredInEveryEnv`
