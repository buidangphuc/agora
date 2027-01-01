## ADDED Requirements

### Requirement: A seller reads gross, commission and net in the statement of an order

`GetOrderStatement` SHALL give, for an order whose sale was credited, one total per type of line with its sign as the wallet shows it: the credit as `ORDER_SETTLEMENT`, the commission as a negative `COMMISSION`, the commission that came back as `COMMISSION_REVERSAL`, and money, xu and platform voucher of its undos as negative `REFUND_DEDUCTION`, `XU_CLAWBACK` and `PLATFORM_VOUCHER_CLAWBACK`, and what Agora paid the seller back, less what it took back, as `COMPENSATION`. A type without a line SHALL have no total. `net` SHALL be the sum of the totals and of the entries of the seller for the order. `commission_rate_bps` SHALL be the rate kept with the sale. Reading a statement SHALL write nothing to the books. Who may read the statement is a rule of the statement itself.

#### Scenario: The statement of a settled order

- **WHEN** the seller of an order of 310000 with a 14000 commission and no refund reads its statement
- **THEN** the totals are `ORDER_SETTLEMENT` 310000 and `COMMISSION` -14000 and no other, `net` is 296000 and `commission_rate_bps` 500
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_figures_test.go` `TestAStatementHasTheFiguresOfASale`

#### Scenario: The statement after a partial refund

- **WHEN** 124000 of the same order has been refunded
- **THEN** `COMMISSION_REVERSAL` is 5600, `REFUND_DEDUCTION` is -124000, `net` is 177600, and there is no total for a platform voucher
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_figures_test.go` `TestAStatementHasTheFiguresOfAPartialRefund`

#### Scenario: An order without a commission has no commission line

- **WHEN** the seller reads the statement of an order of 320000 that was credited at a rate of 0 bps
- **THEN** the only total is `ORDER_SETTLEMENT` 320000, and `net` is 320000 at 0 bps
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_figures_test.go` `TestAStatementWithoutACommissionHasNoLineForIt`

#### Scenario: The net of a fully refunded voucher order is zero in the statement

- **WHEN** an order paid 320000 with a platform voucher of 10000, credited 330000, is refunded in full
- **THEN** `REFUND_DEDUCTION` is -320000, `PLATFORM_VOUCHER_CLAWBACK` is -10000 and `net` is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_figures_test.go` `TestAStatementOfARefundedVoucherOrderEndsAtZero`

#### Scenario: A compensation counts in the net of the statement

- **WHEN** the seller of the worked order reads it after a goodwill refund of 20000 that Agora bears
- **THEN** `REFUND_DEDUCTION` is -18276, `XU_CLAWBACK` -1724, `PLATFORM_VOUCHER_CLAWBACK` -2518, `COMMISSION_REVERSAL` 1125, `COMPENSATION` 21393 and `net` 456650
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_figures_test.go` `TestAStatementNamesTheCompensation`

#### Scenario: Reading the statement writes nothing

- **WHEN** the seller of a credited order with a partial refund reads its statement ten times
- **THEN** each answer has the same `net`, and the balance and the number of entries of the seller are the ones from before
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_figures_test.go` `TestReadingAStatementWritesNothing`

## MODIFIED Requirements

### Requirement: The commission rate is configured and validated at startup

`payment` SHALL read the commission rate from `COMMISSION_RATE_BPS` (integer basis points, default 500, valid
0 to 3000, 0 disables commission). Any other value, including a non-integer, SHALL make `payment` refuse to start
with an error naming the key. The key SHALL be documented in the README and `.env.example`. A rate change SHALL affect
only orders settled afterwards.

#### Scenario: An invalid rate refuses to start

- **WHEN** the `payment` image is started with `COMMISSION_RATE_BPS=-1`, `3001`, `abc` or `5.5`
- **THEN** each container exits non-zero and its log names `COMMISSION_RATE_BPS`
- **VERIFIED BY**: `contexts/payment/payment/internal/config/config_test.go` `TestCommissionRateInvalidRefusesStart`

#### Scenario: The boundary rates are accepted

- **WHEN** `payment` is started with `COMMISSION_RATE_BPS=0` and with `3000`
- **THEN** it starts, and with 3000 an order of items_subtotal 100000 books a `COMMISSION` of -30000
- **VERIFIED BY**: `contexts/payment/payment/internal/config/config_test.go` `TestCommissionRateBoundariesAccepted`

#### Scenario: A rate change does not alter earlier orders

