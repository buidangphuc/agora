# chat-service Specification

## Purpose
Defines how `chat` starts and migrates, and how its RPCs serve threads, messages and quick replies to the participants of a thread only.

## Requirements

### Requirement: Chat RPCs act only for an authenticated thread participant

Every `chat.v1.ChatService` RPC SHALL read the caller from the gateway principal metadata with `auth.RequirePrincipal` and SHALL use the principal id, never a request field, as the acting user. The gateway's anonymous principal (id `anonymous` or type ANONYMOUS) and a missing principal SHALL be rejected with `Unauthenticated`. `GetThreadMessages`, `SendMessage` and `MarkThreadRead` SHALL return `PermissionDenied` when the caller is neither the buyer nor the seller of the thread. `SearchMessages` SHALL return only messages of threads where the caller is a participant, and a blank query SHALL return an empty result without a database query. `GetOrCreateThread` SHALL return `InvalidArgument` for an empty seller id, for an empty listing id and for a seller id equal to the caller, and SHALL accept only the listing's owner as seller (requirement "A thread's seller is the owner of its listing").

#### Scenario: A participant sends and reads a message
- **WHEN** the buyer calls `GetOrCreateThread` for a seller and `SendMessage` with content `hello`, and the seller then calls `GetThreadMessages`
- **THEN** the seller's response contains one message with content `hello` and sender id equal to the buyer id
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestChatLifecycleOverGRPC`

#### Scenario: An anonymous caller is rejected
- **WHEN** `ListThreads` is called with principal metadata id `anonymous` and type `anonymous`, and again with no principal metadata
- **THEN** both calls return `Unauthenticated`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestAnonymousAndMissingPrincipalAreUnauthenticated`

#### Scenario: A non-participant cannot read, send or mark read
- **WHEN** a third user calls `GetThreadMessages`, `SendMessage` and `MarkThreadRead` on another pair's thread
- **THEN** each call returns `PermissionDenied` and no message or outbox row is stored
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestNonParticipantIsDeniedOnEveryThreadRPC`

#### Scenario: Search is limited to the caller's threads
- **WHEN** two threads of different pairs hold the text `needle` and a participant of the first searches for `needle`
- **THEN** the result contains only the message of the first thread
- **VERIFIED BY**: `contexts/messaging/chat/internal/store` `TestSearchMessagesScopedToParticipant` (Postgres)

#### Scenario: A blank search returns nothing
- **WHEN** `SearchMessages` is called with query `   `
- **THEN** the response has zero messages and zero total, and the repository received no search call
- **VERIFIED BY**: `contexts/messaging/chat/internal/chat` `TestSearchMessagesBlankQueryIsEmpty`

#### Scenario: A thread with oneself or without a seller is rejected
- **WHEN** `GetOrCreateThread` is called with an empty seller id, and again with the caller's own id as seller id
- **THEN** both calls return `InvalidArgument`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestGetOrCreateThreadRejectsEmptyAndSelfSeller`

#### Scenario: A thread without a listing is rejected
- **WHEN** `GetOrCreateThread` is called with a valid seller id and an empty listing id
- **THEN** the call returns `InvalidArgument`, the domain client receives no call, and no thread is stored
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestGetOrCreateThreadRequiresListingId`

#### Scenario: An empty message is rejected
- **WHEN** `SendMessage` is called with content `` or with an empty thread id
- **THEN** the call returns `InvalidArgument` and nothing is stored
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestSendMessageRejectsEmptyContentAndThread`

### Requirement: Page sizes keep their defaults and maximum

The rpc layer SHALL resolve the page parameters of `ListThreads`, `GetThreadMessages` and `SearchMessages` once, before calling `chat`. A page size below 1 or above 100 SHALL be replaced by the default (20 for `ListThreads`, 50 for `GetThreadMessages` and `SearchMessages`); a page size from 1 to 100 SHALL be honoured. A cursor that is empty, non-numeric or below 1 SHALL be treated as page 1. The page cursor SHALL stay the decimal page number: `next_cursor` is `page+1` as a decimal string when `page * effective_page_size` is below the total, and empty otherwise, where the effective page size is the one after the fallback and the same one used for the query offset. This corrects today's handler, which computes `next_cursor` with the requested size (for example 101) while the query uses the default.

#### Scenario: Page size defaults apply
- **WHEN** `ListThreads`, `GetThreadMessages` and `SearchMessages` are called with page size 0 over 120 rows each
- **THEN** `ListThreads` returns 20 rows and the other two return 50 rows each, and all three report the total 120
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestPageSizeDefaults`

#### Scenario: A page size that exceeds the maximum is rejected in favour of the default
- **WHEN** `GetThreadMessages` is called with page size 101 and page 0 over 120 rows
- **THEN** it returns 50 rows from offset 0 and does not honour the value 101
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestPageSizeAboveMaximumUsesDefault`

