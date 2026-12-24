## MODIFIED Requirements

### Requirement: Existing payout authorization stays in front of the gate

The gate SHALL run only after the principal, `listing.write` scope, ownership and input checks pass, so authorization and validation errors keep their current codes and never reach `verification`.

#### Scenario: Invalid amount is rejected before the gate
- **WHEN** a seller calls `RequestPayout` with `amount` 0
- **THEN** the call fails `INVALID_ARGUMENT` and `verification` receives 0 status calls
- **VERIFIED BY**: contexts/payment/payment/internal/rpc/payout_kyc_gate_test.go :: TestPayoutKycGate_InvalidAmountIsRejectedBeforeTheGate

#### Scenario: Another seller's wallet is denied before the gate
- **WHEN** a buyer calls `RequestPayout` with another seller's `seller_id`
- **THEN** the call fails `PERMISSION_DENIED` and `verification` receives 0 status calls
- **VERIFIED BY**: contexts/payment/payment/internal/rpc/payout_kyc_gate_test.go :: TestPayoutKycGate_AnotherSellersWalletIsDeniedBeforeTheGate

#### Scenario: Missing listing write scope is denied before the gate
- **WHEN** a user token without `listing.write` calls `RequestPayout`
- **THEN** the call fails `PERMISSION_DENIED` and `verification` receives 0 status calls
- **VERIFIED BY**: contexts/payment/payment/internal/rpc/payout_kyc_gate_test.go :: TestPayoutKycGate_MissingListingWriteScopeIsDeniedBeforeTheGate

#### Scenario: Status comes from the principal not the request
- **WHEN** an unverified seller calls `RequestPayout` with `seller_id` set to a verified seller's id
- **THEN** the call fails `PERMISSION_DENIED` and no payout exists for either seller
- **VERIFIED BY**: contexts/payment/payment/internal/rpc/payout_kyc_gate_test.go :: TestPayoutKycGate_StatusComesFromThePrincipalNotTheRequest

### Requirement: Demo and e2e sellers are verified through real RPCs

The seed and the e2e payout flows SHALL make a seller `VERIFIED` only through `CreateKycUploadUrl`, a presigned PUT, `SubmitKyc` and an admin `ReviewKyc` approve, with no fake service, no bypass flag and no grace period.

#### Scenario: Seeded demo seller can pay out
- **WHEN** the marketplace seed has run and a seeded shop seller with a settled balance calls `RequestPayout`
- **THEN** the call succeeds and `GetVerificationStatus` for that seller returns `VERIFIED`
- **VERIFIED BY**: contexts/payment/payment/readme_test.go :: TestSeedScriptsVerifyPayoutSellers_SeededDemoSellerCanPayOut

#### Scenario: Freshly registered seller is blocked at rollout
- **WHEN** a seller registered after the seed and without a submission calls `RequestPayout`
- **THEN** the call fails `FAILED_PRECONDITION` and `GetVerificationStatus` returns `NOT_SUBMITTED`
- **VERIFIED BY**: e2e/tests/e2e/features/payment/payout_kyc_gate.feature :: Seller who never submitted is refused

## ADDED Requirements

### Requirement: A payout requires a VERIFIED seller

`RequestPayout` SHALL read the caller's KYC status from `VerificationService.GetVerificationStatus` and SHALL proceed only when the status is `VERIFIED`; for any other status it SHALL fail `FAILED_PRECONDITION` with message "seller verification required" before any ledger or payout row is written.

#### Scenario: Verified seller requests a bank payout
- **WHEN** a seller whose status is `VERIFIED` and whose available balance covers the amount calls `RequestPayout`
- **THEN** the call succeeds and `ListPayoutHistory` returns the new payout with the requested amount
- **VERIFIED BY**: e2e/tests/e2e/features/payment/payout_kyc_gate.feature :: Verified seller requests a bank payout

#### Scenario: Seller who never submitted is refused
- **WHEN** a seller with status `NOT_SUBMITTED` and a positive balance calls `RequestPayout`
- **THEN** the call fails `FAILED_PRECONDITION` with message "seller verification required", `ListPayoutHistory` returns 0 payouts and the wallet balance is unchanged
- **VERIFIED BY**: e2e/tests/e2e/features/payment/payout_kyc_gate.feature :: Seller who never submitted is refused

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

## REMOVED Requirements

### Requirement: Payouts require a VERIFIED seller

**Reason**: replaced by "A payout requires a VERIFIED seller", without the scenario of the removed `RequestWalletPayout`.
**Migration**: none; the rule for `RequestPayout` is unchanged.
