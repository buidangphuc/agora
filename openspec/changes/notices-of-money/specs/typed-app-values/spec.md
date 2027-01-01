## ADDED Requirements

### Requirement: Every notice is a code with parameters

`notification` SHALL store and answer every notice as a `NotificationCode` and `NotificationParams`, with an empty title and body. A stored parameter that a version does not know SHALL be skipped, and a value that cannot be read SHALL be an error.

#### Scenario: Typed values: A notice keeps its code and every parameter
- **WHEN** a notice with a code and every parameter is stored and listed, among them a stock of 0 and an amount above 2^53
- **THEN** the code and the parameters read back unchanged
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/notice_code_pg_test.go` `TestANoticeKeepsItsCodeAndEveryParameter`

#### Scenario: Typed values: Parameters of a newer version are read
- **WHEN** a stored notice has a parameter that this version does not know, and another has a value that is no set of parameters
- **THEN** the first is listed with the known parameters and the second is an error
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/notice_code_pg_test.go` `TestStoredParametersOfANewerVersionAreRead`

#### Scenario: Typed values: An order notice is a code too
- **WHEN** each event of an order that tells somebody is consumed
- **THEN** the notice has a code and parameters, and its title and body are empty
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_build_test.go` `TestEveryNoticeOfAnOrderIsACode`

## REMOVED Requirements

### Requirement: A notice is a code with parameters

**Reason**: It allows sentences for the notices of orders.

**Migration**: "Every notice is a code with parameters" says the same without the exception.
