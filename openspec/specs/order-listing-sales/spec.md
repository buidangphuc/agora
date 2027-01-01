# order-listing-sales Specification

## Purpose
Keeps the number of units sold per listing and publishes each change as an absolute value.

## Requirements

### Requirement: Sold count is paid minus cancelled-from-PAID or refunded

The system SHALL keep, per listing, a `sold_count` equal to the total quantity of that listing in paid orders, minus the quantity of orders cancelled from PAID and of orders whose goods were refunded. An order's goods count as refunded with the undo that closes them (`undo-record`): a cancel, a return after which every unit of the order counts as undone, or, when goods were paid, a return, a claim without goods or a goodwill refund with which the goods undone reach the goods paid. A goodwill refund of an order whose vouchers paid all goods never does. A smaller, partial refund SHALL leave the count unchanged. Both SHALL be read under the order row lock, so refunds decided at the same time are counted together. When the refund of all goods of a cash-on-delivery order is decided before the order is counted, its later completion SHALL NOT count it. The count SHALL never go below 0, and each order SHALL be added at most once and subtracted at most once per listing.

#### Scenario: Payment adds the order quantity

- **GIVEN** listing L with `sold_count` 0 and a PENDING order O with 2 units of L
- **WHEN** O moves to PAID
- **THEN** `listing_sales.sold_count` for L is 2
- **VERIFIED BY**: `contexts/ordering/order/internal/events/listing_sales_test.go` `TestListingSalesChanged_PayloadHoldsOnlyListingCountAndTime`; `contexts/catalog/search/internal/events/projection_test.go` `TestSalesHandler_BR1_AppliesAbsoluteValueAtChangedAtNanos`; `contexts/ordering/order/internal/store/listing_sales_test.go` `TestListingSales_PaymentEmitsAbsoluteValue`

#### Scenario: Cancel from PAID subtracts the order quantity

- **GIVEN** a PAID order O with 2 units of L, `sold_count` 5
- **WHEN** O is cancelled from PAID
- **THEN** `sold_count` for L is 3
- **VERIFIED BY**: `contexts/catalog/search/internal/events/projection_test.go` `TestSalesHandler_BR3_ZeroAndLowerValuesAreForwardedForTheIndexGuard`; `contexts/ordering/order/internal/store/listing_sales_test.go` `TestListingSales_CancelFromPaidSubtractsOrderQuantity`

#### Scenario: Refunded return subtracts the order quantity

- **GIVEN** a PAID order O with 2 units of L, `sold_count` 5, and an APPROVED return of O for the value of its goods
- **WHEN** the return moves to REFUND_DECIDED
- **THEN** `sold_count` for L is 3
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunRefundingAReturnPublishesTheReducedSoldCount`, `contexts/ordering/order/internal/store/listing_sales_test.go` `TestListingSales_RefundedReturnSubtractsOrderQuantity`

#### Scenario: Cancel before PAID changes nothing

- **GIVEN** a PENDING order O with 2 units of L, `sold_count` 5
- **WHEN** O is cancelled from PENDING
- **THEN** `sold_count` for L stays 5 and no `ListingSalesChanged` row is written
- **VERIFIED BY**: `contexts/ordering/order/internal/store/listing_sales_test.go` `TestListingSales_CancelFromPendingChangesNothing`

#### Scenario: A repeated or redelivered transition changes nothing

- **GIVEN** order O already counted and then cancelled from PAID, `sold_count` 3
- **WHEN** the cancel or the `OrderCancelled` handling for O is applied a second time
- **THEN** `sold_count` stays 3 and no new `ListingSalesChanged` row is written
- **VERIFIED BY**: `contexts/ordering/order/internal/store/listing_sales_test.go` `TestListingSales_RepeatedTransitionsChangeNothing`

#### Scenario: A cancel and a refund of the same order subtract once

- **GIVEN** a PAID order O with 2 units of L, `sold_count` 5
- **WHEN** O is cancelled from PAID and a refund for O is then applied
- **THEN** `sold_count` for L is 3
- **VERIFIED BY**: `contexts/ordering/order/internal/store/listing_sales_test.go` `TestListingSales_CancelThenRefundSubtractsOnce`, `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnPendingOrCancelledRefused`

#### Scenario: The count never goes below 0
- **VERIFIED BY**: `order` `internal/store` `TestListingSales_FloorsAtZeroWithSeededCount`

- **GIVEN** `listing_sales.sold_count` for L is seeded directly to 1, bypassing the ledger, and a counted order O with 2 units of L
- **WHEN** O is cancelled from PAID
- **THEN** `sold_count` for L is 0 and the stored value is never negative

#### Scenario: A refund or cancel with no counted ledger rows changes nothing
- **VERIFIED BY**: `order` `internal/store` `TestListingSales_NoCountedRowsChangesNothing`

- **GIVEN** a PAID order O whose ledger has no `counted` rows, and `sold_count` 5 for L
- **WHEN** O is cancelled from PAID or its return is refunded
- **THEN** `sold_count` for L stays 5 and no `ListingSalesChanged` row is written

#### Scenario: A client cannot set the sold count

- **WHEN** any caller, including a seller or an admin, sends a request to any `order` RPC with a `sold_count` value
- **THEN** no RPC accepts that field and `listing_sales` stays unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/listing_sales_test.go` `TestListingSales_UnchangedAfterOrderRPCsWithArbitraryInput`, `contexts/ordering/order/internal/rpc/no_sold_count_rpc_test.go` `TestNoRPCAcceptsSoldCount`

