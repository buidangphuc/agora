## MODIFIED Requirements

### Requirement: Thread, message and quick-reply behaviour is unchanged

The port SHALL keep today's thread, message and quick-reply behaviour. `ListQuickReplies` SHALL return the codes (`QuickReply`) of the same built-in replies for every `seller_id`, an empty one included, because no seller can configure replies. `SendMessage` SHALL accept `message_type`, `listing_id` and `payload` (LISTING_CARD and QUICK_REPLY), SHALL return them on read, and a plain TEXT message without them SHALL still work. `MarkThreadRead` SHALL clear the caller's unread count; `ListThreads` SHALL report each thread's unread count, `last_message_text` and `last_message_at`. `GetOrCreateThread` SHALL return the same thread for the same buyer, seller and listing. `SendMessage` and `MarkThreadRead` on an unknown thread SHALL return `NotFound`. `sender_name` SHALL be the display name of the sender and empty without one, never a part of the sender id.

#### Scenario: Quick replies default to the caller and to seeded defaults
- **WHEN** `ListQuickReplies` is called by a seller with an empty `seller_id`, by a buyer with another seller's id, and without a principal
- **THEN** the first two return the same four built-in reply codes and the third returns `Unauthenticated`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestChatHandler_ListQuickReplies`

#### Scenario: Listing card and quick reply messages round-trip
- **WHEN** a message is sent with message type LISTING_CARD, a listing id and a payload, then one with QUICK_REPLY, and the thread is read
- **THEN** both messages come back with the same type, listing id and payload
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

### Requirement: The outbox table has the SDK v1 schema

The initial migration `0001_init` SHALL create `chat_outbox_events` in the shape of `outbox.SchemaSQL` (columns `topic`, `traceparent`, `seq`; `seq` NOT NULL with a sequence default; indexes `chat_outbox_events_status_idx`, `chat_outbox_events_agg_idx`, `chat_outbox_events_pending_idx`; no v0 claim index), and SHALL have a down file that removes the whole schema of the service. Every later migration SHALL have a down file that restores the schema before it. Published rows older than 7 days SHALL be purged on a schedule.

#### Scenario: The outbox table matches the SDK schema
- **WHEN** all migrations are applied to an empty database
- **THEN** every column and index named in `outbox.SchemaSQL("chat_outbox_events")` exists, `seq` is NOT NULL and the v0 claim index does not exist
- **VERIFIED BY**: `contexts/messaging/chat/internal/store` `TestOutboxSchemaMatchesSDK` (Postgres)

#### Scenario: Every up migration has a down migration
- **WHEN** the migration files of `contexts/messaging/migrations/chat` are listed
- **THEN** they are the up and the down files of `0001_init` and `0002_erased_flags`; no up file creates `quick_replies`, and the down file leaves no table, index or sequence of the service
- **VERIFIED BY**: `contexts/messaging/chat/internal/store` `TestEveryUpHasDown` (Postgres)

#### Scenario: Published rows older than 7 days are purged on a schedule
- **WHEN** the service runs with the purge interval set to 100 ms in the test, and the table holds a published row aged 8 days, a published row aged 6 days and a pending row aged 8 days
- **THEN** within 2 s the 8-day published row is deleted by `outbox.Store.Purge(ctx, 7*24h)`, and the 6-day published row and the pending row remain
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestPublishedRowsOlderThanSevenDaysArePurged` (Postgres)

#### Scenario: A purge failure does not stop the service
- **WHEN** the purge call returns an error while a message is sent
- **THEN** the error is logged without message content, the send succeeds and the next scheduled purge runs
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestPurgeFailureDoesNotStopService`

This requirement refines `buyer-notifications` "Chat message events are written through an outbox": creation order within a claimed batch stays true and is strengthened to per-thread `seq` order across batches and retries; the other clauses are unchanged, so no MODIFIED delta is needed.
