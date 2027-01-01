## ADDED Requirements

### Requirement: The reads of undos are routed at the edge

`gateway` SHALL route `OrderService/ListOrderUndos`, `OrderService/QuoteUndo` and `OrderService/ListUndoWork` as reads that may be repeated. It SHALL have no gate of its own for them, because buyers, sellers and staff with different permissions call them; `order` decides.

#### Scenario: Undo edge: The three reads reach order with the caller

- **WHEN** a visitor, a buyer and a member with `refund.view` call the three through the gateway
- **THEN** `order` gets each call with the principal of the caller and its answer, also `PERMISSION_DENIED`, reaches the caller unchanged
- **VERIFIED BY**: `edge/gateway/internal/edge/order_undo_test.go` `TestTheReadsOfUndosReachOrderWithTheCaller`

#### Scenario: Undo edge: Only reads are repeated

- **WHEN** `order` answers `UNAVAILABLE` to the three
- **THEN** each is tried again, and the calls that change an undo still reach `order` once
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`
