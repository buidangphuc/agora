# notification-contract Specification

## Purpose
Fixes what a notice is on the wire: a type, a reader, a code and parameters, and never a sentence.

## Requirements

### Requirement: A notice about money has its own type, reader and code

`notification.proto` SHALL define the type `NOTIFICATION_TYPE_MONEY` with the comment that it cannot be switched off, `NotificationAudience` with buyer and seller, the audience of a notice and of the list, the count and the mark of all, and the codes 100 to 118, 120, 121 and 130 to 137 with a comment that names their parameters and says which are optional. The parameters 18 to 21 and 26 SHALL be enums, the parameter 22 SHALL be a count of units and the parameter 25 a flag. The numbers 29 to 99 SHALL stay free for logistics.

#### Scenario: Money notices: The codes and parameters have fixed names and numbers

- **WHEN** the descriptor test reads `NotificationType`, `NotificationAudience`, the codes from 29 on, the parameters from 18 on and the audience fields of the four messages
- **THEN** each has the name, number and type of the design, and no code between 29 and 99 is taken by money
- **VERIFIED BY**: `contracts/platform/notification/v1/money_notice_contract_test.go` `TestTheMoneyNoticesHaveFixedNamesAndNumbers`

#### Scenario: Money notices: A parameter does not carry typed text

- **WHEN** the descriptor test walks the parameters that the comments of the codes 9, 100 to 118, 120, 121 and 130 to 137 name
- **THEN** each is an id of an order, a number, a time, a flag or an enum, and none is a note, a bank account or a person
- **VERIFIED BY**: `contracts/platform/notification/v1/money_notice_contract_test.go` `TestAMoneyNoticeCarriesNoTypedText`

#### Scenario: Dispute notices: The codes have fixed names, numbers and readers

- **WHEN** the descriptor test reads the codes 130 to 149 and the parameters 25 to 29
- **THEN** 130 to 137 and the parameters 25 and 26 have the names of the design of change `dispute-contract`, each name ends with its reader, and no other number of the two ranges is taken
- **VERIFIED BY**: `contracts/platform/notification/v1/dispute_notice_contract_test.go` `TestTheDisputeNoticesHaveFixedNamesAndNumbers`

### Requirement: A notice has no sentence and no unused code

`Notification` SHALL have no title and no body, `notification` SHALL store none, and the codes 5, 6, 8 and 10 to 13 SHALL be gone, with their numbers and names reserved. Every code of the contract SHALL be written by `notification` or be reserved.

#### Scenario: Older feedback: The sentences are gone

- **WHEN** the descriptor test reads `Notification` and `NotificationCode`, and every migration of `notification` runs on an empty database and on one with notices
- **THEN** fields, codes and columns do not exist, their numbers are reserved, and the notices keep code, parameters and audience
- **VERIFIED BY**: `contracts/platform/notification/v1/money_notice_contract_test.go` `TestTheSentencesAndUnusedCodesAreGone`, `contexts/messaging/notification/internal/store/store_pg_test.go` `TestTheSentencesAreDropped`

#### Scenario: Older feedback: No code is left unwritten

- **WHEN** the test compares the codes of the contract with those that the handlers of `notification` build
- **THEN** both sets are equal, and a code that nobody writes fails the test
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/audience_test.go` `TestEveryCodeIsWritten`

### Requirement: Notification rules name their reason and stored codes are known

Switching off the notices about money SHALL be refused with `MONEY_NOTICES_MANDATORY` of the domain `notification`. The database SHALL accept only the notification types, codes and alert types of the contract.

#### Scenario: Notice refusals: Money notices name their reason

- **WHEN** a user switches off the money notices
- **THEN** the call is `INVALID_ARGUMENT` with that reason
- **VERIFIED BY**: `contexts/messaging/notification/internal/rpc/refusal_test.go` `TestSwitchingOffMoneyNamesItsReason`

#### Scenario: Notice refusals: The database holds the notice codes

- **WHEN** a type, code or alert type outside the contract is written
- **THEN** the database refuses it
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/checks_pg_test.go` `TestTheChecksOfANoticeMatchTheContract`