#### Scenario: Next cursor uses the effective page size
- **WHEN** `GetThreadMessages` is called with page size 101 and cursor `2` over 120 rows
- **THEN** it returns 50 rows from offset 50 and `next_cursor` is `3`, because 2 * 50 is below 120
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestNextCursorUsesEffectivePageSize`

#### Scenario: The page size boundaries are 1 and 100
- **WHEN** `GetThreadMessages` is called with page size 100, then 1, then 0 over 120 rows
- **THEN** the responses hold 100 rows, 1 row and 50 rows, and the first `next_cursor` is `2`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestPageSizeBoundaries`

#### Scenario: ListThreads paginates with its own default
- **WHEN** `ListThreads` is called with page size 101 and cursor `2` over 50 threads, and again with page size 0 and cursor `3`
- **THEN** the first returns 20 rows from offset 20 with `next_cursor` `3`, and the second returns 10 rows with an empty `next_cursor`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestListThreadsPagination`

#### Scenario: SearchMessages paginates with its own default
- **WHEN** `SearchMessages` is called with page size 101 and cursor `2` over 120 matches, and again with cursor `abc` and page size -1
- **THEN** the first returns 50 rows from offset 50 with `next_cursor` `3`, and the second returns the first 50 rows with `next_cursor` `2`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestSearchMessagesPagination`

#### Scenario: The cursor is the next page number
- **WHEN** `GetThreadMessages` is called with page size 50 and no cursor over 120 rows, then with the returned cursor
- **THEN** the first `next_cursor` is `2`, the second is `3`, and the third response has an empty `next_cursor`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestNextCursorIsNextPageNumber`

#### Scenario: Bad cursor and negative page size fall back
- **WHEN** `GetThreadMessages` is called with cursor `abc`, and again with cursor `0`, each with page size -1 over 120 rows
- **THEN** both return page 1 (offset 0) with 50 rows, the default size, and `next_cursor` is `2`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestBadCursorAndNegativePageSizeFallBack`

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

### Requirement: Every stored message yields exactly one chat.events record, delivered in thread order

`SendMessage` SHALL write the message, update the thread and insert one outbox row in `chat_outbox_events` in one database transaction; the row SHALL carry a `platform.events.v1.EventEnvelope` with `event_id` deterministic from the message id, type `platform.chat.v1.ChatMessage`, the recipient id and seller id, and `aggregate_id` equal to the thread id. A failure to build or insert the row SHALL roll back the message. The relayer SHALL be an `outbox.Relayer` that is always running, SHALL publish to `KAFKA_CHAT_TOPIC` keyed by thread id, SHALL keep the order of one thread by `seq`, and SHALL have no attempt limit: a failed publish SHALL retry with capped backoff and a row SHALL be parked only after a permanent record error.

#### Scenario: A message and its event commit together
- **WHEN** the buyer sends a message with recipient the seller
- **THEN** one message row and one outbox row exist, and the envelope's payload decodes to a `ChatMessage` with that recipient id and the thread's seller id
- **VERIFIED BY**: `contexts/messaging/chat/internal/store` `TestSaveMessageIsAtomicWithOutbox` (Postgres)

#### Scenario: A failed outbox insert stores nothing
- **WHEN** the outbox row builder returns an error while a message is saved
- **THEN** the call returns an error and neither the message nor an outbox row exists
- **VERIFIED BY**: `contexts/messaging/chat/internal/store` `TestSaveMessageRollsBackWhenOutboxFails` (Postgres)

#### Scenario: A message sent while Kafka is down is delivered after recovery
- **WHEN** a message is stored while the publisher fails 25 consecutive attempts, and then the publisher succeeds
- **THEN** the row is published once, still pending after the 10th failure (relayer backoff set to base 10 ms and cap 50 ms in the test, so the run is bounded at 5 s; the SDK default cap is 5 minutes), never parked, and the record key equals the thread id
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestRelayerHasNoAttemptLimit` (Postgres, `testkit.Recorder`)

#### Scenario: A permanent record error parks the row only
- **WHEN** the publisher returns an `outbox.Permanent` error for one row while another thread has a pending row
- **THEN** the first row's status is `failed`, and the other thread's row is published
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestPermanentErrorParksOneRowOnly` (Postgres, `testkit.Recorder`)

