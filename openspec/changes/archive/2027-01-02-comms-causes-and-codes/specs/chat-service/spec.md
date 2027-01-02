## MODIFIED Requirements

### Requirement: Thread, message and quick-reply behaviour is unchanged

The port SHALL keep today's thread, message and quick-reply behaviour. `ListQuickReplies` SHALL return the codes (`QuickReply`) of the same built-in replies for every `seller_id`, an empty one included, because no seller can configure replies. `SendMessage` SHALL accept `message_type` and `listing_id` (LISTING_CARD and QUICK_REPLY), SHALL return them on read, and a plain TEXT message without them SHALL still work. `MarkThreadRead` SHALL clear the caller's unread count; `ListThreads` SHALL report each thread's unread count, `last_message_text` and `last_message_at`. `GetOrCreateThread` SHALL return the same thread for the same buyer, seller and listing. `SendMessage` and `MarkThreadRead` on an unknown thread SHALL return `NotFound`. `sender_name` SHALL be the display name of the sender and empty without one, never a part of the sender id.

#### Scenario: Quick replies default to the caller and to seeded defaults
- **WHEN** `ListQuickReplies` is called by a seller with an empty `seller_id`, by a buyer with another seller's id, and without a principal
- **THEN** the first two return the same four built-in reply codes and the third returns `Unauthenticated`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestChatHandler_ListQuickReplies`

#### Scenario: Listing card and quick reply messages round-trip
- **WHEN** a message is sent with message type LISTING_CARD, a listing id, then one with QUICK_REPLY, and the thread is read
- **THEN** both messages come back with the same type and listing id
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestChatHandler_SendListingCardRoundtrip`

#### Scenario: A plain text message keeps working
- **WHEN** `SendMessage` is called with only a thread id and content
- **THEN** the stored message has type TEXT, an empty listing id and an empty payload
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestChatHandler_SendPlainTextBackCompat`

#### Scenario: Marking read clears the unread count
- **WHEN** the buyer sends two messages, the seller calls `ListThreads`, then `MarkThreadRead`, then `ListThreads` again
- **THEN** the seller's unread count is 2 and then 0, and the buyer's own count stays 0
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestChatHandler_GetThreadMessagesAndMarkRead`

#### Scenario: Thread list reports last message and unread
- **WHEN** a thread holds messages `a` then `b` and `ListThreads` is called by the seller
- **THEN** the row has `last_message_text` `b`, a non-empty `last_message_at` and unread count 2
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestChatHandler_ListThreads`; `contexts/messaging/chat/internal/store` `TestUnreadCounts`

#### Scenario: The same thread is returned for the same triple
- **WHEN** the buyer calls `GetOrCreateThread` twice with the same seller and listing, and once with another listing
- **THEN** the first two return the same thread id and the third a different one
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestChatHandler_GetOrCreateThread`

#### Scenario: An unknown thread is NotFound for send and mark read
- **WHEN** `SendMessage` and `MarkThreadRead` are called with a thread id that does not exist
- **THEN** both return `NotFound` and no outbox row is written
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestUnknownThreadIsNotFoundForSendAndMarkRead`

#### Scenario: The sender name is derived from the id
- **WHEN** the user with id `abcdef123456` and no display name sends a message
- **THEN** the stored message has an empty `sender_name`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestSendMessageStoresTheDisplayName`

#### Scenario: A short id gets the fallback sender name
- **WHEN** a user with a short id and no display name sends a message, and a user with the display name `An` sends another
- **THEN** the first stored message has an empty `sender_name` and the second `An`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestSendMessageStoresTheDisplayName`

#### Scenario: A non-participant cannot change another pair's unread count
- **WHEN** a third user calls `MarkThreadRead` on a thread whose buyer and seller are other users
- **THEN** the call returns `PermissionDenied` (forbidden, 403 equivalent) and the thread's unread count is unchanged
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestNonParticipantIsDeniedOnEveryThreadRPC`

#### Scenario: The buyer app writes the words of a quick reply
- **WHEN** the buyer app reads the quick replies, with one code it does not know, and the buyer picks a chip
- **THEN** the unknown code is left out, the chip shows the words of its code and they go into the composer
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/chat.test.ts` `returns the names of the quick replies and leaves out an unknown one`, `apps/buyer/src/features/chat/Chat.test.tsx` `buyer quick replies emit nothing`

### Requirement: A message is capped at 4000 characters

`SendMessage` SHALL return `InvalidArgument` with message `content too long` when `content` has more than 4000 runes, and SHALL store nothing and write no outbox row. A content of exactly 4000 runes SHALL be accepted. Runes are counted, not bytes, so 4000 Vietnamese characters are accepted.

#### Scenario: Content above the cap is refused
- **WHEN** a participant calls `SendMessage` with 4001 runes of content
- **THEN** the call returns `InvalidArgument` `content too long`, and no message row and no outbox row exist
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestSendMessageRejectsContentOverCap`

#### Scenario: Content at the cap is accepted
- **WHEN** a participant calls `SendMessage` with exactly 4000 runes, each a 3-byte Vietnamese character
- **THEN** the call succeeds and the stored content equals the sent content
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestSendMessageAcceptsContentAtCap`

#### Scenario: The cap counts after the participant check
- **WHEN** a non-participant calls `SendMessage` with 4001 runes
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestSendMessageOverCapNonParticipantDenied`

### Requirement: A rich message is well formed

`SendMessage` SHALL accept only the message types TEXT, LISTING_CARD and QUICK_REPLY. A LISTING_CARD SHALL carry a
`listing_id`. A non-empty `payload`, of any type, SHALL be refused, because no client sends one. Anything else SHALL return
`InvalidArgument` and store nothing. The checks SHALL run after the participant check. The buyer app SHALL NOT print the
payload of a card.

#### Scenario: A malformed rich message is refused
- **WHEN** a participant sends a message of type 99, a listing card without `listing_id`, or any payload
- **THEN** each call returns `InvalidArgument` and stores no message and no outbox row
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc/rpc_test.go` `TestSendMessageRefusesMalformedRichMessages`

#### Scenario: A well-formed rich message is accepted
- **WHEN** a participant sends a listing card with `listing_id` or a quick reply, both without a payload, or a plain text
- **THEN** each call stores one message and one outbox row
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc/rpc_test.go` `TestSendMessageRefusesMalformedRichMessages`

#### Scenario: A stranger is refused before the message is checked
- **WHEN** a user who is not in the thread sends the same well-formed and malformed messages
- **THEN** every call returns `PermissionDenied`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc/rpc_test.go` `TestSendMessageRefusesMalformedRichMessages`

#### Scenario: A listing card does not show its raw payload
- **WHEN** a thread holds a listing card with a JSON payload
- **THEN** the card shows its text and links to the listing, and no part of the JSON is on the page
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `shows a listing card without its raw payload`

## ADDED Requirements

### Requirement: A refused chat call names its reason

The rules that a user can hit (own shop, empty or too long message, a seller that does not own the listing, a payload) SHALL carry an ErrorInfo reason of the domain `chat`. The database SHALL hold the message types and the length.

#### Scenario: Chat refusals: A refused call names its reason

- **WHEN** a participant breaks one of these rules
- **THEN** the call is `INVALID_ARGUMENT` with the reason of that rule
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc/refusal_test.go` `TestARefusedChatCallNamesItsReason`

#### Scenario: Chat refusals: The database holds the message rules

- **WHEN** an unknown type or a content of 4001 characters is written
- **THEN** the database refuses it
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/checks_pg_test.go` `TestTheChecksOfAMessageMatchTheGoRules`

