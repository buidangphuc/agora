# undo-follow-up Specification

## Purpose
Says how `order` follows an undo after it decided it: it keeps the last answer of `payment`, asks again when none comes, lets staff ask, and raises an alert when an undo waits, is refused or is stuck.

## Requirements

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

### Requirement: An undo without an end is asked about again

`order` SHALL store the body of `UndoDecided` with the undo and SHALL send it again in `UndoMoneyRepeated`, unchanged, with the number of the ask and the present state of the money: 10 minutes after the decision while the undo is WAITING and then every hour, and every 24 hours while a booked undo is ON_THE_WAY or STUCK. When the cash of a booked undo that AGORA bears becomes CASH_DONE, it SHALL ask 10 minutes later and then every hour until an answer says that `payment` knows it. When the cash of an undo that is not REFUSED moves into or out of SELLER_OWES_RULED, it SHALL ask once more 10 minutes later, so that one lost event does not leave the wallet of the seller held or free; an answer that arrives before SHALL NOT drop that question. It SHALL NOT ask by itself about a REFUSED undo or about any other. Each ask SHALL have an event id of its own, and two replicas SHALL send one. The sweep SHALL ask about at most 100 undos in one run.

#### Scenario: Undo follow-up: When it asks

- **WHEN** the sweep runs every minute for two days over an undo that is never answered, one that is booked after an hour and stays on its way, one that is refused, one that is paid and one of cash
- **THEN** the first is asked about after 10 minutes and then every hour, the second after 10 minutes and then every 24 hours from its answer, and the others at most once before their answer
- **VERIFIED BY**: `contexts/ordering/order/internal/order/undo_ask_test.go` `TestWhenAnUndoIsAskedAbout`

#### Scenario: Undo follow-up: The end of the cash is asked for until it is known

- **WHEN** the buyer confirms the cash of two booked refunds borne by AGORA and of one borne by the seller, `payment` answers the first with `cash_done` at once, and the `UndoProgressed` of the second is lost together with the first question
- **THEN** no question goes out for the first and the third, two go out for the second, 10 and 70 minutes after the confirmation and with CASH_DONE, and none after the answer with `cash_done`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/undo_ask_test.go` `TestTheEndOfTheCashIsAskedForUntilItIsKnown`

#### Scenario: Undo follow-up: An answer that crosses the cash does not stop the question

- **WHEN** the cash becomes CASH_DONE while an answer without `cash_done` is on its way, in both orders of arrival
- **THEN** the next question is due 10 minutes later in both cases
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_answer_test.go` `TestAnAnswerBeforeTheCashKeepsTheQuestion`

#### Scenario: Undo follow-up: The body does not change

- **WHEN** a return is decided, then a goodwill refund and a cancel of the same order, and each undo is asked about
- **THEN** the `UndoDecided` in each question equals the first event byte for byte, and the money state is the present one
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_ask_pg_test.go` `TestTheQuestionHoldsTheFirstBody`

#### Scenario: Undo follow-up: Two replicas ask once

- **WHEN** two sweeps run at the same time over 50 undos that are due
- **THEN** the outbox holds 50 questions with different ids
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_ask_pg_test.go` `TestTwoReplicasAskOnce`

#### Scenario: Undo follow-up: A ruling on cash is told twice

- **GIVEN** a booked undo with owed cash, borne by the seller
- **WHEN** a ruling for the buyer moves the cash and the buyer confirms it a day later
- **THEN** one question goes out 10 minutes after each of the two, with SELLER_OWES_RULED and CASH_DONE, and no other
- **VERIFIED BY**: `contexts/ordering/order/internal/order/undo_ask_test.go` `TestARulingOnCashIsToldTwice`

#### Scenario: Undo follow-up: An answer that crosses a ruling does not stop the question

- **WHEN** the cash becomes SELLER_OWES_RULED while the answer BOOKED to its decision is on its way, in both orders of arrival, and in a third case the undo is REFUSED
- **THEN** the next question is due 10 minutes after the ruling in the first two cases, and none is planned in the third
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_answer_test.go` `TestAnAnswerBeforeTheRulingKeepsTheQuestion`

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

### Requirement: An undo that waits, is refused or is stuck raises an alert

`order` SHALL export the number of undos that were not answered for 15 minutes or whose cash, done at the cost of AGORA, `payment` has not confirmed for 15 minutes, that are refused, whose money is stuck, and whose money is on its way for more than 3 days, with a 0 for a state without one. `UndoNotBooked`, `UndoRefused`, `RefundStuck` and `RefundOnTheWayTooLong` SHALL fire while the number is above 0, and `LooseRefundFailed` while `payment` has a failed transfer of money that belongs to no undo. Compose and the cluster SHALL load the same rules, and the runbook SHALL name for each alert the query, the codes and the call, and for a refused undo how to tell a cause that a repeat heals from an undo that is wrong itself.

#### Scenario: Undo follow-up: The gauge counts each state

- **WHEN** the metrics are read with an undo that waits for 14 minutes, one for 16, one refused, one stuck, one on its way for 2 days, one for 4, one of cash that is owed, and two borne by AGORA whose cash is done for 20 minutes, one of them confirmed
- **THEN** waiting is 2, and refused, stuck and on_the_way are 1 each
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_metrics_test.go` `TestTheGaugeCountsEachOpenState`

#### Scenario: Undo follow-up: The gauge does not read the table

- **WHEN** the statement of the gauge is explained with 10000 booked undos that need nothing
- **THEN** it uses `order_undos_unbooked_idx`, `order_undos_next_ask_idx` and `order_undos_transfer_open_idx` and no sequential scan of `order_undos`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_metrics_test.go` `TestTheGaugeReadsOnlyItsIndexes`

#### Scenario: Undo follow-up: Each alert fires alone

- **WHEN** one of the five series is 1 for 10 minutes and the others are 0, and then all are 0
- **THEN** only its alert fires, with the number in its summary and the runbook, and then none does
- **VERIFIED BY**: `infra/observability/tests/test_undo_alerts.py` `test_each_alert_fires_alone`, `infra/observability/tests/test_undo_alerts.py` `test_without_open_undos_nothing_fires`
