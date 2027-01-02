# seller-money-contract Specification

## Purpose
The names, numbers and texts that payouts, corrections, debts, the order statement and loose money share across services and apps: states and reasons of a payout, the five calls, the three events of `payment.events`, the notice codes 150 to 158 and 160 to 163, and the tables that `payment` keeps for them. It keeps bank details and typed text out of events and notices.

## Requirements

### Requirement: The states and reasons of a payout are enums

`payment.proto` SHALL define the payout status FAILED, the outcomes APPROVED and FAILED, `PayoutFailure` and `PayoutRejectReason`, and `PayoutRequest` SHALL carry the transfer code that `payment` gives an approved payout, both reasons, the times of approval and transfer, whether the account is erased and whether the money is unclaimed, and `PayoutQueueRow` whether an approved payout is still covered, with the names and numbers of the design of change `seller-money-contract`. In messages and enums that existed before, every addition SHALL have a number of 20 or more, except those of step M7.

#### Scenario: Seller money contract: Payouts have fixed names and numbers

- **WHEN** the descriptor test reads `PayoutStatus`, `PayoutOutcome`, `PayoutFailure`, `PayoutRejectReason`, `PayoutRequest`, `ResolvePayoutRequest`, `ListPayoutsRequest` and `PayoutQueueRow`
- **THEN** each addition has the name, number and type of the design, and an earlier one that changed or is missing fails the test
- **VERIFIED BY**: `contracts/platform/payment/v1/seller_money_contract_test.go` `TestThePayoutStatesHaveFixedNamesAndNumbers`, `contracts/platform/payment/v1/payout_queue_contract_test.go` `TestPayoutQueueMessages`

#### Scenario: Seller money contract: The rules of a decision are documented

- **WHEN** the comments of `ResolvePayout` and `ListPayouts` are read
- **THEN** they name `payout.decide` and no service scope, the outcome that each status allows, the facts that each outcome needs, that the transfer code is made at the approval and sent by nobody, the refusals `PAYOUT_STATE_CHANGED` and `PAYOUT_MONEY_IS_BACK`, `PERMISSION_DENIED` for the payout of the caller, and that the full account number is given for PENDING and PROCESSING only
- **VERIFIED BY**: `contracts/platform/payment/v1/payout_queue_contract_test.go` `TestPayoutQueueRulesAreDocumented`

### Requirement: Corrections, debts and the statement have their own calls

`PaymentService` SHALL have `CreateAdjustment`, `ListAdjustments`, `ListReconciliationItems`, `ListSellerDebts` and `GetOrderStatement` with the messages of the design. A correction SHALL have no typed note and no bank reference, and its request SHALL carry the wallet balance that the page showed, as a field that tells 0 from a missing value. The comment of each call SHALL name who may call it: `wallet.adjust` for the first three, `wallet.view` for the fourth, and a seller who has something of the order in the books or `payment.view` for the fifth, which is always the statement of one seller and answers NOT_FOUND to everybody else. Every amount SHALL be an int64 of whole dong. The answer of a correction, a repeated one included, SHALL name the items that it settled, and `ORDER_ZERO` SHALL never be one of them. A call that no change has built yet SHALL answer `UNIMPLEMENTED` and SHALL NOT be routed by `gateway`.

#### Scenario: Seller money contract: The five calls have fixed shapes

- **WHEN** the descriptor test reads the five calls, their messages, `AdjustmentReason`, `SellerDebtCause`, `ReconciliationRule` and the additions to `WalletEntry` and `GetWalletBalanceResponse`
- **THEN** each has the name, number and type of the design, the target of a correction is a choice of one, no message of a correction has a note or a bank reference, the expected balance has presence, and field 4 of `GetWalletBalanceResponse` is free or holds the name of step M7
- **VERIFIED BY**: `contracts/platform/payment/v1/seller_money_contract_test.go` `TestTheCallsOfTheSellersMoneyHaveFixedShapes`, `contracts/platform/identity/v1/trust_legal_compat_test.go` `TestTrustLegal_GetPayoutObligationsExistsWithFixedMessages`

#### Scenario: Seller money contract: Who may call is documented

- **WHEN** the comments of the five calls are read
- **THEN** they name the permissions above, that only named items are settled and never `ORDER_ZERO`, which is refused while another item of its order is open, that a correction is refused with `ADJUSTMENT_BALANCE_CHANGED` when the balance is not the expected one, that the other sellers of an order are named to staff only, `PERMISSION_DENIED` for the wallet of the caller in `CreateAdjustment`, and NOT_FOUND for a stranger and for the buyer in `GetOrderStatement`
- **VERIFIED BY**: `contracts/platform/payment/v1/seller_money_contract_test.go` `TestWhoMayCallIsDocumented`

