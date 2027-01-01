# dispute-contract Specification

## Purpose
The shared contract of disputes: the calls that hold money for a dispute, the event that announces each change, the held amount in the wallet answer and the audit action that closes a hold.

## Requirements

### Requirement: Money is held for a dispute by name

`OrderService` SHALL define `OpenDisputeHold`, which names the return, the order, the dispute and the buyer and answers the seller, the most that a ruling can award and whether only all of it can be awarded, and `CloseDisputeHold`, which names a return and a note. Neither request SHALL carry an amount. The comment of `OpenDisputeHold` SHALL say that it is internal, name its scope `order.dispute_hold`, and say when it takes over a hold and with which reasons it refuses. The comment of `CloseDisputeHold` SHALL name the permission `dispute.decide`, the audit action, the 24 hours and the reason of a refusal.

#### Scenario: Dispute contract: The two calls have fixed names and numbers

- **WHEN** the descriptor test reads both RPCs with their requests and responses
- **THEN** every field has the name, number and type of the design, no request has an integer field, and the comments name the callers and the reasons DISPUTE_OPEN, DISPUTE_NOT_ALLOWED and DISPUTE_HOLD_NOT_CLOSABLE
- **VERIFIED BY**: `contracts/platform/order/v1/dispute_hold_contract_test.go` `TestTheHoldOfADisputeHasFixedNamesAndNumbers`

#### Scenario: Dispute contract: Nobody reaches the hold through the gateway

- **WHEN** an anonymous caller, a buyer and a member of staff with every permission call `OpenDisputeHold` at the gateway
- **THEN** each gets 404 or 501, and the call does not reach `order`
- **VERIFIED BY**: `edge/gateway/internal/edge/rpc_classification_test.go` `TestEveryContractRPCIsEitherRoutedOrInternal`

### Requirement: Every change of a dispute is announced by one event

`events.proto` SHALL define `DisputeChanged` with the ids of the dispute, the order and the return, the status and the one before, the ruling, the awarded value, whether that is all that could be awarded, a version, the user who resolved it and the time. Its comment SHALL state the topic `engagement.events`, key = order id, the event id `dispute-changed:<dispute_id>:<version>`, the envelope type, that a new note alone is no change, and that it has no free text. Neither the message nor its envelope SHALL carry the buyer or the seller, so the envelope SHALL have no principal.

#### Scenario: Dispute contract: The event has fixed names and numbers

- **WHEN** the descriptor test reads `DisputeChanged` and its comment
- **THEN** it has exactly the eleven fields of the design, its strings are ids only, and the comment names topic, key, event id and type
- **VERIFIED BY**: `contracts/platform/engagement/v1/dispute_changed_contract_test.go` `TestDisputeChangedHasFixedNamesAndNumbers`

#### Scenario: Dispute contract: The event does not name the parties

- **WHEN** the descriptor test looks for a claimant, a defendant, a buyer, a seller, a reason, a note or a resolution in `DisputeChanged`
- **THEN** there is none
- **VERIFIED BY**: `contracts/platform/engagement/v1/dispute_changed_contract_test.go` `TestDisputeChangedNamesNoPartyAndNoText`

### Requirement: The wallet tells what waits for a ruling

`GetWalletBalanceResponse` SHALL carry `held_for_rulings` as field 4. Its comment SHALL say that it is the part of `held` that waits for cash which a ruling told the seller to pay, and that it is contained in `held` and not added to it.

#### Scenario: Dispute contract: The part held for rulings is contained in the held money

- **WHEN** the descriptor test reads the response and its comments
- **THEN** field 4 is the int64 `held_for_rulings`, its comment says "Contained in held, not added to it", the fields 1 to 3 have not changed, and a response without the field reads 0 and not as an error
- **VERIFIED BY**: `contracts/platform/payment/v1/dispute_wallet_contract_test.go` `TestTheWalletNamesWhatWaitsForARuling`

### Requirement: Closing a hold has its own audit action

The catalogue of audit actions SHALL hold `return.dispute_hold_close` with the target `return_request` in the shared list, the constants, the comment of `WriteAuditEventRequest` and the words of the admin app.

#### Scenario: Dispute contract: The catalogue lists the close of a hold

- **WHEN** the catalogue tests compare the comment with its count, the shared list, the constants and the words
- **THEN** all of them hold the action, and a list without it is refused
- **VERIFIED BY**: `packages/go/pkg/auditx/catalogue_test.go` `TestTheCatalogueIsTheSharedList`

### Requirement: The readers of a dispute are tested on what is sent

`order` SHALL keep one golden file for each kind of event about a dispute that it writes, and `engagement` one of `DisputeChanged` for each outcome, so that a reader is tested on what the other side really sends.

#### Scenario: Dispute contract: The events of order match their golden files

- **WHEN** the producer test builds a rejection, the opening and the end of a dispute of a claim and of a cash, a rejected dispute after a report, a cash that is owed by ruling, and the refund that a ruling decides online and in cash
- **THEN** each equals its golden file, the opening and the end of a dispute of one claim have different event ids and the time of the change and not of the rejection, neither id is the one of the rejection, and the opening of a released order does not say that money is held
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_events_test.go` `TestTheEventsOfADisputeMatchTheGoldenFiles`

#### Scenario: Dispute contract: The events of engagement match their golden files

- **WHEN** the producer test builds, in the context of a signed-in buyer, a dispute that is opened, investigated, ruled for the buyer with a part and with the whole, ruled for the seller and rejected
- **THEN** each envelope equals its golden file with the order id as its key and without a principal, no byte of it holds the id of the buyer, and one without a version, an order or a return is refused
- **VERIFIED BY**: `contexts/community/engagement/internal/events/dispute_changed_test.go` `TestTheChangesOfADisputeMatchTheGoldenFiles`

#### Scenario: Dispute contract: An open dispute has its stage

- **WHEN** the stage function gets a rejected claim and a cash in each open state, with and without an open dispute
- **THEN** each with a dispute is IN_DISPUTE without a deadline, and each without one keeps the stage of its state and is never IN_DISPUTE
- **VERIFIED BY**: `contexts/ordering/order/internal/store/stage_test.go` `TestAnOpenDisputeHasItsStage`
