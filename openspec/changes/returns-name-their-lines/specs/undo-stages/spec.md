## MODIFIED Requirements

### Requirement: The parties and staff read one list per order

`OrderService.ListOrderUndos` SHALL answer the buyer, the seller and a user with `return.view` or `refund.view` every claim of the order with its refund and every cancel and goodwill refund without a claim, newest first, each with its stage, deadline, money and xu, with the part that is the shipping fee, and a return with its kind and its lines: those of the claim, and once it is decided those of the undo with their value. For a claim that is not decided the money, the xu and the shipping fee SHALL be what the refund would give now, marked as estimated. For an order that was never paid the money SHALL be what came late, else 0. The list SHALL come from one snapshot, and a failure of any read SHALL fail the call. A claim whose refund cannot be calculated SHALL stay in the list, marked and without an amount, with only the actions that need no calculation. The buyer SHALL NOT get the bearer, the voucher part, the net of the seller or a note of staff, and the seller no booking state, no refusal and no note of staff. The seller and staff SHALL get the state of the stock and the units that can be sold again, and the buyer SHALL NOT. The titles of the lines SHALL go to the parties and to staff with `return.view` only. The note that staff get SHALL be the reason of the close of a cash, and without one the note of the goodwill refund.

#### Scenario: Undo list: Online and cash orders read the same

- **GIVEN** the same delivered order of 392000 dong and 37000 xu once paid online and once in cash, each with a goodwill refund of 20000, an open return of 82396 and a rejected one
- **WHEN** the buyer lists both
- **THEN** both lists have the same three rows with the same kinds, amounts and estimates, and differ only in the channel, which is that of the way of paying, and in the stage and deadline of the goodwill refund
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestOnlineAndCashOrdersReadTheSame`

#### Scenario: Undo list: Each reader gets the own fields

- **WHEN** the buyer, the seller, a member with `return.view`, one with `refund.view` and a member of staff who is also the seller list an order with every kind of undo
- **THEN** each gets exactly the fields of the table of the design, the note of the buyer does not reach the member with `refund.view` alone, and no note of staff reaches a party
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestEachReaderGetsTheOwnFields`

#### Scenario: Undo list: Staff read why a cash claim was closed

- **GIVEN** a goodwill refund in cash, with its note, whose cash staff closed with a reason
- **WHEN** a member with `refund.view` lists the order
- **THEN** the note of staff is the reason of the close
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestStaffReadWhyACashClaimWasClosed`

#### Scenario: Undo list: Nobody else reads it

- **WHEN** a visitor, another buyer, another seller, a member with `order.view` alone and a service call it, and the buyer names an unknown order
- **THEN** the visitor gets `UNAUTHENTICATED`, the next four `PERMISSION_DENIED`, and the buyer `NOT_FOUND`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestNobodyElseReadsTheUndos`

#### Scenario: Undo list: An unpaid cancel names no money

- **WHEN** a cash-on-delivery order of 392000 dong and 37000 xu is cancelled and its undo is listed, and later 392000 arrive late for another unpaid order
- **THEN** the first row has 0 money and 37000 xu, and the second 392000 money with the channel NONE
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestAnUnpaidCancelNamesNoMoney`

#### Scenario: Undo list: A failed read is not an empty list

- **WHEN** the read of the order, of the claims or of the undos fails
- **THEN** the call fails with an error and answers no row
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestAFailedReadIsNotAnEmptyList`

#### Scenario: Undo list: A claim that cannot be calculated hides nothing

- **WHEN** the buyer, the seller and staff list an order with impossible amounts that has a pending claim and an earlier refund whose cash is owed
- **THEN** both rows are there, the claim is marked, names no amount and offers the seller and staff REJECT but not APPROVE, the cash keeps its actions, and REQUEST_RETURN is not offered
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestAClaimThatCannotBeCalculatedHidesNothing`

#### Scenario: Undo list: The number of queries does not grow

- **WHEN** orders with 1 and with 30 undos and claims are listed
- **THEN** both make the same number of queries
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_input_pg_test.go` `TestTheListNeedsAFixedNumberOfQueries`

#### Scenario: Return lines: The seller reads the fee before he answers

- **WHEN** the seller and the buyer list an order whose units are all in one pending claim as defective, one with the same claim out of a change of mind, one whose first claim was decided and whose second one returns the last unit, and one with a pending claim of all goods without goods coming back
- **THEN** the first row has 32000 as shipping fee, the second 0, and in the third the decided row keeps its 0 and the pending one names the fee, with money and xu that hold it, and the last has 0
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestTheShippingFeeStandsBesideTheAmount`

#### Scenario: Return lines: Each reader gets the lines that concern him

- **WHEN** the buyer, the seller, a member with `return.view` and one with `refund.view` list an order with a claim of two lines, a decided return whose stock went back and a claim without goods
- **THEN** all four read lines and units, the last one without titles, only the seller and staff the state of the stock and the units that can be sold again, the claim without goods has no line, and the queues of staff show the same
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestEachReaderGetsTheLines`

### Requirement: The allowed actions are the rules of the writes

`order` SHALL name for each row the actions that the caller may take, and for the buyer whether a return can be requested, of goods or without, and the order be cancelled. RECORD_GOODS_BACK SHALL be offered to the seller while the stock of a return waits for his word, in every stage. It SHALL take them from the functions that guard the writes and SHALL keep no second table. RETRY_BOOKING SHALL be offered only for a refused undo, one without an answer for 15 minutes and one whose money is on its way for 3 days. Every write SHALL check again.