#### Scenario: Messages of one thread publish in send order
- **WHEN** five messages of one thread are sent, the first publish attempt fails and later ones succeed
- **THEN** the records arrive in the order the messages were stored
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestThreadEventsPublishInSendOrder` (Postgres, `testkit.Recorder`)

#### Scenario: A denied sender writes no event
- **WHEN** a user who is not a participant calls `SendMessage` and receives `PermissionDenied` (unauthorized)
- **THEN** the outbox table holds no row for that call
- **VERIFIED BY**: `contexts/messaging/chat/internal/chat` `TestDeniedSenderEnqueuesNoEvent`

#### Scenario: The event id is stable per message
- **WHEN** `BuildMessageOutboxRow` runs twice for the same message id
- **THEN** both rows have the same `EventID` and the second insert is a no-op
- **VERIFIED BY**: `contexts/messaging/chat/internal/events` `TestEventIDIsDeterministicPerMessage`

#### Scenario: The event carries the caller and request id
- **WHEN** `BuildMessageOutboxRow` runs with a context holding principal `u1` and request id `r1`
- **THEN** the envelope has principal id `u1`, `request_id` `r1`, and the row's `RequestID` is `r1`
- **VERIFIED BY**: `contexts/messaging/chat/internal/events` `TestEnvelopeCarriesPrincipalAndRequestID`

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

### Requirement: Postgres, Kafka and the relayer are always on and there is no runtime fallback

`chat` SHALL NOT read `DATABASE_ENABLED`, `KAFKA_ENABLED`, `OUTBOX_ENABLED` or any other variable that switches a dependency off. `app.Run` SHALL fail with an error naming the dependency when the database is unreachable or the Kafka client cannot be built, in every `ENV`, and SHALL NOT start the gRPC server in that case. No non-test source file SHALL define or construct an in-memory repository, an in-memory outbox or a no-op publisher.

#### Scenario: An unreachable database fails boot in a local ENV
- **WHEN** `app.Run` starts with `ENV=local` and a `DATABASE_URL` that refuses connections
- **THEN** it returns an error containing `open database` within 10 seconds and nothing listens on the gRPC port
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestRunFailsWhenDatabaseUnreachable`

#### Scenario: A Kafka client that cannot be built fails boot
- **WHEN** `app.Run` starts with a publisher factory that returns an error
- **THEN** it returns an error containing `kafka publisher`, the pool is closed and nothing listens on the gRPC port
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestRunFailsWhenPublisherCannotBeBuilt`

#### Scenario: Removed enable flags are ignored
- **WHEN** settings load with `DATABASE_ENABLED=false`, `KAFKA_ENABLED=false`, `OUTBOX_ENABLED=false` and no `DATABASE_URL`
- **THEN** `config.Load` returns an error naming `DATABASE_URL`
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestRemovedEnableFlagsAreIgnored`

#### Scenario: No source reads an enable flag or builds a fallback
- **WHEN** the string literals and identifiers of every non-test `.go` file under `chat` are scanned
- **THEN** the only name ending in `_ENABLED` is `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`, and no `NewInMemory`, `Noop` or `RequireDurableStorage` identifier exists
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestNoEnableFlagOrFallbackInSource`

### Requirement: Configuration uses the SDK variables and refuses unsafe values

`chat` settings SHALL load with `sdkconfig.Load` into the groups `Runtime`, `GRPC`, `Postgres`, `OTel`, `Kafka` and `Outbox` plus `KAFKA_CHAT_TOPIC` (default `chat.events`). `OTEL_SERVICE_NAME` and `OTEL_EXPORTER_OTLP_ENDPOINT` SHALL stay the OTel group variables, and `Load` SHALL set the service name to `chat` when `OTEL_SERVICE_NAME` is empty (the SDK group has no default). In a local ENV with `KAFKA_BROKERS` unset, `Load` SHALL use the SDK default `localhost:9092`; no setting boots the service without a Kafka client. `UPSTREAM_LISTING_ADDR` (the `listing` gRPC address, no default) is read into a `Domain` group and `UPSTREAM_IDENTITY_ADDR` (the `identity` gRPC address, no default) into an `Identity` group. `ENV`, `GRPC_PORT`, `DATABASE_URL`, `UPSTREAM_LISTING_ADDR` and `UPSTREAM_IDENTITY_ADDR` SHALL be required. In a strict `ENV` (staging, prod and their spellings) `Load` SHALL refuse `GRPC_REFLECTION_ENABLED=true` before any group validation and SHALL require `KAFKA_BROKERS`. gRPC reflection SHALL be off unless `GRPC_REFLECTION_ENABLED=true`. `.env.example` SHALL list exactly the `env` tags of `Settings`.

#### Scenario: Required variables are enforced
- **WHEN** settings load with `ENV=local` and no `GRPC_PORT`, and again with no `ENV`
- **THEN** each `Load` returns an error naming the missing variable, and `GRPC_PORT` has no default
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestRequiredVariables`