#### Scenario: Seller money contract: A rule that staff name is one that the night compares

- **WHEN** the words of `ReconciliationRule` are compared with the rules of the nightly comparison of `payment`
- **THEN** each word is the name of a rule, and a name that no rule has fails the test
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/rules_contract_test.go` `TestEveryRuleOfTheContractExists`

### Requirement: The events of the seller's money name one reader and nobody else

`payment.proto` SHALL define `PayoutChanged`, `SellerBalanceChanged` and `UnmatchedMoneyChanged` for the topic `payment.events`. The only id of a person in them SHALL be `seller_id` in the first two and `buyer_id` in the third. Their other strings SHALL be ids of a payout, an order, a debt, an adjustment or a receipt. They SHALL NOT have a bank code, an account number, a name, a transfer code, a bank reference or the person who decided.

#### Scenario: Seller money contract: The events carry no bank detail

- **WHEN** the descriptor test walks the fields of the three events
- **THEN** the strings are exactly those that the design lists, every reason and state is an enum, and a string field that is not in the list fails the test
- **VERIFIED BY**: `contracts/platform/payment/v1/seller_money_contract_test.go` `TestTheEventsNameOneReaderAndNoBankDetail`

#### Scenario: Seller money contract: The events match what notification reads

- **WHEN** the producer test builds a payout that was approved, paid, failed and rejected, a released order, a debt that opened and one that closed, a correction, and loose money that goes back and that arrived
- **THEN** each equals its golden file, which the consumer test of `notification` reads, and its event id follows from the fact and its version
- **VERIFIED BY**: `contexts/payment/payment/internal/events/seller_money_test.go` `TestTheEventsOfTheSellersMoneyMatchTheGoldenFiles`

#### Scenario: Seller money contract: An erased reader gets no event

- **WHEN** a payout of an erased seller changes, his debt opens, and loose money of an erased buyer moves, 30 days after the erasure
- **THEN** the changes are stored, no event is written for any of them, and the same changes of two other people write one event each
- **VERIFIED BY**: `contexts/payment/payment/internal/store/seller_money_pg_test.go` `TestAnErasedReaderGetsNoEvent`

### Requirement: The notices of the seller's money have their own codes

`notification.proto` SHALL have the codes 150 to 158 and 160 to 163 and the parameters 30 to 34 of the design, all enums, with a comment at each code that names its parameters. The numbers 159 and 164 to 179 and the parameters 35 to 39 SHALL stay free for this step. No parameter that these comments name SHALL hold typed text, a transfer code, a bank reference or an account.

#### Scenario: Seller money contract: The codes and parameters have fixed numbers

- **WHEN** the descriptor test reads the codes from 150 on and the parameters from 30 on
- **THEN** each has the name, number and type of the design, and a code outside the blocks of the steps fails the test
- **VERIFIED BY**: `contracts/platform/notification/v1/seller_money_notice_contract_test.go` `TestTheNoticesOfTheSellersMoneyHaveFixedNamesAndNumbers`, `contracts/platform/notification/v1/money_notice_contract_test.go` `TestTheMoneyNoticesHaveFixedNamesAndNumbers`

#### Scenario: Seller money contract: A notice carries no typed text

- **WHEN** the descriptor test walks the parameters that the comments of these codes name
- **THEN** each is the id of an order, a number or an enum
- **VERIFIED BY**: `contracts/platform/notification/v1/seller_money_notice_contract_test.go` `TestANoticeOfTheSellersMoneyCarriesNoTypedText`

### Requirement: Correcting a wallet is a permission and an audit action of its own

The catalogue of staff permissions SHALL hold `wallet.adjust` in the area `finance`, sensitive, not for the owner only, with the view `wallet.view`. The audit catalogue SHALL hold `payment.wallet_adjust`. A group SHALL NOT hold `wallet.adjust` without `wallet.view`, and no group SHALL get it by a migration.

#### Scenario: Seller money contract: The permission stands in every list

- **WHEN** the shared file is compared with the code of the services and the labels of the admin app
- **THEN** all hold `wallet.adjust` with the same area, flag and view, and a list without it fails the test
- **VERIFIED BY**: `packages/go/pkg/staffperm/catalogue_test.go` `TestCatalogueEqualsTheContractFile`, `apps/admin/src/domain/staffPermissions.contract.test.ts` `the labels cover the contract file`

#### Scenario: Seller money contract: The audit action stands in every list

- **WHEN** the comment of `WriteAuditEventRequest`, the shared list and the constants are compared
- **THEN** all hold `payment.wallet_adjust`, and the header states the number of actions of the list
- **VERIFIED BY**: `contracts/gaps_contract_docs_test.go` `TestAuditCatalogueListsThePayoutResolve`, `packages/go/pkg/auditx/catalogue_test.go` `TestTheCatalogueIsTheSharedList`

### Requirement: The words of the seller's money are one table

`packages/web/contract` SHALL hold the words of the design, in Vietnamese and English, for every value of `PayoutStatus`, `PayoutFailure`, `PayoutRejectReason`, `SellerDebtCause`, `AdjustmentReason`, `ReconciliationRule` and for the reasons of loose money as the buyer reads them. A value without a text SHALL NOT compile. A payout that is approved SHALL read as a transfer to come, and only one whose transfer was recorded as transferred. A payout that is not covered SHALL read as money that was refunded or is on hold. No text SHALL say that a transfer of a seller paid a debt, that released money can be withdrawn, that an order is unpaid because a payment had a wrong amount, or that a debt is gone because a part of it was written off.

#### Scenario: Seller money contract: Every value and every notice has a text

- **WHEN** the codes 150 to 158 and 160 to 163 are written with all parameters, without each required one, and without each optional one
- **THEN** the first hold the values, the second read as an unknown notice, the third are whole sentences without the phrase, and none shows a placeholder
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `writes every code with its parameters in %s`, `packages/web/contract/src/views/notifications.test.ts` `leaves out an optional phrase in %s`, `packages/web/contract/src/views/labels.test.ts` `has a text for every value of the contract and no other`

#### Scenario: Seller money contract: Nobody reads too early that a payout was transferred

- **WHEN** the test searches the texts of every payout status and of the codes 150 to 158 for the words of a transfer that took place
- **THEN** only COMPLETED and code 151 have them, 150 says that Agora will transfer, and 154 does not say that the money can be withdrawn
- **VERIFIED BY**: `packages/web/contract/src/views/seller-money.test.ts` `says that a payout was transferred only when it was`

#### Scenario: Seller money contract: A wrong amount says nothing about the order

- **WHEN** notice 160 is written for the reason WRONG_AMOUNT, with and without an order
- **THEN** both say that the amount is not the one to pay, neither says whether the order is paid, and the one without an order is a whole sentence
- **VERIFIED BY**: `packages/web/contract/src/views/seller-money.test.ts` `says nothing about the order after a wrong amount`

#### Scenario: Seller money contract: A part of a debt that is written off does not end it

- **WHEN** notice 157 is written for a write-off of 5000 while 15000 are still owed and for a transfer of 5000 from a seller without a debt, and notice 156 for a correction that closed the debt
- **THEN** the first names 5000 and a write-off and does not say that the debt is gone, the second says what the transfer was meant for and not that a debt was paid, and only the last says that the wallet is no longer below zero
- **VERIFIED BY**: `packages/web/contract/src/views/seller-money.test.ts` `does not say that a debt is gone after a partial write-off`

### Requirement: A debt opens and closes once for a whole transaction

`payment` SHALL compare the sum of the SELLER entries of a seller with his open row in `seller_debts` once, at the end of a transaction that wrote an entry of him and under his lock. A sum below 0 without a row SHALL open one, with the last batch of the transaction that took money from him as its cause, or, when none took, the newest stored batch that did; a sum below 0 with a row SHALL raise the peak when the debt is larger; a sum of 0 or more SHALL close the row. A seller SHALL have at most one open row. The amount of a debt SHALL always be read from the ledger, and the times of a debt from the clock of the database after the lock. The late credit of a released order SHALL tell its release in the same place, and no other batch SHALL. A correction SHALL write exactly one event, the one about the debt when it opened or closed one.

#### Scenario: Seller money contract: The table of a debt

- **WHEN** the rule runs for a balance of 100, 0, -100 and -250, each with no open row and with one whose peak is 200, for an undo and for a correction
- **THEN** rows and events are those of the table of the design, and the peak ends at 250 and never falls
- **VERIFIED BY**: `contexts/payment/payment/internal/store/seller_debt_test.go` `TestTheTableOfADebt`

#### Scenario: Seller money contract: A debt that nobody had noted gets its row

- **WHEN** a seller stands at -5000 without an open row, and then a sale of 3000, a payout of 3000 that comes back, or a correction of +3000 is booked, and in another case `OpenDebtRow` runs for a repayment
- **THEN** each of the first three commits and opens one row with a peak of 2000 and the newest batch that took from him as its cause, with one event, and the last opens a row with a peak of 5000 and no event
- **VERIFIED BY**: `contexts/payment/payment/internal/store/seller_debt_pg_test.go` `TestADebtThatNobodyNotedGetsItsRow`

#### Scenario: Seller money contract: A writer that waited closes the debt after it was opened

- **WHEN** a credit starts, waits for the seller lock while another transaction opens a debt, and then covers it
- **THEN** it commits, and the debt closes at a time that is not before its opening
- **VERIFIED BY**: `contexts/payment/payment/internal/store/seller_debt_pg_test.go` `TestAWriterThatWaitedClosesTheDebtInOrder`

#### Scenario: Seller money contract: Only the late credit tells a release again

- **WHEN** an order is released before its sale is credited, and later a compensation and a correction of +1000 of this order are booked
- **THEN** the credit writes ORDER_RELEASED once, the correction writes CORRECTED only, and the compensation writes nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/store/seller_debt_pg_test.go` `TestOnlyTheLateCreditTellsTheRelease`

