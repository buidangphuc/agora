## ADDED Requirements

### Requirement: A fee draws on the whole balance

`ChargeSellerFee` SHALL book a fee when `amount` is within the ledger balance, held money included, checked under the seller lock together with the insert. Otherwise it SHALL return `FAILED_PRECONDITION` and write nothing. A requested payout has left the balance already. A fee SHALL NOT make the balance negative, also with fees and payouts at the same time.

#### Scenario: Fee balance: Above the balance
- **WHEN** 199000 is charged to a seller with 100000
- **THEN** it fails with `FAILED_PRECONDITION` and nothing is booked
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestChargeSellerFee` subtest "A fee above the balance is refused"

#### Scenario: Fee balance: Held money pays a fee
- **WHEN** 199000 is charged to a seller with 300000 of which 250000 is held
- **THEN** it is booked and the balance is 101000
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestChargeSellerFeeFromHeldMoney`

#### Scenario: Fee balance: A requested payout is not used twice
- **WHEN** a seller with 300000 has requested a payout of 200000 and 199000 is charged
- **THEN** it fails with `FAILED_PRECONDITION`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestAFeeLeavesARequestedPayoutAlone`

#### Scenario: Fee balance: Fees and payouts at the same time
- **WHEN** 4 fees and 4 payouts of 100000 run at the same time with 300000 released
- **THEN** at most 3 succeed and the balance is not below 0
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestChargeSellerFeeConcurrentWithPayout`

## REMOVED Requirements

### Requirement: A fee draws only on the withdrawable balance

**Reason**: A new seller has no free money for weeks and could not pay a plan. The money stays inside the marketplace.
**Migration**: Requirement "A fee draws on the whole balance".
