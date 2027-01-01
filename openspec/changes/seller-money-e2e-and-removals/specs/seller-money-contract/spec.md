## ADDED Requirements

### Requirement: The older ways of the seller's money are gone

`PaymentService` SHALL NOT have `GetOrderSettlement` or its two messages. `PayoutRequest` SHALL reserve number and name of `resolution_reason` (9), `ResolvePayoutRequest` those of `reason` (3) and `PayoutQueueRow` those of `can_complete` (3). No code of the services, the gateway, the apps, `e2e` or the seed SHALL name what is gone, and the admin app SHALL have no text for the refusal `PAYOUT_NOT_PENDING`. The list of typed texts that stand in a field named like a fixed set SHALL have no entry for a payout.

#### Scenario: Seller money contract: What is gone stays reserved

- **WHEN** the descriptor test reads `PaymentService`, `PayoutRequest`, `ResolvePayoutRequest` and `PayoutQueueRow`
- **THEN** the call, its messages and the three fields are missing, and each number and name of a field is reserved
- **VERIFIED BY**: `contracts/platform/payment/v1/older_seller_money_contract_test.go` `TestTheOlderWaysOfTheSellersMoneyAreGone`

#### Scenario: Seller money contract: A leftover caller fails the test

- **WHEN** the same test searches `apps`, `contexts`, `edge`, `packages`, `e2e` and `tools/seed` for the call, the accessors and JSON names of the fields that no other message has, and `PAYOUT_NOT_PENDING`
- **THEN** it finds none outside migrations, test data and generated code, and a file that names one fails the test with its path
- **VERIFIED BY**: `contracts/platform/payment/v1/older_seller_money_contract_test.go` `TestTheOlderWaysOfTheSellersMoneyAreGone`

#### Scenario: Seller money contract: No typed reason of a payout is excused

- **WHEN** the test of fixed sets walks every string field of the contract
- **THEN** it passes without an entry for `PayoutRequest` and `ResolvePayoutRequest`, and a new field `reason` of type string in one of them is refused
- **VERIFIED BY**: `contracts/fixed_sets_contract_test.go` `TestFieldsNamedLikeAFixedSetAreEnums`