#### Scenario: A missing domain address is refused
- **WHEN** settings load with `ENV=local`, `GRPC_PORT` and `DATABASE_URL` set and `UPSTREAM_LISTING_ADDR` unset
- **THEN** `Load` returns an error naming `UPSTREAM_LISTING_ADDR`
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestRequiresUpstreamDomainAddr`

#### Scenario: Defaults match the documented values
- **WHEN** settings load with only `ENV=local`, `GRPC_PORT=50057`, `DATABASE_URL`, `UPSTREAM_LISTING_ADDR` and `UPSTREAM_IDENTITY_ADDR` set
- **THEN** the chat topic is `chat.events`, outbox poll interval 1s, batch size 100, claim lock 60s, reflection is false, `DB_MAX_CONNS` is 10, shutdown grace is 10s, `LOG_JSON` is true and OTel is disabled even when `OTEL_EXPORTER_OTLP_ENDPOINT` is set
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestDefaults`

#### Scenario: Strict ENV refuses reflection before other validation
- **WHEN** settings load with `ENV=prod`, `GRPC_REFLECTION_ENABLED=true` and no `DATABASE_URL`
- **THEN** `Load` returns an error naming `GRPC_REFLECTION_ENABLED` that does not name `DATABASE_URL`
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestStrictEnvRefusesReflectionFirst`

#### Scenario: Strict ENV requires Kafka brokers
- **WHEN** settings load with `ENV=staging`, `UPSTREAM_LISTING_ADDR` set and `KAFKA_BROKERS` unset
- **THEN** `Load` returns an error naming `KAFKA_BROKERS`
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestStrictEnvRequiresKafkaBrokers`

#### Scenario: A local ENV without brokers uses the SDK default broker
- **WHEN** settings load with `ENV=local`, `GRPC_PORT`, `DATABASE_URL`, `UPSTREAM_LISTING_ADDR` and `UPSTREAM_IDENTITY_ADDR` set and `KAFKA_BROKERS` unset
- **THEN** `Load` succeeds with `KAFKA_BROKERS` resolved to `localhost:9092` by the SDK, and there is no switch that boots without a Kafka client
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestLocalEnvDefaultsKafkaBrokers`

#### Scenario: OTel names keep their variables and the service name default
- **WHEN** settings load with `OTEL_SERVICE_NAME` unset, and again with it set to `chat-x`, and `OTEL_EXPORTER_OTLP_ENDPOINT` set to `http://otel:4317` in both
- **THEN** the OTel service name is `chat` and then `chat-x`, the endpoint is `http://otel:4317`, and OTel stays disabled because `OTEL_ENABLED` is unset
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestOTelNamesAndServiceNameDefault`

#### Scenario: Reflection is not served by default
- **WHEN** the gRPC server is built with default settings and a reflection client lists services
- **THEN** the call returns `Unimplemented`
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestReflectionOffByDefault`

#### Scenario: .env.example is in sync
- **WHEN** the `env` tags of `Settings` and the keys of `.env.example` are compared
- **THEN** both sets are equal and none of the removed names (`SERVER_PORT`, `RUNTIME_LOG_LEVEL`, `POSTGRES_HOST`, `KAFKA_ENABLED`, `OUTBOX_ENABLED`, `OUTBOX_MAX_ATTEMPTS`, `UPSTREAM_LISTING_ADDR`) appears
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestEnvExampleInSync`

### Requirement: Readiness depends on Postgres only and liveness on nothing

The service SHALL register one readiness check, `postgres.Checker(pool)`, and no Kafka check. The overall health status SHALL be SERVING while Postgres answers and NOT_SERVING within two health intervals after it stops answering (2 s with a 1 s health interval in tests; `healthx.DefaultInterval` is 5 s in production). The `liveness` health service SHALL be SERVING from construction regardless of any check and NOT_SERVING only after drain at shutdown.

#### Scenario: A Kafka outage keeps the service ready
- **WHEN** the publisher fails every attempt and `SendMessage` is called
- **THEN** the call succeeds and the overall health status stays SERVING
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestKafkaOutageKeepsReadiness` (Postgres)

