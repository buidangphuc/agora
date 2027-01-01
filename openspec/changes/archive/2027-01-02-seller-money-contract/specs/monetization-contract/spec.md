## MODIFIED Requirements

### Requirement: Fee and commission ledger types
`WalletTransactionType` SHALL add `WALLET_TRANSACTION_TYPE_COMMISSION = 4`, `WALLET_TRANSACTION_TYPE_COMMISSION_REVERSAL = 5`, `WALLET_TRANSACTION_TYPE_SUBSCRIPTION_FEE = 6` and `WALLET_TRANSACTION_TYPE_AD_SPEND = 7`, the last documented as reserved and never written in v1. Values 0 to 3 SHALL keep their numbers.

#### Scenario: Four new types at 4 to 7
- **WHEN** the descriptor of `platform.payment.v1.WalletTransactionType` is inspected
- **THEN** it has `COMMISSION=4`, `COMMISSION_REVERSAL=5`, `SUBSCRIPTION_FEE=6` and `AD_SPEND=7`, exactly 16 values in total with those of the later steps, and values 0 to 3 are identical to the baseline pinned in the test
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_WalletTypesShape"

#### Scenario: Old consumer meets a new type
- **WHEN** a message carrying a `WalletTransactionType` field set to 4 is parsed by the previous schema
- **THEN** parsing succeeds, the field reads as enum number 4 with no defined name and every other field is unchanged
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_OldSchemaParsesNewType"

#### Scenario: AD_SPEND is documented as reserved
- **WHEN** the comment on `WALLET_TRANSACTION_TYPE_AD_SPEND` is read
- **THEN** it states that the value is reserved and is not written in v1 because the ad budget is a campaign counter
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_AdSpendDocumentedReserved"
