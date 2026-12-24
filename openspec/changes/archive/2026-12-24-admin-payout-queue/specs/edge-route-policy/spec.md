## ADDED Requirements

### Requirement: The payout queue is routed and gated on admin at the edge

`gateway` SHALL route `PaymentService/ListPayouts` and `PaymentService/ResolvePayout` to payment and SHALL require the scope `admin` on both before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401) and a verified caller without `admin` SHALL receive `permission_denied` (HTTP 403); in both cases payment SHALL receive no call. `ListPayouts` SHALL be forwarded as a read. `ResolvePayout` SHALL be forwarded as a write: one attempt, never retried. `PaymentService/RequestWalletPayout` SHALL NOT exist.

#### Scenario: Payout queue edge: Anonymous and seller callers are refused
- **WHEN** a request without a token and a logged-in seller each call `ListPayouts` and `ResolvePayout` through the gateway
- **THEN** the gateway answers HTTP 401 to the first and HTTP 403 to the second for both RPCs, and payment receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestPayoutQueueNeedsTheAdminScope`

#### Scenario: Payout queue edge: An admin call reaches payment with the admin principal
- **WHEN** an admin calls `ListPayouts` and `ResolvePayout` through the gateway
- **THEN** payment receives each request unchanged with the admin's principal id and the answer passes through
- **VERIFIED BY**: `gateway` `internal/edge` `TestPayoutQueueForwardsTheAdminPrincipal`

#### Scenario: Payout queue edge: A failed resolve is not retried
- **WHEN** payment answers `unavailable` to `ResolvePayout` and, in another call, to `ListPayouts`
- **THEN** payment received exactly 1 `ResolvePayout` call, and the caller gets HTTP 503
- **VERIFIED BY**: `gateway` `internal/edge` `TestResolvePayoutIsNotRetried`

#### Scenario: Payout queue edge: The policy entries are pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list contains `PaymentServiceListPayoutsProcedure` and `PaymentServiceResolvePayoutProcedure` with the scope `admin`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinnedSet`
