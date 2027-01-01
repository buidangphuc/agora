# goods-back Specification

## Purpose
Defines how the seller of a decided return says which units can be sold again, and how their stock goes back exactly once.

## Requirements

### Requirement: The seller says what can be sold again

`OrderService.RecordGoodsBack` SHALL let the seller of a decided return of goods say for each of its lines how many units can be sold again, from 0 to the returned units, once and at any time after the decision, whoever decided it. The stock of such a return SHALL wait for that word, and no timer and no ruling SHALL give it. A claim without goods, a goodwill refund and a cancel SHALL NOT ask for it. The same numbers again SHALL change nothing; other numbers SHALL fail with `FAILED_PRECONDITION` and reason `GOODS_BACK_RECORDED`. A return that is not decided or has no goods SHALL fail with `RETURN_STATUS_NOT_ALLOWED`. An open answer SHALL hold back neither the refund, nor the release of the seller's money, nor the deletion of an account.

#### Scenario: Goods back: One of two can be sold again

- **WHEN** the seller of a decided return of two units of one line and one of another says 1 and 0, and says the same again
- **THEN** the stock of the first product rises by 1, that of the second stays, the return reads RETURNED, and `listing` was given one unit once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goods_back_pg_test.go` `TestOneOfTwoCanBeSoldAgain`

#### Scenario: Goods back: None can be sold again

- **WHEN** the seller says 0 for every line
- **THEN** the return reads WRITTEN_OFF, `listing` is not called, and the sweep does not look at it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goods_back_pg_test.go` `TestNoneCanBeSoldAgain`

#### Scenario: Goods back: The word is given once

- **WHEN** two different answers arrive at the same time, and later a third
- **THEN** one is stored, the others fail with `GOODS_BACK_RECORDED`, and the stock has the units of the stored one
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goods_back_pg_test.go` `TestTheWordIsGivenOnce`

#### Scenario: Goods back: A wrong answer is refused

- **WHEN** the seller leaves a line out, names one twice, names one of another return, says 3 of 2 units and a negative number, and answers for a pending, a rejected, a closed claim, one without goods and a goodwill refund in cash
- **THEN** the first five fail with `INVALID_ARGUMENT`, the others with `RETURN_STATUS_NOT_ALLOWED`, and nothing is stored
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goods_back_test.go` `TestAWrongAnswerIsRefused`

#### Scenario: Goods back: Only the seller answers

- **WHEN** a visitor, the buyer, another seller, a member with `return.decide`, a service and the seller whose rights to sell are restricted call it
- **THEN** the visitor gets `UNAUTHENTICATED`, the next four `PERMISSION_DENIED`, and the restricted seller succeeds
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goods_back_test.go` `TestOnlyTheSellerAnswers`

#### Scenario: Goods back: A silent seller holds nothing back

- **WHEN** a completed order has a decided return, booked and without an answer about the stock, and its window ends, and its seller asks to delete the account
- **THEN** `OrderReturnsClosed` is written, the obligations of the seller do not count the return, and its stock state is still WAITING_SELLER
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goods_back_pg_test.go` `TestASilentSellerHoldsNothingBack`

### Requirement: The stock comes back once

`order` SHALL store the answer with the mark OWED in one transaction and call `ListingService.ReturnStock` after it with the id of the undo as key. When `listing` does not take the units, the answer SHALL still succeed, the mark SHALL stay and a sweep of its own SHALL repeat the same call until it succeeds, also while `promotion` is down. A refusal of one return SHALL NOT stop the others. Marks that are older than an hour SHALL raise the alert `StockReturnOwed`. The units of a flash sale SHALL go back to the normal stock, and the hold of the flash sale SHALL NOT change. A cancel SHALL give its reservations back as before.

#### Scenario: Goods back: The stock waits for listing

- **WHEN** `listing` is down when the seller answers, `promotion` stays down, and `listing` comes back
- **THEN** the call of the seller succeeds with OWED, the next sweep returns the units, the state is RETURNED, and the stock rose once
- **VERIFIED BY**: `contexts/ordering/order/internal/order/goods_back_test.go` `TestTheStockWaitsForListing`

#### Scenario: Goods back: A lost answer returns nothing twice

- **WHEN** `listing` took the units and its answer was lost, and the sweep and a second worker repeat the call at the same time
- **THEN** the stock rose once and the state is RETURNED
- **VERIFIED BY**: `contexts/ordering/order/internal/order/goods_back_test.go` `TestALostAnswerReturnsNothingTwice`

#### Scenario: Goods back: One refused return does not stop the others

- **WHEN** `listing` refuses the first of three owed returns for good
- **THEN** the other two are RETURNED, the first stays OWED, its undo id and the code are in the log and no id of a person is, and after an hour the gauge counts it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/goods_back_test.go` `TestOneRefusedReturnDoesNotStopTheOthers`

#### Scenario: Goods back: A flash unit goes to the normal stock

- **WHEN** a unit that was bought in a flash sale is returned and can be sold again
- **THEN** the normal stock rises by 1, and `promotion` is not called
- **VERIFIED BY**: `contexts/ordering/order/internal/order/goods_back_test.go` `TestAFlashUnitGoesToTheNormalStock`

#### Scenario: Goods back: The sweep reads only its index

- **WHEN** the statement of the sweep is explained with a generic plan and 100000 returns that are done
- **THEN** it uses the partial index of owed marks and does not scan the table
- **VERIFIED BY**: `contexts/ordering/order/internal/store/index_plan_pg_test.go` `TestTheStockSweepReadsOnlyItsIndex`