#### Scenario: A Postgres outage flips readiness but not liveness
- **WHEN** the pool is closed while the service runs
- **THEN** within 2 s (health interval 1 s) the overall status is NOT_SERVING and the `liveness` status is SERVING
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestPostgresOutageFlipsReadinessNotLiveness` (Postgres)

#### Scenario: Shutdown drains health before stopping gRPC
- **WHEN** the context ends while a `SendMessage` is in flight and `SHUTDOWN_DRAIN_DELAY` is 200ms
- **THEN** the overall and `liveness` status become NOT_SERVING before the gRPC server stops, the in-flight call completes, and the relayer stops after the server
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestShutdownOrder` (Postgres)

### Requirement: Errors reach callers without internal detail

An error that is not a gRPC status or a known domain error SHALL be logged server-side and returned as `Internal` with the message `internal error`; driver, SQL and user-id text SHALL NOT appear in the message. A cancelled request SHALL return `Canceled` and an expired deadline `DeadlineExceeded`. A unique violation (SQLSTATE 23505) SHALL return `AlreadyExists`. `chat.ErrUnauthorizedChat` SHALL map to `PermissionDenied` and `store.ErrThreadNotFound` to `NotFound`.

#### Scenario: A database error is masked
- **WHEN** the repository returns an error containing `pq: relation "chat_messages" does not exist`
- **THEN** the caller receives `Internal` with message `internal error` and the text `chat_messages` appears only in the server log
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestInternalErrorIsMasked`

#### Scenario: Cancellation and deadline are not Internal
- **WHEN** the repository returns `context.Canceled`, and again `context.DeadlineExceeded`
- **THEN** the codes are `Canceled` and `DeadlineExceeded`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestContextErrorsKeepTheirCodes`

#### Scenario: A unique violation is AlreadyExists
- **WHEN** the repository returns a `pgconn.PgError` with code `23505`
- **THEN** the code is `AlreadyExists`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestUniqueViolationIsAlreadyExists`

#### Scenario: A non-participant gets PermissionDenied without thread detail
- **WHEN** a non-participant calls `GetThreadMessages` on an existing thread
- **THEN** the code is `PermissionDenied` (forbidden) and the message does not contain the buyer id or the seller id
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestPermissionDeniedLeaksNoParticipantIDs`

#### Scenario: An unknown thread is NotFound
- **WHEN** `GetThreadMessages` is called with a thread id that does not exist
- **THEN** the code is `NotFound`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestUnknownThreadIsNotFound`

### Requirement: Message content never reaches logs

`chat` SHALL NOT write message `content`, `payload` or `sender_name`, or the Kafka record key, to any log record, including error logs.

#### Scenario: A sent message leaves no content in the logs
- **WHEN** a message with content `s3cret-needle` and sender name `Ana Nguyen` is sent, relayed, and one repository call fails
- **THEN** the captured log output contains neither `s3cret-needle` nor `Ana Nguyen`
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestLogsNeverContainMessageContent` (Postgres)

### Requirement: Personal data handling is unchanged

Message content, `payload`, `sender_name` and the thread participant ids are personal data processed to deliver messages between a buyer and a seller; the basis is legitimate interest (settled in design Clarifications) and retention is unchanged by this change. Outbox payloads and logs SHALL carry no more personal data than today.

#### Scenario: The event envelope carries no more than today
- **WHEN** `BuildMessageOutboxRow` builds a row for a message with content `s3cret-needle`
- **THEN** the envelope payload decodes to a `ChatMessage` holding exactly the fields it holds on main and its bytes do not contain `s3cret-needle` unless `ChatMessage` already carries content on main
- **VERIFIED BY**: `contexts/messaging/chat/internal/events` `TestEnvelopeCarriesNoMoreThanToday`

#### Scenario: A non-participant cannot obtain message content
- **WHEN** a third user calls `GetThreadMessages` on a thread holding `s3cret-needle`
- **THEN** the call returns `PermissionDenied` (forbidden, not a participant) and the response carries no message
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestPermissionDeniedLeaksNoParticipantIDs`

### Requirement: A thread's seller is the owner of its listing

`GetOrCreateThread` SHALL require a non-empty `listing_id`, SHALL read the listing from `listing` with `ListingService.GetListing` (address `UPSTREAM_LISTING_ADDR`, forwarding the caller's principal, the SDK's fixed 2 s upstream timeout), and SHALL accept `seller_id` only when it equals `listing.seller_id`. A `seller_id` that is not the owner SHALL return `InvalidArgument`; a listing the domain reports as not found (unknown, or not visible to the buyer such as a draft) SHALL return `NotFound`; an unreachable or timed-out domain SHALL return `Unavailable`. No thread and no outbox row SHALL be written on any refusal. The domain client SHALL be created lazily and SHALL NOT be a readiness check. Threads stored before this requirement, including those with an empty `listing_id`, SHALL stay readable and writable by their participants; only `GetOrCreateThread` is stricter. The listing owner check SHALL run after the caller-equals-seller check and before any store access.

#### Scenario: The owner of the listing is accepted as seller
- **WHEN** the buyer calls `GetOrCreateThread` with listing `L1` owned by `S1` and `seller_id` `S1`, twice
- **THEN** both calls return the same thread whose `seller_id` is `S1`, and the domain received `GetListing` for `L1` with the buyer's principal
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestChatHandler_GetOrCreateThread`

