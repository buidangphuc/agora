## MODIFIED Requirements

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
