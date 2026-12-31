## MODIFIED Requirements

### Requirement: The payment reports what was refunded and by which refund

Every `PaymentTransaction` returned by `GetPayment` SHALL carry its cumulative `refunded_amount`
and its refunds, oldest first. Each refund SHALL carry:

- its id;
- its source (`SELLER_OR_ADMIN`, `RETURN` or `ORDER_CANCEL`);
- its source id: the refund id of a goodwill refund, the return id or the order id;
- the requested amount and the applied amount;
- its reason, one of the fixed words `goodwill`, `return_refunded` and `order_cancelled`;
- its creation time.

The refunds SHALL be the undos that are booked on the payment; a refused undo and an unpaid cancel that gave nothing back SHALL NOT be listed.
`ListLedgerEntries` SHALL carry each entry's reference: the order id for an `ORDER_SETTLEMENT`, the undo id for a
`REFUND_DEDUCTION`, and the payout id for a payout (`balanced-ledger`).

#### Scenario: A partially refunded payment lists its refunds through the gateway

- **WHEN** the seller of a paid order of 500000 gives back 200000 with refund id R1, and 100000
  with refund id R2
- **THEN** the buyer's `GetPayment` through the gateway reads `PARTIALLY_REFUNDED` with a refunded amount of 300000
- **AND** it lists two refunds in that order, each with source `SELLER_OR_ADMIN`, source ids R1 and R2, and requested
  and applied amounts of 200000 and 100000
- **AND** each has the reason `goodwill`, and no note of a person is in the answer
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payment_refunds_test.go` `TestAPaymentListsItsRefundsWithFixedReasons`

#### Scenario: The seller's ledger entries name the refund each deduction belongs to

- **WHEN** a credited payment of 500000 has two refunds, R1 of 200000 and R2 of 100000
- **THEN** the seller's `ListLedgerEntries` shows the `ORDER_SETTLEMENT` referencing the order id
- **AND** it shows two `REFUND_DEDUCTION` entries whose references are the two refunds' ids

#### Scenario: Undo answers: A refused undo is not a refund

- **WHEN** a return is refused and its buyer reads the payment
- **THEN** no refund is listed and the refunded amount is unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payment_refunds_test.go` `TestARefusedUndoIsNotListedAsARefund`

### Requirement: A refund goes back through the provider that took the money

A refund with a positive applied amount of a payment that a provider receipt settled SHALL write one provider refund in the same transaction, with the refund id as its id. A refund of money of a payment without a receipt SHALL be refused with ABOVE_RECEIPT, and so SHALL one that the receipt does not cover (`undo-booking`). Every row of unmatched money SHALL get one provider refund in the transaction that writes it, without a refund of the payment and without a seller entry. The provider refunds of one receipt SHALL never exceed its amount; a refund above it SHALL move nothing. Each `PaymentRefund` SHALL carry the status of its provider refund.

#### Scenario: Provider refund: a refund goes back once and the payment shows it
- **WHEN** a return of 120000 of an online payment of 300000 is refunded twice by redelivery, and the order is then cancelled
- **THEN** the provider gets one refund of 120000 and one of 180000, and both read SUCCEEDED on the payment
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundOfAnOnlinePaymentGoesBackThroughTheProvider`; `e2e/tests/e2e/features/payment/provider_refund.feature` `Provider refund: a cancelled paid order is sent back`

#### Scenario: Provider refund: a payment without a receipt has no provider refund

- **WHEN** a paid payment with money that no provider receipt settled, and a paid payment of 0 dong are refunded
- **THEN** the first undo is REFUSED with ABOVE_RECEIPT and nothing is refunded, the second is BOOKED without a provider refund
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundOfAPaymentWithoutAReceipt`

