## MODIFIED Requirements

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