#### Scenario: Another user cannot be named as seller
- **WHEN** the buyer calls `GetOrCreateThread` with listing `L1` owned by `S1` and `seller_id` `S2`
- **THEN** the call returns `InvalidArgument`, no thread row and no outbox row exist, and the message does not contain `S1`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestGetOrCreateThreadRefusesSellerThatDoesNotOwnListing`

#### Scenario: An unknown or unpublished listing is NotFound
- **WHEN** the domain answers `NotFound` for the listing id
- **THEN** `GetOrCreateThread` returns `NotFound` and no thread is stored
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestGetOrCreateThreadListingNotFound`

#### Scenario: A domain outage fails only thread creation
- **WHEN** the domain is unreachable, then a participant calls `SendMessage` on an existing thread and `GetThreadMessages`
- **THEN** `GetOrCreateThread` returns `Unavailable` and the other two calls succeed
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestGetOrCreateThreadDomainUnavailable`
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestDomainOutageKeepsReadiness`

#### Scenario: An existing thread without a listing stays usable
- **WHEN** a thread stored with an empty `listing_id` exists and its buyer calls `SendMessage` and `GetThreadMessages`
- **THEN** both succeed and no domain call is made
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestThreadWithoutListingStaysUsable`

#### Scenario: An anonymous caller is refused before the domain is asked
- **WHEN** `GetOrCreateThread` is called with the anonymous principal
- **THEN** the call returns `Unauthenticated` and the domain received no call
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestGetOrCreateThreadAnonymousSkipsDomain`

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

### Requirement: chat is a unit of the root module and shares its make and lint files

`contexts/messaging/chat` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/messaging/chat` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only load settings and call `internal/app.Run`.

#### Scenario: Make and lint files are referenced, not copied
- **WHEN** the files of `chat` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk`, `third_party` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestSharedMakeAndLintAreReferenced`

#### Scenario: main stays a thin entry point
- **WHEN** `cmd/server/main.go` is read
- **THEN** it imports `internal/app` and `internal/config`, calls `app.Run`, and defines no other function than `main` and `run`
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestMainOnlyCallsAppRun`

### Requirement: A thread shows the product it is about

When `GetOrCreateThread` creates a thread it SHALL store the title and the first image key that `listing` returned in the same
`GetListing` response that names the seller, and SHALL make no other call for them. They are a snapshot: a later change of
the listing SHALL NOT change an existing thread, and only the erasure of the seller clears them (`chat-user-erasure`). The buyer app SHALL show the picture in the thread list and in the thread
header, and the shop or buyer icon when there is no picture. Only the two participants read a thread, as before.

#### Scenario: A new thread shows the product's title and picture
- **WHEN** a buyer opens a thread with a seller on a listing that has a title and a picture, then opens the inbox of the buyer app
- **THEN** the inbox shows that title and that picture
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `shows the product picture in the thread list and the header`; `contexts/messaging/chat/internal/app/run_test.go` `TestNewThreadStoresTheListingTitleAndFirstImage`; `contexts/messaging/chat/internal/upstream/domain_test.go` `TestReadListingReturnsSellerTitleFirstImageAndForwardsPrincipal`; `apps/buyer/src/lib/gateway/chat.test.ts` `resolves the stored image key to a picture URL and keeps no image empty`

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

### Requirement: A thread is read from its newest message back

`GetThreadMessages` SHALL count its pages from the newest message: page 1 SHALL hold the newest messages of the thread, and
each further page the messages directly before the page in front of it. Inside a page the messages SHALL be ordered oldest
first. The order SHALL be by creation time and then by message id, so that messages with an equal time have one fixed place.
While no message is added, the pages of a thread SHALL hold every message exactly once. A message that arrives between two
reads moves older messages to later pages, so a later page can repeat messages but SHALL NOT skip one.

