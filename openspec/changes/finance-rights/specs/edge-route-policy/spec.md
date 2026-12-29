## ADDED Requirements

### Requirement: The edge asks for the finance permissions

The procedure policy SHALL map `ListPayouts` to `payout.view`, `ResolvePayout` to `payout.decide`, `ListProviderRefunds` to `refund.view`, `ResolveProviderRefund` to `refund.decide` and `GetXuLiability` to `xu.view`. Calls shared with buyers and sellers SHALL have no gate there.

#### Scenario: Finance edge: The pinned set
- **WHEN** the policy is read, and a principal with only `admin` and `promotion.admin` calls each of the five
- **THEN** the set is exactly as listed and each call is refused without a call to the service
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`; `edge/gateway/internal/edge/finance_policy_test.go` `TestFinanceCallsNeedTheirPermission`
