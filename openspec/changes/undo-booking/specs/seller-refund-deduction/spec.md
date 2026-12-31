## MODIFIED Requirements

### Requirement: A refund claws back the platform voucher share in proportion

The seller is credited the paid amount plus the platform voucher share (`ORDER_SETTLEMENT` amount minus the payment amount). When a refund of such a payment is applied, `payment` SHALL append, in the same database transaction as the refund's `REFUND_DEDUCTION`, one `PLATFORM_VOUCHER_CLAWBACK` ledger entry (negative, status `COMPLETED`, for the credited seller) referencing the refund key, of the amount `target - already_clawed`, where `target = floor(share x refunded / paid)` for a refund that `payment` decided and the voucher undone so far named by the event for a refund booked from `UndoDecided` (`undo-booking`), `refunded` is the payment's cumulative refunded amount after this refund, `paid` is the payment amount and `already_clawed` is the sum of the payment's earlier clawbacks. A negative difference SHALL write nothing. The computation SHALL use integer arithmetic only. The sum of clawbacks SHALL never exceed the share; a full refund and the cancel of a paid order (refund key `cancel:<order_id>`) SHALL claw back exactly the share in total. No entry SHALL be written when the amount is 0, when the credit carries no platform voucher share, or on a replay of the same refund key. A refund recorded before the credit SHALL get its clawback from the credit path in refund order with the same cumulative rule. `REFUND_DEDUCTION` and its amount rule are unchanged.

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
