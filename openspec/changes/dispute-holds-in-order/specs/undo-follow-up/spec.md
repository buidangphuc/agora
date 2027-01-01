## MODIFIED Requirements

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
