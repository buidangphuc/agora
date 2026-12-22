## MODIFIED Requirements

### Requirement: Errors map through one gRPC error table

Every RPC handler SHALL return errors through `grpcx.Status` with one service `ErrorTable`. A Postgres unique violation (SQLSTATE 23505) SHALL map to `AlreadyExists`, `context.Canceled` to `Canceled` and `context.DeadlineExceeded` to `DeadlineExceeded`. An error with no table entry SHALL return `Internal` with the message "internal error" and SHALL NOT contain driver or upstream error text. A request without a principal or with an anonymous principal SHALL fail `Unauthenticated` on every RPC except `CalculateShippingFee`. The message texts that existing scenarios pin for client-visible failures SHALL be unchanged. The audit write bound is the fixed SDK 2 s; it is no longer configurable (the former `UPSTREAM_CALL_TIMEOUT_SECONDS` is removed).

#### Scenario: A unique violation maps to AlreadyExists
- **WHEN** a store call fails with a Postgres error of SQLSTATE 23505
- **THEN** the handler returns `AlreadyExists`
- **VERIFIED BY**: team-order `internal/rpc` `TestUniqueViolationMapsToAlreadyExists`

#### Scenario: Context errors keep their gRPC codes
- **WHEN** a store call returns `context.Canceled`, and another returns `context.DeadlineExceeded`
- **THEN** the handler returns `Canceled` and `DeadlineExceeded` respectively
- **VERIFIED BY**: team-order `internal/rpc` `TestContextErrorsKeepGRPCCodes`

#### Scenario: An unexpected error does not leak its cause
- **WHEN** a store call fails with the error text "pq: connection to 10.0.0.9 refused"
- **THEN** the handler returns `Internal` with the message "internal error" and the message does not contain "10.0.0.9"
- **VERIFIED BY**: team-order `internal/rpc` `TestHandlerInternalErrorsAreGenericAndDoNotLeakCause`

#### Scenario: An anonymous principal is rejected
- **WHEN** `GetCart` is called with principal id `anonymous`, and `ListBuyerOrders` is called with no principal
- **THEN** both calls fail `Unauthenticated`
- **VERIFIED BY**: team-order `internal/rpc` `TestAnonymousPrincipalUnauthenticated`

#### Scenario: A buyer cannot read another buyer's order
- **WHEN** buyer B calls `GetOrder` for an order between buyer A and seller S
- **THEN** the call fails `PermissionDenied`
- **VERIFIED BY**: team-order `internal/rpc` `TestGetOrderStrangerPermissionDenied`

#### Scenario: Shipment tracking is no longer an anonymous exception
- **WHEN** `GetShipmentTracking` is called with principal id `anonymous`, and with no principal
- **THEN** both calls fail `Unauthenticated`, while `CalculateShippingFee` with principal id `anonymous` still succeeds
- **VERIFIED BY**: team-order `internal/rpc` `TestGetShipmentTrackingAnonymousUnauthenticated`
