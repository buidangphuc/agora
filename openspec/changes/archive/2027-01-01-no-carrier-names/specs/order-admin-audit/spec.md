## MODIFIED Requirements

### Requirement: A shipment made by staff is audited without a carrier

`OrderService.CreateShipment` SHALL, when the caller holds `order.edit`, write one `audit` event after validation and loading the order and before creating the shipment. The event SHALL have `action=shipment.admin_create`, `target_type=order`, `target_id` equal to the order id, `actor_id` equal to the caller's user id and no `metadata`. The tracking code SHALL NOT be recorded. A caller without `order.edit` (a pure seller) SHALL cause no audit call. When the audit write fails or times out on the admin path, the RPC SHALL return `Unavailable` and no shipment SHALL be created.

#### Scenario: Order audit: Admin creates a shipment
- **WHEN** an admin with `order.edit` calls CreateShipment with carrier "Chuồn Chuồn" on a Paid order of seller "sa"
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