#### Scenario: Seller money contract: The in-memory books keep what the tables keep

- **WHEN** an order is released twice with two times in memory, and a run that opened a debt and recorded an event is restored
- **THEN** seller and time are those of the first release, and the debt and the event are gone
- **VERIFIED BY**: `contexts/payment/payment/internal/store/fake/seller_money_test.go` `TestTheTwinKeepsTheFirstRelease`, `contexts/payment/payment/internal/store/fake/seller_money_test.go` `TestTheTwinForgetsAFailedRun`

#### Scenario: Seller money contract: A minus and a plus in one transaction open nothing

- **WHEN** one transaction writes an undo of -88135 and its compensation of +88135 for a seller with a balance of 0
- **THEN** no row and no event is written
- **VERIFIED BY**: `contexts/payment/payment/internal/store/seller_debt_pg_test.go` `TestABalancedTransactionOpensNoDebt`

#### Scenario: Seller money contract: One open row however many writers

- **WHEN** eight transactions take 1000 each from a seller with a balance of 0 at the same time
- **THEN** one row is open with a peak of 8000, and one event says that the debt opened
- **VERIFIED BY**: `contexts/payment/payment/internal/store/seller_debt_pg_test.go` `TestOneDebtIsOpenPerSeller`

#### Scenario: Seller money contract: Rows that cannot be are refused

