# payment-payout-obligations Specification

## Purpose
Reports the wallet money and pending payouts of a seller, so that an account with obligations is not deleted.

## Requirements

### Requirement: GetPayoutObligations reports a user's wallet money and pending payouts

`PaymentService.GetPayoutObligations` SHALL return, for the requested `user_id` as seller, `available_balance` (the
ledger balance minus the held amount, never below 0), `held_balance` (proceeds of orders that can still be returned and the open cash debts of the seller, at most the balance),
`pending_payouts` (payout requests in status PENDING or PROCESSING) and `debt_balance` (the amount by which the sum of the
ledger is below 0, as a positive number, otherwise 0). It SHALL accept only a SERVICE principal
with scope `payment.internal.read` and SHALL NOT be routed at the gateway.

#### Scenario: PAY-1 Balance, hold and pending payouts are reported
- **GIVEN** seller S has ledger credits of 500000, of which 200000 are held, and 2 PENDING payout debits of 50000 each
- **WHEN** a SERVICE principal with scope `payment.internal.read` calls `GetPayoutObligations` for S
- **THEN** the response is `available_balance` 200000, `held_balance` 200000 and `pending_payouts` 2
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_obligations_test.go` `TestGetPayoutObligationsReportsMoney`, `contexts/payment/payment/internal/store/payout_obligations_test.go` `TestPayoutObligationsBalances`

#### Scenario: PAY-2 A buyer with no wallet reads zeros
- **WHEN** the service calls `GetPayoutObligations` for a user with no ledger entries and no payout requests
- **THEN** the response is OK with `available_balance` 0, `held_balance` 0, `pending_payouts` 0
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_obligations_test.go` `TestGetPayoutObligationsUnknownUserReadsZeros`, `contexts/payment/payment/internal/store/payout_obligations_test.go` `TestPayoutObligationsBalances`

#### Scenario: PAY-3 Completed and rejected payouts are not pending
- **GIVEN** S has payout requests in COMPLETED and REJECTED status only
- **WHEN** the service calls `GetPayoutObligations` for S
- **THEN** `pending_payouts` is 0
- **VERIFIED BY**: contexts/payment/payment/internal/store TestPayoutObligationsBalances

#### Scenario: PAY-4 A negative balance reads as no available money
- **GIVEN** S's ledger sum is -50000 after a refund deduction
- **WHEN** the service calls `GetPayoutObligations` for S
- **THEN** `available_balance` is 0 and `debt_balance` is 50000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_obligations_test.go` `TestPayoutObligationsBalances`, `contexts/payment/payment/internal/rpc/payout_obligations_unit_test.go` `TestPayoutObligationsKeepTheirFields`

#### Scenario: PAY-5 Another seller's money is not included
- **GIVEN** S has released ledger credits of 100000 and T has ledger credits of 900000
- **WHEN** the service calls `GetPayoutObligations` for S
- **THEN** `available_balance` is 100000 and `held_balance` is 0
- **VERIFIED BY**: contexts/payment/payment/internal/store TestPayoutObligationsBalances

#### Scenario: PAY-6 An empty user id is rejected
- **WHEN** the service calls `GetPayoutObligations` with `user_id` ""
- **THEN** the call fails with `INVALID_ARGUMENT`
- **VERIFIED BY**: contexts/payment/payment/internal/rpc TestGetPayoutObligationsRejectsEmptyUserID

#### Scenario: PAY-7 A user principal is refused
- **WHEN** a signed-in USER principal, including a seller reading its own wallet, calls `GetPayoutObligations`
- **THEN** the call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_obligations_test.go` `TestGetPayoutObligationsRefusesCallers`

#### Scenario: PAY-8 A service principal without the scope is refused
- **WHEN** a SERVICE principal holding only `order.read` calls `GetPayoutObligations`
- **THEN** the call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_obligations_test.go` `TestGetPayoutObligationsRefusesCallers`

#### Scenario: PAY-9 An anonymous caller is refused
- **WHEN** a call without a principal reaches `GetPayoutObligations`
- **THEN** the call fails with `UNAUTHENTICATED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_obligations_test.go` `TestGetPayoutObligationsRefusesCallers`

#### Scenario: PAY-10 The gateway does not route the RPC
- **WHEN** a browser client calls `PaymentService/GetPayoutObligations` through the gateway
- **THEN** the gateway answers HTTP 501 and `payment` receives no request
- **VERIFIED BY**: `edge/gateway/internal/edge/obligations_501_test.go` `TestObligationRPCsAreNotRoutedAtTheGateway`

#### Scenario: PAY-11 A store failure never reads as zero money
- **GIVEN** the payment database is unreachable
- **WHEN** the service calls `GetPayoutObligations` for S
- **THEN** the call fails with a non-OK gRPC status and the response carries no balances
- **VERIFIED BY**: contexts/payment/payment/internal/rpc TestGetPayoutObligationsStoreFailure

#### Scenario: PAY-12 A seller without a debt reads zero debt
- **GIVEN** S has a positive ledger sum of which everything is held
- **WHEN** the service calls `GetPayoutObligations` for S
- **THEN** `debt_balance` is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_obligations_test.go` `TestPayoutObligationsBalances`

#### Scenario: PAY-13 An open cash debt is held
- **GIVEN** S has released ledger credits of 100000 and an open cash debt of 75290, and T has an open cash debt and no ledger entry
- **WHEN** the service calls `GetPayoutObligations` for S and for T
- **THEN** S has `available_balance` 24710, `held_balance` 75290 and `debt_balance` 0, and T has 0 in each
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_obligations_test.go` `TestPayoutObligationsCountTheCashDebt`

### Requirement: A resolved payout stops counting as pending

`GetPayoutObligations.pending_payouts` SHALL count only payout requests in status PENDING or PROCESSING. A payout that `ResolvePayout` completes, fails or rejects (see `seller-payout-holdback`) SHALL leave that count in the same transaction that moves its `PAYOUT` ledger line out of PENDING, so the payout row and the ledger line never disagree about being pending. An approval SHALL NOT change the count.

#### Scenario: A completed payout is no longer pending
- **GIVEN** seller S has 2 PENDING payouts
- **WHEN** one is approved and then completed
- **THEN** `GetPayoutObligations` for S reports `pending_payouts` 2 after the approval and 1 after the completion
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_obligations_test.go` `TestPayoutObligationsStopCountingResolvedPayouts`

#### Scenario: A rejected payout is no longer pending and its money is available again
- **GIVEN** seller S with a 200000 PENDING payout and a remaining available balance of 100000 outside the hold window
- **WHEN** the payout is resolved REJECTED
- **THEN** `pending_payouts` is 0 and `available_balance` is 300000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_obligations_test.go` `TestPayoutObligationsStopCountingResolvedPayouts`

#### Scenario: A failed payout is no longer pending and its money is available again
- **GIVEN** seller S with a payout of 200000 in PROCESSING and a remaining available balance of 100000
- **WHEN** the payout is resolved FAILED
- **THEN** `pending_payouts` is 0 and `available_balance` is 300000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_obligations_test.go` `TestPayoutObligationsStopCountingResolvedPayouts`

#### Scenario: A PROCESSING payout still counts
- **GIVEN** seller S has a payout in PROCESSING
- **WHEN** the service calls `GetPayoutObligations` for S
- **THEN** `pending_payouts` is 1
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_obligations_test.go` `TestPayoutObligationsBalances`
