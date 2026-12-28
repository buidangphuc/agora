## MODIFIED Requirements

### Requirement: Settings load from the environment with no dependency enable flags

`config.Load` SHALL build `Settings` from the SDK groups `Runtime`, `GRPC`, `Postgres`, `OTel`, `Kafka` and `LogKeyFP` plus the service fields `LOW_STOCK_THRESHOLD` (default 5), the topic, DLQ topic and consumer-group names of the listing, chat and order consumers (unchanged names and defaults), `UPSTREAM_SHOP_ADDR` and `UPSTREAM_IDENTITY_ADDR`. It SHALL fail before any resource is opened when `ENV`, `GRPC_PORT` or `DATABASE_URL` is unset, when `KAFKA_BROKERS` or `LOG_KEY_FP_SECRET` is unset in a strict ENV (staging, prod), when `UPSTREAM_SHOP_ADDR` or `UPSTREAM_IDENTITY_ADDR` is unset in any ENV (required, no default and no fallback mode), or when `LOW_STOCK_THRESHOLD` is not an integer in [0, 2147483647]. The service SHALL NOT read `DATABASE_ENABLED`, `KAFKA_ENABLED` or any other dependency enable flag; the only `*_ENABLED` keys are `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED` (default false, refused when `ENV` is strict). `.env.example` SHALL list exactly the keys `Settings` reads.

#### Scenario: A missing DATABASE_URL fails load
- **WHEN** `Load` runs with `ENV=local`, `GRPC_PORT=50058` and no `DATABASE_URL`
- **THEN** it returns an error that names `DATABASE_URL`
- **VERIFIED BY**: `notification` `internal/config` `TestLoadRejectsMissingDatabaseURL`

#### Scenario: Kafka brokers and the key fingerprint secret are required in a strict ENV
- **WHEN** `Load` runs with `ENV=staging` and `KAFKA_BROKERS` unset, then again with `KAFKA_BROKERS` set and `LOG_KEY_FP_SECRET` unset
- **THEN** each call returns an error naming the missing key, and with `ENV=local` both load with the SDK local defaults
- **VERIFIED BY**: `notification` `internal/config` `TestLoadRequiresKafkaBrokersAndKeyFPSecretInStrictEnv`

#### Scenario: Upstream addresses are required in every ENV
- **WHEN** `Load` runs with `ENV=prod` and `UPSTREAM_SHOP_ADDR` unset, then with `UPSTREAM_IDENTITY_ADDR` unset, and with `ENV=local` and each unset in turn
- **THEN** every call returns an error naming the missing key; no `localhost` default is applied
- **VERIFIED BY**: `notification` `internal/config` `TestLoadRequiresUpstreamAddrsInEveryEnv`

#### Scenario: No dependency enable flag exists
- **WHEN** the `Settings` struct tags, `.env.example`, `README.md` and the Go sources under `cmd/` and `internal/` (all inside `contexts/messaging/notification/`) are scanned for `_ENABLED`, `DATABASE_ENABLED`, `KAFKA_ENABLED` and `SHUTDOWN_GRACE_SECONDS`
- **THEN** the only `_ENABLED` matches are `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`, and the other two names match nowhere; compose and gitops are outside the service directory and are covered by the Deploy track
- **VERIFIED BY**: `notification` `internal/config` `TestNoDependencyEnableFlags`

#### Scenario: Reflection is refused in a strict ENV and off by default
- **WHEN** `Load` runs with `ENV=prod` and `GRPC_REFLECTION_ENABLED=true`, and again with `ENV=local` and the variable unset
- **THEN** the first call returns an error before any group validation, and the second returns `ReflectionEnabled=false`
- **VERIFIED BY**: `notification` `internal/config` `TestLoadRefusesReflectionInStrictEnv`

#### Scenario: The low-stock threshold boundaries
- **WHEN** `LOW_STOCK_THRESHOLD` is `0`, `2147483647`, `-1`, `2147483648` or `abc`
- **THEN** the first two load with that value, and the last three return an error that contains `invalid LOW_STOCK_THRESHOLD`; unset loads 5
- **VERIFIED BY**: `notification` `internal/config` `TestLoadLowStockThreshold`

#### Scenario: .env.example matches Settings
- **WHEN** `config.CheckEnvExample` compares `.env.example` with `Settings`
- **THEN** it reports no missing and no extra key, and `.env.example` lists neither `DATABASE_ENABLED`, `KAFKA_ENABLED` nor `SHUTDOWN_GRACE_SECONDS`
- **VERIFIED BY**: `notification` `internal/config` `TestEnvExampleInSync`

### Requirement: Sender names come from the SDK upstream client as a read-only service principal

`UPSTREAM_SHOP_ADDR` and `UPSTREAM_IDENTITY_ADDR` SHALL be set in every ENV. The chat consumer SHALL resolve the sender name through `upstream.NewClient` connections to `shop` (`BatchGetShops`, by owner id) and `identity` (`GetPublicProfiles`), calling as service principal `service-notification` with exactly the scopes `shop.read` and `identity.read`. The pair of lookups SHALL be bounded to 2 s. WHEN there is no shop or no answer, the name of the seller SHALL be "Shop #" with the first six characters of the owner id. A failed, late or empty lookup of a buyer SHALL give the neutral label. In every case the notification SHALL still be created. The service SHALL NOT start without the resolver and SHALL NOT log a "lookup disabled" state.

#### Scenario: A seller reply names the shop
- **WHEN** the sender is the thread's seller and `shop` returns the name "Nhà Sách An Nhiên"
- **THEN** the chat notification title contains "Nhà Sách An Nhiên"
- **VERIFIED BY**: `notification` `internal/names` `TestResolve_SellerGetsShopName`

#### Scenario: Lookup failure still notifies
- **WHEN** both upstream calls return an error
- **THEN** the resolver returns "Shop #" with the id for the seller and an empty name for a buyer, and the chat notification of a buyer is created with the label `Người dùng`
- **VERIFIED BY**: `notification` `internal/names` `TestResolve_LookupFailureYieldsNoPersonalName`; `notification` `internal/events` `TestChat_LookupFailureStillNotifies`

#### Scenario: The lookup carries the read-only service principal
- **WHEN** the resolver calls an upstream test server
- **THEN** the incoming metadata has `x-principal-id=service-notification`, `x-principal-type=service` and `x-principal-scopes=shop.read,identity.read`, whatever principal the consumer context had
- **VERIFIED BY**: `notification` `internal/names` `TestResolverSendsReadOnlyServicePrincipal`

#### Scenario: The resolver principal cannot use the per-user RPCs
- **WHEN** a client calls `ListNotifications` and `MarkAsRead` with the exact metadata the resolver sends (`x-principal-type=service`, scopes `shop.read,identity.read`)
- **THEN** both are denied with `PermissionDenied` and no row is read or changed
- **VERIFIED BY**: `notification` `internal/rpc` `TestResolverPrincipalDeniedOnPerUserRPCs`

#### Scenario: A slow upstream is cut at 2 seconds
- **WHEN** `shop` does not answer for 10 s
- **THEN** the resolver returns "Shop #" with the id within 2.5 s
- **VERIFIED BY**: `notification` `internal/names` `TestResolverBoundedToTwoSeconds`
