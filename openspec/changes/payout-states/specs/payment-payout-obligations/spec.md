## MODIFIED Requirements

### Requirement: A resolved payout stops counting as pending

`GetPayoutObligations.pending_payouts` SHALL count only payout requests in status PENDING or PROCESSING. A payout that `ResolvePayout` completes, fails or rejects (see `seller-payout-holdback`) SHALL leave that count in the same transaction that moves its `PAYOUT` ledger line out of PENDING, so the payout row and the ledger line never disagree about being pending. An approval SHALL NOT change the count.

#### Scenario: A completed payout is no longer pending
- **GIVEN** seller S has 2 PENDING payouts
- **WHEN** one is approved and then completed with a bank reference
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
