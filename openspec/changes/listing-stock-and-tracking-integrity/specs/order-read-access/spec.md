## ADDED Requirements

### Requirement: Shipment tracking is readable only by the order's parties

`OrderService.GetShipmentTracking` SHALL fail `InvalidArgument` when none of `tracking_code`, `order_id` and `shipment_id` is set, SHALL require a principal (`Unauthenticated` for none or an anonymous one), SHALL resolve the shipment by tracking code, shipment id or order id as before, SHALL load the shipment's order and SHALL return the shipment only when `canViewOrder` holds for the principal (the order's buyer, its seller, an admin, or a service with scope `order.read`); any other caller SHALL get `PermissionDenied` and no shipment data. An unknown shipment SHALL be `NotFound` for an authenticated caller.

#### Scenario: The buyer and the seller read the tracking of their order
- **GIVEN** an order of buyer B and seller S with a shipment and two checkpoints
- **WHEN** B calls `GetShipmentTracking` by `order_id`, and S calls it by `tracking_code`
- **THEN** both receive the shipment with its two checkpoints
- **VERIFIED BY**: team-order `internal/rpc` `TestGetShipmentTrackingBuyerAndSellerAllowed`

#### Scenario: A service with order.read and an admin may read it
- **WHEN** a service principal with scope `order.read`, and an admin principal, call `GetShipmentTracking` by `shipment_id`
- **THEN** both receive the shipment
- **VERIFIED BY**: team-order `internal/rpc` `TestGetShipmentTrackingServiceAndAdminAllowed`

#### Scenario: A stranger gets nothing by any lookup key
- **GIVEN** an order of buyer B with a shipment
- **WHEN** user X, who is neither its buyer nor its seller, calls `GetShipmentTracking` by `order_id`, by `shipment_id` and by `tracking_code`
- **THEN** each call fails `PermissionDenied` and the response carries no carrier, location or description
- **VERIFIED BY**: team-order `internal/rpc` `TestGetShipmentTrackingStrangerPermissionDenied`

#### Scenario: A service without order.read is denied
- **WHEN** a service principal with no `order.read` scope calls `GetShipmentTracking`
- **THEN** the call fails `PermissionDenied`
- **VERIFIED BY**: team-order `internal/rpc` `TestGetShipmentTrackingServiceWithoutScopeDenied`

#### Scenario: An anonymous caller is unauthenticated
- **WHEN** a caller with no principal, and a caller with principal id `anonymous`, call `GetShipmentTracking` with a valid tracking code
- **THEN** both fail `Unauthenticated`
- **VERIFIED BY**: team-order `internal/rpc` `TestGetShipmentTrackingAnonymousUnauthenticated`

#### Scenario: An empty request or an unknown shipment is rejected
- **WHEN** an authenticated user calls `GetShipmentTracking` with no key, and then with an unknown `tracking_code`
- **THEN** the first fails `InvalidArgument` and the second `NotFound`
- **VERIFIED BY**: team-order `internal/rpc` `TestGetShipmentTrackingInvalidAndUnknown`
