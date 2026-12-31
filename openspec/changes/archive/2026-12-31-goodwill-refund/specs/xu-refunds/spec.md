## ADDED Requirements

### Requirement: The order returns the xu of every undo

The write of an undo with xu SHALL mark them as owed, whatever its kind and its channel. `order` SHALL call `ReturnXu` with the undo id as the refund key and the xu of the undo: at once after a cancel, a decision and a goodwill refund, and by a sweep of at most 100 undos per pass until it succeeded. The cancel for a ban and the ruling of a dispute SHALL leave it to the sweep. The mark SHALL be cleared only after an answer without an error. A failed call SHALL NOT fail the decision, and no caller SHALL wait more than 2 s for it; only the sweep MAY wait longer. The gauge `order.xu_owed` SHALL count the undos per kind whose xu have waited for more than an hour.

#### Scenario: XUR-17 Xu of a cancelled paid order come back without an announcement of payment
- **WHEN** a paid order with 37000 xu is cancelled and no event of `payment` ever arrives
- **THEN** `ReturnXu` was called once with `cancel:<order_id>` and 37000, and nothing is owed
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_owed_pg_test.go` `TestTheXuOfACancelledPaidOrderComeBackWithoutPayment`

#### Scenario: XUR-18 Every kind of undo returns its own xu
- **WHEN** a paid cancel, an unpaid cancel, a return paid online, a cash return, a goodwill refund and a ruling are decided for orders with xu, and one of each for an order without xu
- **THEN** each of the first six calls names its undo id and the xu of its undo, the others make no call, and the xu of an order never pass what it used
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_owed_pg_test.go` `TestEveryKindOfUndoReturnsItsXu`

#### Scenario: XUR-19 A failed return of xu is repeated
- **WHEN** `promotion` is down during the decision and for two passes of the sweep, and then answers
- **THEN** the decision succeeded, each pass stopped after the first failed call, the third pass returns the xu, and a pass after it makes no call
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_owed_pg_test.go` `TestAFailedReturnOfXuIsRepeated`

#### Scenario: XUR-22 A promotion that hangs does not hold the caller
- **WHEN** `promotion` accepts `ReturnXu` and never answers while an order is cancelled, a return is decided and a goodwill refund is made
- **THEN** each call succeeds within 3 s, the xu stay owed, and the sweep returns them once `promotion` answers
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_owed_pg_test.go` `TestAHangingReturnOfXuDoesNotHoldTheCaller`

#### Scenario: XUR-20 Xu that wait are seen
- **WHEN** a cancel, a return and a goodwill refund owe xu for two hours and another cancel for ten minutes
- **THEN** the gauge reads 1 for each of the three kinds, and 0 for all of them once the xu are back
- **VERIFIED BY**: `contexts/ordering/order/internal/store/xu_owed_metrics_test.go` `TestTheGaugeCountsOldOwedXuPerKind`

## MODIFIED Requirements

### Requirement: The order counts returns in order value

`order` SHALL cap the returns and goodwill refunds of an order at `total_amount + xu_amount`, also when a ruling approves a rejected return. The goods paid and every part of an undo SHALL be order value, and `UndoDecided` SHALL name the money and the xu of the undo. The sold count SHALL fall when the undone goods reach the goods paid.

#### Scenario: XUR-11 An order of 0 dong can be returned
- **WHEN** the buyer of a shipped order of 0 dong and 100000 xu asks for a return without an amount, and later for one more dong
- **THEN** the return is over 100000 and the second one is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_return_test.go` `TestAnOrderOfZeroCanBeReturnedForItsValue`, `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeCapsTheReturnAtTheOrderValue`

#### Scenario: XUR-12 The sold count falls at the full goods value
- **WHEN** a shipped order of 60000 dong and 40000 xu gets a decided return of 60000 and a goodwill refund of 40000
- **THEN** the sold count falls with the second, and both events carry goods of 100000 and the running sum in value
- **VERIFIED BY**: `contexts/ordering/order/internal/store/xu_return_pg_test.go` `TestTheSoldCountFallsAtTheFullGoodsValue`
