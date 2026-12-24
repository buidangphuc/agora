## ADDED Requirements

### Requirement: Account mails are delivered by a consumer group of their own

`notification` SHALL consume `identity.events` in the group `KAFKA_ACCOUNT_MAIL_CONSUMER_GROUP` (default `notification.account-mail`) with the dead-letter topic `identity.events.notification-mail.dlq`, apart from the erasure group. For an `AccountMailRequested` event it SHALL call `AccountMailService.IssueAccountMail` on `UPSTREAM_IDENTITY_ADDR` as `service-notification` with the scope `identity.mail` only, within 2 s, render the Vietnamese text of the purpose and hand it to the mail sender. It SHALL ignore every other event type, acknowledge a mail that `identity` calls not deliverable (`FAILED_PRECONDITION`) without sending, dead-letter a malformed event at once, and retry any other failure within the retry budget. The link SHALL be `BUYER_APP_URL` plus `/verify-email#token=<token>`. The text SHALL contain no user-supplied text and SHALL say that only the latest mail works. Logs, errors and dead-letter records SHALL contain the mail id and neither the address nor the token.

#### Scenario: Account email: A mail request becomes one mail with a link
- **WHEN** the service runs against Postgres, Redpanda and an `identity` server and an `AccountMailRequested` event is produced
- **THEN** one mock mail for the user exists within 30 s, addressed to the address that `identity` returned, with the link `/verify-email#token=` and the token
- **VERIFIED BY**: `contexts/messaging/notification/internal/app/account_mail_test.go` `TestAccountMailRequestBecomesOneMail`

#### Scenario: Account email: An unreachable identity service is retried
- **WHEN** `IssueAccountMail` fails with `UNAVAILABLE` and then succeeds
- **THEN** the first attempt returns a retryable error and sends no mail, and the second sends one
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailIdentityDownIsRetried`

#### Scenario: Account email: A mail that is not deliverable is acknowledged without a mail
- **WHEN** `IssueAccountMail` answers `FAILED_PRECONDITION`
- **THEN** the record is acknowledged, no mail is sent and nothing is dead-lettered
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailNotDeliverableIsAcknowledged`

#### Scenario: Account email: A malformed mail request is dead-lettered
- **WHEN** a record is not an envelope, has a broken payload, has an empty `mail_id`, or `identity` returns a purpose without a template
- **THEN** the handler returns a permanent error and sends no mail
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailMalformedIsPermanent`

#### Scenario: Account email: Other identity events are ignored by the mail consumer
- **WHEN** `UserRegistered`, `UserErased`, `SessionRevoked` and an unknown event type are consumed
- **THEN** each is acknowledged and `identity` is not called
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailIgnoresOtherEvents`

#### Scenario: Account email: Erasure keeps moving while mail fails
- **WHEN** `identity` is down, a mail request is on the topic and a `UserErased` event follows it
- **THEN** the user's rows are deleted within 20 s, before the mail request is given up
- **VERIFIED BY**: `contexts/messaging/notification/internal/app/account_mail_test.go` `TestErasureKeepsMovingWhileMailFails`

#### Scenario: Account email: The call-back carries the mail scope only
- **WHEN** the consumer calls `identity`
- **THEN** the metadata has the id `service-notification`, the type `service` and exactly the scope `identity.mail`, and a call without an answer ends within 2.5 s
- **VERIFIED BY**: `contexts/messaging/notification/internal/mail/issuer_test.go` `TestIssuerSendsTheMailScopeOnly`, `contexts/messaging/notification/internal/mail/issuer_test.go` `TestIssuerIsBounded`

#### Scenario: Account email: The verification text holds the link and no user-supplied text
- **WHEN** the verification mail is rendered
- **THEN** it has a Vietnamese subject, the link with the token in the fragment, the expiry in Vietnam time and the note about the latest mail, and it does not contain the address or a user name
- **VERIFIED BY**: `contexts/messaging/notification/internal/mail/template_test.go` `TestVerifyEmailTemplate`

#### Scenario: Account email: Failures name the mail id and not the address or the token
- **WHEN** the sender fails after `identity` returned an address and a token
- **THEN** the error and every log line contain the mail id and contain neither the address nor the token
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailFailureLeaksNothing`

### Requirement: Mail goes to a mock table until a real sender exists

`MOCK_DATA=mail` SHALL select a sender that writes the mail to the table `mock_mails`. Without it the service SHALL have no live sender: a mail SHALL fail with a permanent error and be dead-lettered. A strict ENV SHALL refuse `MOCK_DATA`. The service SHALL delete `mock_mails` rows older than 24 hours at start and every hour. `BUYER_APP_URL` (default `http://localhost:3000`) SHALL be an absolute http or https address without a query or fragment, and https in a strict ENV.

#### Scenario: Account email: The mock sender stores the mail
- **WHEN** `MOCK_DATA=mail` is set and a mail is sent
- **THEN** one `mock_mails` row has the user id, the address, the subject, the body and the time
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/mock_mails_pg_test.go` `TestMockMailsStoreAndPurge`, `contexts/messaging/notification/internal/mail/sender_test.go` `TestSelectSender`

#### Scenario: Account email: Without the mock a mail is dead-lettered
- **WHEN** `MOCK_DATA` is empty and a mail is requested
- **THEN** the sender returns a permanent error that does not contain the address, and no row is written
- **VERIFIED BY**: `contexts/messaging/notification/internal/mail/sender_test.go` `TestSelectSender`, `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailWithoutASenderIsPermanent`

#### Scenario: Account email: The mock is refused in a strict ENV
- **WHEN** the settings are loaded with `ENV=staging` and `MOCK_DATA=mail`, and with an unknown adapter name in a local ENV
- **THEN** the first load fails and names `MOCK_DATA`, and the second fails at boot and names the adapter
- **VERIFIED BY**: `contexts/messaging/notification/internal/config/config_test.go` `TestMockMailIsRefusedInStrictEnv`, `contexts/messaging/notification/internal/app/account_mail_test.go` `TestUnknownMockAdapterFailsBoot`

#### Scenario: Account email: Mock mails older than 24 hours are deleted
- **WHEN** the purge runs over a mail of 25 hours and a mail of 23 hours
- **THEN** the older one is gone and the younger one is not
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/mock_mails_pg_test.go` `TestMockMailsStoreAndPurge`

#### Scenario: Account email: An invalid buyer address fails load
- **WHEN** `BUYER_APP_URL` is relative, has a query or a fragment, or is http in a strict ENV
- **THEN** `Load` returns an error that names `BUYER_APP_URL`
- **VERIFIED BY**: `contexts/messaging/notification/internal/config/config_test.go` `TestBuyerAppURLRules`
