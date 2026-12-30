## MODIFIED Requirements

### Requirement: HasCompletedOrder is restricted to SERVICE principals with order.read

`OrderService.HasCompletedOrder` SHALL be callable only by a SERVICE principal holding the `order.read` scope.
Unlike `canViewOrder`, the staff permission `order.view` does not grant access here.

#### Scenario: Buyer principal refused

- **WHEN** a USER principal (the buyer themselves or a seller) calls `HasCompletedOrder`
- **THEN** the system SHALL fail with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/q7_has_completed_order_test.go` `TestQ7HasCompletedOrder_CallerAuthorization`

#### Scenario: Admin refused

- **WHEN** a USER principal holding `order.view` calls `HasCompletedOrder`
- **THEN** the system SHALL fail with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/q7_has_completed_order_test.go` `TestQ7HasCompletedOrder_CallerAuthorization`

#### Scenario: Service without the scope refused

- **WHEN** a SERVICE principal without the `order.read` scope calls `HasCompletedOrder`
- **THEN** the system SHALL fail with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/q7_has_completed_order_test.go` `TestQ7HasCompletedOrder_CallerAuthorization`

#### Scenario: Unauthenticated call refused

- **WHEN** the call carries no principal
- **THEN** the system SHALL fail with `UNAUTHENTICATED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/q7_has_completed_order_test.go` `TestQ7HasCompletedOrder_CallerAuthorization`
