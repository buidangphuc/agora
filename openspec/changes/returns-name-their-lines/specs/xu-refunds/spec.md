## MODIFIED Requirements

### Requirement: The order counts returns in order value

`order` SHALL cap the returns and goodwill refunds of an order at `total_amount + xu_amount`, also when a ruling approves a rejected return. The goods paid and every part of an undo SHALL be order value, and `UndoDecided` SHALL name the money and the xu of the undo. The sold count SHALL fall with the undo that closes the goods (`undo-record`).

#### Scenario: XUR-11 An order of 0 dong can be returned
- **WHEN** the buyer of a shipped order of 0 dong and 100000 xu asks for a return of all its units as defective, and later for one more dong without goods
- **THEN** the return is over 100000 and the second one is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_return_test.go` `TestAnOrderOfZeroCanBeReturnedForItsValue`, `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeCapsTheReturnAtTheOrderValue`

#### Scenario: XUR-12 The sold count falls at the full goods value
- **WHEN** a shipped order of 60000 dong and 40000 xu gets a decided claim without goods of 60000 and a goodwill refund of 40000
- **THEN** the sold count falls with the second, and both events carry goods of 100000 and the running sum in value
- **VERIFIED BY**: `contexts/ordering/order/internal/store/xu_return_pg_test.go` `TestTheSoldCountFallsAtTheFullGoodsValue`
