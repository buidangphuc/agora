# seller-refund-deduction Specification

## Purpose
Defines how a refund comes out of the seller's wallet: exactly once per refunded payment, only for money the seller
was actually credited, never blocked by the seller's balance or hold, and applied automatically when a paid order
is cancelled.

## Requirements

### Requirement: A refund deducts the refunded amount from the credited seller exactly once

Each refund of a payment SHALL be identified by its refund id (see `payment-cumulative-refunds`). For a payment whose
seller was credited, each applied refund with a positive amount SHALL result in exactly one `REFUND_DEDUCTION` ledger
entry for that seller, of minus that refund's applied amount, referencing that refund's id rather than the payment.
Retrying a refund with the same refund id SHALL write no further deduction. A refund the payment refuses (the
payment is `REFUNDED`, or the amount exceeds the refundable remainder) SHALL write no deduction. Concurrent refunds
of one payment SHALL each write exactly one deduction when they succeed. Their deductions together SHALL never
exceed the payment amount.

#### Scenario: Refunding a credited payment deducts the refunded amount from the seller

- **WHEN** a seller was credited 500000 for a paid order and the seller refunds 200000 of that payment through the
  gateway with a fresh refund id
- **THEN** the payment reads `PARTIALLY_REFUNDED` with a refunded amount of 200000
- **AND** the seller's ledger has exactly one `REFUND_DEDUCTION` of -200000, whose reference is that refund's id
- **AND** `GetWalletBalance` is 300000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/settlement_test.go` `TestCreditThenRefund_OneCreditOneDeduction`, `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_PartialRefundReturnsProportionOfCommission`

#### Scenario: A second refund of the same payment deducts its own amount

- **WHEN** the seller then refunds a further 300000 of the same payment with another fresh refund id
- **THEN** the payment reads `REFUNDED` with a refunded amount of 500000
- **AND** the seller's ledger has two `REFUND_DEDUCTION` entries, -200000 and -300000, each referencing its own
  refund
- **AND** `GetWalletBalance` is 0

#### Scenario: A second refund of the same payment is refused and deducts nothing more

- **WHEN** a credited payment of 500000 has been refunded in full by one refund, and the seller refunds it again with a
  fresh refund id
- **THEN** the call fails with `FAILED_PRECONDITION`
- **AND** the seller still has exactly one `REFUND_DEDUCTION` for the payment, of -500000, and the same balance
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_TwoPartialRefunds`, `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_FullRefundReturnsExactlyTheCommission`

#### Scenario: Concurrent refunds of one payment deduct once

- **WHEN** the seller of a credited payment of 500000 sends eight concurrent refunds of 100000, all with the same
  refund id
- **THEN** every call succeeds
- **AND** the payment reads `PARTIALLY_REFUNDED` with a refunded amount of 100000
- **AND** the seller has exactly one `REFUND_DEDUCTION` of -100000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/settlement_test.go` `TestConcurrentRefunds_SameKeyWritesOnce`

### Requirement: A refund deducts only money that was credited, in either arrival order

The deduction SHALL follow the credit. A refund of a payment whose order never became `Paid` SHALL NOT deduct the
seller. Refunds processed before the payment's credit is written SHALL still end with exactly one credit, and with one
deduction per refund that had a positive applied amount, once the credit is written.

#### Scenario: Refunding a payment whose order was cancelled deducts nothing

- **WHEN** a buyer's payment for an order was refused because the order was `Cancelled`, and the order's seller refunds
  it in full
- **THEN** the refund fails with `failed_precondition` and the payment reads `CANCELLED`
- **AND** after a sentinel order of the same seller is credited, the seller's ledger has no entry for the cancelled
  order and the balance equals the sentinel's amount
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_OnACancelledPaymentIsRefused`

#### Scenario: A refund issued right after payment ends with one credit and one deduction

- **WHEN** a buyer pays an order of 500000 and its seller refunds 500000 immediately after the payment call returns,
  before the credit is observed
- **THEN** once the order's credit is written, the seller has exactly one `ORDER_SETTLEMENT` entry of +500000 and one
  `REFUND_DEDUCTION` entry of -500000 for it
