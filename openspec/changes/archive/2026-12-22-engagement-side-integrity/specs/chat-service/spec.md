## MODIFIED Requirements

### Requirement: Chat RPCs act only for an authenticated thread participant

Every `chat.v1.ChatService` RPC SHALL read the caller from the gateway principal metadata with `auth.RequirePrincipal` and SHALL use the principal id, never a request field, as the acting user. The gateway's anonymous principal (id `anonymous` or type ANONYMOUS) and a missing principal SHALL be rejected with `Unauthenticated`. `GetThreadMessages`, `SendMessage` and `MarkThreadRead` SHALL return `PermissionDenied` when the caller is neither the buyer nor the seller of the thread. `SearchMessages` SHALL return only messages of threads where the caller is a participant, and a blank query SHALL return an empty result without a database query. `GetOrCreateThread` SHALL return `InvalidArgument` for an empty seller id, for an empty listing id and for a seller id equal to the caller, and SHALL accept only the listing's owner as seller (requirement "A thread's seller is the owner of its listing").

#### Scenario: A participant sends and reads a message
- **WHEN** the buyer calls `GetOrCreateThread` for a seller and `SendMessage` with content `hello`, and the seller then calls `GetThreadMessages`
- **THEN** the seller's response contains one message with content `hello` and sender id equal to the buyer id
- **VERIFIED BY**: `team-chat/internal/rpc` `TestChatLifecycleOverGRPC`

#### Scenario: An anonymous caller is rejected
- **WHEN** `ListThreads` is called with principal metadata id `anonymous` and type `anonymous`, and again with no principal metadata
- **THEN** both calls return `Unauthenticated`
- **VERIFIED BY**: `team-chat/internal/rpc` `TestAnonymousAndMissingPrincipalAreUnauthenticated`

#### Scenario: A non-participant cannot read, send or mark read
- **WHEN** a third user calls `GetThreadMessages`, `SendMessage` and `MarkThreadRead` on another pair's thread
- **THEN** each call returns `PermissionDenied` and no message or outbox row is stored
- **VERIFIED BY**: `team-chat/internal/rpc` `TestNonParticipantIsDeniedOnEveryThreadRPC`

#### Scenario: Search is limited to the caller's threads
- **WHEN** two threads of different pairs hold the text `needle` and a participant of the first searches for `needle`
- **THEN** the result contains only the message of the first thread
- **VERIFIED BY**: `team-chat/internal/store` `TestSearchMessagesScopedToParticipant` (Postgres)

#### Scenario: A blank search returns nothing
- **WHEN** `SearchMessages` is called with query `   `
- **THEN** the response has zero messages and zero total, and the repository received no search call
- **VERIFIED BY**: `team-chat/internal/chat` `TestSearchMessagesBlankQueryIsEmpty`

#### Scenario: A thread with oneself or without a seller is rejected
- **WHEN** `GetOrCreateThread` is called with an empty seller id, and again with the caller's own id as seller id
- **THEN** both calls return `InvalidArgument`
- **VERIFIED BY**: `team-chat/internal/rpc` `TestGetOrCreateThreadRejectsEmptyAndSelfSeller`

#### Scenario: A thread without a listing is rejected
- **WHEN** `GetOrCreateThread` is called with a valid seller id and an empty listing id
- **THEN** the call returns `InvalidArgument`, the domain client receives no call, and no thread is stored
- **VERIFIED BY**: `team-chat/internal/rpc` `TestGetOrCreateThreadRequiresListingId`

#### Scenario: An empty message is rejected
- **WHEN** `SendMessage` is called with content `` or with an empty thread id
- **THEN** the call returns `InvalidArgument` and nothing is stored
- **VERIFIED BY**: `team-chat/internal/rpc` `TestSendMessageRejectsEmptyContentAndThread`

### Requirement: Configuration uses the SDK variables and refuses unsafe values

team-chat settings SHALL load with `sdkconfig.Load` into the groups `Runtime`, `GRPC`, `Postgres`, `OTel`, `Kafka` and `Outbox` plus `KAFKA_CHAT_TOPIC` (default `chat.events`). `OTEL_SERVICE_NAME` and `OTEL_EXPORTER_OTLP_ENDPOINT` SHALL stay the OTel group variables, and `Load` SHALL set the service name to `team-chat` when `OTEL_SERVICE_NAME` is empty (the SDK group has no default). In a local ENV with `KAFKA_BROKERS` unset, `Load` SHALL use the SDK default `localhost:9092`; no setting boots the service without a Kafka client. `UPSTREAM_DOMAIN_ADDR` (the team-domain gRPC address, no default) is read into a `Domain` group. `ENV`, `GRPC_PORT`, `DATABASE_URL` and `UPSTREAM_DOMAIN_ADDR` SHALL be required. In a strict `ENV` (staging, prod and their spellings) `Load` SHALL refuse `GRPC_REFLECTION_ENABLED=true` before any group validation and SHALL require `KAFKA_BROKERS`. gRPC reflection SHALL be off unless `GRPC_REFLECTION_ENABLED=true`. `.env.example` SHALL list exactly the `env` tags of `Settings`.

