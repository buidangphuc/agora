## MODIFIED Requirements

### Requirement: A return never refunds more than the order and the payment still allow

`order` SHALL refuse a `CreateReturnRequest` with `INVALID_ARGUMENT` when its refund amount exceeds the order's
returnable remainder: the order total minus the direct refunds of the order and minus the refund amounts of its returns
that are not `REJECTED`. Approving a rejected return again SHALL use the same remainder.

- A request without an amount SHALL default to the remainder. A remainder of 0 SHALL refuse the request with
  `FAILED_PRECONDITION`.
- The check SHALL be serialised per order, so concurrent requests never exceed the order total.
- A rejected return SHALL free its amount for later returns.

When a `ReturnRefunded` asks for more than the payment's refundable remainder at the time it is applied (because a
seller or admin refund, or a cancellation, took part of it), `payment` SHALL refund only the remainder and record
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

#### Scenario: An RMA refund larger than what remains refunds only the remainder

- **WHEN** a credited paid order of 500000 has an approved return of 300000, its seller refunds 400000 of the payment
  directly, and the seller then refunds the return
- **THEN** within the settle window the payment reads `REFUNDED` with a refunded amount of 500000
- **AND** the return's refund lists requested 300000 and applied 100000
- **AND** the seller's deductions for the order are -400000 and -100000
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnRefunded_ClampsAfterADirectRefund`

#### Scenario: An RMA refund after the payment was fully refunded records nothing to refund

- **WHEN** the seller of a credited paid order of 500000 refunds the payment in full directly, and then approves and
  refunds a return of 200000 on that order
- **THEN** within the settle window the payment stays `REFUNDED` with a refunded amount of 500000
- **AND** it lists the return's refund with requested 200000 and applied 0
- **AND** the seller has no `REFUND_DEDUCTION` for the return
- **AND** `order.events.payment-settlement.dlq` has no record for it
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnRefunded_ClampsAfterADirectRefund`

#### Scenario: Direct refund: A return can ask only for what a direct refund left

- **WHEN** 100000 of a paid order of 500000 was refunded directly and the buyer requests a return
- **THEN** a return of 500000 is refused, one without an amount asks for 400000, and a rejected return of 500000 cannot be approved again
- **VERIFIED BY**: `contexts/ordering/order/internal/store/direct_refund_test.go` `TestAReturnCanAskOnlyForWhatADirectRefundLeft`