#### Scenario: The first page holds the newest messages
- **WHEN** a thread holds 60 messages and a participant reads it without a cursor
- **THEN** the page holds messages 11 to 60 in this order, the total is 60, and the next page holds messages 1 to 10 in this order
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/chat_pg_test.go` `TestThreadPagesStartAtTheNewestMessage`

#### Scenario: Equal timestamps give no gap and no repeat
- **WHEN** a thread holds 60 messages with the same creation time and is read in pages of 7
- **THEN** the pages together hold every message exactly once, and page after page the ids go down
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/chat_pg_test.go` `TestThreadPagesWithEqualTimestampsHaveNoGapOrRepeat`

#### Scenario: The cursor walks back in time
- **WHEN** a participant reads a thread of 120 messages with page size 50, following the returned cursors
- **THEN** the pages hold messages 71 to 120, 21 to 70 and 1 to 20, and the last one has no cursor
- **VERIFIED BY**: `contexts/messaging/chat/internal/app/run_test.go` `TestThreadCursorWalksBackInTime`

### Requirement: The buyer app shows the newest messages of a long thread and loads older ones on request

The buyer app SHALL open a thread at its newest page. While the thread has older messages that are not loaded, the app SHALL
show the button "Xem tin nhắn cũ hơn" above the first message. The button SHALL add the older messages above the loaded ones,
each message once, and SHALL keep the reading position. The periodic refresh SHALL merge the newest page into the loaded
messages by message id: a new or changed message appears and loaded older messages stay. When the newest page shares no
message with the loaded ones, it SHALL replace them, so that no gap is hidden. A failed load SHALL say so and keep the button.

#### Scenario: A long conversation shows its newest messages and loads older ones on request
- **WHEN** a buyer opens a conversation of 60 messages in the buyer app, then presses "Xem tin nhắn cũ hơn", and the seller then sends message 61
- **THEN** message 59 is shown and message 10 is not; after the button message 1 is shown; message 61 appears without a reload and message 1 stays
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `adds the older page above the loaded messages and drops the button on the last page`, `keeps loaded older messages when a refresh brings a new message`; `apps/buyer/src/lib/gateway/chat.test.ts` `getThreadMessages maps the newest page and its cursor`, `getOlderMessages asks for the page of the cursor and lets errors through`; `contexts/messaging/chat/internal/store/chat_pg_test.go` `TestThreadPagesStartAtTheNewestMessage`; `contexts/messaging/chat/internal/app/run_test.go` `TestThreadCursorWalksBackInTime`

#### Scenario: The older page is added above the loaded messages
- **WHEN** the reader presses the button on a thread with one more page, and the older page repeats a message that is already loaded
- **THEN** the older messages stand above the loaded ones, the repeated message is shown once, and the button is gone
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `adds the older page above the loaded messages and drops the button on the last page`

#### Scenario: A page that holds only loaded messages is skipped
- **WHEN** so many messages arrived that the next page repeats only loaded messages
- **THEN** the same press loads the page after it
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `goes on to the next page when a page holds only loaded messages`

#### Scenario: A refresh keeps the loaded older messages
- **WHEN** older messages are loaded and a refresh, or a new render of the page, brings a newest page with a new message
- **THEN** the new message appears at the end and the older messages stay
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `keeps loaded older messages when a refresh brings a new message`, `apps/buyer/src/features/chat/Chat.test.tsx` `keeps loaded older messages when the page renders again`

#### Scenario: A newest page without a shared message replaces the list
- **WHEN** a refresh brings a newest page that shares no message with the loaded ones
- **THEN** only the newest page is shown, with the button for the messages before it
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `replaces the list when the newest page shares no message with it`

#### Scenario: A failed load keeps the button
- **WHEN** the call for the older page fails
- **THEN** the loaded messages stay, an error is shown, and a second press tries the same page again
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `keeps the button and says so when the older page does not load`

#### Scenario: An older page of another thread is dropped
- **WHEN** the reader presses the button and opens another thread before the older page arrives
- **THEN** no message of the first thread is shown in the second
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `drops an older page that arrives after a thread switch`

#### Scenario: Loading older messages keeps the reading position
- **WHEN** an older page is added above the loaded messages
- **THEN** the distance from the reading position to the end of the conversation stays the same, and only a new last message scrolls to the end
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `keeps the reading position when older messages are added`

### Requirement: chat never migrates at boot

`app.Run` SHALL NOT run any DDL; a service started against an unmigrated database SHALL make `SendMessage` fail with `Internal` and SHALL NOT create any table.

