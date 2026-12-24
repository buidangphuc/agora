## 1. Contract

- [x] 1.1 Red descriptor and comment tests, then `ListPayouts`, `resolution_reason`, `resolved_at` and the catalogue of 28 actions

## 2. Payment

- [x] 2.1 Red Postgres tests, then the balance rule of COMPLETED under the seller lock, with its reason codes
- [x] 2.2 REJECTED needs a reason; the payout history shows the outcome
- [x] 2.3 `ListPayouts`: keyset paging, one money query per page, admin only, masked account numbers, index migration
- [x] 2.4 A repeated resolve answers `already_resolved`

## 3. Gateway

- [x] 3.1 Forward `ListPayouts` as a read and `ResolvePayout` as a write, both in `adminProcedures`

## 4. One payout path

- [x] 4.1 Seller dialog with bank details, one key per submission, locked from an attempt without an answer until the submission succeeds
- [x] 4.2 Remove `RequestWalletPayout` from the contract, payment, the gateway, the seller app and e2e

## 5. Screens

- [x] 5.1 Admin: `/admin/payouts` with the filter, the two dialogs and the conflict and audit errors
- [x] 5.2 Seller: payout history with the status and the reject reason
- [x] 5.3 FEATURES.yaml of the admin and seller apps: planned entries become not-testable with their tests

## 6. Documentation

- [x] 6.1 READMEs and FEATURES.yaml of payment, gateway and contracts

## 7. e2e

- [x] 7.1 [e2e] capability: admin-payout-queue-ui scenario: "Payout queue: An admin completes one payout and rejects the other"
- [x] 7.2 [e2e] capability: payout-kyc-gate scenario: "Verified seller requests a bank payout"

## 8. Verification

- [x] 8.1 Go, web, proto, specs, features and repo jobs of `ci_local.sh`
- [x] 8.2 e2e green for the payout features on a stack with `e2e/compose/standing.yaml`