#### Scenario: Undo actions: Offered exactly when accepted

- **WHEN** the test walks every state of a claim and an undo, on an order on the road, a delivered, a completed and a cancelled one, for the buyer, the seller, staff with each permission and a stranger, and makes the call of every action
- **THEN** an action is offered exactly when the call is accepted, and a refused call changes nothing; RETRY_BOOKING and DISPUTE are accepted whenever they are offered, and may be accepted where they are not
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_actions_pg_test.go` `TestAnActionIsOfferedExactlyWhenItIsAccepted`

#### Scenario: Undo actions: A buyer can ask for what is left

- **WHEN** a buyer lists a delivered order with a rejected return, one with a refund of a part, one that was given back in full, one whose goods all came back out of a change of mind, one whose goods were all refunded without coming back, one with a claim without goods for a part, one of three units worth 100000 in three open claims of one unit each, one whose goods vouchers paid and whose units are all in open claims, one after its return window, and one on the road
- **THEN** REQUEST_RETURN is offered for the first two and for the one with a claim for a part, and not for the others
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_actions_pg_test.go` `TestABuyerCanAskForWhatIsLeft`

### Requirement: A quote is the decision without the write

`OrderService.QuoteUndo` SHALL answer a new return and a cancel to the buyer, the refund of a claim to the seller and staff with `return.decide`, and a goodwill refund to the seller and staff with `payment.refund`. A new return SHALL be quoted by the same kind, reason, units and amount as it is requested, and the answer SHALL name for each line of the order the units that can still be returned, for a claim without goods the highest amount, which is the same for every reason, and whether a claim without goods blocks a return of goods. The quote SHALL NOT ask for the note or the request key. An ask for a new return that names neither units nor an amount SHALL answer only what is left, also when a return of goods is blocked. It SHALL read the order, its lines, its claims and its undos in one snapshot and pass them to the same functions as the decision. It SHALL write nothing, lock nothing and audit nothing, and SHALL refuse with the reasons of the call that it previews. The voucher part SHALL be 0 for the buyer, and the money 0 when nothing was collected.

#### Scenario: Undo quote: The decision gives what the quote said

- **WHEN** random orders with random claims, rejections, refunds and rulings get a quote of each kind, for a new return of both kinds with every reason that fits, OTHER without its note too, and then the call with the same content
- **THEN** the stored amounts of a claim are those of its quote, and goods, shipping, money, xu, channel and voucher of a decision are those of the quote just before it; a decision right after the request gives at least the quoted goods, and more only when another open return had cut the quote; where the quote was refused the call is refused with the same reason
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_quote_property_test.go` `TestTheDecisionGivesWhatTheQuoteSaid`

#### Scenario: Undo quote: The buyer sees money and xu before asking

- **WHEN** the buyer of a delivered order of 392000 dong and 37000 xu quotes one of three units, then all goods as defective after 20000 were given back, the same out of a change of mind, and then 397000 without goods
- **THEN** the first answers 75290 money and 7106 xu, the second 377000 goods and 32000 shipping, the third 377000 goods and no shipping, and the last fails with `REFUND_AMOUNT_INVALID`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_quote_test.go` `TestTheBuyerSeesMoneyAndXuBeforeAsking`

#### Scenario: Undo quote: A cancel after a goodwill refund names the rest

- **WHEN** 20000 of a paid order of 392000 dong and 37000 xu were given back and its buyer quotes the cancel, and the buyer of an unpaid order does the same
- **THEN** the first answers 373724 money and 35276 xu, and the second 0 money and its xu
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_quote_test.go` `TestACancelAfterAGoodwillRefundNamesTheRest`

#### Scenario: Undo quote: Nobody quotes the order of somebody else

- **WHEN** a stranger, a visitor, a service, the buyer for a goodwill refund, the seller for a new return of goods and one without, and a member without the permission of the case call it
- **THEN** the visitor gets `UNAUTHENTICATED` and the others `PERMISSION_DENIED`, also when the refund would be refused, and the order is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_quote_test.go` `TestNobodyQuotesTheOrderOfSomebodyElse`

#### Scenario: Return lines: The quote names what is left

- **WHEN** an order of three units of one line and one of another has one unit returned, one in an open claim and a rejected claim for the last item, and the buyer quotes without units, once without a reason, once as not received and once as OTHER
- **THEN** the first line has 1 unit left and the second 1, the highest amount is each time the goods that are neither undone nor in the open claim, without the shipping, a return is not blocked, the parts are 0, and nothing is written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_quote_test.go` `TestTheQuoteNamesWhatIsLeft`

#### Scenario: Return lines: The quote says that a return is blocked

- **WHEN** the buyer of the worked order has a pending claim of 100000 without goods and quotes without units and amount, one unit as defective and 297000 without goods, and the same after the claim was rejected
- **THEN** the first answers that a return is blocked and the highest amount 297000, the second fails with `CLAIMED_WITHOUT_GOODS`, the third answers 297000 goods and no shipping; after the rejection no return is blocked, the highest amount is 397000 and the unit gives 82396
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_quote_test.go` `TestTheQuoteSaysThatAReturnIsBlocked`
