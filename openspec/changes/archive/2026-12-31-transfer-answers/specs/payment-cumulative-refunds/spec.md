## MODIFIED Requirements

### Requirement: Paying a refund by hand asks the provider first

Only a FAILED refund SHALL be decided. Recording a payment by hand SHALL need a note of at most 200 characters and the reference of the bank transfer, 1 to 64 characters after trimming, else it SHALL fail with `INVALID_ARGUMENT`, and it SHALL ask the provider first: when the provider paid or is paying, the call SHALL fail with the reason `REFUND_ALREADY_PAID` and the refund SHALL follow the provider; when the provider does not answer, the call SHALL fail with `UNAVAILABLE` and change nothing. A refund paid by hand SHALL never be sent again. The reference SHALL be shown to staff with `refund.view` and SHALL NOT be in an event, a log line or an audit entry.

#### Scenario: Provider refund: a refund paid by hand is never sent again
- **WHEN** a member with `refund.decide` records a FAILED refund as paid by hand with a note and a bank reference
- **THEN** it reads SUCCEEDED and paid by hand, and later sweeps send nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundPaidByHandIsNeverSentAgain`

#### Scenario: Provider refund: paying by hand is refused when the provider already paid
- **WHEN** the provider paid a FAILED refund after all and a member with `refund.decide` records a payment by hand
- **THEN** the call fails with `REFUND_ALREADY_PAID` and the refund reads SUCCEEDED, not paid by hand
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestPayingByHandIsRefusedWhenTheProviderAlreadyPaid`

#### Scenario: Provider refund: paying by hand waits for an answer of the provider
- **WHEN** the provider does not answer the question
- **THEN** the call fails with `UNAVAILABLE` and the refund stays FAILED
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestPayingByHandWaitsForAnAnswerOfTheProvider`

#### Scenario: Provider refund: paying by hand needs a bank reference

- **WHEN** a member with `refund.decide` records a FAILED refund as paid by hand without a reference, with one of 65 characters, and with a valid one
- **THEN** the first two fail with `INVALID_ARGUMENT` before the audit entry and before the provider is asked, and the third is listed with its reference
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestPayingByHandNeedsABankReference`, `apps/admin/src/features/admin/RefundsView.test.tsx` `asks for the bank reference of a refund paid by hand`
