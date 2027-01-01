## ADDED Requirements

### Requirement: One contract tells the state of a refund

`ListOrderReturns` and the parts, deadlines and cash states of `OrderReturn` and `StaffReturnRow` SHALL be gone, their numbers and names reserved, and no reader of the contract SHALL use them. A column or another message MAY have the same name. `OrderReturn` SHALL keep `can_escalate`, which `engagement` reads before it stores a dispute.

#### Scenario: Older feedback: Nothing names what went

- **WHEN** the test reads the descriptors and searches the apps, the services, the gateway, the seed and the e2e suite for the removed call and for the accessors and JSON names that no other message has
- **THEN** the call and the fields do not exist, their numbers are reserved, and a file that still names one fails the test
- **VERIFIED BY**: `contracts/platform/order/v1/older_feedback_contract_test.go` `TestTheOlderFeedbackIsGone`

#### Scenario: Older feedback: A dispute can still be checked

- **WHEN** `engagement` asks for a rejected return inside and outside the time for a dispute
- **THEN** `GetReturnRequest` answers `can_escalate` true and false, and a dispute outside the time is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestCanEscalateRejectedOnShipped`, `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeEscalatesRejectedReturn`

### Requirement: Every return status has a word for the filter of staff

The web contract SHALL give every `ReturnStatus` its own Vietnamese word for the tabs by which staff filter returns. A number that is not in the contract SHALL read "Chưa xác định". No page SHALL use these words for the state of a refund; that is the stage (`undo-words`).

#### Scenario: Older feedback: A status does not read as unknown

- **WHEN** the test walks every value of `ReturnStatus` and a number that is not in the contract
- **THEN** each value has its own word, and only the number reads "Chưa xác định"
- **VERIFIED BY**: `packages/web/contract/src/views/enum-coverage.test.ts` `has its own text for every value of the contract`

## REMOVED Requirements

### Requirement: Every return status and cash state has a text

**Reason**: The state of the cash is a stage now, with words for each reader.

**Migration**: `undo-words` "Every stage has words for each reader"; the words of a status are in "Every return status has a word for the filter of staff".

### Requirement: Every kind of return has a word

**Reason**: The card names the kind of the undo: cancel, return or goodwill refund, the same for online and cash.

**Migration**: `undo-screens` "One list shows everything that takes back an order" and the label set `undoKind` of `undo-words`.
