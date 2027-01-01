# order-statement Specification

## Purpose
The statement of an order for its seller and for staff with `payment.view`: every line of the wallet that the order caused, their totals, the commission rate, the release, and for a cash order the cash beside the lines. It reads and never writes, adds up to the wallet, and tells a stranger nothing.

## Requirements

### Requirement: A statement shows every line of an order

`GetOrderStatement` SHALL answer every line that one seller has in his wallet from the batches of an order, oldest first, with the same id, type, amount, status, reference, batch and time as `ListLedgerEntries`. It SHALL answer one total for each type that occurs, in the order of the first line, and a net that is the sum of the lines and of the SELLER entries of the order that he owns. It SHALL answer the commission rate of his sale and the part of it that was paid with xu, both 0 without a sale. An entry of his batches that has no line SHALL fail the call and SHALL NOT be left out. The statement SHALL come from one snapshot of the books, and reading it SHALL write nothing.

#### Scenario: Order statement: The worked order with a return

- **WHEN** the seller reads the statement of the order of 392000 dong and 37000 xu with a voucher of 50000 and a commission of 22350 at 500 basis points, after a return of 82396
- **THEN** it has ORDER_SETTLEMENT +479000, COMMISSION -22350, REFUND_DEDUCTION -75290, COMMISSION_REVERSAL +4638, PLATFORM_VOUCHER_CLAWBACK -10377 and XU_CLAWBACK -7106 in this order, a total for each, a net of 368515, a rate of 500 and 37000 paid with xu
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestTheStatementOfTheWorkedOrder`, `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestTheSellerReadsTheStatement`

#### Scenario: Order statement: Corrections and compensations are lines too

- **WHEN** an order has a goodwill refund that Agora bears, a later undo that takes the compensation back, and a correction of -1000
- **THEN** the statement has both COMPENSATION lines with one total of 0, and an ADJUSTMENT line of -1000 that counts in the net
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestEveryKindOfAnOrderIsInItsStatement`

#### Scenario: Order statement: Statement and wallet agree for any order

- **WHEN** random orders, online and cash, are credited, undone and compensated in both stores, and each statement is compared with the lines of the wallet
- **THEN** the lines of the order are the same in both, the net equals the SELLER entries of the order that the seller owns, the totals add up to the net, and both stores give the same statement
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_pg_test.go` `TestTheStatementAgreesWithTheWallet`

#### Scenario: Order statement: An account without a line fails

- **WHEN** an order has a batch of a kind and account that the table of lines does not name
- **THEN** no statement is given, the seller gets `INTERNAL` with a fixed text that holds neither the order id nor the batch id, and the log of `payment` names the batch and the account
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestAnAccountWithoutALineFailsTheStatement`, `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestAFaultyStatementSaysNothingOfTheOrder`

#### Scenario: Order statement: Reading writes nothing

- **WHEN** the seller and staff read the statement of an order with a return ten times each
- **THEN** every answer is the same, and balance, lines, batches and outbox rows are those from before
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_pg_test.go` `TestReadingAStatementWritesNothing`

#### Scenario: Order statement: One order is found by its indexes

- **WHEN** the reads of a statement are explained with a generic plan on 50000 orders
- **THEN** the plans use `ledger_batches_order_idx` and `payment_undos_order_idx` and scan none of the tables as a whole
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_pg_test.go` `TestTheStatementReadsOnlyItsOrder`

### Requirement: A statement is of one seller

An order can have batches of more than one seller, when its sale was booked for the wrong one and both were corrected. A statement SHALL be of one seller, and amounts of two SHALL never be added up. Lines, totals, net, commission rate, xu and cash SHALL come only from rows that name this seller. A seller SHALL read his own statement. Staff who have no row of their own in the order SHALL read that of the seller of the cash sale, else of the release, else of the first batch, else of the first undo. Staff SHALL be given the ids of the other sellers who have batches of the order, and a seller without `payment.view` SHALL NOT be told that there are any.

#### Scenario: Order statement: A sale for the wrong seller and its two corrections

- **WHEN** the sale of an order of B, 500000 with a commission of 25000, was booked for A, the order is released for B, B is corrected by +475000 and then A by -475000, and A, B and a member with `payment.view` read the statement before and after the corrections
- **THEN** before them A has a net of 475000 and B no line and a net of 0; after them A has ORDER_SETTLEMENT +500000, COMMISSION -25000, ADJUSTMENT -475000 and a net of 0, and B has only ADJUSTMENT +475000, which is his net; staff read that of B with A as the other seller each time, and neither A nor B is told of the other
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestTwoSellersOfOneOrderReadTheirOwnStatements`, `contexts/payment/payment/internal/store/order_statement_pg_test.go` `TestTheStatementOfEachSellerAgreesWithHisWallet`

#### Scenario: Order statement: Which seller staff read

- **WHEN** the cash sale, the release, the first batch and the first undo of an order name four sellers, and these rows are taken away one after the other in this order
- **THEN** staff read the statement of the seller of the cash sale, of the release, of the first batch and of the first undo in turn, and NOT_FOUND when no row is left
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestWhichSellerStaffRead`

