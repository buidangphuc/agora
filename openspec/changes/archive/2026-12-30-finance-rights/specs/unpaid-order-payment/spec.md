## MODIFIED Requirements

### Requirement: A cancelled payment cannot be settled

`ProcessMockPayment` SHALL refuse a CANCELLED transaction, for both success and failure simulation, with `FAILED_PRECONDITION`, leaving the status CANCELLED, and SHALL keep checking first that the caller is the buyer. Before a success settle it SHALL re-read the order from `order` (`GetOrder`): a CANCELLED order refuses the settle with `FAILED_PRECONDITION` "payment cancelled" and voids the PENDING or FAILED transaction to CANCELLED, and an unreachable `order` refuses with `UNAVAILABLE` without settling. The settle SHALL proceed only when the re-read order is PENDING; any other status (PAID, SHIPPED, COMPLETED, RETURNED, or any status other than PENDING and CANCELLED) refuses with `FAILED_PRECONDITION` `order is not awaiting payment`, writes no `PaymentSettled` outbox row and leaves the transaction exactly as it was (the stray transaction is not voided). This precondition applies to every settle path that reaches the settle step (mock and any real-provider path), not only `ProcessMockPayment`.

#### Scenario: Paying a cancelled transaction is refused
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on a CANCELLED transaction
- **THEN** the call returns `FAILED_PRECONDITION` "payment cancelled", the transaction still reads CANCELLED and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: `payment` `internal/rpc` `TestProcessMockPaymentCancelledRefused`

#### Scenario: Simulated failure on a cancelled transaction is refused
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=false on a CANCELLED transaction
- **THEN** the call returns `FAILED_PRECONDITION` and the transaction still reads CANCELLED (not FAILED)
- **VERIFIED BY**: `payment` `internal/rpc` `TestProcessMockPaymentCancelledFailureRefused`

#### Scenario: Non-owner is denied before the cancelled check
- **WHEN** a user who is who is not the buyer, staff included, calls ProcessMockPayment on a CANCELLED transaction
- **THEN** the call returns `PERMISSION_DENIED`, not `FAILED_PRECONDITION`
- **VERIFIED BY**: `payment` `internal/rpc` `TestProcessMockPaymentCancelledNonOwnerDenied`

#### Scenario: Settle that loses the race to the void is refused
- **WHEN** a success settle's compare-and-set finds the transaction CANCELLED because the void committed between its read and its write
- **THEN** the call returns `FAILED_PRECONDITION` "payment cancelled" and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: `payment` `internal/payment` `TestSettleLosingToVoidIsRefused`

#### Scenario: Settle on an order already cancelled upstream is refused and voided
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on PENDING transaction "P-4" whose order `order` GetOrder reports CANCELLED (the transaction was opened after the cancel event was consumed)
- **THEN** the call returns `FAILED_PRECONDITION` "payment cancelled", "P-4" reads `PAYMENT_STATUS_CANCELLED` and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: `payment` `internal/payment` `TestProcessMockPaymentRereadsCancelledOrder`

#### Scenario: Settle is not attempted when order is unreachable
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on a PENDING transaction and `order` GetOrder returns `UNAVAILABLE`
- **THEN** the call returns `UNAVAILABLE`, the transaction still reads PENDING and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: `payment` `internal/rpc` `TestProcessMockPaymentOrderUnavailableNoSettle`

#### Scenario: Retry payment still works before the cancel
- **WHEN** a buyer's FAILED transaction on a PENDING order is re-settled with simulate_success=true before any cancel
- **THEN** the transaction reads PAID and one `PaymentSettled` outbox row is written
- **VERIFIED BY**: `payment` `internal/payment` `TestFailedTransactionCanBeResettledBeforeCancel`

#### Scenario: Cancelled order cannot open a new transaction
- **WHEN** the buyer calls CreatePayment for a CANCELLED order that has no transaction
- **THEN** the call returns `FAILED_PRECONDITION` and no transaction row exists
- **VERIFIED BY**: `payment` `internal/rpc` `TestCreatePaymentCancelledOrderRefused`

#### Scenario: Settle on an order that is no longer pending is refused and leaves the transaction
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on PENDING transaction "P-7" whose order `order` GetOrder reports SHIPPED
- **THEN** the call returns `FAILED_PRECONDITION` `order is not awaiting payment`, "P-7" still reads `PAYMENT_STATUS_PENDING` and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: `payment` `internal/payment` `TestProcessMockPaymentRefusesNonPendingOrder`

#### Scenario: Settle on an already paid order's stray transaction is refused
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on a FAILED transaction whose order GetOrder reports PAID (the order was paid through another transaction)
- **THEN** the call returns `FAILED_PRECONDITION`, the transaction still reads `PAYMENT_STATUS_FAILED` and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: `payment` `internal/payment` `TestProcessMockPaymentRefusesStrayTransactionOfPaidOrder`

#### Scenario: A pending order still settles
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on a PENDING transaction whose order GetOrder reports PENDING
- **THEN** the transaction reads PAID and exactly one `PaymentSettled` outbox row is written
- **VERIFIED BY**: `payment` `internal/payment` `TestProcessMockPaymentSettlesPendingOrder`

### Requirement: A payment that settles after the cancel is refunded once

If the order's transaction is PAID when an `OrderCancelled` with `previous_status` PENDING is applied (the settle won the race, or the void lost its compare-and-set), the system SHALL refund the transaction's full remainder exactly once under key `cancel:<order_id>`, write no seller credit and no seller deduction, and leave the transaction REFUNDED.

#### Scenario: Late payment is refunded in full
- **WHEN** order "O-3" (amount 500000) is settled PAID, then `OrderCancelled` with previous_status PENDING and reason `PAYMENT_EXPIRED` is applied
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
- **WHEN** a success `ProcessMockPayment` and the cancel consumer run concurrently on a PENDING transaction, repeated 50 times
- **THEN** every run ends either CANCELLED with 0 refunds, or REFUNDED with exactly 1 refund of the full amount; never PAID, and never 2 refunds
- **VERIFIED BY**: `payment` `internal/payment` `TestSettleAndCancelRaceConverges` (Postgres integration)

#### Scenario: Already refunded payment gets no second refund
- **WHEN** the transaction is already REFUNDED (full) when the PENDING-cancel is applied
- **THEN** no refund row is added and no error is returned
- **VERIFIED BY**: `payment` `internal/payment` `TestVoidCancelledOrderOnRefundedPayments`

#### Scenario: Partially refunded late payment is refunded the remainder once
- **WHEN** order "O-6" (amount 500000) was settled PAID and partially refunded 200000, then `OrderCancelled` with previous_status PENDING is applied, and then delivered again
- **THEN** exactly one refund row with key `cancel:O-6` and applied amount 300000 exists, the refunded amount reads 500000 and the transaction reads REFUNDED after both deliveries
- **VERIFIED BY**: `payment` `internal/settlement` `TestCancelledPendingPartiallyRefundedRefundsRemainderOnce`

#### Scenario: Buyer cannot trigger the late-payment refund by RPC
- **WHEN** a buyer who is not the order's seller and holds no `payment.refund` calls RefundPayment on the late-settled payment of a cancelled order
- **THEN** the call returns `PERMISSION_DENIED` and the refunded amount is unchanged
- **VERIFIED BY**: `payment` `internal/rpc` `TestRefundPaymentBuyerDeniedOnCancelledOrderPayment`
