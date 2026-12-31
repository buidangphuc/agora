## ADDED Requirements

### Requirement: The readers of an undo are tested on what order sends

The tests of `order` SHALL keep one golden file of `UndoDecided` per kind and channel that it writes, and those of `payment` one of `UndoMoneyChanged` per kind of answer, so that a reader is tested on what the other side really sends. The fields and messages that listed refunded and valued returns apart SHALL be gone from `OrderMoney`, their numbers and names reserved.

#### Scenario: One decider contract: The golden undos match what the order writes

- **WHEN** the producer test builds the undo of a paid cancel, an unpaid cancel, a return paid online and a cash return
- **THEN** each equals its golden file, and a field that is missing or changed fails the test
- **VERIFIED BY**: `contexts/ordering/order/internal/events/undo_contract_test.go` `TestTheUndosMatchTheGoldenFilesThatReadersUse`

#### Scenario: Old books: The older lists are gone

- **WHEN** the descriptor test reads `OrderMoney` and `PaymentRefundSource`, and the test looks for the removed names in the apps, the services, the gateway and the e2e suite
- **THEN** `refunded_returns`, `valued_returns`, `RefundedReturn`, `ValuedReturn` and the source LEGACY are gone, the numbers 10, 12 and 4 are reserved, and no code names them
- **VERIFIED BY**: `contracts/platform/order/v1/old_books_contract_test.go` `TestTheOlderListsAreGone`

#### Scenario: Old books: The older tables are gone

- **WHEN** every migration of `payment` runs on an empty database and on one with rows in the older tables
- **THEN** `payment_refunds`, `cod_share_reversals`, `wallet_ledger`, `seller_wallets`, `wallet_transactions` and `payout_requests.ledger_entry_id` do not exist, and the open items of the rules that went are closed
- **VERIFIED BY**: `contexts/payment/payment/internal/store/schema_pg_test.go` `TestTheOlderBooksAreGone`

## MODIFIED Requirements

### Requirement: A claim and its cash travel in two events

`order.proto` SHALL define `ReturnChanged` with the ids, the new and the previous status, the kind, the actor, the reason code and the amounts of a return, and `UndoProgressed` with the ids, the new and the previous cash state, the money and the xu of an undo. Neither SHALL carry typed text. `OrderReturnsClosed` SHALL say whether all goods of the order were undone. `OrderReturn` SHALL carry its kind.

#### Scenario: One decider contract: The new events have fixed names and numbers

- **WHEN** the descriptor test reads `ReturnChanged`, `UndoProgressed`, `ReturnKind`, field 4 of `OrderReturnsClosed` and field 18 of `OrderReturn`
- **THEN** each has the name, number and type of the design of change `one-decider-contract`
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheClaimEventsHaveFixedNamesAndNumbers`

#### Scenario: One decider contract: The new events do not carry typed text

- **WHEN** the descriptor test looks for a field for a note, a reason in words, an address or a phone number in both events
- **THEN** there is none, and every set of values is an enum
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheNewEventsCarryNoTypedText`

#### Scenario: One decider contract: No number of another branch is taken

- **WHEN** `buf breaking` compares the contract with `main`, and the descriptor test reads `CancelReason`, `UndoActor`, `Order` and `OrderShipped`
- **THEN** nothing earlier is changed or missing, and the values 9 to 12 of `CancelReason`, the value 7 of `UndoActor`, field 34 of `Order` and the fields 7 to 14 of `OrderShipped` are free or hold the names of logistics
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheNumbersOfLogisticsStayFree`

## REMOVED Requirements

### Requirement: The readers of an undo have something to check against

**Reason**: what it says changes, and some of its cases can no longer arise: "One decider contract: A refunded return names its undo".

**Migration**: requirement "The readers of an undo are tested on what order sends" of this capability.