#### Scenario: Order statement: Staff who sell read their own

- **WHEN** a member with `payment.view` has a batch of an order whose release names another seller with a batch
- **THEN** the statement is that of the member, and it names the other seller
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestStaffWhoSellReadTheirOwnStatement`

#### Scenario: Order statement: A fault of one seller fails only his statement

- **WHEN** an order has a batch of A without a fault and a batch of B with an account that has no line, and A and B read the statement
- **THEN** the call of B fails with `INTERNAL`, and A reads his lines and his net
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestAFaultOfOneSellerFailsOnlyHisStatement`

### Requirement: A cash order has a statement

For a completed cash order the statement of its seller SHALL say what the seller received in cash, and what he gave back in cash by undos that are booked and whose cash is known to be done. Both SHALL stand outside the lines, the totals and the net, because this money was never in the wallet. Xu and platform voucher of a cash order SHALL be lines. An order with nothing in the books and no completed cash sale, such as an unpaid cancel, SHALL answer no lines and no cash.

#### Scenario: Order statement: A cash order without xu and voucher

- **WHEN** a cash order of 300000 without xu and voucher is completed and a return of 100000 is booked, and later its cash is done
- **THEN** the statement has no line and a net of 0, 300000 received, and 0 given back at first and 100000 in the end
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_pg_test.go` `TestTheCashOfAnOrderStandsBesideItsLines`

#### Scenario: Order statement: Cash that nobody gave back is not counted

- **WHEN** staff close the cash claim of one return of a cash order, the seller still owes the cash of a second, and a third undo was refused by `payment`
- **THEN** the statement says that 0 was given back
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_pg_test.go` `TestOnlyCashThatIsDoneWasGivenBack`

#### Scenario: Order statement: A cash order with xu and voucher

- **WHEN** a cash order with 7106 xu and a voucher of 10377 is completed
- **THEN** the statement has one COD_PLATFORM_SHARE line of +17483, which is the net, 7106 paid with xu, and the cash beside it
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestACashOrderWithXuAndVoucherHasLinesAndCash`

#### Scenario: Order statement: Orders without a sale

- **WHEN** a cash parcel with goods of 300000 was lost by Agora, and another order was cancelled before it was paid
- **THEN** the first has one COMPENSATION line of +300000 and no cash, and the second has no line, a net of 0 and no cash
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestOrdersWithoutASaleHaveAStatement`

### Requirement: A statement says whether the order is released

The statement SHALL carry the time from which the order can no longer be returned, and none before. A second release of the same order SHALL NOT change the time. The statement SHALL NOT carry an amount of held money.

#### Scenario: Order statement: The release shows

- **WHEN** the statement of a credited order is read before its release, after it and after a second release with a later time, and that of an order whose release came before its credit
- **THEN** the first is without a time, the second and the third have the time of the first release and the same lines, and the last order has its time before and after the credit
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_pg_test.go` `TestTheStatementSaysWhenTheOrderWasReleased`

### Requirement: Only the seller and staff for payments read a statement

`GetOrderStatement` SHALL answer a user who is named as the seller by a batch, the cash sale, the release or an undo of the order, and a user with `payment.view`. Everybody else, also the buyer of the order, staff with `wallet.view` alone and a service, SHALL get NOT_FOUND with the same text as for an order that `payment` has nothing about. A visitor SHALL get `UNAUTHENTICATED`, and an empty order id `INVALID_ARGUMENT`. The caller SHALL be checked before the lines are built, so that a fault in the books of an order tells a stranger nothing. The seller SHALL be read from the tables of `payment`, and `order` SHALL NOT be asked. No error SHALL repeat the order id or a value of a row.

#### Scenario: Order statement: Who reads it

- **WHEN** the seller, a member with `payment.view`, the buyer, another seller, a member with `wallet.view` alone, a service with `payment:write` and a visitor ask for the same order, and the seller asks without an order id
- **THEN** the first two get the statement, the next four get NOT_FOUND, the visitor gets `UNAUTHENTICATED` and the last call `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestWhoReadsAStatement`

#### Scenario: Order statement: A stranger learns nothing

- **WHEN** another seller asks for a credited order, for an order that is paid and not credited yet, for an order with a batch that has no line, and for an id that does not exist
- **THEN** the four answers have the same code and the same text
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestAStrangerCannotTellAnOrderFromNone`

#### Scenario: Order statement: A refused undo opens nothing of another seller

- **WHEN** an undo that names seller B is refused for the credited order of seller A, and both ask for the statement
- **THEN** A reads the lines of the sale, and B reads a statement of his own without a line, with a net of 0 and without a word of A
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestARefusedUndoOfAnotherSellerOpensNothing`
