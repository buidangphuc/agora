## ADDED Requirements

### Requirement: The words of payment are gone from its contract

`PaymentRefund.reason`, `ProviderRefund.last_error_code` and `ProcessMockPaymentResponse.message` SHALL be gone, their numbers and names reserved, and no reader of the contract SHALL use them. `payment` MAY keep the raw code of the provider in its own table.

#### Scenario: Older feedback: Payment has no free word left

- **WHEN** the descriptor test reads the three messages and searches the apps, the services and the e2e suite for the accessors and JSON names that no other message has
- **THEN** the fields do not exist, their numbers are reserved, and a file that still names one fails the test
- **VERIFIED BY**: `contracts/platform/payment/v1/plain_answers_contract_test.go` `TestTheOlderWordsAreGone`
