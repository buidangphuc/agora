## MODIFIED Requirements

### Requirement: A payout requires a VERIFIED seller

`RequestPayout` SHALL read the caller's KYC status from `VerificationService.GetVerificationStatus` and SHALL proceed only when the status is `VERIFIED`; for any other status it SHALL fail `FAILED_PRECONDITION` with message "seller verification required" before any ledger or payout row is written.

#### Scenario: Verified seller requests a bank payout
- **WHEN** a seller whose status is `VERIFIED` and whose available balance covers the amount calls `RequestPayout`
- **THEN** the call succeeds and `ListPayoutHistory` returns the new payout with the requested amount
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payout_kyc_gate_test.go` `TestPayoutKycGate_VerifiedSellerRequestsABankPayout`; `contexts/payment/payment/internal/upstream/verification_test.go` `TestPayoutGateVerifiedPasses`; `contexts/payment/payment/internal/store/holdback_test.go` `TestOnlyTheClosedOrderIsPayable`

#### Scenario: Seller who never submitted is refused
- **WHEN** a seller with status `NOT_SUBMITTED` and a positive balance calls `RequestPayout`
- **THEN** the call fails `FAILED_PRECONDITION` with message "seller verification required", `ListPayoutHistory` returns 0 payouts and the wallet balance is unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/upstream/verification_test.go` `TestPayoutGateNonVerifiedStatusesRefused`; `contexts/payment/payment/internal/rpc/payout_kyc_gate_test.go` `TestPayoutKycGate_SellerWhoLosesVerificationIsRefusedOnTheNextCall`

#### Scenario: Seller with a pending submission is refused
- **WHEN** a seller whose latest submission is `PENDING` calls `RequestPayout`
- **THEN** the call fails `FAILED_PRECONDITION` and `ListLedgerEntries` contains 0 new entries
- **VERIFIED BY**: contexts/payment/payment/internal/upstream/verification_test.go :: TestPayoutGateNonVerifiedStatusesRefused

#### Scenario: Seller with a rejected submission is refused
- **WHEN** a seller whose latest submission is `REJECTED` calls `RequestPayout`
- **THEN** the call fails `FAILED_PRECONDITION` and the wallet balance is unchanged
- **VERIFIED BY**: contexts/payment/payment/internal/upstream/verification_test.go :: TestPayoutGateNonVerifiedStatusesRefused

#### Scenario: Seller who loses verification is refused on the next call
- **WHEN** a seller who completed one payout has a newer submission that is not `VERIFIED` and calls `RequestPayout` again
- **THEN** the second call fails `FAILED_PRECONDITION` and `ListPayoutHistory` still returns exactly 1 payout
- **VERIFIED BY**: contexts/payment/payment/internal/rpc/payout_kyc_gate_test.go :: TestPayoutKycGate_SellerWhoLosesVerificationIsRefusedOnTheNextCall
