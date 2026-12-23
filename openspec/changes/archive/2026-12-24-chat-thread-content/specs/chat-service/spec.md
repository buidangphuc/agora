## ADDED Requirements

### Requirement: A thread shows the product it is about

When `GetOrCreateThread` creates a thread it SHALL store the title and the first image key that `listing` returned in the same
`GetListing` response that names the seller, and SHALL make no other call for them. They are a snapshot: a later change of
the listing SHALL NOT change an existing thread, and only the erasure of the seller clears them (`chat-user-erasure`). The buyer app SHALL show the picture in the thread list and in the thread
header, and the shop or buyer icon when there is no picture. Only the two participants read a thread, as before.

#### Scenario: A new thread shows the product's title and picture
- **WHEN** a buyer opens a thread with a seller on a listing that has a title and a picture, then opens the inbox of the buyer app
- **THEN** the inbox shows that title and that picture

#### Scenario: The title and the first image key are stored
- **WHEN** a thread is created on a listing with two images, and another on a listing without images
- **THEN** both threads carry the title listing reported, the first carries the first image key, the second an empty one, and listing received one `GetListing` call per thread
- **VERIFIED BY**: `contexts/messaging/chat/internal/app/run_test.go` `TestNewThreadStoresTheListingTitleAndFirstImage`, `contexts/messaging/chat/internal/upstream/domain_test.go` `TestReadListingReturnsSellerTitleFirstImageAndForwardsPrincipal`

#### Scenario: The inbox shows the picture of the product
- **WHEN** the buyer app renders a thread with an image key
- **THEN** the thread list and the thread header show the picture at the public media URL of that key
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `shows the product picture in the thread list and the header`, `apps/buyer/src/lib/gateway/chat.test.ts` `resolves the stored image key to a picture URL and keeps no image empty`

#### Scenario: A thread without a picture keeps the icon
- **WHEN** the thread has no image key, or its picture does not load
- **THEN** the shop or buyer icon is shown in both places
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `keeps the shop icon when the product has no picture`, `apps/buyer/src/features/chat/Chat.test.tsx` `falls back to the shop icon when the picture does not load`

### Requirement: A rich message is well formed

`SendMessage` SHALL accept only the message types TEXT, LISTING_CARD and QUICK_REPLY. A LISTING_CARD SHALL carry a
`listing_id`. A non-empty `payload`, of any type, SHALL be valid JSON of at most 4096 bytes. Anything else SHALL return
`InvalidArgument` and store nothing. The checks SHALL run after the participant check. The buyer app SHALL NOT print the
payload of a card.

#### Scenario: A malformed rich message is refused
- **WHEN** a participant sends a message of type 99, a listing card without `listing_id`, a payload that is not JSON, or a JSON payload of 4097 bytes
- **THEN** each call returns `InvalidArgument` and stores no message and no outbox row
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc/rpc_test.go` `TestSendMessageRefusesMalformedRichMessages`

#### Scenario: A well-formed rich message is accepted
- **WHEN** a participant sends a listing card with `listing_id` and a JSON payload of 4096 bytes, a card or a quick reply without a payload, or a plain text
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

## MODIFIED Requirements

### Requirement: The service binary applies migrations through a migrate up subcommand and never at boot

`contexts/messaging/chat/cmd/server` SHALL accept the subcommand `migrate up`, which SHALL apply the embedded migrations (`internal/store/migrations`) to `DATABASE_URL` with `migrate.Up`, exit 0 when applied or when nothing is pending, and exit non-zero with the cause when it fails. `app.Run` SHALL NOT call `migrate.Up` or run any DDL; a service started against an unmigrated database SHALL make `SendMessage` fail with `Internal` and SHALL NOT create any table. The `migrate up` subcommand SHALL be configured by `ENV` and `DATABASE_URL` only (a separate `config.LoadMigrate`), and SHALL NOT require Kafka, `GRPC_PORT` or any other variable.

#### Scenario: migrate up applies all migrations and is idempotent
- **WHEN** the `migrate up` subcommand runs twice against an empty database with only `ENV=local` and `DATABASE_URL` set
- **THEN** both runs exit 0, and after the first the table `chat_outbox_events` matches `outbox.SchemaSQL` and `schema_migrations` holds version 2, and the table `quick_replies` does not exist
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestMigrateUpAppliesAndIsIdempotent` (Postgres)

