## ADDED Requirements

### Requirement: The edge asks for the finance permissions

The procedure policy SHALL map `ListPayouts` to `payout.view`, `ResolvePayout` to `payout.decide`, `ListProviderRefunds` to `refund.view`, `ResolveProviderRefund` to `refund.decide` and `GetXuLiability` to `xu.view`. Calls shared with buyers and sellers SHALL have no gate there.

#### Scenario: Finance edge: The pinned set
- **WHEN** the policy is read, and a principal with only `admin` and `promotion.admin` calls each of the five
- **THEN** the set is exactly as listed and each call is refused without a call to the service
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`; `edge/gateway/internal/edge/finance_policy_test.go` `TestFinanceCallsNeedTheirPermission`

## RENAMED Requirements

- FROM: `### Requirement: The payout queue is routed and gated on admin at the edge`
- TO: `### Requirement: The payout queue is routed and gated by the payout permissions at the edge`

- FROM: `### Requirement: The xu calls are routed for signed-in users and the xu report for promotion.admin`
- TO: `### Requirement: The xu calls are routed for signed-in users and the xu report for xu.view`

- FROM: `### Requirement: Provider refunds are routed and gated on admin at the edge`
- TO: `### Requirement: Provider refunds are routed and gated by the refund permissions at the edge`

## MODIFIED Requirements

### Requirement: The payout queue is routed and gated by the payout permissions at the edge

`gateway` SHALL route `PaymentService/ListPayouts` and `PaymentService/ResolvePayout` to payment and SHALL require `payout.view` on `ListPayouts` and `payout.decide` on `ResolvePayout` before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401) and a verified caller without the permission of the call SHALL receive `permission_denied` (HTTP 403); in both cases payment SHALL receive no call. `ListPayouts` SHALL be forwarded as a read. `ResolvePayout` SHALL be forwarded as a write: one attempt, never retried. `PaymentService/RequestWalletPayout` SHALL NOT exist.

#### Scenario: Payout queue edge: Anonymous and seller callers are refused
- **WHEN** a request without a token and a logged-in seller each call `ListPayouts` and `ResolvePayout` through the gateway
- **THEN** the gateway answers HTTP 401 to the first and HTTP 403 to the second for both RPCs, and payment receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestPayoutQueueNeedsTheAdminScope`

#### Scenario: Payout queue edge: An admin call reaches payment with the admin principal
- **WHEN** a member with `payout.view` and `payout.decide` calls `ListPayouts` and `ResolvePayout` through the gateway
- **THEN** payment receives each request unchanged with the member's principal id and the answer passes through
- **VERIFIED BY**: `gateway` `internal/edge` `TestPayoutQueueForwardsTheAdminPrincipal`

#### Scenario: Payout queue edge: A failed resolve is not retried
- **WHEN** payment answers `unavailable` to `ResolvePayout` and, in another call, to `ListPayouts`
- **THEN** payment received exactly 1 `ResolvePayout` call, and the caller gets HTTP 503
- **VERIFIED BY**: `gateway` `internal/edge` `TestResolvePayoutIsNotRetried`

#### Scenario: Payout queue edge: The policy entries are pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list contains `PaymentServiceListPayoutsProcedure` and `PaymentServiceResolvePayoutProcedure` with the scopes `payout.view` and `payout.decide`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinnedSet`

### Requirement: The xu calls are routed for signed-in users and the xu report for xu.view

`gateway` SHALL route `XuService/CheckIn`, `GetMyXu` and `ListMyXuEntries` for every signed-in caller without a scope, and SHALL answer `unauthenticated` (HTTP 401) to an anonymous caller without a call to `promotion`. It SHALL require `xu.view` on `XuService/GetXuLiability` before forwarding.

#### Scenario: Xu edge: the report needs promotion.admin
- **WHEN** a caller with `admin` and `promotion.admin` only, and a caller with `xu.view`, call `GetXuLiability` through the gateway, and a signed-in user without a scope calls the other three
- **THEN** the first gets HTTP 403 and `promotion` receives no call, and each other call reaches `promotion` once
- **VERIFIED BY**: `edge/gateway/internal/edge/xu_test.go` `TestXuCallsNeedNoScopeExceptTheReport`

### Requirement: Provider refunds are routed and gated by the refund permissions at the edge

`gateway` SHALL route `PaymentService/ListProviderRefunds` as a read and `PaymentService/ResolveProviderRefund` as a write that is never retried. `ListProviderRefunds` SHALL need `refund.view` and `ResolveProviderRefund` `refund.decide` before forwarding.

#### Scenario: Provider refund edge: only an admin reaches payment
- **WHEN** an anonymous caller, a seller and a member with the permission call both procedures
- **THEN** the first gets 401 and the second 403 without a call to payment, and the member gets the answer of payment
- **VERIFIED BY**: `edge/gateway/internal/edge/provider_refund_test.go` `TestProviderRefundsNeedTheAdminScope`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

#### Scenario: Provider refund edge: a decision is not retried
- **WHEN** payment answers `unavailable` to a decision and the gateway may retry 2 times
- **THEN** payment receives exactly 1 call and the member gets 503
- **VERIFIED BY**: `edge/gateway/internal/edge/provider_refund_test.go` `TestARefundDecisionIsNotRetried`