#### Scenario: Provider refund: money that fits no order goes back in full
- **WHEN** a buyer pays 1700 for two orders of which one of 700 was cancelled, and then pays the same attempt again
- **THEN** 700 and 1700 go back through the provider, the paid order keeps its payment and has no refund
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestMoneyThatFitsNoOrderGoesBackInFull`; `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestASecondPaymentIsListedAsReturnedAndTheOrderStaysPaid`

#### Scenario: Provider refund: refunds never exceed the received amount
- **WHEN** 12 refunds of 900 for the two orders of a receipt of 5000 run in parallel, and then a payment row claims more than was received
- **THEN** the provider refunds add up to 5000, and the refund above it is REFUSED with ABOVE_RECEIPT and no transfer
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestRefundsOfOneReceiptStayWithinTheReceivedAmount`

### Requirement: A payment takes several undos up to its value

`payment` SHALL book several undos on one payment whose status is `PAID` or `PARTIALLY_REFUNDED`. After each, the payment's refunded amount SHALL grow by the money of the undo, and its refunded xu by its xu. Its status SHALL be
`PARTIALLY_REFUNDED` while the refunded value is below the value of the payment and `REFUNDED` once they are equal, for a payment of value 0 with the undo that closes its goods. An undo without a value SHALL leave the status as it is otherwise.

`payment` SHALL offer no call that decides a refund: what goes back is decided in `order` (`undo-record`, `goodwill-refunds`). The only refund that `payment` starts itself is that of money that settled after an
unpaid cancel (`unpaid-order-payment`). The refunded value SHALL never exceed the value of the payment, including under concurrent undos of any kind: an undo above what is left SHALL be refused and not cut.

#### Scenario: Two partial refunds leave the payment partially refunded and then refunded

- **WHEN** the seller of a shipped order of 500000 gives back 200000 and then 300000 through the gateway, each with its own
  refund id
- **THEN** within the settle window the payment reads `PARTIALLY_REFUNDED` with a refunded amount of 200000 after the first
- **AND** `REFUNDED` with a refunded amount of 500000 after the second
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/cumulative_refunds.feature` `Two partial refunds leave the payment partially refunded and then refunded`

#### Scenario: Concurrent refunds with their own ids refund at most the payment amount

- **WHEN** eight undos of 125000 of a credited payment of 500000, each with its own key, are booked at the same time
- **THEN** the payment reads `REFUNDED` with a refunded amount of 500000, four undos are BOOKED and four REFUSED with ABOVE_PAYMENT
- **AND** the seller has exactly four `REFUND_DEDUCTION` entries of -125000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_test.go` `TestUndosAtOnceNeverPassThePayment`

#### Scenario: Payment offers no refund call

- **WHEN** the descriptor test reads the calls of `PaymentService`, and a caller sends the path of the former `RefundPayment` to the gateway
- **THEN** no call of the service takes a refund amount, the gateway does not forward the request, and no payment is refunded
- **VERIFIED BY**: `contracts/platform/order/v1/one_decider_contract_test.go` `TestTheOldWayToRefundIsGone`

### Requirement: Each refund is identified by its undo and applied once

The key of a refund SHALL be the id of its undo, so a redelivered or repeated event maps to the same refund:

- `return:<return_id>` for a return.
- `cancel:<order_id>` for a cancellation, also for money that settled after an unpaid one.
- `rpc:<refund_id>` for a goodwill refund, with the refund id of the caller.

An event that repeats a key already applied with the same parts SHALL write nothing more and be answered. A key already applied with other parts or for another order SHALL be parked and write nothing.
Concurrent deliveries of one key SHALL apply the refund once.

#### Scenario: Retrying a refund with the same refund id refunds once

- **WHEN** the `UndoDecided` of a goodwill refund of 200000 of a credited order of 500000 is delivered twice, and eight times at once
- **THEN** the payment reads `PARTIALLY_REFUNDED` with a refunded amount of 200000 and one refund
- **AND** the seller has exactly one `REFUND_DEDUCTION` of -200000
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUndoIsBookedOnce`

#### Scenario: Reusing a refund id for a different amount is refused

- **WHEN** an undo of 200000 with the key K was booked and an event with the key K and 100000 arrives
- **THEN** it is parked after one attempt and the refunded amount of the payment stays 200000
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestARecordThatCannotBeAnsweredIsParked`
