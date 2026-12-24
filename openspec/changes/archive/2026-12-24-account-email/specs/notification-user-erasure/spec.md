## ADDED Requirements

### Requirement: An erased user's mock mails are deleted

On `identity.events/UserErased` `notification` SHALL delete the `mock_mails` rows of the user in the same statement as the other rows, and no row of another user.

#### Scenario: Account email: The mock mails of an erased user are deleted
- **WHEN** a `UserErased` event is consumed for a user with 2 mock mails while another user has one
- **THEN** no mock mail of the erased user remains and the mail of the other user is not deleted
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/mock_mails_pg_test.go` `TestEraseDeletesTheMockMailsOfTheUser`
