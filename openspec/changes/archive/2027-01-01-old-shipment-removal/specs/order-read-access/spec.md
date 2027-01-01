## MODIFIED Requirements

### Requirement: Admin overrides on order RPCs require order.admin

Wherever an order RPC lets staff act on an order that is not theirs, `order` SHALL recognise them by the permission of
the call only: `order.view` for `GetOrder` and `GetSagaState`, `order.edit` for `UpdateOrderStatus`, `return.view` and `return.decide` for the return-request RPCs. The scopes `admin` and `order.admin`
SHALL NOT open an order. The order's own buyer or seller keeps their access, and a SERVICE principal
holding `order.read` keeps `GetOrder`.

#### Scenario: An admin token without order.admin cannot read another user's saga

- **WHEN** a caller whose token carries `admin` and `order.admin` but not `order.view` calls `GetSagaState` on a buyer's order
- **THEN** the call fails with `permission_denied`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_scope_test.go` `TestBareAdminDoesNotOpenOrders`

#### Scenario: The admin can still read another user's saga

- **WHEN** the seeded admin calls `GetSagaState` on a buyer's order
- **THEN** the call succeeds and returns that order's saga view
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_scope_test.go` `TestBareAdminDoesNotOpenOrders`

#### Scenario: A buyer cannot force-fail another buyer's order

- **WHEN** buyer B calls `ForceFailSaga` on buyer A's `Pending` order
- **THEN** the gateway answers 403 and A's order is still `Pending`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_scope_test.go` `TestForceFailSaga_NeedsAdminAndOrderAdmin`

## REMOVED Requirements

### Requirement: Shipment tracking is readable only by the order's parties

**Reason**: `GetShipmentTracking` is gone; the parcel belongs to `logistics`.

**Migration**: Read the moves of a parcel with `GetTracking` of `logistics`.
