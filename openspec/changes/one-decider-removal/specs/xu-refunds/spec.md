## ADDED Requirements

### Requirement: Promotion gives the xu of an undo back once

`ReturnXu` SHALL return the asked xu of an order to the lots the order took them from, at most once per order and refund key and never more than the hold of the order still has. Expired xu SHALL come back by the rule of a release. A repeat and the hold of an erased buyer SHALL answer success with 0. An order that never held xu SHALL answer `NOT_FOUND`. The call SHALL be open to a service with `promotion.reserve` only. `promotion` SHALL NOT read `payment.events`.

#### Scenario: XUR-8 A repeated call returns the xu once
- **WHEN** 20000 and 20000 xu of an order that holds 40000 xu are asked for with two keys, each twice
- **THEN** the buyer has 40000 xu back and one return entry per key
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_return_test.go` `TestAReturnGivesItsXuOnce`

#### Scenario: XUR-9 A release and a return of one order do not both pay
- **WHEN** the hold of an order is released and its xu are returned, in either order and at the same time
- **THEN** the buyer has the xu of the order back once
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_return_test.go` `TestAReleaseAndARefundPayOnce`

#### Scenario: XUR-10 An erased buyer gets no xu and stops nothing
- **WHEN** the xu of an order are asked for whose buyer was erased, and of an order that never held xu
- **THEN** the first call answers 0 and books nothing, and the second is `NOT_FOUND`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/xu_hold_test.go` `TestAReturnForAnErasedBuyerBooksNothing`

#### Scenario: XUR-21 Only a service with the right gives xu back
- **WHEN** a buyer, a member of staff and a service without `promotion.reserve` call `ReturnXu`
- **THEN** each gets `PERMISSION_DENIED` and no xu move
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/xu_hold_test.go` `TestOnlyAServiceWithTheRightReturnsXu`

## MODIFIED Requirements

### Requirement: Every online ending gives both parts back

Whatever ends an order that was paid in the system, the buyer SHALL have both parts back once and the net of its seller SHALL be 0 after the full value is refunded.

#### Scenario: XUR-15 Each ending settles each kind of payment
- **WHEN** orders paid with money, with both, with xu alone and with a platform voucher end by a cancel before the settle, a cancel after it, two returns, and a goodwill refund followed by a cancel
- **THEN** in each case the undos sum to the money and the xu of the order, `payment` books exactly these parts, the net of the seller is 0, and an order cancelled without a payment gets nothing back
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/xu_refund_test.go` `TestEveryOnlineEndingGivesBothPartsBack`

#### Scenario: XUR-16 Returns and a cancel give xu and money back end to end
- **WHEN** a buyer returns an order paid with money and 10000 xu in two parts, and cancels a paid order bought with xu alone
- **THEN** the first return gives its share of the xu back and the second one the rest, the payment reads `REFUNDED`, the cancel gives all its xu back, and both sellers have a balance of 0
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/xu_refunds.feature` `XUR-16 Returns and a cancel give xu and money back end to end`

## REMOVED Requirements

### Requirement: A refund is announced with both parts

**Reason**: `payment` announces no refund any more.

**Migration**: The parts are in `UndoDecided`. The payment still shows the money and the xu of each refund (`payment-cumulative-refunds`), and a transfer is asked for the money only (`provider-refunds`).

### Requirement: Promotion returns the xu of a refund once

**Reason**: `promotion` no longer reads `payment.events`; `order` calls `ReturnXu` for every undo.

**Migration**: "The order returns the xu of every undo" and "Promotion gives the xu of an undo back once" of this capability.