#### Scenario: Required variables are enforced
- **WHEN** settings load with `ENV=local` and no `GRPC_PORT`, and again with no `ENV`
- **THEN** each `Load` returns an error naming the missing variable, and `GRPC_PORT` has no default
- **VERIFIED BY**: `team-chat/internal/config` `TestRequiredVariables`

#### Scenario: A missing domain address is refused
- **WHEN** settings load with `ENV=local`, `GRPC_PORT` and `DATABASE_URL` set and `UPSTREAM_DOMAIN_ADDR` unset
- **THEN** `Load` returns an error naming `UPSTREAM_DOMAIN_ADDR`
- **VERIFIED BY**: `team-chat/internal/config` `TestRequiresUpstreamDomainAddr`

#### Scenario: Defaults match the documented values
- **WHEN** settings load with only `ENV=local`, `GRPC_PORT=50057`, `DATABASE_URL` and `UPSTREAM_DOMAIN_ADDR` set
- **THEN** the chat topic is `chat.events`, outbox poll interval 1s, batch size 100, claim lock 60s, reflection is false, `DB_MAX_CONNS` is 10, shutdown grace is 10s, `LOG_JSON` is true and OTel is disabled even when `OTEL_EXPORTER_OTLP_ENDPOINT` is set
- **VERIFIED BY**: `team-chat/internal/config` `TestDefaults`

#### Scenario: Strict ENV refuses reflection before other validation
- **WHEN** settings load with `ENV=prod`, `GRPC_REFLECTION_ENABLED=true` and no `DATABASE_URL`
- **THEN** `Load` returns an error naming `GRPC_REFLECTION_ENABLED` that does not name `DATABASE_URL`
- **VERIFIED BY**: `team-chat/internal/config` `TestStrictEnvRefusesReflectionFirst`

#### Scenario: Strict ENV requires Kafka brokers
- **WHEN** settings load with `ENV=staging`, `UPSTREAM_DOMAIN_ADDR` set and `KAFKA_BROKERS` unset
- **THEN** `Load` returns an error naming `KAFKA_BROKERS`
- **VERIFIED BY**: `team-chat/internal/config` `TestStrictEnvRequiresKafkaBrokers`

#### Scenario: A local ENV without brokers uses the SDK default broker
- **WHEN** settings load with `ENV=local`, `GRPC_PORT`, `DATABASE_URL` and `UPSTREAM_DOMAIN_ADDR` set and `KAFKA_BROKERS` unset
- **THEN** `Load` succeeds with `KAFKA_BROKERS` resolved to `localhost:9092` by the SDK, and there is no switch that boots without a Kafka client
- **VERIFIED BY**: `team-chat/internal/config` `TestLocalEnvDefaultsKafkaBrokers`

#### Scenario: OTel names keep their variables and the service name default
- **WHEN** settings load with `OTEL_SERVICE_NAME` unset, and again with it set to `chat-x`, and `OTEL_EXPORTER_OTLP_ENDPOINT` set to `http://otel:4317` in both
- **THEN** the OTel service name is `team-chat` and then `chat-x`, the endpoint is `http://otel:4317`, and OTel stays disabled because `OTEL_ENABLED` is unset
- **VERIFIED BY**: `team-chat/internal/config` `TestOTelNamesAndServiceNameDefault`

#### Scenario: Reflection is not served by default
- **WHEN** the gRPC server is built with default settings and a reflection client lists services
- **THEN** the call returns `Unimplemented`
- **VERIFIED BY**: `team-chat/internal/app` `TestReflectionOffByDefault`

#### Scenario: .env.example is in sync
- **WHEN** the `env` tags of `Settings` and the keys of `.env.example` are compared
- **THEN** both sets are equal and none of the removed names (`SERVER_PORT`, `RUNTIME_LOG_LEVEL`, `POSTGRES_HOST`, `KAFKA_ENABLED`, `OUTBOX_ENABLED`, `OUTBOX_MAX_ATTEMPTS`, `UPSTREAM_LISTING_ADDR`) appears
- **VERIFIED BY**: `team-chat/internal/config` `TestEnvExampleInSync`