- **WHEN** an order is settled at 500 bps, `payment` is restarted with 1000 bps, and the earlier order is
  refunded in full
- **THEN** the reversal equals the original commission and `GetOrderStatement` for it reports
  `commission_rate_bps` 500
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_figures_test.go` `TestAStatementKeepsTheRateOfItsSale`

### Requirement: Commission goes back with the goods of an undo

For every booked undo of an order whose sale was credited with a commission, `payment` SHALL give back the commission that belongs to the goods of that undo, in the same batch as the rest of the undo, shown as one `COMMISSION_REVERSAL` with the undo id as reference. The amount SHALL be the difference of two cumulative shares, by the sums that `UndoDecided` names (`undo-booking`), so it SHALL NOT depend on which undos were booked before. The computation SHALL use integer arithmetic only. The sum over all undos SHALL never exceed the commission and SHALL be exactly the commission once all goods are undone. No line SHALL be shown when the amount is 0, when the sale has no commission, or on a replay. An undo booked before the credit SHALL get its commission from the credit path.

#### Scenario: A 40% partial refund returns 40% of the commission

- **WHEN** 112000 of the goods of an order of 300000 with 280000 for goods and a 14000 commission is given back
- **THEN** the ledger has a `REFUND_DEDUCTION` of -112000 and a `COMMISSION_REVERSAL` of +5600 referencing the same
  refund key
- **AND** `GetOrderStatement` reports `net` 179600
- **VERIFIED BY**: e2e `payment/psc_commission.feature::A 40% partial refund returns 40% of the commission`

#### Scenario: A full refund returns exactly the commission

- **WHEN** the same order is then refunded the remaining 168000 of the goods and 20000 of the shipping
- **THEN** a second `COMMISSION_REVERSAL` of +8400 is booked and the reversals total 14000
- **AND** the seller's balance for that order is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_FullRefundReturnsExactlyTheCommission`

#### Scenario: Cumulative rounding never exceeds the commission

- **WHEN** a payment of 310000 for goods with a 14000 commission is undone in 310 undos of 1000
- **THEN** the sum of `COMMISSION_REVERSAL` entries is exactly 14000 after the last refund
- **AND** no prefix of the sequence has booked more than `floor(14000 x goods undone / 310000)`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_CumulativeRoundingNeverExceedsCommission`

#### Scenario: A tiny refund whose share rounds to zero books no reversal

- **WHEN** the same payment is refunded 1 VND once
- **THEN** a `REFUND_DEDUCTION` of -1 is booked and no `COMMISSION_REVERSAL` entry is written
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_TinyRefundBooksNoReversal`

#### Scenario: Cancelling a paid order returns the whole commission

- **WHEN** a credited order with a 14000 commission is cancelled from `Paid` and its undo is
  applied twice
- **THEN** exactly one `COMMISSION_REVERSAL` of +14000 exists and the order's net is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_CancellingPaidOrderReturnsWholeCommission`

#### Scenario: A refund that landed before the credit still gets its reversal

- **WHEN** an undo of 112000 of the goods is recorded for the payment of 300000 before its `OrderPaidEvent` is consumed, and the event is then
  consumed
- **THEN** the ledger has the credit, the commission, the deduction of -112000 and a reversal of +5600, once each
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_RefundBeforeCreditStillGetsItsReversal`

#### Scenario: A replayed refund writes no second reversal

- **WHEN** the `UndoDecided` event of an already applied refund is redelivered
- **THEN** the ledger entries and the balance are unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_ReplayedRefundWritesNoSecondReversal`

#### Scenario: A payment without commission is refunded without a reversal

- **WHEN** a payment that was credited at a rate of 0 bps is refunded in part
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
  `net` reported by `GetOrderStatement`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_reconcile_test.go` `TestReconcile_LedgerReconcilesAfterAnyOrderOfEvents`

## REMOVED Requirements

### Requirement: A seller reads gross, commission and net of a settled order

**Reason**: It describes `GetOrderSettlement`, which is gone. That call answered NOT_FOUND for every cash order and had no field for a correction.

**Migration**: The figures, and that a read writes nothing, stand in "A seller reads gross, commission and net in the statement of an order". Who may read, the answer to a stranger and to a buyer, an unknown order, an empty id and a call without a token belong to the requirements of `GetOrderStatement` that change `order-statement-and-loose-money` adds. Staff read it with `payment.view` and no longer with `wallet.view`.