#### Scenario: migrate up fails loudly on an unreachable database
- **WHEN** `migrate up` runs with a `DATABASE_URL` that refuses connections
- **THEN** it returns a non-zero exit code and an error naming the database, within 10 seconds
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestMigrateUpFailsOnUnreachableDatabase`

#### Scenario: Service boot never migrates
- **WHEN** `app.Run` starts against an empty database with no tables
- **THEN** no table is created (`schema_migrations` and `chat_outbox_events` do not exist after boot) and a `SendMessage` returns `Internal` with the text `internal error`
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestBootDoesNotMigrate` (Postgres)

### Requirement: Thread, message and quick-reply behaviour is unchanged

The port SHALL keep today's thread, message and quick-reply behaviour. `ListQuickReplies` SHALL return the same built-in replies for every `seller_id`, an empty one included, because no seller can configure replies. `SendMessage` SHALL accept `message_type`, `listing_id` and `payload` (LISTING_CARD and QUICK_REPLY), SHALL return them on read, and a plain TEXT message without them SHALL still work. `MarkThreadRead` SHALL clear the caller's unread count; `ListThreads` SHALL report each thread's unread count, `last_message_text` and `last_message_at`. `GetOrCreateThread` SHALL return the same thread for the same buyer, seller and listing. `SendMessage` and `MarkThreadRead` on an unknown thread SHALL return `NotFound`. `sender_name` SHALL be `"User "` plus the first 6 characters of the sender id when the id is longer than 6 characters, and `"Người dùng"` otherwise; this derivation lives in the rpc layer (today in `handler.SendMessage`) and moves with it into `rpc`, not into `chat`.

#### Scenario: Quick replies default to the caller and to seeded defaults
- **WHEN** `ListQuickReplies` is called by a seller with an empty `seller_id`, by a buyer with another seller's id, and without a principal
- **THEN** the first two return the same four built-in replies and the third returns `Unauthenticated`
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
- **WHEN** the user with id `abcdef123456` sends a message
- **THEN** the stored message has `sender_name` `User abcdef`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestSenderNameIsDerivedFromID`

#### Scenario: A short id gets the fallback sender name
- **WHEN** a user with id `abcdef` (6 characters) sends a message, and a user with id `abcdefg` (7 characters) sends another
- **THEN** the first stored message has `sender_name` `Người dùng` and the second `User abcdef`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestSenderNameIsDerivedFromID`

#### Scenario: A non-participant cannot change another pair's unread count
- **WHEN** a third user calls `MarkThreadRead` on a thread whose buyer and seller are other users
- **THEN** the call returns `PermissionDenied` (forbidden, 403 equivalent) and the thread's unread count is unchanged
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestNonParticipantIsDeniedOnEveryThreadRPC`

### Requirement: The outbox table has the SDK v1 schema

The initial migration `0001_init` SHALL create `chat_outbox_events` in the shape of `outbox.SchemaSQL` (columns `topic`, `traceparent`, `seq`; `seq` NOT NULL with a sequence default; indexes `chat_outbox_events_status_idx`, `chat_outbox_events_agg_idx`, `chat_outbox_events_pending_idx`; no v0 claim index), and SHALL have a down file that removes the whole schema of the service. Every later migration SHALL have a down file that restores the schema before it. Published rows older than 7 days SHALL be purged on a schedule.

#### Scenario: The outbox table matches the SDK schema
- **WHEN** all migrations are applied to an empty database
- **THEN** every column and index named in `outbox.SchemaSQL("chat_outbox_events")` exists, `seq` is NOT NULL and the v0 claim index does not exist
- **VERIFIED BY**: `contexts/messaging/chat/internal/store` `TestOutboxSchemaMatchesSDK` (Postgres)

#### Scenario: Every up migration has a down migration
- **WHEN** the embedded migration files are listed
- **THEN** they are `0001_init` and `0002_drop_quick_replies`, each with an up and a down file; after `migrate.Up` the down file of 0002 restores `quick_replies` with its index, and the down file of 0001 then leaves no table, index or sequence of the service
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

### Requirement: A message is capped at 4000 characters

`SendMessage` SHALL return `InvalidArgument` with message `content too long` when `content` has more than 4000 runes, and SHALL store nothing and write no outbox row. A content of exactly 4000 runes SHALL be accepted. `payload` has its own limit (see "A rich message is well formed"). Runes are counted, not bytes, so 4000 Vietnamese characters are accepted.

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
