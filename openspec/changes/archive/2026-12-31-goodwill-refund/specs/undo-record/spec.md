## ADDED Requirements

### Requirement: Every change of a claim and of its cash is said once

`order` SHALL write one `ReturnChanged` in the transaction that gives a return a status: PENDING with its request, APPROVED, REJECTED and REFUND_DECIDED, with the previous status and who did it. It SHALL write one `UndoProgressed` in the transaction that moves the cash of an undo, with the previous state, the cash and the xu. The event ids SHALL be `return-changed:<return_id>:<status>` and `undo-progressed:<undo_id>:<money_state>`. For a decision, `UndoDecided` SHALL come before `ReturnChanged`. A change that is refused or already made SHALL write none.

#### Scenario: Undo record: A return tells its way

- **WHEN** a return is requested by its buyer, approved by the sweep and decided by staff, another is rejected by the seller, and each of these calls comes twice
- **THEN** the outbox holds one `ReturnChanged` per status with the actors BUYER, SYSTEM, STAFF and SELLER, and `UndoDecided` before the one of REFUND_DECIDED
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_changed_test.go` `TestAReturnTellsEachStatusOnce`

#### Scenario: Undo record: The cash tells its way

- **WHEN** the cash of one undo is reported and confirmed, of another reported and ended by the sweep, and of a third closed by staff
- **THEN** each move wrote one `UndoProgressed` with the previous state, the cash and the xu, and a refused report wrote none
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cash_claim_test.go` `TestEachMoveOfTheCashIsToldOnce`

### Requirement: What an order gives back never passes what was paid

`orders` SHALL hold the goods and the shipping that were paid, fixed at placement, and what is undone of each, and a CHECK SHALL keep the second at or below the first. A goodwill refund (`goodwill-refunds`) SHALL count as undone with the goods and the shipping it names. The amounts of a claim SHALL be reserved from its request until it is decided or rejected, and a decision or a goodwill refund SHALL take at most what is left without the reservations of other open claims. The goods of a claim that are no longer left SHALL be asked as shipping: a decision takes the goods of the claim up to the goods left, then the rest of the claimed amount up to the shipping left, each without the reservations. The stored split of the claim SHALL NOT change.

#### Scenario: Undo record: A goodwill refund counts as undone

- **WHEN** 100000 of the goods of a shipped order of 429000 are given back, then a return of 82396 is decided and the goodwill refund is sent again
- **THEN** 182396 goods are undone, and the undo of the return has `before_value` 100000, 7107 xu and 75289 dong
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAGoodwillRefundCountsAsUndone`

#### Scenario: Undo record: Open claims never pass what was paid

- **WHEN** random claims and goodwill refunds of one order are recorded and the claims are decided in a random order
- **THEN** each decision takes its goods up to the goods left and the rest up to the shipping left, without the other claims, and what is undone never passes the goods or the shipping paid
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_plan_test.go` `TestOpenClaimsNeverPassWhatWasPaid`

#### Scenario: Undo record: Any series closes exactly

- **WHEN** a random order gets claims, rejections, decisions, goodwill refunds and a cancel in a random order
- **THEN** no cap is passed, `before_value` of each undo is the sum of what was undone before it, and what is undone in the end is at most the value of the order
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_property_test.go` `TestAnySeriesOfUndosKeepsTheCaps`

## REMOVED Requirements

### Requirement: An order never gives back more than was paid

**Reason**: `payment` announces no direct refund any more; a goodwill refund is an undo with exact amounts, so nothing has to be cut.

**Migration**: "What an order gives back never passes what was paid" of this capability.
