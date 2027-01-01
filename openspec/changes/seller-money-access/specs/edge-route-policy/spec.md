## MODIFIED Requirements

### Requirement: The payout queue is routed and gated by the payout permissions at the edge

`gateway` SHALL route `PaymentService/ListPayouts` and `PaymentService/ResolvePayout` to payment and SHALL require `payout.view` on `ListPayouts` and `payout.decide` on `ResolvePayout` before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401) and a verified caller without the permission of the call SHALL receive `permission_denied` (HTTP 403); in both cases payment SHALL receive no call. `ListPayouts` SHALL be forwarded as a read. `ResolvePayout` SHALL be forwarded as a write: one attempt, never retried, for every outcome. The gateway SHALL pass the outcome and the reasons on unchanged and SHALL check none of them; whether the payout is the caller's own is decided by payment. `PaymentService/RequestWalletPayout` SHALL NOT exist.

#### Scenario: Payout queue edge: Anonymous and seller callers are refused
- **WHEN** a request without a token and a logged-in seller each call `ListPayouts` and `ResolvePayout` through the gateway
- **THEN** the gateway answers HTTP 401 to the first and HTTP 403 to the second for both RPCs, and payment receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestPayoutQueueNeedsTheAdminScope`

#### Scenario: Payout queue edge: An admin call reaches payment with the admin principal
- **WHEN** a member with `payout.view` and `payout.decide` calls `ListPayouts` and `ResolvePayout` through the gateway
- **THEN** payment receives each request unchanged, the decision with its outcome and reason, with the member's principal id, and the answer passes through
- **VERIFIED BY**: `gateway` `internal/edge` `TestPayoutQueueForwardsTheAdminPrincipal`

#### Scenario: Payout queue edge: A failed resolve is not retried
- **WHEN** payment answers `unavailable` to `ResolvePayout` and, in another call, to `ListPayouts`
- **THEN** payment received exactly 1 `ResolvePayout` call, and the caller gets HTTP 503
- **VERIFIED BY**: `gateway` `internal/edge` `TestResolvePayoutIsNotRetried`

#### Scenario: Payout queue edge: The policy entries are pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list contains `PaymentServiceListPayoutsProcedure` and `PaymentServiceResolvePayoutProcedure` with the scopes `payout.view` and `payout.decide`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinnedSet`

### Requirement: The edge asks for the finance permissions

The procedure policy SHALL map `ListPayouts` to `payout.view`, `ResolvePayout` to `payout.decide`, `ListProviderRefunds` to `refund.view`, `ResolveProviderRefund` to `refund.decide`, `GetXuLiability` to `xu.view`, `CreateAdjustment`, `ListAdjustments` and `ListReconciliationItems` to `wallet.adjust` and `ListSellerDebts` to `wallet.view`. Calls shared with buyers and sellers, `GetOrderStatement` among them, SHALL have no gate there.

#### Scenario: Finance edge: The pinned set
- **WHEN** the policy is read, and a principal with only `admin` and `promotion.admin` calls each of the nine
- **THEN** the set is exactly as listed and each call is refused without a call to the service
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`; `edge/gateway/internal/edge/finance_policy_test.go` `TestFinanceCallsNeedTheirPermission`

#### Scenario: Finance edge: Reading wallets does not open corrections
- **WHEN** a visitor, a member with only `wallet.view`, one with only `wallet.adjust` and a service with the name of a staff permission call the procedures of their and of the other permission
- **THEN** `wallet.view` opens `ListSellerDebts` only, `wallet.adjust` opens `CreateAdjustment`, `ListAdjustments` and `ListReconciliationItems` only, the visitor gets HTTP 401, every other refusal is HTTP 403, and no refused call reaches the service
- **VERIFIED BY**: `edge/gateway/internal/edge/finance_policy_test.go` `TestFinanceCallsNeedTheirPermission`; `edge/gateway/internal/edge/old_scopes_test.go` `TestAServiceWithAStaffNameIsRefused`

## ADDED Requirements

### Requirement: The calls of the seller's money are routed at the edge

`gateway` SHALL route `PaymentService/CreateAdjustment` as a write with one attempt that is never retried, and `ListAdjustments`, `ListReconciliationItems`, `ListSellerDebts` and `GetOrderStatement` as reads that may be repeated. It SHALL pass requests, answers and the reasons of refusals on unchanged. It SHALL forward `GetOrderStatement` for every caller with the caller's principal; `payment` decides. It SHALL NOT write a bank reference, an amount or a raw user id of these calls into a log line.

#### Scenario: Seller money edge: A correction is sent once
- **WHEN** a member with `wallet.adjust` sends a correction that also settles a second item, `payment` answers it, and answers the next one `UNAVAILABLE` while the gateway may retry 2 times
- **THEN** `payment` gets each request once, unchanged and with the member's principal id, and the member gets the answer and then HTTP 503
- **VERIFIED BY**: `edge/gateway/internal/edge/seller_money_test.go` `TestACorrectionReachesPaymentUnchangedAndOnce`; `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

#### Scenario: Seller money edge: The statement reaches payment with the caller
- **WHEN** a visitor, a buyer, a seller and a member with `payment.view` ask for the statement of an order, and `payment` answers, answers NOT_FOUND, or answers UNAUTHENTICATED
- **THEN** `payment` gets each call with the principal of the caller, and each answer and each code reaches the caller unchanged
- **VERIFIED BY**: `edge/gateway/internal/edge/seller_money_test.go` `TestTheStatementReachesPaymentWithTheCaller`

#### Scenario: Seller money edge: No call of the contract is forgotten
- **WHEN** every call of the contracts is made through the gateway by a member with every permission
- **THEN** the five calls reach `payment`, and none of them stands in the list of internal calls
- **VERIFIED BY**: `edge/gateway/internal/edge/rpc_classification_test.go` `TestEveryContractRPCIsEitherRoutedOrInternal`

#### Scenario: Seller money edge: The log holds no typed text
- **WHEN** a repayment with a bank reference succeeds, is refused with `ADJUSTMENT_REFERENCE_TAKEN`, and fails because `payment` is down
- **THEN** each call has one request line with its method and code, the refusal reaches the member with its reason, and no log line holds the bank reference, the amount, the seller id or the id of the member
- **VERIFIED BY**: `edge/gateway/internal/edge/seller_money_test.go` `TestACorrectionLeavesNoTextInTheLog`
