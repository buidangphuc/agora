## ADDED Requirements

### Requirement: A notice is a code with parameters

`notification` SHALL store and answer the notices of listings, chat messages and referral rewards as a `NotificationCode` and `NotificationParams`, with an empty title and body. The notices of orders SHALL keep their title and body, with the code unset and no params. A stored parameter that a version does not know SHALL be skipped, and a value that cannot be read SHALL be an error.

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

### Requirement: The buyer app writes the words of a notice

The buyer app SHALL write the title and the body of a coded notice from the label tables in the chosen language, with numbers formatted for that language, and SHALL fill the placeholders in one pass. A notice with an unset code SHALL show its stored title and body. A code that the app does not know, or a missing value of a placeholder, SHALL give the text of the unset code, and no placeholder SHALL stay unfilled. A chat notice without a sender name SHALL be titled as a new message, and one of an erased sender SHALL also say that the content was deleted.

#### Scenario: Typed values: The buyer app writes the words of a coded notice
- **WHEN** a notice with a code and its parameters is listed
- **THEN** the app shows a title and a body that hold the values
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `writes every code with its parameters in %s`; `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `writes the words of a coded notice`; `apps/buyer/src/lib/gateway/notification.contract.test.ts` `notices map to plain codes and parameters`

#### Scenario: Typed values: A notice the app cannot write shows no placeholder
- **WHEN** a notice has a code that the app does not know, or lacks a value
- **THEN** the app shows the text of the unset code in its place
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `shows no placeholder when a value is missing in %s`, `writes the text of an unknown code for a code it does not know`, `writes the text of an unknown code for a missing value`
