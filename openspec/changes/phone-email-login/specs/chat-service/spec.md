## MODIFIED Requirements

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
- **WHEN** the user with id `abcdef123456` and no display name sends a message
- **THEN** the stored message has `sender_name` `Người dùng` and no part of the id
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestSendMessageStoresTheDisplayName`

#### Scenario: A short id gets the fallback sender name
- **WHEN** a user with a short id and no display name sends a message, and a user with the display name `An` sends another
- **THEN** the first stored message has `sender_name` `Người dùng` and the second `An`
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestSendMessageStoresTheDisplayName`

#### Scenario: A non-participant cannot change another pair's unread count
- **WHEN** a third user calls `MarkThreadRead` on a thread whose buyer and seller are other users
- **THEN** the call returns `PermissionDenied` (forbidden, 403 equivalent) and the thread's unread count is unchanged
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc` `TestNonParticipantIsDeniedOnEveryThreadRPC`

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
