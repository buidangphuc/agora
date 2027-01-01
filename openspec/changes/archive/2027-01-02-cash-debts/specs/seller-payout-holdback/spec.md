## MODIFIED Requirements

### Requirement: Proceeds are held until the order can no longer be returned

The withdrawable amount SHALL be `max(0, balance - held)`. `balance` SHALL be the ledger sum. `held` SHALL be, for each order without a stored `OrderReturnsClosed`, the sum of all entries of the seller for that order, never below 0 for one order, and then the sum over the orders, plus the open cash debts of the seller (`cash-debts`). It SHALL NOT depend on the kind of an entry, so a compensation is held like a sale, and the debt of one order SHALL NOT free the held money of another. Payouts and plan fees belong to no order and SHALL NOT count. `RequestPayout` SHALL refuse an amount above the withdrawable amount and write nothing, decided in the transaction and under the seller lock that write the payout. No setting SHALL shorten or switch off the hold. The release of an order SHALL NOT end a cash debt. The release SHALL be stored by order id, also when no credit of the order exists yet, and a repeated event SHALL change nothing.

#### Scenario: Payout hold: An order on its way or in its window adds nothing
- **WHEN** a seller has one paid order, one shipped order and one completed order without `OrderReturnsClosed`, and asks for a payout of 1
- **THEN** it fails with `FAILED_PRECONDITION`, the ledger has no `PAYOUT` entry and the balance is the full sum
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestProceedsAreHeldUntilTheReturnsAreClosed`

#### Scenario: Payout hold: A closed order is payable
- **WHEN** `OrderReturnsClosed` arrives for one of two orders of 300000 and 500000
- **THEN** a payout of the first amount is accepted, and one more of 1 is refused as held
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestOnlyTheClosedOrderIsPayable`

#### Scenario: Payout hold: The release comes before the credit
- **WHEN** `OrderReturnsClosed` of a cash order is handled before its `OrderCompleted`
- **THEN** the share of the platform is withdrawable as soon as it is credited
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/returns_closed_test.go` `TestAReleaseBeforeTheCreditCounts`

#### Scenario: Payout hold: The event comes twice
- **WHEN** the same event is handled twice
- **THEN** one release is stored and the second succeeds
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/returns_closed_test.go` `TestARepeatedReleaseChangesNothing`

#### Scenario: Payout hold: A held sale is held net
- **WHEN** a held sale has a commission and two partial refunds
- **THEN** exactly the rest is held, and older released money stays withdrawable
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestAHeldSaleIsHeldNetOfItsDeductions`

#### Scenario: Payout hold: Payouts at the same time
- **WHEN** 8 payouts of 40000 run at the same time with 100000 withdrawable and 500000 held
- **THEN** exactly 2 succeed
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_ConcurrentPayoutsCannotOverdraw`

#### Scenario: Payout hold: From the sale to the payout
- **WHEN** a buyer pays an order of a new seller, the seller asks for a payout, the order is shipped, completed and its window ends
- **THEN** the first request is refused as held, and a request after the window is accepted
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/payout_hold.feature` `Payout hold: From the sale to the payout`

#### Scenario: Payout hold: Any kind of entry of an open order is held

- **WHEN** a batch of every kind that belongs to an order is written for an order that is not released, and then `OrderReturnsClosed` of it arrives
- **THEN** the whole sum of the order is held before the event and withdrawable after it
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestAnyKindOfEntryOfAnOpenOrderIsHeld`

#### Scenario: Payout hold: The debt of one order frees nothing

- **WHEN** a seller has a held sale of 500000 and another order that stands at -5000
- **THEN** 500000 are held, the balance is 495000 and nothing can be withdrawn
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestTheDebtOfOneOrderFreesNothing`

#### Scenario: Payout hold: A release does not end a cash debt

- **WHEN** a seller has one order of 500000 and an open cash debt of 75290, and `OrderReturnsClosed` of the order arrives
- **THEN** 424710 can be withdrawn and 75290 stays held
- **VERIFIED BY**: `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestAReleaseDoesNotEndACashDebt`
