## ADDED Requirements

### Requirement: One attempt pays one or more orders of a checkout

`StartPayment` SHALL take 1 to 20 order ids. Every order SHALL belong to the caller, be PENDING and be before its payment deadline; all orders SHALL have the same online method, which the active adapter serves, and the same non-empty `checkout_id` (one order alone needs none). The method SHALL be read from the orders. The amount SHALL be the sum of the order totals and the attempt SHALL end at the earlier of 15 minutes and the first payment deadline. The same set of orders SHALL return its open attempt. Another set that shares an order SHALL mark the old attempt SUPERSEDED. A refused call SHALL store nothing. An order with a total of 0 SHALL be paid at once without the provider and without an attempt. The redirect address SHALL be a path of the shop or an https address on a host that the adapter names.

#### Scenario: Provider payment: two shops are paid with one attempt
- **WHEN** a buyer starts a payment for two PENDING orders of one checkout, 300000 and 120000 VND, and pays at the provider
- **THEN** there is one attempt of 420000 VND, both payments read PAID and each order has exactly one `PaymentSettled` row
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestOneAttemptPaysEveryOrderOfACheckout`; `e2e/tests/e2e/features/payment/provider_payment.feature` `Provider payment: two shops are paid with one attempt`

#### Scenario: Provider payment: orders that cannot be paid together are refused
- **WHEN** a buyer starts a payment for no order, 21 orders, a foreign order, a cash-on-delivery order, orders of two methods or two checkouts, a shipped order, or an order past its deadline
- **THEN** each call fails and no payment is stored
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestStartPaymentRefusesOrdersThatCannotBePaidTogether`

#### Scenario: Provider payment: a repeated start returns the open attempt
- **WHEN** a buyer starts a payment for the same two orders twice, and then for one of them
- **THEN** the second call returns the first attempt, the third opens a new attempt, and the first attempt reads SUPERSEDED
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestARepeatedStartReturnsTheOpenAttemptAndAnotherSetReplacesIt`

#### Scenario: Provider payment: an attempt ends at the first payment deadline
- **WHEN** one of two orders has 4 minutes left to be paid
- **THEN** the attempt expires after 4 minutes, while an attempt for an order with more time expires after 15 minutes
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestAnAttemptEndsAtTheFirstPaymentDeadline`

#### Scenario: Provider payment: an order of zero is paid without the provider
- **WHEN** a buyer starts a payment twice for an order with a total of 0
- **THEN** the order is paid, one `PaymentSettled` row exists and there is no attempt; together with another order only the other one is in the attempt
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestAnOrderOfZeroIsPaidWithoutTheProvider`

#### Scenario: Provider payment: a refused payment can be tried again
- **WHEN** the provider reports a refused payment and the buyer starts the payment again
- **THEN** the first attempt reads FAILED, a new attempt opens, and paying it settles the order
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestARefusedPaymentCanBeTriedAgain`

### Requirement: Received money is recorded before any order is touched

A paid result of the provider SHALL first be stored as a receipt under its provider transaction id and committed. In a second transaction every item of the attempt SHALL be decided from a fresh read of its order: PENDING settles the payment with its `PaymentSettled` row; cancelled, paid or no longer pending stores one `unmatched_money` row for the item and settles nothing. An amount other than the attempt's, a second payment of a settled attempt and an unknown attempt SHALL store the whole amount as one `unmatched_money` row. The settled and the unmatched parts of a receipt SHALL add up to its amount. When an order cannot be read, the receipt SHALL stay open and be tried again. A receipt SHALL be applied once, whatever the number of callbacks, status checks and replicas. A refused result SHALL never undo a receipt. Money for a SUPERSEDED, FAILED or EXPIRED attempt SHALL take the same path.

#### Scenario: Provider payment: a repeated callback settles once
- **WHEN** the same signed callback arrives 10 more times in parallel after the payment was settled
- **THEN** the payment reads PAID, one `PaymentSettled` row exists and there is no unmatched money
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestARepeatedCallbackSettlesOnce`; `e2e/tests/e2e/features/payment/provider_payment.feature` `Provider payment: a repeated callback settles once`

#### Scenario: Provider payment: the callback and the status check race
- **WHEN** 10 callbacks and 10 status checks of two replicas report the same payment at the same time
- **THEN** each order of the attempt is settled once and there is no unmatched money
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestParallelFirstCallbacksAndTheStatusCheckSettleOnce`

