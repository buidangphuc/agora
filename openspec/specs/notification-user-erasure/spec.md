# notification-user-erasure Specification

## Purpose
Deletes the notifications, alerts and preferences of an erased user.

## Requirements

### Requirement: An erased user's notifications, alerts and preferences are deleted

On `identity.events/UserErased` `notification` SHALL delete every notification, alert subscription and notification
preference row of the user and no row of another user.

#### Scenario: The user's notification data is deleted

- **WHEN** a `UserErased` event is consumed for a user with 4 notifications, 2 alert subscriptions and a preferences row
- **THEN** zero rows for that user remain in `notifications`, `alert_subscriptions` and `notification_prefs`
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/erase_pg_test.go` `TestEraseDeletesAllRowsOfTheUser`; `contexts/messaging/notification/internal/app/run_test.go` `TestUserErasedIsAppliedOnlyFromTheIdentityTopicAndBadOnesAreDeadLettered`

#### Scenario: Other users' notifications are untouched

- **WHEN** a `UserErased` event for user A is consumed and user B has notifications and alert subscriptions
- **THEN** every row of user B is unchanged and user B still lists their notifications
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/erase_pg_test.go` `TestEraseLeavesOtherUsersUntouched`

#### Scenario: A user with no notification data is a no-op

- **WHEN** a `UserErased` event is consumed for a user who has no rows
- **THEN** the handler returns no error and nothing is published to the DLQ
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/erase_pg_test.go` `TestEraseUnknownUserIsNoOp`

#### Scenario: Erasure is reachable only through the identity topic

- **WHEN** a `UserErased` record is produced to a topic other than `identity.events`, or a user principal calls any `notification` RPC naming another user
- **THEN** no notification of the named user is deleted
- **VERIFIED BY**: `contexts/messaging/notification/internal/app/run_test.go` `TestUserErasedIsAppliedOnlyFromTheIdentityTopicAndBadOnesAreDeadLettered`

### Requirement: The notification erasure consumer is idempotent and fail-visible

The `notification` consumer SHALL use its own consumer group and the DLQ `identity.events.notification.dlq`, SHALL
apply each event in one transaction, SHALL skip event types other than `UserErased`, and SHALL produce the same end
state on replay.

#### Scenario: A replayed event changes nothing

- **WHEN** the same `UserErased` event is delivered twice
- **THEN** the second delivery returns no error and no row of the user exists
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/erase_pg_test.go` `TestEraseReplayChangesNothing`, `contexts/messaging/notification/internal/events/identity_test.go` `TestIdentityReplayedUserErasedReturnsNoError`

#### Scenario: A malformed event goes to the DLQ

- **WHEN** a record on `identity.events` is not a valid `EventEnvelope`, or a `UserErased` payload has an empty `user_id`
- **THEN** the record is published to `identity.events.notification.dlq` without retry and no row changes
- **VERIFIED BY**: `contexts/messaging/notification/internal/app/run_test.go` `TestUserErasedIsAppliedOnlyFromTheIdentityTopicAndBadOnesAreDeadLettered`

#### Scenario: A store failure rolls back and is retried

- **WHEN** the erase transaction fails half-way because Postgres is unavailable
- **THEN** no table keeps a partial deletion, the record is retried up to 5 times, and the erasure completes after the database returns with the DLQ empty
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/erase_pg_test.go` `TestEraseRollsBackOnFailure`

#### Scenario: Other identity events are ignored

- **WHEN** a `UserStatusChanged` event for a user is consumed
- **THEN** no notification of that user is deleted and nothing is published to the DLQ
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/identity_test.go` `TestIdentityIgnoresOtherEventTypes`

#### Scenario: The erased id is not logged

- **WHEN** the consumer handles a `UserErased` event
- **THEN** the service log holds a count and a hashed id and no line contains the raw user id
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/identity_test.go` `TestIdentityErasureLogsNoRawUserID`

### Requirement: An erased user's mock mails are deleted

On `identity.events/UserErased` `notification` SHALL delete the `mock_mails` rows of the user in the same statement as the other rows, and no row of another user.

#### Scenario: Account email: The mock mails of an erased user are deleted
- **WHEN** a `UserErased` event is consumed for a user with 2 mock mails while another user has one
- **THEN** no mock mail of the erased user remains and the mail of the other user is not deleted
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/mock_mails_pg_test.go` `TestEraseDeletesTheMockMailsOfTheUser`

### Requirement: An erased user leaves the chat notices of other people

`notification` SHALL store the sender of a chat message as `actor_id` of the notice. On `UserErased` it SHALL, in the erasure transaction, set every notice with that `actor_id` to an empty title and body, the code `NOTIFICATION_CODE_CHAT_MESSAGE_RECIPIENT`, params that hold only `sender_erased`, and `actor_id` NULL, and SHALL store the lowercase hex SHA-256 of the user id with the time in `notification_erased_users`. The chat handler SHALL look for that hash under a lock per sender that the erasure takes before its writes; WHEN it is there, THE SYSTEM SHALL store the notice with that code, params that hold only `sender_erased`, and without `actor_id`. A hash SHALL be deleted 14 days after it was written. Migration 0002 SHALL give the chat notices that exist before it the neutral title and body, because their sender is unknown.

#### Scenario: Sender erasure: The notices of the recipient lose name and text
- **WHEN** A sent chat messages to B and C, D sent one to B, B has an order notice, and A is erased
- **THEN** no notice of B or C holds the name or text of A in title, body or params, their number and links are unchanged, and the notice from D and the order notice are unchanged
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/erase_sender_pg_test.go` `TestErasingASenderNeutralisesTheNoticesOfOthers`

#### Scenario: Sender erasure: A late message stores no name and no text
- **WHEN** the chat event of A arrives after the `UserErased` of A
- **THEN** B gets one notice whose params hold only `sender_erased`, with no `actor_id`
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/chat_erased_sender_test.go` `TestAMessageAfterTheErasureOfItsSenderIsNeutral`

#### Scenario: Sender erasure: A message and the erasure overlap
- **WHEN** 20 chat events of A and the erasure of A run at the same time
- **THEN** no notice holds the name or text of A
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/chat_erased_sender_test.go` `TestMessagesDuringTheErasureOfTheirSenderAreNeutral`

#### Scenario: Sender erasure: A failed erasure leaves no hash
- **WHEN** the erasure fails after the hash was written
- **THEN** no hash is stored and the notices are unchanged
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/erase_sender_pg_test.go` `TestAFailedErasureLeavesNoHash`

#### Scenario: Sender erasure: A hash is deleted after 14 days
- **WHEN** the purge runs with one hash of 15 days and one of 13 days
- **THEN** only the one of 13 days is left
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/erase_sender_pg_test.go` `TestAnErasedSenderHashIsDeletedAfter14Days`

#### Scenario: Sender erasure: Older chat notices become neutral
- **WHEN** migration 0002 runs on a database with a chat notice and an order notice
- **THEN** the chat notice has the neutral title and body, and the order notice is unchanged
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/erase_sender_pg_test.go` `TestMigration0002NeutralisesOlderChatNotices`
