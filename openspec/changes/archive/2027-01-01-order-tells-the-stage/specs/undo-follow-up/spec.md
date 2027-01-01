## MODIFIED Requirements

### Requirement: Order keeps the last answer of payment on the undo

Every undo SHALL start as WAITING. On `UndoMoneyChanged` `order` SHALL store on the undo whether it is BOOKED or REFUSED with which code, the commission that went back, what the seller got or gave, the late money and the version, and SHALL do so only when the version is above the stored one. For the channel PROVIDER the state of the money SHALL become the state of the transfer; for NONE it SHALL when late money is on its way or further; for SELLER_CASH an answer SHALL never change it. The amounts of the undo SHALL never change, a BOOKED undo SHALL stay BOOKED, and the order and its time of change SHALL NOT be touched. The undo SHALL be locked while an answer is applied, and an answer that changes its stage SHALL write one `UndoProgressed` in the same transaction (`undo-stages`). An answer for an unknown undo SHALL be parked.

#### Scenario: Undo follow-up: An answer is kept

- **WHEN** the golden answers of `payment` arrive for an undo through the provider: BOOKED and on its way with commission back 4638 and seller net -88135, then PAID
- **THEN** the undo reads booked and on_the_way with both amounts, then paid, the versions are 1 and 2, and `orders.updated_at` is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/events/undo_money_test.go` `TestAnAnswerIsKeptOnTheUndo`, `contexts/ordering/order/internal/store/undo_answer_test.go` `TestAnAnswerNeverTouchesTheOrder`

#### Scenario: Undo follow-up: Only a newer answer counts

- **WHEN** the versions 3, 1, 2 and 3 arrive in this order, and eight answers with different versions at once
- **THEN** the undo has the content of the highest version, and every record is acknowledged
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_answer_test.go` `TestOnlyANewerAnswerCounts`

#### Scenario: Undo follow-up: Each state of a transfer has its state on the undo

- **WHEN** the table is walked with every channel, every money state and every `UndoTransferState`
- **THEN** PROVIDER and NONE take over the states of a transfer, a cash state never changes, and a value that the build does not know changes nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_answer_test.go` `TestEachTransferStateHasItsMoneyState`

#### Scenario: Undo follow-up: Late money moves an unpaid cancel

- **WHEN** an undo with the channel NONE is answered BOOKED with NOT_COLLECTED, and later ON_THE_WAY with 392000 of late money
- **THEN** it first stays not_collected and then reads on_the_way with the late money
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_answer_test.go` `TestLateMoneyMovesAnUnpaidCancel`

#### Scenario: Undo follow-up: An answer that fits no undo is parked

- **WHEN** an answer has no undo id, no version, an unknown undo, or the id of an undo of another order
- **THEN** each goes to `payment.events.dlq` after one attempt, nothing is written, and the next `PaymentSettled` is handled
- **VERIFIED BY**: `contexts/ordering/order/internal/events/undo_money_test.go` `TestAnAnswerWithoutAnUndoIsParked`

#### Scenario: Undo follow-up: An answer that changes the stage is told on

- **WHEN** the golden answers BOOKED on its way, STUCK and PAID arrive for an undo through the provider, and a REFUSED one for another
- **THEN** the outbox holds one `UndoProgressed` for each with the actor SYSTEM and the stages MONEY_ON_THE_WAY, MONEY_STUCK, MONEY_PAID and REFUND_REFUSED, and `orders.updated_at` is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/events/undo_money_test.go` `TestAnAnswerThatChangesTheStageIsToldOn`

### Requirement: Staff can ask payment again

`OrderService.RetryUndoBooking` SHALL be open to a principal of type user with `refund.decide` and to nobody else, a service and the seller of the order included. It SHALL write one audit event `order.undo_retry` with the order as the target and exactly `undo_id`, `booking_state` and `answer_code` as metadata before it changes anything, and SHALL be `UNAVAILABLE` without a change when the audit fails. It SHALL set a REFUSED undo to WAITING, keep the version of the answer and its last code until the next answer, write one `UndoProgressed` when that changes the stage, and send one question; every other undo SHALL keep its state and SHALL be asked about too. It SHALL NOT book, send or change an amount. The gateway SHALL make one attempt.

#### Scenario: Undo follow-up: A refused undo is tried again

- **WHEN** a member with `refund.decide` calls it for a refused undo, and `payment` then answers BOOKED with the next version
- **THEN** the undo reads waiting and then booked, one question was sent, and the old answer that arrives once more changes nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_retry_test.go` `TestARefusedUndoIsTriedAgain`

#### Scenario: Undo follow-up: Nobody else asks

- **WHEN** a visitor, the buyer, the seller of the order, a member with `refund.view` and `payment.refund`, and a service with every permission name call it
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and no audit entry and no question exist
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_retry_test.go` `TestNobodyElseAsksAgain`, `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

#### Scenario: Undo follow-up: What cannot be asked

- **WHEN** a call names no undo, an unknown one, and one without a stored body
- **THEN** they fail with `INVALID_ARGUMENT`, `NOT_FOUND` and `FAILED_PRECONDITION` with the reason `UNDO_NOT_REPEATABLE`, and nothing is written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_retry_test.go` `TestWhatCannotBeAskedAgain`

#### Scenario: Undo follow-up: The call is audited first

- **WHEN** the audit service is down and a member calls it
- **THEN** the call is `UNAVAILABLE`, the undo stays refused and no question is sent
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_retry_test.go` `TestAskingAgainIsAuditedFirst`

#### Scenario: Undo follow-up: The gateway does not repeat the call

- **WHEN** `order` answers `UNAVAILABLE` to `RetryUndoBooking` through the gateway
- **THEN** the gateway made one attempt and passes the error on
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`