#### Scenario: Provider payment: a wrong amount settles nothing
- **WHEN** the provider reports 1001 VND for an attempt of 1000 VND
- **THEN** the payment stays PENDING, 1001 VND are kept as WRONG_AMOUNT, and a later payment of the right amount settles the order
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestAWrongAmountSettlesNothing`

#### Scenario: Provider payment: a second real payment is kept as unmatched money
- **WHEN** a buyer pays the same attempt twice at the provider
- **THEN** the orders are settled once and the whole second amount is kept as DUPLICATE_PAYMENT
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestASecondPaymentOfOneAttemptIsKeptAsUnmatchedMoney`

#### Scenario: Provider payment: a cancelled order leaves its part of the money unmatched
- **WHEN** one of two orders is cancelled while the payment is open and the buyer pays both
- **THEN** the other order is PAID and one ORDER_CANCELLED row holds the amount of the cancelled one
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestMoneyForACancelledOrderIsKeptApartFromTheOtherOrder`; `e2e/tests/e2e/features/payment/provider_payment.feature` `Provider payment: a cancelled order does not stop the other one`

#### Scenario: Provider payment: money waits while the order service is down
- **WHEN** a paid callback arrives while `order` is unreachable
- **THEN** the provider gets 200, the attempt reads as being confirmed, a new start offers no page to pay again, and the sweep settles the order once `order` answers
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestMoneyWaitsWhileTheOrderServiceIsDown`

#### Scenario: Provider payment: late money still pays an open order
- **WHEN** money arrives for an EXPIRED attempt, or for a SUPERSEDED attempt whose successor is paid too
- **THEN** the open order is settled once and the second amount for it is kept as ALREADY_PAID
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestLateMoneyStillPaysAnOpenOrder`

#### Scenario: Provider payment: a refusal after the money changes nothing
- **WHEN** a refused result arrives after a paid one whose order could not be read yet
- **THEN** the payment is not marked FAILED and the sweep settles it
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestARefusalAfterTheMoneyChangesNothing`

### Requirement: A lost callback is found by asking the provider

A sweep SHALL ask the provider about every open attempt after `PAYMENT_CHECK_AFTER` and at that interval until 15 minutes after the attempt expired, and SHALL then ask one last time and close it. A STARTED attempt SHALL be closed as EXPIRED. Rows SHALL be claimed with `SKIP LOCKED`. A failed question SHALL NOT close the attempt and SHALL NOT stop the check of other attempts.

#### Scenario: Provider payment: a lost callback is found by the status check
- **WHEN** a buyer pays and the provider sends no callback
- **THEN** the payment is PENDING after 4 minutes and PAID after the check that follows 5 minutes
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestALostCallbackIsFoundByTheStatusCheck`; `e2e/tests/e2e/features/payment/provider_payment.feature` `Provider payment: a lost callback is found by the status check`

#### Scenario: Provider payment: a failed status check stops nothing else
- **WHEN** the provider fails to answer for one attempt that has expired and answers for another
- **THEN** the other attempt is settled in the same sweep, the first stays open, and it is closed as EXPIRED once the provider answers
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestAFailedStatusCheckStopsNothingElse`

### Requirement: Every provider adapter keeps one contract

An adapter SHALL start the same attempt twice with the same result, SHALL refuse a callback without a valid signature, and SHALL answer 200 only for a stored payment. Without an adapter every call SHALL be refused. The mock adapter SHALL sign every field of its callback with HMAC-SHA256 under `MOCK_PROVIDER_SECRET`. The service SHALL refuse to start when `MOCK_DATA` names `payment-provider` and the secret has fewer than 16 characters.

#### Scenario: Provider payment: every adapter keeps the port
- **WHEN** the contract suite runs against each adapter and against a service without one
- **THEN** every adapter passes it, and without an adapter start, callback and status check are refused
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_contract_test.go` `TestEveryProviderKeepsThePort`

#### Scenario: Provider payment: a forged callback changes nothing
- **WHEN** a callback arrives without a signature, with another one, or with a changed outcome, attempt, amount or extra field
- **THEN** each is answered with HTTP 400 and no attempt and no payment changes
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestAForgedCallbackChangesNothing`; `e2e/tests/e2e/features/payment/provider_payment.feature` `Provider payment: a changed signature is refused`

#### Scenario: Provider payment: the mock provider needs a secret
- **WHEN** `MOCK_DATA` names `payment-provider` and `MOCK_PROVIDER_SECRET` has 5 characters
- **THEN** the provider is refused with an error that names `MOCK_PROVIDER_SECRET`
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestTheProviderNeedsASecretOnlyWithMockData`
