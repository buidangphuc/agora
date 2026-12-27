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

### Requirement: A seller fee is debited once per reference

`PaymentService.ChargeSellerFee` SHALL append exactly one `SUBSCRIPTION_FEE` ledger entry with status `COMPLETED` and
amount `-amount` for `seller_id`, referencing `reference_id`, and return its `entry_id` with `created=true`. A second
call with the same `reference_id`, sequential or concurrent, SHALL book nothing and return the original `entry_id` with
`created=false`. The new entry SHALL appear in the seller's `ListLedgerEntries` as type `SUBSCRIPTION_FEE` with a
negative amount and SHALL lower `GetWalletBalance` by `amount`.

#### Scenario: A fee is debited from the wallet
- **WHEN** a service principal calls `ChargeSellerFee` for a seller with a balance of 500000, kind `SUBSCRIPTION`, amount 199000 and a new `reference_id`
- **THEN** the response has `created=true`, the ledger shows one new `SUBSCRIPTION_FEE` entry of -199000 with status `COMPLETED`, and `GetWalletBalance` is 301000
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestChargeSellerFee` subtest "A fee is debited from the wallet"

#### Scenario: Replaying a reference books nothing
- **WHEN** the same call is repeated with the same `reference_id`
- **THEN** the response has `created=false` with the first call's `entry_id`, and there is still one `SUBSCRIPTION_FEE` entry for it and the same balance
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestChargeSellerFee` subtest "Replaying a reference books nothing"

#### Scenario: Concurrent charges of one reference book once
- **WHEN** eight concurrent `ChargeSellerFee` calls with one `reference_id` arrive for a seller who could pay it
- **THEN** exactly one response has `created=true`, seven have `created=false`, and the seller has one `SUBSCRIPTION_FEE` entry
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestChargeSellerFee` subtest "Concurrent charges of one reference book once"

#### Scenario: A replay still succeeds after the balance dropped
- **WHEN** the fee was booked, a payout then took the balance to 0, and the same call is repeated
- **THEN** the response has `created=false` with the original `entry_id` and no error
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestChargeSellerFee` subtest "A replay still succeeds after the balance dropped"

#### Scenario: Reusing a reference with a different amount is rejected
- **WHEN** a call reuses a booked `reference_id` with a different `amount`
- **THEN** the call fails with `ALREADY_EXISTS` and the ledger and balance are unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestChargeSellerFee` subtest "Reusing a reference with a different amount is rejected"

## REMOVED Requirements

### Requirement: A seller fee is debited once per reference from the withdrawable balance

**Reason**: A fee draws on the whole balance.
**Migration**: Requirement "A seller fee is debited once per reference".

### Requirement: A fee draws only on the withdrawable balance

**Reason**: A new seller has no free money for weeks and could not pay a plan. The money stays inside the marketplace.
**Migration**: Requirement "A fee draws on the whole balance".