#### Scenario: An order with several lines of the same listing is summed
- **VERIFIED BY**: `order` `internal/store` `TestListingSales_SeveralLinesOfOneListingAreSummed`

- **GIVEN** order O with lines of 1 and 3 units of L in different variants
- **WHEN** O moves to PAID
- **THEN** `sold_count` for L increases by 4

#### Scenario: A partial refund keeps the sold count

- **GIVEN** a PAID order O with 2 units of L, total 120 with 20 shipping, and two APPROVED returns of 60 and 40
- **WHEN** the return of 60 moves to REFUND_DECIDED, and then the return of 40
- **THEN** `sold_count` for L is unchanged and no `ListingSalesChanged` row is written after the first, and it drops by 2 after the second
- **VERIFIED BY**: `contexts/ordering/order/internal/store/listing_sales_partial_refund_test.go` `TestListingSales_PartialRefundKeepsTheCountUntilTheGoodsAreRefunded`

#### Scenario: Concurrent partial refunds subtract once

- **GIVEN** a PAID order O with 2 units of L whose two APPROVED returns together cover its goods
- **WHEN** both returns move to REFUND_DECIDED at the same time
- **THEN** `sold_count` for L drops by 2 exactly once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/listing_sales_partial_refund_test.go` `TestListingSales_ConcurrentPartialRefundsReverseTheCountOnce`

#### Scenario: Return endings: Settling a counted cash-on-delivery return subtracts the order quantity

- **GIVEN** a COMPLETED cash-on-delivery order O with 2 units of L, counted, and an APPROVED return of O for the value of its goods
- **WHEN** the return moves to REFUND_DECIDED
- **THEN** `sold_count` for L drops by 2
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_sales_test.go` `TestCodSales_DecidedAfterCompletionIsReversed`

#### Scenario: Return endings: A return settled before completion is never counted

- **GIVEN** a SHIPPED cash-on-delivery order O with 2 units of L and `sold_count` 0, whose APPROVED return covers its goods
- **WHEN** the return moves to REFUND_DECIDED and O is then completed
- **THEN** `sold_count` for L stays 0 and no `ListingSalesChanged` row is written
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_sales_test.go` `TestCodSales_DecidedBeforeCompletionIsNeverCounted`

#### Scenario: Return endings: A partial settlement keeps the sold count

- **WHEN** a return below the value of the goods moves to REFUND_DECIDED, before or after O is completed
- **THEN** O still counts its 2 units of L once completed
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_sales_test.go` `TestCodSales_PartialRefundKeepsTheCount`

#### Scenario: Return endings: Settling and completing at the same time never leaves a count

- **WHEN** the decision of the whole return and the completion of O run at the same time
- **THEN** `sold_count` for L ends at 0
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_sales_test.go` `TestCodSales_DecisionRacingCompletionEndsAtZero`

#### Scenario: Return lines: The sold count falls with the last unit

- **GIVEN** a PAID order O with 2 units of L whose goods vouchers paid, with 30000 shipping, and `sold_count` 5
- **WHEN** a goodwill refund gives the 30000 back, then one unit is returned, and then the other
- **THEN** `sold_count` for L stays 5 after the first two and is 3 after the last
- **VERIFIED BY**: `contexts/ordering/order/internal/store/listing_sales_partial_refund_test.go` `TestListingSales_TheLastUnitSubtractsTheOrder`

### Requirement: Sales changes are published as absolute values

The system SHALL write one `ListingSalesChanged{listing_id, sold_count, changed_at}` row to `order_outbox_events` in the same transaction as each projection change, produce it to `order.events` keyed by `listing_id`, and carry the absolute post-change `sold_count`, with no party or order identifier.

#### Scenario: A payment emits the new absolute value

- **GIVEN** `sold_count` for L is 3
- **WHEN** an order of 2 units of L is paid
- **THEN** exactly one `ListingSalesChanged{listing_id=L, sold_count=5}` is produced to `order.events` within 5 s
- **VERIFIED BY**: `contexts/ordering/order/internal/store/listing_sales_test.go` `TestListingSales_PaymentEmitsAbsoluteValue`

#### Scenario: The event commits or rolls back with the state
- **VERIFIED BY**: `order` `internal/store` `TestListingSales_PaidRollbackLeavesNoRows`

- **WHEN** the transaction that moves an order to PAID is rolled back
- **THEN** `listing_sales`, the ledger and the outbox contain no row for that order

#### Scenario: A multi-listing order emits one event per listing

- **GIVEN** an order with lines for listings L1 and L2
- **WHEN** it moves to PAID
- **THEN** one event per listing is produced, each carrying that listing's own `sold_count`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/listing_sales_test.go` `TestListingSales_MultiListingOrderEmitsOneEventPerListing`

#### Scenario: The payload carries no personal identifier

- **WHEN** a `ListingSalesChanged` message is decoded
- **THEN** it holds only `listing_id`, `sold_count` and `changed_at`
- **VERIFIED BY**: `contexts/ordering/order/internal/events/listing_sales_test.go` `TestListingSalesChanged_PayloadHoldsOnlyListingCountAndTime`

#### Scenario: A redelivered relay does not change the meaning
- **VERIFIED BY**: `order` `internal/events` `TestListingSalesChanged_RelayedTwiceKeepsValueAndID`

- **WHEN** the relayer produces the same `ListingSalesChanged` row twice
- **THEN** both messages carry the same `sold_count` and the same event id
