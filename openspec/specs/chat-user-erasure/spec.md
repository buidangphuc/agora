# chat-user-erasure Specification

## Purpose
Removes the messages of an erased user, and the product shown on the threads of an erased seller, from `chat`.

## Requirements

### Requirement: An erased user's chat messages are replaced by a placeholder

On `identity.events/UserErased` `chat` SHALL empty the text, the sender name and the rich payload of every message the user
sent and mark it `erased`, keep the thread and the counterparty's messages, and, for a thread whose last message was the
user's, empty `last_message_text` and set `last_message_erased`. A new message SHALL clear `last_message_erased`. An erased
message SHALL NOT be found by the message search. The apps SHALL write the words of erased content from the flags.

#### Scenario: The user's messages are replaced and the thread is kept

- **WHEN** a `UserErased` event is consumed for a buyer who sent 3 messages in a thread where the seller sent 2
- **THEN** the buyer's 3 messages are `erased` with empty text and sender name, the seller's 2 messages are unchanged and the thread still lists for the seller
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/erase_pg_test.go` `TestEraseReplacesUserMessagesAndKeepsThread`; `contexts/messaging/chat/internal/app/run_test.go` `TestUserErasedIsAppliedOnlyFromTheIdentityTopic`

#### Scenario: A rich message payload is emptied

- **WHEN** a `UserErased` event is consumed for a user who sent an image message with a non-empty payload
- **THEN** that message's payload and text are empty and it is `erased`
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/erase_pg_test.go` `TestEraseEmptiesRichPayload`

#### Scenario: The thread preview no longer shows erased text

- **WHEN** a `UserErased` event is consumed for the sender of the last message of a thread
- **THEN** the thread's `last_message_text` is empty with `last_message_erased` and, where the counterparty sent the last message, `last_message_text` is unchanged
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/erase_pg_test.go` `TestEraseReplacesThreadPreviewOnlyWhereUserSentLast`

#### Scenario: Other users' messages are untouched

- **WHEN** a `UserErased` event for user A is consumed and user B sent messages in other threads
- **THEN** every message and thread of user B is unchanged
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/erase_pg_test.go` `TestEraseLeavesOtherUsersUntouched`

#### Scenario: Erasure is reachable only through the identity topic

- **WHEN** a `UserErased` record is produced to a topic other than `identity.events`, or a user principal calls any `chat` RPC naming another user
- **THEN** no message of the named user is replaced or changed
- **VERIFIED BY**: `contexts/messaging/chat/internal/app/run_test.go` `TestUserErasedIsAppliedOnlyFromTheIdentityTopic`

#### Scenario: A message after the erasure shows in the preview
- **WHEN** a participant sends a message in a thread whose preview was erased
- **THEN** the preview is that message and `last_message_erased` is false
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/erase_pg_test.go` `TestSaveMessageAfterErasureClearsThePreviewFlag`

#### Scenario: A second erasure replaces nothing
- **WHEN** the same user is erased twice
- **THEN** the second erasure replaces 0 messages
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/erase_pg_test.go` `TestEraseTwiceReplacesNoMessageAgain`

#### Scenario: The flags of erased content reach the apps
- **WHEN** a thread with an erased last message is listed and its messages are read
- **THEN** the thread carries `last_message_erased` and the message `erased`, and the buyer app names the sender "Người dùng đã xóa"
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc/rpc_test.go` `TestChatHandlerSendsTheErasedFlags`, `apps/buyer/src/lib/gateway/chat.test.ts` `maps the erased flags of a thread and a message`

#### Scenario: The buyer app writes erased content, not a fallback
- **WHEN** the chat shows a thread with an erased preview, and an erased listing card
- **THEN** the preview reads "Tin nhắn đã bị xóa" and not "Bắt đầu cuộc trò chuyện...", and the card is a plain bubble with the same words
- **VERIFIED BY**: `apps/buyer/src/features/chat/ChatView.test.tsx` `says an erased preview was deleted, not that the chat has not started`, `apps/buyer/src/features/chat/ChatView.test.tsx` `shows an erased listing card as a plain deleted bubble`

#### Scenario: The copilot is off when nothing readable is left
- **WHEN** no readable message of the other person is loaded in the open thread, because all are erased or there is none
- **THEN** the copilot button is disabled and no suggestion is asked for, and an older readable message is used when a newer one is erased
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `disables the copilot when the other person has no readable message`, `apps/buyer/src/features/chat/Chat.test.tsx` `is disabled with no message and an empty preview`, `apps/buyer/src/features/chat/Chat.test.tsx` `is disabled with only the seller's own messages`, `apps/buyer/src/features/chat/Chat.test.tsx` `uses the older readable message when the newest one is erased`

### Requirement: The chat erasure consumer is idempotent and fail-visible

The `chat` consumer SHALL use its own consumer group and the DLQ `identity.events.chat.dlq`, SHALL apply each
event in one transaction, SHALL skip event types other than `UserErased`, and SHALL produce the same end state on replay.

#### Scenario: A replayed event changes nothing

- **WHEN** the same `UserErased` event is delivered twice
- **THEN** the second delivery returns no error and the messages equal the state after the first delivery
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/erase_pg_test.go` `TestEraseReplayChangesNothing`

#### Scenario: A malformed event goes to the DLQ

- **WHEN** a record on `identity.events` is not a valid `EventEnvelope`, or a `UserErased` payload has an empty `user_id`
- **THEN** the record is published to `identity.events.chat.dlq` without retry and no message changes
- **VERIFIED BY**: `contexts/messaging/chat/internal/events/identity_test.go` `TestIdentityEmptyUserIDIsPermanentAndErasesNothing`

#### Scenario: A store failure rolls back and is retried

- **WHEN** the erase transaction fails half-way because Postgres is unavailable
- **THEN** no message or thread keeps a partial change, the record is retried up to 5 times, and the erasure completes after the database returns with the DLQ empty
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/erase_pg_test.go` `TestEraseRollsBackOnFailure`

#### Scenario: Other identity events are ignored

- **WHEN** a `UserStatusChanged` event for a user is consumed
- **THEN** no message of that user changes and nothing is published to the DLQ
- **VERIFIED BY**: `contexts/messaging/chat/internal/events/identity_test.go` `TestIdentityIgnoresOtherEventTypes`

#### Scenario: Message text and the erased id are not logged

- **WHEN** the consumer handles a `UserErased` event
- **THEN** the service log holds a count and a hashed id and no line contains the raw user id or any message text
- **VERIFIED BY**: `contexts/messaging/chat/internal/events/identity_test.go` `TestIdentityErasureLogsNoRawUserIDOrText`

### Requirement: The threads of an erased seller no longer show the product

On `identity.events/UserErased` `chat` SHALL set the listing title and the listing image key to empty on every thread whose
seller is the erased user, in the transaction that replaces the user's messages. The thread, its listing id and the
counterparty's messages SHALL stay. Threads where the erased user is the buyer SHALL keep both fields, because they are the
seller's. Opening the same thread again SHALL NOT bring them back.

#### Scenario: The product of an erased seller's threads is cleared
- **WHEN** a `UserErased` event is applied for a user who is the seller of two threads and the buyer of another, is applied again, and a buyer of the first two opens them again
- **THEN** those two threads have an empty title and an empty image key and are otherwise unchanged, the thread where the user is the buyer and the threads of other sellers keep theirs, and the second delivery changes nothing
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/erase_pg_test.go` `TestEraseClearsTheListingOfTheSellersThreads`
