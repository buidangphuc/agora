## ADDED Requirements

### Requirement: Every refusal of payment names its reason

Every `FAILED_PRECONDITION` and `ALREADY_EXISTS` of `payment` SHALL carry an `ErrorInfo` with the domain `payment` and a reason of `contracts/testdata/refusal-reasons.json`, and so SHALL a bank that is not supported. The reasons SHALL come from the one error table of the service. The apps SHALL show a text of their own for every reason that they can meet. A caller who is not the buyer SHALL be refused before any of these reasons.

#### Scenario: Payment reasons: Each refused payment says why

- **WHEN** a buyer starts a payment after its deadline, for a cancelled, a refunded and a paid order, and for orders of two checkouts
- **THEN** the calls fail with `PAYMENT_DEADLINE_PASSED`, `ORDER_NOT_AWAITING_PAYMENT` three times and `CHECKOUT_MIXED`, and no attempt exists
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refusal_reasons_test.go` `TestEachRefusedPaymentSaysWhy`

#### Scenario: Payment reasons: No rule is without one

- **WHEN** the test walks the error table of the service and the source test looks for a bare refusal
- **THEN** each rule with one of the two codes has a reason of the shared table, and a new one without it fails the test
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refusal_reasons_test.go` `TestNoRefusalIsWithoutAReason`, `contracts/refusal_reasons_contract_test.go` `TestEveryEmittedRefusalReasonIsInTheTableTheAppsRead`

#### Scenario: Payment reasons: Another person learns nothing

- **WHEN** another buyer starts a payment for a cancelled order and for one that waits for its payment
- **THEN** both fail with `PERMISSION_DENIED` and without a reason
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refusal_reasons_test.go` `TestAnotherPersonLearnsNothing`

#### Scenario: Payment reasons: The apps have a text for each

- **WHEN** each reason of `payment` is given to the app that the table names as its audience
- **THEN** buyer, seller and staff read a text of its own and not the generic one, and an unknown reason reads as the generic one
- **VERIFIED BY**: `apps/buyer/src/features/order/refusals.contract.test.ts` `every payment refusal has its text`, `apps/seller/src/features/seller/actions.test.ts` `names each refused payout`, `apps/admin/src/features/admin/refusals.contract.test.ts` `payment/PAYOUT_NOT_BOOKED`

### Requirement: Payment answers with codes and not with sentences

`ProviderRefund.last_error` SHALL say why the last try failed as one of no answer, no provider and refused. The code that a provider sent SHALL stay in the database and the log of `payment` and SHALL NOT be in a response. No response of `payment` SHALL hold a sentence for a person.

#### Scenario: Payment codes: The word of the provider stays inside

- **WHEN** a provider refuses a transfer with the code `ACC-0123456789 NGUYEN VAN A`, another does not answer, and a third is not configured
- **THEN** `ListProviderRefunds` answers REFUSED, NO_ANSWER and NO_PROVIDER, and no response has any part of the first code
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestTheWordOfTheProviderStaysInside`

#### Scenario: Payment codes: A mock payment answers without a sentence

- **WHEN** a mock payment succeeds, fails and is repeated
- **THEN** the response has the transaction and whether it succeeded, and its message is empty
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/mock_payment_test.go` `TestAMockPaymentAnswersWithoutASentence`

### Requirement: The transfers of one order can be listed

`ListProviderRefunds` with an order id SHALL answer only the transfers of this order (those of its undos and those of money that paid it too late or twice), in every state unless one is named, with the same permission `refund.view`. An order without a transfer SHALL give an empty list.

#### Scenario: Payment codes: A stuck refund leads to its transfer

- **WHEN** an order has a stuck refund, late money and a second payment on their way, another order has one, and a transfer fits no order, and staff list the first order
- **THEN** exactly its three transfers are answered, an unknown order gives none, and a caller without `refund.view` gets `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestAStuckRefundLeadsToItsTransfer`

### Requirement: The status of a payment does not say that money arrived

The web contract SHALL write PARTIALLY_REFUNDED as "Đã chấp nhận hoàn một phần" and REFUNDED as "Đã chấp nhận hoàn toàn bộ", because `payment` sets them when it books a refund. The payment page of staff SHALL call the sums of booked refunds "Đã ghi hoàn" and SHALL take the reason of a refund from its source.

#### Scenario: Payment codes: A booked refund is not called refunded

- **WHEN** a payment with a booked refund whose transfer failed is shown to staff
- **THEN** the page reads "Đã chấp nhận hoàn một phần" and "Đã ghi hoàn", and does not read "Đã hoàn tiền"
- **VERIFIED BY**: `packages/web/contract/src/views/payment.test.ts` `a booked refund is not called refunded`, `apps/admin/src/features/finance/PaymentView.test.tsx` `calls a booked refund booked`
