## MODIFIED Requirements

### Requirement: Refunds return commission proportionally

When a refund of a payment that was credited and charged a commission is applied, `payment` SHALL append, in the
same database transaction as the refund's `REFUND_DEDUCTION`, one `COMMISSION_REVERSAL` ledger entry (positive, status
`COMPLETED`, for the credited seller) referencing the refund key, of the amount `target - already_reversed`, where
`target = floor(commission x refunded / paid)` for a refund that `payment` decided, and the goods-based target of `undo-booking` for a refund booked
from `UndoDecided`; `refunded` is the payment's cumulative refunded amount after
this refund, `paid` is the payment amount, and `already_reversed` is the sum of the payment's earlier reversals. A
negative difference SHALL write nothing. The
computation SHALL use integer arithmetic only. The sum of reversals SHALL never exceed the commission and a full
refund SHALL return exactly the commission. No entry SHALL be written when the amount is 0, when the payment has no
`COMMISSION` entry, or on a replay of the same refund key. Refunds recorded before the credit SHALL get their
reversals from the credit path in refund order, with the same cumulative rule. Cancellation of a paid order (a
refund of the remainder keyed `cancel:<order_id>`) and a return refund SHALL both follow this rule.

#### Scenario: A 40% partial refund returns 40% of the commission

- **WHEN** the order of 310000 with a 14000 commission is refunded 124000 by a return
- **THEN** the ledger has a `REFUND_DEDUCTION` of -124000 and a `COMMISSION_REVERSAL` of +5600 referencing the same
  refund key
- **AND** `GetOrderSettlement` reports `net` 177600
- **VERIFIED BY**: e2e `payment/psc_commission.feature::A 40% partial refund returns 40% of the commission`

#### Scenario: A full refund returns exactly the commission

- **WHEN** the same order is then refunded the remaining 186000
- **THEN** a second `COMMISSION_REVERSAL` of +8400 is booked and the reversals total 14000
- **AND** the seller's balance for that order is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_FullRefundReturnsExactlyTheCommission`

#### Scenario: Cumulative rounding never exceeds the commission

- **WHEN** a payment of 310000 with a 14000 commission is refunded in 310 refunds of 1000
- **THEN** the sum of `COMMISSION_REVERSAL` entries is exactly 14000 after the last refund
- **AND** no prefix of the sequence has booked more than `floor(14000 x refunded / 310000)`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_math_test.go` `TestRefundedPart_CumulativeNeverExceedsCommissionAndEndsExact`

#### Scenario: A tiny refund whose share rounds to zero books no reversal

- **WHEN** the same payment is refunded 1 VND once
- **THEN** a `REFUND_DEDUCTION` of -1 is booked and no `COMMISSION_REVERSAL` entry is written
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_TinyRefundBooksNoReversal`

#### Scenario: Cancelling a paid order returns the whole commission

- **WHEN** a credited order with a 14000 commission is cancelled from `Paid` and the `OrderCancelled` event is
  applied twice
- **THEN** exactly one `COMMISSION_REVERSAL` of +14000 exists and the order's net is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_CancellingPaidOrderReturnsWholeCommission`

#### Scenario: A refund that landed before the credit still gets its reversal

- **WHEN** a refund of 124000 is recorded for a payment before its `OrderPaidEvent` is consumed, and the event is then
  consumed
- **THEN** the ledger has the credit, the commission, the deduction of -124000 and a reversal of +5600, once each
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_RefundBeforeCreditStillGetsItsReversal`

#### Scenario: A refund by a seller who is not the order's seller is denied and reverses nothing

- **WHEN** another seller calls `RefundPayment` for the payment of a commissioned order
- **THEN** the call fails with `PERMISSION_DENIED` and the ledger has no new `REFUND_DEDUCTION` or
  `COMMISSION_REVERSAL`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refund_audit_test.go` `TestRefundPaymentNonSellerDeniedNoAudit`

#### Scenario: A replayed refund writes no second reversal

- **WHEN** the `ReturnRefunded` event of an already applied refund is redelivered
- **THEN** the ledger entries and the balance are unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_ReplayedRefundWritesNoSecondReversal`

#### Scenario: A payment without commission is refunded without a reversal

- **WHEN** a payment credited from an event without the price breakdown is refunded in part
- **THEN** a `REFUND_DEDUCTION` is booked and no `COMMISSION_REVERSAL` entry exists for it
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_PaymentWithoutCommissionIsRefundedWithoutReversal`

#### Scenario: Concurrent refunds never reverse more than the commission

- **WHEN** eight concurrent refunds of 1/8 of a credited payment with a 14000 commission, each with its own refund
  key, are applied
- **THEN** the reversals sum to exactly 14000 and the payment reads `REFUNDED`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_ConcurrentRefundsNeverReverseMoreThanTheCommission`

#### Scenario: The ledger reconciles after any order of events

- **WHEN** credit, commission, deduction and reversal events for a set of orders are applied in a shuffled order with
  duplicates
- **THEN** each seller's balance equals the sum of their ledger entries and equals, per order, the
  `net` reported by `GetOrderSettlement`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_reconcile_test.go` `TestReconcile_LedgerReconcilesAfterAnyOrderOfEvents`
