## ADDED Requirements

### Requirement: A refund goes back through the provider that took the money

A refund with a positive applied amount of a payment that a provider receipt settled SHALL write one provider refund in the same transaction, with the refund id as its id. A payment without a receipt SHALL get none. Every row of unmatched money SHALL get one provider refund in the transaction that writes it, without a refund of the payment and without a seller entry. The provider refunds of one receipt SHALL never exceed its amount; a refund above it SHALL fail and write nothing. Each `PaymentRefund` SHALL carry the status of its provider refund.

#### Scenario: Provider refund: a refund goes back once and the payment shows it
- **WHEN** a return of 120000 of an online payment of 300000 is refunded twice by redelivery, and the order is then cancelled
- **THEN** the provider gets one refund of 120000 and one of 180000, and both read SUCCEEDED on the payment
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundOfAnOnlinePaymentGoesBackThroughTheProvider`; `e2e/tests/e2e/features/payment/provider_refund.feature` `Provider refund: a cancelled paid order is sent back`

#### Scenario: Provider refund: a payment without a receipt has no provider refund
- **WHEN** a payment that no provider receipt settled is refunded
- **THEN** the refund is recorded and no provider refund exists
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundOfAPaymentWithoutAReceiptStaysInTheLedger`

#### Scenario: Provider refund: money that fits no order goes back in full
- **WHEN** a buyer pays 1700 for two orders of which one of 700 was cancelled, and then pays the same attempt again
- **THEN** 700 and 1700 go back through the provider, the paid order keeps its payment and has no refund
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestMoneyThatFitsNoOrderGoesBackInFull`; `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestASecondPaymentIsListedAsReturnedAndTheOrderStaysPaid`

#### Scenario: Provider refund: refunds never exceed the received amount
- **WHEN** 12 refunds of 900 for the two orders of a receipt of 5000 run in parallel, and then a payment row claims more than was received
- **THEN** the provider refunds add up to 5000, and the refund above it is refused and writes nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestRefundsOfOneReceiptStayWithinTheReceivedAmount`

### Requirement: A provider refund is sent once and followed until it arrives

The service SHALL send a due refund outside a database transaction, under the same id on every try. It SHALL store the refund as SENT before it calls the provider, and SHALL ask the provider about a SENT refund before it sends it again. A refund that failed SHALL be tried again after waits that double up to `PAYMENT_REFUND_MAX_WAIT`. After 10 failed tries the refund SHALL be FAILED and SHALL NOT be sent until an admin decides.

#### Scenario: Provider refund: a timeout after the provider paid refunds once
- **WHEN** the provider pays a refund but its answer times out
- **THEN** the next try asks the provider, finds the payment, and sends nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestATimeoutAfterTheProviderPaidRefundsOnce`

#### Scenario: Provider refund: two replicas send a refund once
- **WHEN** 10 sweeps of two replicas run at the same time with one due refund
- **THEN** the provider receives it once
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestTwoReplicasSendARefundOnce`

#### Scenario: Provider refund: a failed refund waits for an admin
- **WHEN** the provider refuses a refund 10 times and an admin then sends it again
- **THEN** it reads FAILED and is not sent in between, and succeeds after the retry
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestAFailedRefundWaitsForAnAdminAndSucceedsAfterARetry`; `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestTheAuditTargetOfLooseMoneyFitsTheAuditLog`; `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestASellerRefundThatTheProviderRefusesFailsAfterTenTriesAndSucceedsAfterARetry`

### Requirement: Paying a refund by hand asks the provider first

Only a FAILED refund SHALL be decided. Recording a payment by hand SHALL need a note of at most 200 characters and SHALL ask the provider first: when the provider paid or is paying, the call SHALL fail with the reason `REFUND_ALREADY_PAID` and the refund SHALL follow the provider; when the provider does not answer, the call SHALL fail with `UNAVAILABLE` and change nothing. A refund paid by hand SHALL never be sent again.

#### Scenario: Provider refund: a refund paid by hand is never sent again
- **WHEN** an admin records a FAILED refund as paid by hand with a note
- **THEN** it reads SUCCEEDED and paid by hand, and later sweeps send nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundPaidByHandIsNeverSentAgain`

#### Scenario: Provider refund: paying by hand is refused when the provider already paid
- **WHEN** the provider paid a FAILED refund after all and an admin records a payment by hand
- **THEN** the call fails with `REFUND_ALREADY_PAID` and the refund reads SUCCEEDED, not paid by hand
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestPayingByHandIsRefusedWhenTheProviderAlreadyPaid`

#### Scenario: Provider refund: paying by hand waits for an answer of the provider
- **WHEN** the provider does not answer the question
- **THEN** the call fails with `UNAVAILABLE` and the refund stays FAILED
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestPayingByHandWaitsForAnAnswerOfTheProvider`