- **WHEN** a second open debt of a seller, a correction of 0, one with two targets or none, a write-off without a debt, a repayment with a target, one of -100, a second correction of one batch, and a correction whose two persons are the same are inserted directly, and then a repayment with and one without an open debt
- **THEN** each of the first inserts fails with a violation of its constraint, and both repayments are stored
- **VERIFIED BY**: `contexts/payment/payment/internal/store/schema_pg_test.go` `TestTheTablesOfTheSellersMoneyRefuseRowsThatCannotBe`

#### Scenario: Seller money contract: Debts from before get a row

- **WHEN** the migration runs on a database with one seller at -5000 and one at +5000
- **THEN** the first has one open row with a peak of 5000 and his last batch below 0 as its cause, and the second has none
- **VERIFIED BY**: `contexts/payment/payment/internal/store/schema_pg_test.go` `TestTheMigrationOpensTheDebtsFromBefore`

### Requirement: The older ways of the seller's money are gone

`PaymentService` SHALL NOT have `GetOrderSettlement` or its two messages. `PayoutRequest` SHALL reserve number and name of `resolution_reason` (9), `ResolvePayoutRequest` those of `reason` (3) and `PayoutQueueRow` those of `can_complete` (3). No code of the services, the gateway, the apps, `e2e` or the seed SHALL name what is gone, and the admin app SHALL have no text for the refusal `PAYOUT_NOT_PENDING`. The list of typed texts that stand in a field named like a fixed set SHALL have no entry for a payout.

#### Scenario: Seller money contract: What is gone stays reserved

- **WHEN** the descriptor test reads `PaymentService`, `PayoutRequest`, `ResolvePayoutRequest` and `PayoutQueueRow`
- **THEN** the call, its messages and the three fields are missing, and each number and name of a field is reserved
- **VERIFIED BY**: `contracts/platform/payment/v1/older_seller_money_contract_test.go` `TestTheOlderWaysOfTheSellersMoneyAreGone`

#### Scenario: Seller money contract: A leftover caller fails the test

- **WHEN** the same test searches `apps`, `contexts`, `edge`, `packages`, `e2e` and `tools/seed` for the call, the accessors and JSON names of the fields that no other message has, and `PAYOUT_NOT_PENDING`
- **THEN** it finds none outside migrations, test data and generated code, and a file that names one fails the test with its path
- **VERIFIED BY**: `contracts/platform/payment/v1/older_seller_money_contract_test.go` `TestTheOlderWaysOfTheSellersMoneyAreGone`

#### Scenario: Seller money contract: No typed reason of a payout is excused

- **WHEN** the test of fixed sets walks every string field of the contract
- **THEN** it passes without an entry for `PayoutRequest` and `ResolvePayoutRequest`, and a new field `reason` of type string in one of them is refused
- **VERIFIED BY**: `contracts/fixed_sets_contract_test.go` `TestAFixedSetDoesNotTravelAsText`
