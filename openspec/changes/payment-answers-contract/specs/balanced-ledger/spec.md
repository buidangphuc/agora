## ADDED Requirements

### Requirement: Every batch of the ledger sums to zero

`payment` SHALL keep its books in batches. A batch SHALL have a kind, a seller, the thing that it is about and one entry for each account that it touches; the accounts are SELLER with the seller as its owner, and BUYER_MONEY, BANK, COMMISSION, XU_COST, VOUCHER_COST, FEE and COMPENSATION of Agora without an owner. Above 0 means that the account gains or is owed. The entries of a batch SHALL sum to 0. An entry of 0 SHALL NOT be written, and a batch without entries SHALL NOT be written. One function SHALL write batches and SHALL refuse any other sum, and the database SHALL refuse a commit that leaves a batch with another sum. An entry SHALL never be changed or deleted by the service.

#### Scenario: Balanced ledger: The worked order in batches

- **WHEN** the batches are built for the order of 392000 dong and 37000 xu with a platform voucher of 50000 and a commission of 22350, for a return of 82396, a goodwill refund of 20000 and the return of the rest
- **THEN** the sale gives SELLER +456650, COMMISSION +22350, VOUCHER_COST -50000, XU_COST -37000 and BUYER_MONEY -392000, the undos give SELLER -88135, -21393 and -347122, each batch sums to 0, and so does each account over the four
- **VERIFIED BY**: `contexts/payment/payment/internal/books/books_test.go` `TestTheWorkedOrderInBatches`

#### Scenario: Balanced ledger: Any order ends at zero

- **WHEN** a random order, also one whose vouchers paid all goods or everything, is undone by random undos and a cancel that the seller bears, and their batches are built in a random order
- **THEN** every batch sums to 0, no undo gives the seller money, and every account of the order sums to 0
- **VERIFIED BY**: `contexts/payment/payment/internal/books/books_property_test.go` `TestAnyOrderThatIsUndoneEndsAtZero`

#### Scenario: Balanced ledger: The database refuses a batch that does not balance

- **WHEN** two entries of +100 and -99 are inserted in one transaction, or one entry of a stored batch is deleted by hand, and the transaction commits
- **THEN** the commit fails with a check violation of `ledger_entries_balance_check` and the balance of the seller is unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/books/write_pg_test.go` `TestTheDatabaseRefusesAnUnbalancedBatch`

#### Scenario: Balanced ledger: Rows that cannot be are refused

- **WHEN** an entry of 0, an entry of the account SELLER without an owner or of COMMISSION with one, an unknown account or kind, a sale without an order and a payout with one are inserted directly
- **THEN** each insert fails with a check violation
- **VERIFIED BY**: `contexts/payment/payment/internal/store/schema_pg_test.go` `TestTheBooksRefuseRowsThatCannotBe`

#### Scenario: Balanced ledger: One place writes

- **WHEN** the test reads the Go sources of `payment`
- **THEN** both tables are inserted into by the package `books` only, and nothing updates or deletes their rows
- **VERIFIED BY**: `contexts/payment/payment/internal/store/ledger_writers_test.go` `TestOnlyBooksWritesTheLedger`

### Requirement: A batch is written once under a natural key

The key of a batch SHALL follow from what it is about: `sale:<order_id>`, `undo:<undo_id>`, `<undo_id>:compensation`, `<undo_id>:compensation-cash`, `<undo_id>:compensation-back`, `payout:<payout_id>`, `payout:<payout_id>:back` and `fee:subscription:<reference>`. Writing a batch whose key is stored with the same content SHALL change nothing and say so; the same key with another seller, order or entries SHALL fail and write nothing. No two different things SHALL share a key, whatever characters a refund id has.

#### Scenario: Balanced ledger: A repeat writes nothing

- **WHEN** one batch is written twice, and eight times at once
- **THEN** one batch with its entries exists, and exactly one call says that it wrote it
- **VERIFIED BY**: `contexts/payment/payment/internal/books/write_pg_test.go` `TestABatchIsWrittenOnce`

#### Scenario: Balanced ledger: A used key with other content is refused

- **WHEN** a batch comes with a stored key and another amount, another seller or one entry more
- **THEN** the call fails with the conflict error and the stored batch is unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/books/write_pg_test.go` `TestAUsedKeyWithOtherContentIsRefused`

#### Scenario: Balanced ledger: A refund id cannot take the key of another batch

- **WHEN** the keys of all batches of the undos `rpc:X`, `rpc:X:compensation` and `rpc:X:compensation-cash` and of a payout and a fee with the same words are built
- **THEN** all keys are different
- **VERIFIED BY**: `contexts/payment/payment/internal/books/books_test.go` `TestNoTwoBatchesShareAKey`