- **AND** the balance contribution of that order is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/store/settlement_test.go` `TestRefundThenCredit_OneCreditOneDeduction`, `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_RefundBeforeCreditStillGetsItsReversal`

#### Scenario: Two refunds issued before the credit end with one deduction each

- **WHEN** a buyer pays an order of 500000 and its seller refunds 100000 and then 150000 of it, with two refund ids,
  immediately after the payment call returns and before the credit is observed
- **THEN** once the order's credit is written, the payment reads `PARTIALLY_REFUNDED` with a refunded amount of
  250000
- **AND** the seller has exactly one `ORDER_SETTLEMENT` of +500000 and two `REFUND_DEDUCTION` entries, -100000 and
  -150000, each referencing its own refund
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_TwoRefundsBeforeTheCredit`

### Requirement: Refunds are never blocked by the seller's balance or hold

A refund SHALL be applied even when the deduction takes the seller's balance below zero (the proceeds were already
paid out) or when the proceeds are inside the hold window.

#### Scenario: A refund after the proceeds were paid out takes the balance negative

- **WHEN** a seller's 500000 credit has passed the hold window and been paid out in full, and the seller then refunds
  200000 of that payment
- **THEN** the refund succeeds, the seller's ledger has one `REFUND_DEDUCTION` of -200000, and `GetWalletBalance` is
  -200000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_AfterThePayoutTakesTheBalanceNegative`

### Requirement: Cancelling a paid order refunds the buyer and deducts the seller exactly once

When an order is cancelled from `Paid`, `payment` SHALL refund whatever is still refundable on the order's
payment (the payment amount minus the cumulative refunded amount), without any further call by the buyer, seller or
an admin. This is one refund with the refund id `cancel:<order_id>`, after which the payment reads `REFUNDED`. For a
credited payment with a positive remainder, it SHALL write exactly one `REFUND_DEDUCTION` of minus that remainder for
the seller, referencing the cancel refund.

The refund SHALL be driven by a cancellation fact that `order` records in the same transaction as the cancel, so
it is applied even if `payment` is unavailable at cancel time. The cancel and the payment's credit SHALL give the
same result in either arrival order. A redelivered cancellation SHALL refund and deduct nothing more. A payment that
is already `REFUNDED` before the cancel SHALL be left as it is, with no further refund or deduction. An order
cancelled from `Pending` SHALL trigger no refund.

#### Scenario: Cancelling a credited paid order refunds the buyer and deducts the seller

- **WHEN** a buyer pays an order of 500000, its seller's credit of +500000 is observed, and the buyer cancels the order
  through the gateway
- **THEN** within the settle window the buyer's `GetPayment` reads `REFUNDED` with a refunded amount of 500000
- **AND** the seller's ledger has exactly one `REFUND_DEDUCTION` of -500000 for it, referencing `cancel:<order_id>`
- **AND** the seller's balance is back to its value before the payment

#### Scenario: Cancelling a paid order before its credit is observed ends with one credit and one deduction

- **WHEN** a buyer pays an order of 500000 and cancels it as soon as the order reads `Paid`, before the seller's credit
  is observed
- **THEN** once both are applied the payment reads `REFUNDED`
- **AND** the seller has exactly one `ORDER_SETTLEMENT` of +500000 and one `REFUND_DEDUCTION` of -500000 for the order
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cancel_test.go` `TestCancel_BeforeCreditEndsWithOneCreditOneDeduction`

#### Scenario: A cancel while payment is stopped is refunded when it restarts

- **WHEN** a credited paid order is cancelled by its buyer while `payment` is stopped, and `payment` is then
  started again
- **THEN** the buyer's payment reads `REFUNDED`
- **AND** the seller has exactly one `REFUND_DEDUCTION` of minus the payment amount

#### Scenario: A redelivered cancellation does not refund or deduct again

- **WHEN** a cancelled paid order has been refunded and deducted, and its cancellation record is produced to
  `order.events` again, byte for byte
- **THEN** after a sentinel order of the same seller is credited, the seller still has exactly one `REFUND_DEDUCTION`
  for the cancelled order
