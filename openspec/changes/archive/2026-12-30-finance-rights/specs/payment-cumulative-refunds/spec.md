## MODIFIED Requirements

### Requirement: A payment can be refunded several times up to its amount

`RefundPayment` SHALL accept a refund of a payment whose status is `PAID` or `PARTIALLY_REFUNDED` when the requested
amount is positive and at most the refundable remainder (the payment amount minus its cumulative refunded amount).
After an accepted refund, the payment's refunded amount SHALL grow by the refund's amount. Its status SHALL be
`PARTIALLY_REFUNDED` while the refunded amount is below the payment amount and `REFUNDED` once they are equal.

A refund of a `REFUNDED` payment, or one above the remainder, SHALL fail with `FAILED_PRECONDITION` and write nothing.
The message for an amount above the remainder SHALL be `refund amount exceeds the refundable remainder`. The
refunded amount SHALL never exceed the payment amount, including under concurrent refunds by any path (seller or
staff calls, returns, cancellation).

#### Scenario: Two partial refunds leave the payment partially refunded and then refunded

- **WHEN** the seller of a paid order of 500000 refunds 200000 and then 300000 through the gateway, each with its own
  refund id
- **THEN** after the first refund the payment reads `PARTIALLY_REFUNDED` with a refunded amount of 200000
- **AND** after the second it reads `REFUNDED` with a refunded amount of 500000

#### Scenario: A refund above the remainder is refused and writes nothing

- **WHEN** 200000 of a paid order of 500000 has been refunded and the seller refunds 300001 with a fresh refund id
- **THEN** the call fails with `FAILED_PRECONDITION` and message `refund amount exceeds the refundable remainder`
- **AND** the payment still reads `PARTIALLY_REFUNDED` with a refunded amount of 200000 and one refund
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_AboveRemainderWritesNothing`

#### Scenario: Two partial refunds racing near the cap cannot over-refund

- **WHEN** 300000 of a credited payment of 500000 has been refunded and the seller sends two concurrent refunds of
  150000 with different refund ids
- **THEN** exactly one succeeds and the other fails with `FAILED_PRECONDITION`
- **AND** the payment reads `PARTIALLY_REFUNDED` with a refunded amount of 450000
- **AND** the seller has exactly two `REFUND_DEDUCTION` entries for the payment, -300000 and -150000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_ConcurrentNearTheCap`

#### Scenario: Concurrent refunds with their own ids refund at most the payment amount

- **WHEN** the seller of a credited payment of 500000 sends eight concurrent refunds of 125000, each with its own
  refund id
- **THEN** exactly four succeed and the other four fail with `FAILED_PRECONDITION`
- **AND** the payment reads `REFUNDED` with a refunded amount of 500000 and four refunds
- **AND** the seller has exactly four `REFUND_DEDUCTION` entries of -125000, each referencing one of the successful
  refunds
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_ConcurrentDistinctKeysCapAtAmount`

### Requirement: The order's seller can read the order's payment

`GetPayment` SHALL return the payment to three callers:

- the order's buyer;
- the order's seller, as reported by `order`;
- a principal of type user with `payment.view`.

Every other caller SHALL get `PERMISSION_DENIED`.

#### Scenario: The order's seller reads the payment of their order

- **WHEN** the seller of a paid order calls `GetPayment` with the order id through the gateway
- **THEN** the call returns the order's payment with its status, refunded amount and refunds
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refund_rpc_test.go` `TestGetPayment_ReadersAndWireRefunds`

#### Scenario: Another seller cannot read the payment of an order

- **WHEN** a seller who does not sell the order calls `GetPayment` with that order's id through the gateway
- **THEN** the call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refund_rpc_test.go` `TestGetPayment_ReadersAndWireRefunds`

### Requirement: A provider refund is sent once and followed until it arrives

The service SHALL send a due refund outside a database transaction, under the same id on every try. It SHALL store the refund as SENT before it calls the provider, and SHALL ask the provider about a SENT refund before it sends it again. A refund that failed SHALL be tried again after waits that double up to `PAYMENT_REFUND_MAX_WAIT`. After 10 failed tries the refund SHALL be FAILED and SHALL NOT be sent until a member with `refund.decide` decides.

#### Scenario: Provider refund: a timeout after the provider paid refunds once
- **WHEN** the provider pays a refund but its answer times out
- **THEN** the next try asks the provider, finds the payment, and sends nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestATimeoutAfterTheProviderPaidRefundsOnce`

#### Scenario: Provider refund: two replicas send a refund once
- **WHEN** 10 sweeps of two replicas run at the same time with one due refund
- **THEN** the provider receives it once
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestTwoReplicasSendARefundOnce`

#### Scenario: Provider refund: a failed refund waits for an admin
- **WHEN** the provider refuses a refund 10 times and a member with `refund.decide` then sends it again
- **THEN** it reads FAILED and is not sent in between, and succeeds after the retry
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestAFailedRefundWaitsForAnAdminAndSucceedsAfterARetry`; `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestTheAuditTargetOfLooseMoneyFitsTheAuditLog`; `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestASellerRefundThatTheProviderRefusesFailsAfterTenTriesAndSucceedsAfterARetry`

### Requirement: Paying a refund by hand asks the provider first

Only a FAILED refund SHALL be decided. Recording a payment by hand SHALL need a note of at most 200 characters and SHALL ask the provider first: when the provider paid or is paying, the call SHALL fail with the reason `REFUND_ALREADY_PAID` and the refund SHALL follow the provider; when the provider does not answer, the call SHALL fail with `UNAVAILABLE` and change nothing. A refund paid by hand SHALL never be sent again.

#### Scenario: Provider refund: a refund paid by hand is never sent again
- **WHEN** a member with `refund.decide` records a FAILED refund as paid by hand with a note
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
