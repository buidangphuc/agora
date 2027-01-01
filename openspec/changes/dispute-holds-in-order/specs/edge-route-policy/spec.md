## MODIFIED Requirements

### Requirement: The dispute procedures of the staff are gated by their permission at the edge

The gateway SHALL forward `ListDisputes` only with `dispute.view`, and `ResolveDispute` and `OrderService/CloseDisputeHold` only with `dispute.decide`. The scope `admin` SHALL open none of them. `CloseDisputeHold` SHALL be sent once. `OrderService/OpenDisputeHold` SHALL NOT be routed.

#### Scenario: Dispute edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` only and members with one permission each call the three procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches the service, all others get HTTP 403, and `OpenDisputeHold` gives HTTP 501 for each
- **VERIFIED BY**: `edge/gateway/internal/edge/customer_care_policy_test.go` `TestDisputeProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`; `edge/gateway/internal/edge/rpc_classification_test.go` `TestEveryContractRPCIsEitherRoutedOrInternal`

#### Scenario: Dispute edge: The close of a hold is sent once

- **WHEN** `order` answers `UNAVAILABLE` to `CloseDisputeHold` through the gateway
- **THEN** the gateway made one attempt and passes the error on
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`
