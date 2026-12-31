## MODIFIED Requirements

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