#### Scenario: Service boot never migrates
- **WHEN** `app.Run` starts against an empty database with no tables
- **THEN** no table is created (`chat_outbox_events` does not exist and `schema_migrations` is empty after boot) and a `SendMessage` returns `Internal` with the text `internal error`
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestBootDoesNotMigrate` (Postgres)

### Requirement: The buyer app keeps an open conversation up to date over a live stream

While a conversation is open in a visible tab, the buyer app SHALL hold one `/api/events/live` stream for the room of that
thread and SHALL read the newest page when the stream opens and on each hint. Hints that arrive during a read SHALL be joined
into one further read. The app SHALL also read the newest page every 30 seconds while the stream is open and every 4 seconds
while it is not. When the stream closes or sends `unauthenticated`, the app SHALL first read the newest page, which renews the
session, and then open the stream again after 1, 2, 4 and 8 seconds; after 5 failures in a row it SHALL stop until the thread
changes or the tab is shown again. A hidden tab SHALL hold no stream and make no reads. A page that arrives after a switch to
another thread SHALL be dropped.

#### Scenario: A seller's message appears in the open conversation of the buyer
- **WHEN** a buyer has a conversation open in the buyer app with its live stream connected, and the seller sends a message
- **THEN** the message shows in the browser of the buyer within 10 seconds, without a reload and before the 30-second poll
- **VERIFIED BY**: e2e `e2e/tests/e2e/features/chat/chat_live_push.feature` `A seller's message appears in the open conversation of the buyer`

#### Scenario: A hint reads the newest page once
- **WHEN** the stream opens, and then one hint arrives
- **THEN** the app reads the newest page once for each and shows the new message
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `reads the newest page when the stream opens and once per hint`

#### Scenario: Hints during a read are joined
- **WHEN** ten hints arrive while the newest page is being read
- **THEN** exactly one more read follows
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `joins the hints that arrive during a read into one more read`

#### Scenario: The poll slows down while the stream is open
- **WHEN** the stream is not open yet, then opens, then closes
- **THEN** the newest page is read every 4 seconds, then every 30 seconds, then every 4 seconds again
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `polls every 4 seconds without a stream and every 30 seconds with one`

#### Scenario: A lost stream is opened again after a read
- **WHEN** the stream closes, or sends the `unauthenticated` event
- **THEN** the app closes it, reads the newest page, and only after that read opens a new stream
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `reads the newest page before it opens a closed stream again`, `opens the stream again after the unauthenticated event`

#### Scenario: Five failures in a row end the attempts
- **WHEN** the stream fails five times in a row without opening
- **THEN** no sixth stream is opened, the 4-second poll goes on, and showing the tab again starts a new attempt
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `waits longer after each failure and stops after five`

#### Scenario: A hidden tab holds no stream
- **WHEN** the tab is hidden for a minute and then shown
- **THEN** the stream is closed and nothing is read while it is hidden, and a new stream is opened when it is shown
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `closes the stream of a hidden tab and opens it when shown`

#### Scenario: A page of another thread is dropped
- **WHEN** the reader opens another thread while a page of the first one is still being read
- **THEN** no message of the first thread is shown in the second
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `drops a page of the first thread that arrives after a switch`, `keeps the open thread when the page renders the first thread again`

### Requirement: A sent message stays on the screen until the server returns it

The buyer app SHALL show a sent message at once and SHALL keep it at the end of the conversation through every refresh until a
page holds the server copy, which SHALL replace it, so that the message is shown exactly once. A message that could not be sent
SHALL be removed.

#### Scenario: A refresh during a send keeps the message
- **WHEN** a refresh without the sent message arrives before and after the send is confirmed, and then one with it
- **THEN** the message is shown exactly once each time
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `keeps a sent message through refreshes until the server copy arrives`

#### Scenario: The server copy arrives before the send is confirmed
- **WHEN** a refresh brings the server copy and the send is confirmed after it
- **THEN** the message is shown once after the confirmation
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `shows a message once when its server copy arrives before the confirmation`

#### Scenario: A message that could not be sent is removed
- **WHEN** the send fails
- **THEN** the message is no longer shown
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `removes a message that could not be sent`

### Requirement: The chat claims no presence

The buyer chat SHALL show no "Trực tuyến" label and no online dot, and the chat bubble SHALL NOT pulse.

#### Scenario: The chat claims no one is online
- **WHEN** a buyer opens a conversation
- **THEN** no online label or dot is shown
- **VERIFIED BY**: `apps/buyer/src/features/chat/ChatView.test.tsx` `claims no one is online`

#### Scenario: The chat bubble does not pulse
- **WHEN** the bubble is drawn
- **THEN** it does not pulse
- **VERIFIED BY**: `apps/buyer/src/components/ui/FloatingChatBubble.test.tsx` `shows no pulse, because no presence data stands behind it`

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
