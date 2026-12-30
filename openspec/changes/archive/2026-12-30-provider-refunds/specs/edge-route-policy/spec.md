## ADDED Requirements

### Requirement: Provider refunds are routed and gated on admin at the edge

`gateway` SHALL route `PaymentService/ListProviderRefunds` as a read and `PaymentService/ResolveProviderRefund` as a write that is never retried. Both SHALL be in the set of admin procedures.

#### Scenario: Provider refund edge: only an admin reaches payment
- **WHEN** an anonymous caller, a seller and an admin call both procedures
- **THEN** the first gets 401 and the second 403 without a call to payment, and the admin gets the answer of payment
- **VERIFIED BY**: `edge/gateway/internal/edge/provider_refund_test.go` `TestProviderRefundsNeedTheAdminScope`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

#### Scenario: Provider refund edge: a decision is not retried
- **WHEN** payment answers `unavailable` to a decision and the gateway may retry 2 times
- **THEN** payment receives exactly 1 call and the admin gets 503
- **VERIFIED BY**: `edge/gateway/internal/edge/provider_refund_test.go` `TestARefundDecisionIsNotRetried`
