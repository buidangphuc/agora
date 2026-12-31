## ADDED Requirements

### Requirement: A return never refunds more than the order still allows

`order` SHALL refuse a `CreateReturnRequest` with `INVALID_ARGUMENT` when its refund amount exceeds the order's
returnable remainder: the value of the order minus what is undone of it (`undo-record`) and minus the amounts of its returns that are
`PENDING` or `APPROVED`. A ruling on a rejected return SHALL give at most the same remainder, and SHALL be refused only when it is 0 (`order-dispute-refund`).

- A request without an amount SHALL default to the remainder. A remainder of 0 SHALL refuse the request with
  `FAILED_PRECONDITION`.
- The check SHALL be serialised per order, so concurrent requests never exceed the order value.
- A rejected return SHALL free its amount for later returns.

When a decided return asks for more than the payment's refundable remainder at the time it is applied (because the event of an earlier undo was
parked and sent again after it), `payment` SHALL refund only the remainder and record
the refund with the return's amount as requested and the remainder as applied. When nothing remains, the refund SHALL
be recorded with an applied amount of 0 and no deduction. Such a fact SHALL NOT be dead-lettered.

#### Scenario: A return above the order's remaining returnable amount is refused

- **WHEN** a paid order of 500000 has an open return of 300000 and the buyer requests a second return of 300000
- **THEN** the call fails with `INVALID_ARGUMENT`
- **AND** a second return of 200000 is accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: A rejected return frees its amount for a new return

- **WHEN** a paid order of 500000 has a return of 500000 that the seller rejects, and the buyer then requests a return
  of 500000
- **THEN** the new return is accepted as `PENDING`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: Concurrent return requests cannot exceed the order total

- **WHEN** the buyer of a paid order of 500000 sends eight concurrent return requests of 100000
- **THEN** exactly five are accepted and three fail with `INVALID_ARGUMENT`
- **AND** `ListOrderReturns` lists five returns totalling 500000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRepoContract_Postgres`

#### Scenario: A return that finds less in the payment is cut and not parked

- **WHEN** the undo of a return of 300000 was parked, the cancel of the rest of its order refunded all that was left of the payment, and the undo is sent again
- **THEN** the payment stays `REFUNDED`, the refund of the return lists requested 300000 and applied 0, and the seller has no `REFUND_DEDUCTION` for it
- **AND** `order.events.payment-settlement.dlq` has no new record for it
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUndoNeverPassesWhatThePaymentHasLeft`

#### Scenario: Goodwill: A return can ask only for what a goodwill refund left

- **WHEN** 100000 of a shipped order of 500000 was given back and the buyer requests a return
- **THEN** a return of 500000 is refused, one without an amount asks for 400000, and a ruling on a return of 500000 that was rejected before the refund gives 400000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAReturnCanAskOnlyForWhatAGoodwillRefundLeft`

## REMOVED Requirements

### Requirement: A return never refunds more than the order and the payment still allow

**Reason**: A refund that `payment` decided beside a return no longer exists.

**Migration**: "A return never refunds more than the order still allows" of this capability.
