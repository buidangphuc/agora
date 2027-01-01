## MODIFIED Requirements

### Requirement: Every change of a claim and of its cash is said once

`order` SHALL write one `ReturnChanged` in the transaction that gives a return a status: PENDING with its request, APPROVED, REJECTED, REFUND_DECIDED and CLOSED, with the previous status and who did it. It SHALL write one `UndoProgressed` in the transaction that moves the cash of an undo, with the previous state, the cash and the xu, and one for every other change of its stage (`undo-stages`). A move of the cash that leaves a shown dispute as it is SHALL write none, because the stage stays IN_DISPUTE. The event ids SHALL be `return-changed:<return_id>:<status>` and `undo-progressed:<undo_id>:<version>`, where the version counts the stages of the undo from 1 at its decision. A dispute that opens or ends and leaves the status of a claim as it is SHALL be told by one `ReturnChanged` with the same status twice, the id `return-disputed:<return_id>:<dispute_id>:<opened or closed>` and the time at which it opened or ended. A ruling for the buyer that finds nothing left to give SHALL write none, also when the dispute was shown, because the event would read as a dispute that the buyer lost (`order-dispute-refund`). For a decision, `UndoDecided` SHALL come before `ReturnChanged`. A cancel SHALL close each PENDING or APPROVED claim of its order with the actor of the cancel, and that `ReturnChanged` SHALL come before the `UndoDecided` of the cancel. A change that is refused or already made SHALL write none.

#### Scenario: Undo record: A return tells its way

- **WHEN** a return is requested by its buyer, approved by the sweep and decided by staff, another is rejected by the seller, and each of these calls comes twice
- **THEN** the outbox holds one `ReturnChanged` per status with the actors BUYER, SYSTEM, STAFF and SELLER, and `UndoDecided` before the one of REFUND_DECIDED
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_changed_test.go` `TestAReturnTellsEachStatusOnce`

#### Scenario: Undo record: The cash tells its way

- **WHEN** the cash of one undo is reported and confirmed, of another reported and ended by the sweep, and of a third closed by staff
- **THEN** each move wrote one `UndoProgressed` with the previous state, the cash, the xu and the next version, and a refused report wrote none
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cash_claim_test.go` `TestEachMoveOfTheCashIsToldOnce`

#### Scenario: Undo record: A cancel closes the open claims

- **WHEN** an order with a pending, an approved, a rejected and a decided claim is cancelled
- **THEN** the two open claims read CLOSED with one `ReturnChanged` each before the undo, the other two keep their status and nothing changes a closed claim afterwards
- **VERIFIED BY**: `contexts/ordering/order/internal/store` `TestACancelClosesTheOpenClaims`; `contexts/ordering/order/internal/app/wiring_test.go` `TestAClosedClaimIsAnnouncedByTheRunningService`

#### Scenario: Undo record: A dispute about a rejection is told at both ends

- **WHEN** a rejected return is disputed, announced twice and then lost
- **THEN** the outbox holds three `ReturnChanged`: the rejection, the opening with the stage IN_DISPUTE, and the end with the stage RETURN_REJECTED and the stage before IN_DISPUTE, with three different ids and rising times
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestADisputeAboutARejectionIsToldAtBothEnds`

### Requirement: One undo closes the goods of an order

`order` SHALL set `UndoDecided.closes_goods` for the undo that closes the goods of an order that were open before it: a cancel, a return or a goodwill refund that takes all that was paid for goods, and, when vouchers paid all goods, a cancel or a return that `all_goods_undone` marks. A part that a ruling awards SHALL NOT set it, whatever its amount is (`order-dispute-refund`), and, when goods were paid, neither SHALL a later undo that takes no goods after such a part. A later return or goodwill refund that gives back the rest of the goods after a part SHALL set it. A goodwill refund of the shipping alone SHALL NOT set it, and a later undo of goods that are closed SHALL NOT set it again.

#### Scenario: Undo record: The goods are closed once

- **WHEN** an order with 30000 shipping whose goods a shop voucher paid wholly gets a goodwill refund of 30000 and is then cancelled because its parcel was lost, another one is returned in full, and a paid order of 392000 dong and 37000 xu gets a goodwill refund of 20000 and is then cancelled
- **THEN** the flag is false for both goodwill refunds and true for the two cancels and the return, and an undo after goods that are closed does not have it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_plan_test.go` `TestOneUndoClosesTheGoods`, `contexts/ordering/order/internal/events/undo_test.go` `TestTheEventSaysWhichUndoClosesTheGoods`
