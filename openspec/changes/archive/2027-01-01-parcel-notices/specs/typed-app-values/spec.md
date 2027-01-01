## MODIFIED Requirements

### Requirement: A notice is a code with parameters

`notification` SHALL store and answer the notices of listings, chat messages, referral rewards, parcels, shipped orders and cancels by delivery as a `NotificationCode` and `NotificationParams`, with an empty title and body. The other notices of orders SHALL keep their title and body, with the code unset and no params. A stored parameter that a version does not know SHALL be skipped, and a value that cannot be read SHALL be an error.

#### Scenario: Typed values: A notice keeps its code and every parameter
- **WHEN** a notice with a code and every parameter is stored and listed, among them a stock of 0 and an amount above 2^53
- **THEN** the code and the parameters read back unchanged
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/notice_code_pg_test.go` `TestANoticeKeepsItsCodeAndEveryParameter`

#### Scenario: Typed values: An order notice has no code and no parameters
- **WHEN** a notice with a title and a body is stored and listed
- **THEN** its code is unspecified, it has no params and its texts are unchanged
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/notice_code_pg_test.go` `TestAnOrderNoticeReadsBackWithoutParameters`

#### Scenario: Typed values: Parameters of a newer version are read
- **WHEN** a stored notice has a parameter that this version does not know, and another has a value that is no set of parameters
- **THEN** the first is listed with the known parameters and the second is an error
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/notice_code_pg_test.go` `TestStoredParametersOfANewerVersionAreRead`
