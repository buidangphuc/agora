## ADDED Requirements

### Requirement: The SQL of a service types no code value

The SQL in the Go sources of `order`, `audit`, `shop` and `notification` SHALL NOT compare or set a status, type, kind, state, reason or method with a number or word typed there, also where a query parameter stands left of it with `=`, `<>`, `!=` or `IN`. A statement that a partial index serves SHALL keep its literal, built from the constant.

#### Scenario: Typed values: The guard reads the SQL of order, audit, shop and notification
- **WHEN** the guard reads the SQL in the Go sources of `order`, `audit`, `shop` and `notification`
- **THEN** it finds no typed code value
- **VERIFIED BY**: `contexts/ordering/order/internal/store/sqlguard_test.go` `TestNoSQLOfTheServiceTypesACodeValue`; `contexts/audit/audit/internal/store/sqlguard_test.go` `TestNoSQLOfTheServiceTypesACodeValue`; `contexts/shop/shop/internal/store/sqlguard_test.go` `TestNoSQLOfTheServiceTypesACodeValue`; `contexts/messaging/notification/internal/store/sqlguard_test.go` `TestNoSQLOfTheServiceTypesACodeValue`

#### Scenario: Typed values: A typed value beside a parameter is refused
- **WHEN** a statement compares a parameter with a typed number or word
- **THEN** the guard reports it
- **VERIFIED BY**: `packages/go/pkg/sqlguard/sqlguard_test.go` `TestACodeColumnComparedWithATypedValueIsFound`

#### Scenario: Typed values: A sweep keeps its partial index
- **WHEN** the statements of the sweeps are planned without values for their parameters
- **THEN** each plan names its partial index
- **VERIFIED BY**: `contexts/ordering/order/internal/store/index_plan_pg_test.go` `TestTheSweepsWithALiteralUseTheirPartialIndex`; `contexts/ordering/order/internal/store/returns_closed_pg_test.go` `TestTheSweepUsesItsIndex`, `TestTheSweepOfCancelledOrdersUsesItsIndex`