- **AND** the payment lists exactly one refund with source `ORDER_CANCEL`
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cancel_test.go` `TestCancel_RedeliveredIsNoop`, `contexts/payment/payment/internal/payment/refund_test.go` `TestRefundCancelledOrder_RemainderMode`

#### Scenario: Cancelling a partially refunded order refunds the remainder

- **WHEN** the seller of a credited paid order of 500000 refunds 200000, and the buyer then cancels the order
- **THEN** within the settle window the payment reads `REFUNDED` with a refunded amount of 500000
- **AND** the payment lists two refunds, 200000 from the seller and 300000 with source `ORDER_CANCEL`
- **AND** the seller has exactly two `REFUND_DEDUCTION` entries for the order, -200000 and -300000
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cancel_test.go` `TestCancel_AfterSellerPartialRefundRefundsTheRemainder`, `contexts/payment/payment/internal/payment/refund_test.go` `TestRefundCancelledOrder_RemainderMode`

#### Scenario: Cancelling an order its seller already refunded deducts nothing more

- **WHEN** the seller of a credited paid order of 500000 refunds 500000, and the buyer then cancels the order
- **THEN** the payment stays `REFUNDED` with one refund
- **AND** after a sentinel order of the same seller is credited, the seller has exactly one `REFUND_DEDUCTION` of
  -500000 for the order
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cancel_test.go` `TestCancel_AfterSellerFullRefundDeductsNothingMore`

### Requirement: A refund claws back the platform voucher share in proportion

The seller is credited the paid amount plus the platform voucher share (`ORDER_SETTLEMENT` amount minus the payment amount). When a refund of such a payment is applied, `payment` SHALL append, in the same database transaction as the refund's `REFUND_DEDUCTION`, one `PLATFORM_VOUCHER_CLAWBACK` ledger entry (negative, status `COMPLETED`, for the credited seller) referencing the refund key, of the amount `target - already_clawed`, where `target = floor(share x refunded / paid)` for a refund that `payment` decided and the voucher target of `undo-booking` for a refund booked from `UndoDecided`, `refunded` is the payment's cumulative refunded amount after this refund, `paid` is the payment amount and `already_clawed` is the sum of the payment's earlier clawbacks. A negative difference SHALL write nothing. The computation SHALL use integer arithmetic only. The sum of clawbacks SHALL never exceed the share; a full refund and the cancel of a paid order (refund key `cancel:<order_id>`) SHALL claw back exactly the share in total. No entry SHALL be written when the amount is 0, when the credit carries no platform voucher share, or on a replay of the same refund key. A refund recorded before the credit SHALL get its clawback from the credit path in refund order with the same cumulative rule. `REFUND_DEDUCTION` and its amount rule are unchanged.

#### Scenario: A 40% refund claws back 40% of the platform voucher
- **WHEN** a credited payment of 320000 with a platform voucher share of 10000 is refunded 128000
- **THEN** the ledger has a `REFUND_DEDUCTION` of -128000 and a `PLATFORM_VOUCHER_CLAWBACK` of -4000 referencing the same refund key
- **VERIFIED BY**: `payment` `internal/store` `TestClawback_PartialRefundClawsBackProportionally`

#### Scenario: A full refund claws back exactly the share
- **WHEN** the same payment is then refunded the remaining 192000
- **THEN** a second clawback of -6000 is booked, the clawbacks total -10000 and the order's deductions plus clawbacks equal minus the credit of 330000
- **VERIFIED BY**: `payment` `internal/store` `TestClawback_FullRefundClawsBackExactlyTheShare`

#### Scenario: Cancelling a paid order claws back the whole share once
- **WHEN** a credited order with a platform voucher share of 10000 is cancelled from `Paid` and the `OrderCancelled` event is applied twice
- **THEN** exactly one `PLATFORM_VOUCHER_CLAWBACK` of -10000 referencing `cancel:<order_id>` exists
- **VERIFIED BY**: `payment` `internal/store` `TestClawback_CancellingPaidOrderClawsBackWholeShare`

#### Scenario: Cumulative rounding never exceeds the share
- **WHEN** a payment of 320000 with a share of 10000 is refunded in 320 refunds of 1000
- **THEN** the clawbacks sum to exactly 10000 after the last refund and no prefix has booked more than `floor(10000 x refunded / 320000)`
- **VERIFIED BY**: `payment` `internal/store` `TestClawback_CumulativeNeverExceedsShareAndEndsExact`

#### Scenario: A payment without a platform voucher gets no clawback
- **WHEN** a payment credited without a platform voucher is refunded in part, and a voucher payment is refunded 1 VND
- **THEN** each writes its `REFUND_DEDUCTION` and no `PLATFORM_VOUCHER_CLAWBACK` entry
- **VERIFIED BY**: `payment` `internal/store` `TestClawback_NoShareOrZeroAmountWritesNothing`

#### Scenario: A refund that landed before the credit still gets its clawback
- **WHEN** a refund of 128000 is recorded for the 320000 voucher payment before the credit is written, and the credit is then written
- **THEN** the ledger has the credit, the deduction of -128000 and a clawback of -4000, once each
- **VERIFIED BY**: `payment` `internal/store` `TestClawback_RefundBeforeCreditStillGetsItsClawback`

#### Scenario: A replayed refund writes no second clawback
- **WHEN** the refund of an already applied refund key is replayed
- **THEN** the ledger entries and the balance are unchanged
- **VERIFIED BY**: `payment` `internal/store` `TestClawback_ReplayedRefundWritesNoSecondClawback`

#### Scenario: Concurrent refunds never claw back more than the share
- **WHEN** eight concurrent refunds of 1/8 of the credited voucher payment, each with its own refund key, are applied
- **THEN** the clawbacks sum to exactly 10000 and the payment reads `REFUNDED`
- **VERIFIED BY**: `payment` `internal/store` `TestClawback_ConcurrentRefundsNeverExceedTheShare`

#### Scenario: A refund by a seller who is not the order's seller claws back nothing
- **WHEN** another seller calls `RefundPayment` for the voucher payment
- **THEN** the call fails with `PERMISSION_DENIED` and the ledger has no new `REFUND_DEDUCTION` or `PLATFORM_VOUCHER_CLAWBACK`
- **VERIFIED BY**: `payment` `internal/rpc` `TestRefundPaymentOtherSellerWritesNoClawback`

#### Scenario: The same partial return takes the same voucher share online and by cash on delivery
- **WHEN** an order with a value of 3 and a platform voucher share of 1 is returned by 2, once paid online and once by cash on delivery
- **THEN** both take back a voucher share of 0, and the return of the rest takes back 1
- **VERIFIED BY**: `payment` `internal/store` `TestRefundedPart_EqualsTheShareOfACodReturn`

### Requirement: The ledger list reports a clawback under its own type

`ListLedgerEntries` SHALL return a `PLATFORM_VOUCHER_CLAWBACK` entry with the enum value `WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK`, never as another type, and its `reference_id` is the refund key.

#### Scenario: A clawback is listed with its own type
- **WHEN** a refunded voucher order's seller calls `ListLedgerEntries`
- **THEN** the page holds one entry of type `WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK` with amount -4000 and the refund key as `reference_id`
- **VERIFIED BY**: `payment` `internal/rpc` `TestListLedgerEntriesReportsClawbackType`

#### Scenario: Another seller does not see the clawback
- **WHEN** a different seller calls `ListLedgerEntries` with the first seller's id
- **THEN** the call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `payment` `internal/rpc` `TestListLedgerEntriesOtherSellerDenied`

### Requirement: The ledger store keeps clawback rows unique and sign-consistent

The `payment` ledger store SHALL refuse a second `PLATFORM_VOUCHER_CLAWBACK` entry for one refund reference, a `PLATFORM_VOUCHER_CLAWBACK` entry that is not negative and any such entry without a reference. Entries of the other types SHALL keep their rules.

#### Scenario: The store refuses a second clawback for one refund
- **WHEN** a second `PLATFORM_VOUCHER_CLAWBACK` row with an already used reference is inserted directly
- **THEN** the insert fails with SQLSTATE 23505 and the seller's balance is unchanged
- **VERIFIED BY**: `payment` `internal/store` `TestStoreRefusesSecondClawbackForOneRefund`

#### Scenario: The store refuses a clawback that is not negative
- **WHEN** a `PLATFORM_VOUCHER_CLAWBACK` row of +1 with a fresh reference is inserted directly
- **THEN** the insert fails with SQLSTATE 23514
- **VERIFIED BY**: `payment` `internal/store` `TestStoreRefusesClawbackThatIsNotNegative`

#### Scenario: The store refuses a clawback without a reference
- **WHEN** a `PLATFORM_VOUCHER_CLAWBACK` row of -1 without a reference is inserted directly
- **THEN** the insert fails with SQLSTATE 23514
- **VERIFIED BY**: `payment` `internal/store` `TestStoreRefusesClawbackWithoutReference`
