## ADDED Requirements

### Requirement: A resolved payout stops counting as pending

`GetPayoutObligations.pending_payouts` SHALL count only payout requests in status PENDING or PROCESSING. A payout resolved through `ResolvePayout` (see `seller-payout-holdback`) SHALL leave that count in the same transaction that moves its `PAYOUT` ledger entry out of PENDING, so the payout row and the ledger entry never disagree about being pending.

#### Scenario: A completed payout is no longer pending
- **GIVEN** seller S has 2 PENDING payouts
- **WHEN** one is resolved COMPLETED
- **THEN** `GetPayoutObligations` for S reports `pending_payouts` 1
- **VERIFIED BY**: team-payment `internal/store` `TestPayoutObligationsStopCountingResolvedPayouts`

#### Scenario: A rejected payout is no longer pending and its money is available again
- **GIVEN** seller S with a 200000 PENDING payout and a remaining available balance of 100000 outside the hold window
- **WHEN** the payout is resolved REJECTED
- **THEN** `pending_payouts` is 0 and `available_balance` is 300000
- **VERIFIED BY**: team-payment `internal/store` `TestPayoutObligationsStopCountingResolvedPayouts`

#### Scenario: A PROCESSING payout still counts
- **GIVEN** seller S has a payout in PROCESSING
- **WHEN** the service calls `GetPayoutObligations` for S
- **THEN** `pending_payouts` is 1
- **VERIFIED BY**: team-payment `internal/store` `TestPayoutObligationsBalances`