## ADDED Requirements

### Requirement: A thread's seller is the owner of its listing

`GetOrCreateThread` SHALL require a non-empty `listing_id`, SHALL read the listing from team-domain with `ListingService.GetListing` (address `UPSTREAM_DOMAIN_ADDR`, forwarding the caller's principal, the SDK's fixed 2 s upstream timeout), and SHALL accept `seller_id` only when it equals `listing.seller_id`. A `seller_id` that is not the owner SHALL return `InvalidArgument`; a listing the domain reports as not found (unknown, or not visible to the buyer such as a draft) SHALL return `NotFound`; an unreachable or timed-out domain SHALL return `Unavailable`. No thread and no outbox row SHALL be written on any refusal. The domain client SHALL be created lazily and SHALL NOT be a readiness check. Threads stored before this requirement, including those with an empty `listing_id`, SHALL stay readable and writable by their participants; only `GetOrCreateThread` is stricter. The listing owner check SHALL run after the caller-equals-seller check and before any store access.

#### Scenario: The owner of the listing is accepted as seller
- **WHEN** the buyer calls `GetOrCreateThread` with listing `L1` owned by `S1` and `seller_id` `S1`, twice
- **THEN** both calls return the same thread whose `seller_id` is `S1`, and the domain received `GetListing` for `L1` with the buyer's principal
- **VERIFIED BY**: `team-chat/internal/rpc` `TestChatHandler_GetOrCreateThread`

#### Scenario: Another user cannot be named as seller
- **WHEN** the buyer calls `GetOrCreateThread` with listing `L1` owned by `S1` and `seller_id` `S2`
- **THEN** the call returns `InvalidArgument`, no thread row and no outbox row exist, and the message does not contain `S1`
- **VERIFIED BY**: `team-chat/internal/rpc` `TestGetOrCreateThreadRefusesSellerThatDoesNotOwnListing`

#### Scenario: An unknown or unpublished listing is NotFound
- **WHEN** the domain answers `NotFound` for the listing id
- **THEN** `GetOrCreateThread` returns `NotFound` and no thread is stored
- **VERIFIED BY**: `team-chat/internal/rpc` `TestGetOrCreateThreadListingNotFound`

#### Scenario: A domain outage fails only thread creation
- **WHEN** the domain is unreachable, then a participant calls `SendMessage` on an existing thread and `GetThreadMessages`
- **THEN** `GetOrCreateThread` returns `Unavailable` and the other two calls succeed
- **VERIFIED BY**: `team-chat/internal/rpc` `TestGetOrCreateThreadDomainUnavailable`
- **VERIFIED BY**: `team-chat/internal/app` `TestDomainOutageKeepsReadiness`

#### Scenario: An existing thread without a listing stays usable
- **WHEN** a thread stored with an empty `listing_id` exists and its buyer calls `SendMessage` and `GetThreadMessages`
- **THEN** both succeed and no domain call is made
- **VERIFIED BY**: `team-chat/internal/rpc` `TestThreadWithoutListingStaysUsable`

#### Scenario: An anonymous caller is refused before the domain is asked
- **WHEN** `GetOrCreateThread` is called with the anonymous principal
- **THEN** the call returns `Unauthenticated` and the domain received no call
- **VERIFIED BY**: `team-chat/internal/rpc` `TestGetOrCreateThreadAnonymousSkipsDomain`

### Requirement: A message is capped at 4000 characters

`SendMessage` SHALL return `InvalidArgument` with message `content too long` when `content` has more than 4000 runes, and SHALL store nothing and write no outbox row. A content of exactly 4000 runes SHALL be accepted. `payload` SHALL NOT be capped by the service (the edge bounds the request at 16384 bytes). Runes are counted, not bytes, so 4000 Vietnamese characters are accepted.

#### Scenario: Content above the cap is refused
- **WHEN** a participant calls `SendMessage` with 4001 runes of content
- **THEN** the call returns `InvalidArgument` `content too long`, and no message row and no outbox row exist
- **VERIFIED BY**: `team-chat/internal/rpc` `TestSendMessageRejectsContentOverCap`

#### Scenario: Content at the cap is accepted
- **WHEN** a participant calls `SendMessage` with exactly 4000 runes, each a 3-byte Vietnamese character
- **THEN** the call succeeds and the stored content equals the sent content
- **VERIFIED BY**: `team-chat/internal/rpc` `TestSendMessageAcceptsContentAtCap`

#### Scenario: The cap counts after the participant check
- **WHEN** a non-participant calls `SendMessage` with 4001 runes
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: `team-chat/internal/rpc` `TestSendMessageOverCapNonParticipantDenied`
