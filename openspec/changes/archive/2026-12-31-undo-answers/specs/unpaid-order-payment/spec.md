## MODIFIED Requirements

### Requirement: Money that settles after an unpaid cancel goes back once

If the order's transaction is PAID when the `UndoDecided` of a cancel with channel NONE is applied (the settle won the race, or the void lost its compare-and-set), the system SHALL refund the transaction in full exactly once under key `cancel:<order_id>`, tell it as late money on the undo (`undo-booking`), write no seller credit and no seller deduction, and leave the transaction REFUNDED. `payment` SHALL make no call and send no event for the xu of it: `order` returned them with the undo (`xu-refunds`).

#### Scenario: Late payment is refunded in full
- **WHEN** order "O-3" (amount 500000) is settled PAID, then the undo of its cancel with channel NONE and reason `PAYMENT_EXPIRED` is applied
- **THEN** the transaction reads REFUNDED with refunded amount 500000, exactly one refund row with key `cancel:O-3` and applied amount 500000 exists, and the seller's ledger has 0 ORDER_SETTLEMENT and 0 REFUND_DEDUCTION entries
- **VERIFIED BY**: `payment` `internal/settlement` `TestCancelledPendingRefundsLateSettledPayment`

#### Scenario: Redelivery after a late-payment refund moves no money again
- **WHEN** the same cancel is delivered again after the refund of "O-3"
- **THEN** the refunded amount stays 500000 and the refund rows stay 1
- **VERIFIED BY**: `payment` `internal/settlement` `TestCancelledPendingLateRefundRedeliveryIsNoop`

#### Scenario: Void that loses the compare-and-set falls back to the refund
- **WHEN** the void finds 0 rows to update because the transaction became PAID between the consumer's read and its write
- **THEN** the consumer re-reads, refunds the full remainder once and ends with the transaction REFUNDED
- **VERIFIED BY**: `payment` `internal/payment` `TestVoidLosingToSettleRefunds`

#### Scenario: Concurrent settle and cancel converge
- **WHEN** a success `ProcessMockPayment` and the undo of the unpaid cancel run concurrently on a PENDING transaction, repeated 50 times
- **THEN** every run ends either CANCELLED with 0 refunds (or, when the money arrived after the void, 1 refund of the full amount as late money), or REFUNDED with exactly 1 refund of the full amount; never PAID, and never 2 refunds
- **VERIFIED BY**: `payment` `internal/payment` `TestSettleAndCancelRaceConverges` (Postgres integration)

#### Scenario: Already refunded payment gets no second refund
- **WHEN** the transaction is already REFUNDED (full) when the undo of the unpaid cancel is applied
- **THEN** no refund row is added and no error is returned
- **VERIFIED BY**: `payment` `internal/payment` `TestVoidCancelledOrderOnRefundedPayments`

### Requirement: An unpaid cancel voids the payment

When `payment` consumes the `UndoDecided` of a cancel with channel NONE, the system SHALL set the order's payment transaction to `PAYMENT_STATUS_CANCELLED` if it is PENDING or FAILED, emit no `PaymentSettled` event for it, and leave an absent or already CANCELLED transaction unchanged. The undo SHALL be booked in each case and answered with NOT_COLLECTED, with NOTHING_TO_SEND when it names no money, and with the late money and the state of its transfer when money of the cancelled transaction was already found (`undo-booking`). A call of the buyer that finds his order cancelled SHALL void an open transaction and refund nothing by itself.

#### Scenario: Pending transaction is voided on unpaid cancel
- **WHEN** the undo of a cancel with channel NONE and reason `PAYMENT_EXPIRED` arrives for order "O-1" whose transaction "P-1" is PENDING
- **THEN** "P-1" reads `PAYMENT_STATUS_CANCELLED` through GetPayment, no refund row exists, `GetPayment` lists no refund, and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: `payment` `internal/settlement` `TestCancelledPendingVoidsPendingTransaction`

#### Scenario: Failed transaction is voided on unpaid cancel
- **WHEN** the undo of a cancel with channel NONE arrives for order "O-2" whose transaction is FAILED
- **THEN** the transaction reads `PAYMENT_STATUS_CANCELLED`
- **VERIFIED BY**: `payment` `internal/settlement` `TestCancelledPendingVoidsFailedTransaction`

#### Scenario: Order without a transaction is a no-op
- **WHEN** the undo of a cancel with channel NONE arrives for an order that has no transaction (for example a COD order)
- **THEN** the record is committed, no transaction or refund row is created and nothing is parked in the DLQ
- **VERIFIED BY**: `payment` `internal/settlement` `TestCancelledPendingWithoutTransactionIsNoop`

#### Scenario: Redelivered cancel leaves one end state
- **WHEN** the same undo with channel NONE is delivered twice for an order whose transaction was PENDING
- **THEN** the transaction reads CANCELLED, there are 0 refund rows, and the second delivery returns no error
- **VERIFIED BY**: `payment` `internal/settlement` `TestCancelledPendingRedeliveryIsIdempotent`

#### Scenario: Paid-order cancel still refunds without voiding
- **WHEN** the undo of a cancel with channel PROVIDER arrives for order "O-5" (amount 300000) whose transaction is PAID
- **THEN** exactly one refund row with key `cancel:O-5` and applied amount 300000 exists, the transaction reads REFUNDED and never CANCELLED
- **VERIFIED BY**: `payment` `internal/settlement` `TestCancelledPaidStillRefundsWithoutVoid`

#### Scenario: Malformed cancel is parked
- **WHEN** the undo of a cancel with an empty order_id arrives
- **THEN** the record cannot be answered, goes to the DLQ as a permanent error and the offset is committed
- **VERIFIED BY**: `payment` `internal/settlement` `TestCancelledMissingOrderIDIsPermanent`
