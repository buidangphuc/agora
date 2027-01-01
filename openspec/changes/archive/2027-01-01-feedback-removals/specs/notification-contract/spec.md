## ADDED Requirements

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
