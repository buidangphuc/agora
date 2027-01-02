# referral-service Specification

## Purpose
Defines how `referral` runs and how it serves referral codes and rewards to the signed-in user.

## Requirements

### Requirement: Settings come from SDK groups and the service has no dependency enable flags

`referral` SHALL load its settings with `config.Load` over the SDK groups `Runtime`, `GRPC`, `Postgres`, `OTel`, `Kafka` and `Outbox`, plus a `Referral` group. `ENV`, `GRPC_PORT` and `DATABASE_URL` SHALL be required and have no default; `Load` SHALL return one error naming every one of them that is unset. The `Referral` group SHALL read `REFERRAL_REWARD_XU` (default 10000), `REFERRAL_DAILY_CAP` (default 5), `REFERRAL_LIFETIME_CAP` (default 50), `REFERRAL_REDEEM_MAX_ACCOUNT_AGE` (default 168h), `REFERRAL_RELEASE_SWEEP_INTERVAL` (default 1m), `REFERRAL_CAP_TIMEZONE` (default `Asia/Ho_Chi_Minh`), `IDENTITY_EVENTS_TOPIC` (default `identity.events`), `ORDER_EVENTS_TOPIC` (default `order.events`), `REFERRAL_EVENTS_TOPIC` (default `referral.events`), the consumer groups `REFERRAL_IDENTITY_CONSUMER_GROUP` and `REFERRAL_ORDER_CONSUMER_GROUP`, and the dead-letter topics `REFERRAL_IDENTITY_DLQ_TOPIC` and `REFERRAL_ORDER_DLQ_TOPIC`. `Load` SHALL return an error naming each of `REFERRAL_REWARD_XU`, `REFERRAL_DAILY_CAP`, `REFERRAL_LIFETIME_CAP`, `REFERRAL_REDEEM_MAX_ACCOUNT_AGE` and `REFERRAL_RELEASE_SWEEP_INTERVAL` that is zero or negative or unparsable, and `REFERRAL_CAP_TIMEZONE` that is not a known IANA zone. The service SHALL NOT declare or read `DATABASE_ENABLED`, or any other `*_ENABLED` variable except `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`; reflection SHALL be off unless `GRPC_REFLECTION_ENABLED=true`. `contexts/growth/referral/.env.example` SHALL contain exactly the keys declared by `Settings`.

#### Scenario: Missing database URL fails the load
- **WHEN** settings load with `ENV=local`, `GRPC_PORT=50062` and no `DATABASE_URL`
- **THEN** `Load` returns an error whose text names `DATABASE_URL`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestLoadRequiresDatabaseURL`

#### Scenario: Missing ENV or port fails the load
- **WHEN** settings load with a valid `DATABASE_URL` and neither `ENV` nor `GRPC_PORT` set
- **THEN** `Load` returns one error that names both `ENV` and `GRPC_PORT`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestLoadRequiresEnvAndPort`

#### Scenario: A removed enable flag is ignored, not honoured
- **WHEN** settings load with `ENV=local`, `DATABASE_ENABLED=false` and no `DATABASE_URL`
- **THEN** `Load` returns an error that names `DATABASE_URL`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestLoadIgnoresRemovedEnableFlags`

#### Scenario: No enable flag is declared
- **WHEN** the env keys declared by `Settings` are listed
- **THEN** the only keys ending in `_ENABLED` are `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestNoEnableFlagsDeclared`

#### Scenario: The env example matches the settings
- **WHEN** `.env.example` is compared with the keys declared by `Settings`
- **THEN** the two key sets are equal and `DATABASE_ENABLED` is absent from the file
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestEnvExampleInSync`

#### Scenario: Referral settings default to the locked values
- **WHEN** settings load with only `ENV`, `GRPC_PORT` and `DATABASE_URL` set
- **THEN** the reward is 10000, the daily cap 5, the lifetime cap 50, the redeem age limit 168h, the sweep interval 1m and the cap timezone `Asia/Ho_Chi_Minh`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestReferralSettingsDefaults`

#### Scenario: A non-positive cap or an unknown timezone fails the load
- **WHEN** settings load with `REFERRAL_DAILY_CAP=0`, with `REFERRAL_RELEASE_SWEEP_INTERVAL=-1s`, and separately with `REFERRAL_CAP_TIMEZONE=Mars/Base`
- **THEN** each load returns an error whose text names the offending variable
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestReferralSettingsRejectInvalid`

#### Scenario: Referral settings can be overridden from the environment
- **WHEN** settings load with `REFERRAL_DAILY_CAP=2`, `REFERRAL_LIFETIME_CAP=3` and `REFERRAL_REWARD_XU=500`
- **THEN** the loaded caps are 2 and 3 and the reward is 500
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestReferralSettingsOverride`

### Requirement: The service always uses Postgres and never serves from memory

`referral` SHALL open Postgres with `postgres.Open` during boot, in every `ENV` including `local` and `test`, and SHALL return an error from `app.Run` before opening the gRPC listener when the database cannot be reached. The production binary (`cmd/server` and `internal/app`) SHALL NOT import an in-memory store; the in-memory repository SHALL live under `internal/store/fake` and be imported by tests only. The readiness health service (empty name) SHALL report `NOT_SERVING` within 10 seconds (2 x `healthx.DefaultInterval` of 5 s) after the database stops answering and `SERVING` while it answers; the `liveness` health service SHALL stay `SERVING` regardless of the database. Migrations SHALL stay owned by the deploy migrate job: the service SHALL NOT apply them at boot.

#### Scenario: Unreachable database refuses to boot in the local environment
- **WHEN** `app.Run` starts with `ENV=local` and `DATABASE_URL` pointing at a closed port
- **THEN** it returns an error and nothing listens on the gRPC port
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestBootFailsWhenDatabaseUnreachableEvenLocally`

#### Scenario: Unreachable database refuses to boot outside local
- **WHEN** `app.Run` starts with `ENV=production` and `DATABASE_URL` pointing at a closed port
- **THEN** it returns an error and nothing listens on the gRPC port
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestBootFailsWhenDatabaseUnreachableOutsideLocal`

#### Scenario: A reachable database serves from Postgres
- **WHEN** `app.Run` starts against a Postgres with the migrations applied and a caller creates a referral code, then the process restarts on the same database and the same caller reads its referral
- **THEN** the second read returns the code created before the restart
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestServesFromPostgresAcrossRestart`

#### Scenario: Health turns NOT_SERVING when the database is lost
- **WHEN** the database of a running `referral` stops accepting connections
- **THEN** within 10 seconds `grpc.health.v1.Health/Check` for the empty service name returns `NOT_SERVING` while the service name `liveness` still returns `SERVING`
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestHealthReportsDatabaseDown`

#### Scenario: Production code cannot reach the in-memory repository
- **WHEN** the imports of the non-test files under `cmd/` and `internal/app` are listed
- **THEN** none of them is `internal/store/fake`, and no non-test file outside `internal/store/fake` defines an in-memory repository
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestProductionCodeDoesNotImportFake`

#### Scenario: Compose and gitops carry no removed flag
- **WHEN** the `referral` service in `infra/compose/services.yaml` and every `gitops` values file for `referral` are read
- **THEN** none contains `DATABASE_ENABLED`, and each sets `ENV` and `GRPC_PORT`, and the baseline values set `probes.livenessService` to `liveness`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestDeployFilesCarryNoRemovedFlag`

### Requirement: Every RPC acts only on the authenticated caller

Every `ReferralService` RPC SHALL resolve the caller with `auth.RequirePrincipal` from the gateway metadata (`x-principal-id`, `x-principal-type`) and SHALL NOT read an identity from the request body. A missing principal, the id `anonymous`, or the type `anonymous` SHALL return `Unauthenticated` with the message `authentication required`. Each RPC SHALL read or write only the caller's own rows; there is no admin or cross-user path and no scope gate.

#### Scenario: A call without a principal is rejected
- **WHEN** `CreateReferralCode`, `GetMyReferral`, `RedeemReferral` and `ListReferralRewards` are each called with no `x-principal-id` metadata
- **THEN** every call returns `Unauthenticated`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestHandlerRejectsAnonymous`

#### Scenario: The gateway's anonymous principal is rejected
- **WHEN** a call carries `x-principal-id: anonymous` with `x-principal-type: anonymous`, or an id `u-1` with type `anonymous`, or the id `anonymous` with no type
- **THEN** each call returns `Unauthenticated` and no row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestGatewayAnonymousIsUnauthenticated`

#### Scenario: A buyer reaches the service through the gateway
- **WHEN** an authenticated buyer creates a referral code through the gateway and then calls `GetMyReferral` and `ListReferralRewards`
- **THEN** `GetMyReferral` returns the same code and the rewards call succeeds
- **VERIFIED BY**: `e2e/tests/e2e/features/services/new_services.feature` scenario "A buyer reaches the service through the gateway"

#### Scenario: One user cannot see another user's data
- **WHEN** user `bob` calls `GetMyReferral` and `ListReferralRewards` after user `alice` created a code and earned a reward
- **THEN** `bob` receives his own code, an invited count of 0 and an empty reward list, and `alice`'s code and reward are absent
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestHandlerScopesToPrincipal`

### Requirement: Reward listing is newest first with a decimal row-offset cursor

`ListReferralRewards` SHALL return the caller's rewards newest first. The page size SHALL default to 20 and be clamped to at most 100 with `pagination.Clamp`. The cursor SHALL be a decimal row offset; a response with a further page SHALL carry the next offset and the last page SHALL carry an empty cursor. A malformed or negative cursor SHALL start at offset 0. `page.total` SHALL equal the number of rewards in the returned page. A storage error SHALL return `Internal` with the message `internal error` and no driver text.

#### Scenario: Pages walk the ledger
- **WHEN** a user with 5 rewards lists with page size 2, then with the returned cursor, then again
- **THEN** the pages hold 2, 2 and 1 rewards, the cursors are `2`, `4` and empty, and no reward repeats
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestListRewardsPagination`

#### Scenario: Page size is clamped
- **WHEN** a user lists with page size 0 and with page size 1000 over 150 rewards
- **THEN** the pages hold 20 and 100 rewards
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestListRewardsPageSizeClamp`

#### Scenario: A malformed cursor restarts at the first page
- **WHEN** a user lists with the cursor `abc` and with the cursor `-3`
- **THEN** both responses equal the first page and no error is returned
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestMalformedCursorStartsAtZero`

#### Scenario: The page total is the page length
- **WHEN** a user with 5 rewards lists page size 2
- **THEN** `page.total` is 2
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestPageTotalIsPageLength`

#### Scenario: A storage failure does not leak its cause
- **WHEN** the store returns an error containing the text `pq: secret-host` during a call
- **THEN** the caller receives `Internal` with the message `internal error` and the text `secret-host` is absent from the response
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestMapErrHidesInternalCause`

#### Scenario: A new user sees an empty ledger
- **WHEN** a signed-in buyer with no rewards opens the referral page
- **THEN** the rewards area shows the Empty state "Chưa có phần thưởng nào."
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S19 shows Empty when there are no rewards`

### Requirement: Unique violations and cancellation map to their own status codes

A Postgres unique violation (SQLSTATE 23505) that reaches the handler SHALL map to `AlreadyExists` with the message `already exists` and no constraint detail. A cancelled request SHALL map to `Canceled` and an expired deadline to `DeadlineExceeded`. The redeem race on `referee_id` SHALL still return `FailedPrecondition` because the store maps it to the already-redeemed sentinel first.

#### Scenario: A unique violation is AlreadyExists
- **WHEN** a write fails because the store returns a `pgconn.PgError` with code `23505` for `CreateReferralCode`
- **THEN** the call returns `AlreadyExists` with the message `already exists`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestUniqueViolationIsAlreadyExists`

#### Scenario: A cancelled request is Canceled
- **WHEN** a read fails because the store returns `context.Canceled` during `GetMyReferral`
- **THEN** the call returns `Canceled`, not `Internal`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestCancelledRequestIsCanceled`

#### Scenario: The redeem race keeps FailedPrecondition
- **WHEN** the store reports the already-redeemed sentinel after a concurrent redeem
- **THEN** the call returns `FailedPrecondition`, not `AlreadyExists`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestRedeemRaceIsFailedPrecondition`

### Requirement: Referral codes are minted once per user and redeeming attributes the referee without crediting

`CreateReferralCode` SHALL return the caller's code, minting `REF` followed by 8 characters of a UUID when none exists, and SHALL return the same code on every later call. `GetMyReferral` SHALL return the caller's code (minted on first read), `invited_count`, `pending_xu` (sum of the caller's `PENDING` rewards), `released_xu` (sum of the caller's `RELEASED` rewards) and `rewards_total` equal to `released_xu`. `RedeemReferral` SHALL attribute the caller as referee of the code's owner exactly as the `UserRegistered` consumer does (referral row with status `ATTRIBUTED`, outbox event `ReferralAttributed` in the same transaction) and SHALL NOT append any reward or credit anything. `RedeemReferral` SHALL return `InvalidArgument` for an empty code and `NotFound` for an unknown code, and SHALL return `FailedPrecondition` with an English message and the reason `SELF_REFERRAL`, `ALREADY_REDEEMED`, `NOT_ELIGIBLE`, `ALREADY_PURCHASED`, `REGISTRATION_PENDING` or `REFERRER_CAPPED` (domain `referral`) when the code is the caller's own, when the caller already has a referral, when the code owner has reached the lifetime cap, or when the caller is not eligible: eligible means a stored registration time (from `UserRegistered`) younger than `REFERRAL_REDEEM_MAX_ACCOUNT_AGE` and no stored `OrderCompleted` for the caller. A failed redeem SHALL write no row.

#### Scenario: Creating a code twice returns the same code
- **WHEN** a user calls `CreateReferralCode` twice
- **THEN** both responses carry the same code, which matches `^REF[0-9a-f]{8}$`
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestCreateThenGetRoundtrip`

#### Scenario: Redeeming attributes the referee and credits nothing
- **WHEN** `bob`, registered 1 hour ago with no completed order, redeems the code of `alice`
- **THEN** `alice`'s `invited_count` is 1, `pending_xu` and `released_xu` are 0, her reward list is empty, the referral is `ATTRIBUTED` and one `ReferralAttributed` outbox row exists
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemAttributesWithoutCredit`

#### Scenario: An empty code is rejected
- **WHEN** a user calls `RedeemReferral` with an empty code
- **THEN** the call returns `InvalidArgument` and no row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestRedeemEmptyCodeIsInvalidArgument`

#### Scenario: An unknown code is not found
- **WHEN** a user calls `RedeemReferral` with the code `NOT-A-REAL-CODE`
- **THEN** the call returns `NotFound`, and the referral page shows "Mã giới thiệu không tồn tại." in the message in place and under the field, chosen by the code and not by the message
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestHandlerScopesToPrincipal`, `apps/buyer/src/features/account/referral/actions.test.ts` `tells the buyer that an unknown code does not exist, by code and not by message`

#### Scenario: Self-referral and a second redeem are refused
- **WHEN** `alice` redeems her own code, and separately `bob` redeems `alice`'s code and then `carol`'s code
- **THEN** the own-code call and the second call of `bob` return `FailedPrecondition` with their reasons, and `alice` has no reward and one referral
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemRejectsSelfAndUnknown` and `TestRedeemRejectsSecondRedeem`

#### Scenario: The second redeem is refused by the database too
- **WHEN** two redeems for the same referee run against Postgres
- **THEN** the second returns the already-redeemed error and `referrals` holds one row for that referee
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestPostgresRedeemTwiceIsAlreadyRedeemed`

#### Scenario: An anonymous caller cannot redeem
- **WHEN** a call without a verified principal sends `RedeemReferral` with the valid code of `alice`
- **THEN** the call returns `Unauthenticated`, `alice`'s `invited_count` stays 0 and no outbox row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestAnonymousRedeemWritesNothing`

#### Scenario: Users are isolated in the ledger
- **WHEN** rewards exist for `alice` and `bob` and each lists and sums its own
- **THEN** each sees only its own rows and totals
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestCrossUserIsolation`

#### Scenario: An account older than the limit cannot redeem
- **WHEN** `dave`, whose stored registration is 169 hours old with `REFERRAL_REDEEM_MAX_ACCOUNT_AGE=168h`, redeems a valid code
- **THEN** the call returns `FailedPrecondition` with the reason `NOT_ELIGIBLE` and no row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemRefusesOldAccount`

#### Scenario: An account exactly at the age limit is refused and one just under is accepted
- **WHEN** two buyers registered 168h and 167h59m ago redeem a valid code with `REFERRAL_REDEEM_MAX_ACCOUNT_AGE=168h`
- **THEN** the first call returns `FailedPrecondition` and the second succeeds
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemAgeBoundary`

#### Scenario: An account with a completed order cannot redeem
- **WHEN** `erin`, registered 1 hour ago, has a stored `OrderCompleted` and redeems a valid code
- **THEN** the call returns `FailedPrecondition` with the reason `ALREADY_PURCHASED` and no referral row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemRefusesAfterCompletedOrder`

#### Scenario: An account with no stored registration cannot redeem
- **WHEN** a buyer for whom no `UserRegistered` was ever consumed redeems a valid code
- **THEN** the call returns `FailedPrecondition` with the reason `REGISTRATION_PENDING` and no row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemRefusesUnknownRegistration`

#### Scenario: A code owner at the lifetime cap refuses a manual redeem
- **WHEN** `alice` has 50 non-void rewards and an eligible `bob` redeems her code with `REFERRAL_LIFETIME_CAP=50`
- **THEN** the call returns `FailedPrecondition` and no referral row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestRedeemRefusesCappedReferrer`

### Requirement: Signup attributes a referral from identity.events asynchronously

`referral` SHALL consume `identity.events` (envelope type `platform.identity.v1.UserRegistered`) with a durable consumer group and ignore every other envelope type. For each event it SHALL, in one transaction, record the processed event id, upsert the user's registration time (`registered_at`, the earliest one seen) and, when `referral_code` is non-empty, resolve the code. A code owned by another user whose owner is under the lifetime cap SHALL create one `referrals` row with status `ATTRIBUTED` and one outbox row `ReferralAttributed{referee_id, referrer_id, attributed_at}`. Otherwise it SHALL write one outbox row `ReferralRejected{referee_id, reason}` with `UNKNOWN_CODE`, `SELF_REFERRAL` or `REFERRER_CAPPED`. An event with an empty `referral_code` SHALL emit nothing. When the referee already has a referral row, the event SHALL change nothing except the processed event id and registration time, and SHALL emit no event. The consumers expose no RPC and the only identity they use is the event's `user_id`; no caller-supplied identity is trusted. Outbox rows SHALL be published to `referral.events` keyed by referee id with envelope type `platform.referral.v1.<Message>` and a stable event id derived from the message name and the referee id. A malformed event SHALL go to the dead-letter topic and SHALL NOT block later events.

#### Scenario: A valid code creates an attributed referral
- **WHEN** `UserRegistered{user_id: bob, referral_code: <alice's code>}` is consumed
- **THEN** `referrals` holds one row for `bob` with referrer `alice` and status `ATTRIBUTED`, and `referral.events` carries one `ReferralAttributed` keyed by `bob` within 10 seconds
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredAttributes`

#### Scenario: An unknown code is rejected with a verdict event
- **WHEN** `UserRegistered` carries the code `NOT-A-REAL-CODE`
- **THEN** no referral row is created and one `ReferralRejected` with reason `UNKNOWN_CODE` is emitted
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredUnknownCode`

#### Scenario: A self-referral is rejected with a verdict event
- **WHEN** `UserRegistered` carries the code owned by the registering user
- **THEN** no referral row is created and one `ReferralRejected` with reason `SELF_REFERRAL` is emitted
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredSelfReferral`

#### Scenario: A capped inviter is rejected with a verdict event
- **WHEN** `UserRegistered` carries the code of an inviter who has 50 non-void rewards with `REFERRAL_LIFETIME_CAP=50`
- **THEN** no referral row is created and one `ReferralRejected` with reason `REFERRER_CAPPED` is emitted
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredCappedReferrer`

#### Scenario: A signup without a code stores the registration and emits nothing
- **WHEN** `UserRegistered` with an empty `referral_code` is consumed
- **THEN** the user's `registered_at` is stored, no referral row exists and no outbox row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredWithoutCode`

#### Scenario: A redelivered signup creates nothing twice
- **WHEN** the same `UserRegistered` event id is delivered twice
- **THEN** `referrals` holds one row for the referee, the outbox holds one row, and `referral.events` carries one message with that stable event id
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredRedelivery`

#### Scenario: A signup for a referee who already has a referral changes nothing
- **WHEN** `bob` already has a referral row and a `UserRegistered` with a new event id for `bob` carries another user's code
- **THEN** the referral row keeps its referrer and status, and no outbox row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestUserRegisteredForAlreadyReferredUser`

#### Scenario: A malformed event is dead-lettered
- **WHEN** a record on `identity.events` has an envelope type `platform.identity.v1.UserRegistered` and an undecodable payload
- **THEN** the record is published to `REFERRAL_IDENTITY_DLQ_TOPIC`, no row is written and the next valid event is processed
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestMalformedUserRegisteredIsDeadLettered`

#### Scenario: Referral rows are committed atomically with the event
- **WHEN** the outbox insert fails while a valid `UserRegistered` is handled
- **THEN** the transaction rolls back, no referral row exists, and the event is retried
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestAttributionRollsBackWithOutbox`

#### Scenario: A later signup event does not make the account younger
- **WHEN** `UserRegistered` of `bob` is consumed, and then another event id of `bob` with a time two days later
- **THEN** `registered_at` stays the first time; an event with an earlier time moves it back
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestALaterSignupEventDoesNotMakeTheAccountYounger`

### Requirement: The first completed order of an invitee creates a pending reward

`referral` SHALL consume `order.events` `platform.order.v1.OrderCompleted`. For every event it SHALL record in one transaction the processed event id and the buyer's first completed-order time. When the buyer's referral is `ATTRIBUTED` and the inviter has fewer than `REFERRAL_LIFETIME_CAP` rewards in status `PENDING` or `RELEASED`, it SHALL create one reward with status `PENDING`, amount `REFERRAL_REWARD_XU`, reason `invitee_first_order`, the order id, and `release_at` equal to `return_window_ends_at` (the earliest date, for display), and set the referral to `QUALIFIED` in that transaction. When the inviter is at the lifetime cap it SHALL create no reward and set the referral to `CAPPED`. An `OrderCompleted` for a buyer with no referral, or whose referral is not `ATTRIBUTED`, SHALL change nothing but the recorded completed-order fact. When the order is already stored as closed, the reward SHALL carry the closing time, and with all goods undone no reward SHALL be created. The order id SHALL be unique across rewards. The check and the insert SHALL run while the inviter's code row is locked `FOR UPDATE`.

#### Scenario: The first order creates a pending reward
- **WHEN** `OrderCompleted{buyer: bob, order: o1, return_window_ends_at: T}` is consumed for an `ATTRIBUTED` referral of `alice`
- **THEN** one reward exists for `alice` with status `PENDING`, amount 10000, order `o1` and `release_at` `T`, the referral is `QUALIFIED`, and `alice`'s `pending_xu` is 10000 and `released_xu` 0
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestOrderCompletedCreatesPendingReward`

#### Scenario: A buyer with no referral is ignored
- **WHEN** `OrderCompleted` is consumed for a buyer with no referral row
- **THEN** no reward and no outbox row are written and the buyer's completed-order fact is stored
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestOrderCompletedWithoutReferral`

#### Scenario: A second order of a qualified invitee creates nothing
- **WHEN** `OrderCompleted` for order `o2` is consumed after `bob`'s referral is `QUALIFIED` for order `o1`
- **THEN** `alice` still has exactly one reward
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestSecondOrderDoesNotCreateSecondReward`

#### Scenario: A redelivered order event creates one reward
- **WHEN** the same `OrderCompleted` event id is delivered twice, and separately a different event id carries the same order id
- **THEN** exactly one reward exists for that order in both cases
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestOrderCompletedRedelivery`

#### Scenario: A capped inviter gets no pending reward
- **WHEN** `OrderCompleted` is consumed for the invitee of an inviter with 50 non-void rewards and `REFERRAL_LIFETIME_CAP=50`
- **THEN** no reward is created and the referral status is `CAPPED`
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestOrderCompletedAtLifetimeCap`

#### Scenario: Concurrent completions cannot exceed the lifetime cap
- **WHEN** two invitees of one inviter with 49 non-void rewards complete orders concurrently with `REFERRAL_LIFETIME_CAP=50`
- **THEN** exactly one reward is created and the other referral is `CAPPED`
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestLifetimeCapHoldsUnderConcurrency`

### Requirement: A sweeper releases due rewards under daily and lifetime caps

Every `REFERRAL_RELEASE_SWEEP_INTERVAL` `referral` SHALL select `PENDING` rewards whose order is marked as closed (see "An order returned in full voids the reward"), oldest closing first, and for each one in a transaction that locks the inviter's code row it SHALL first hold a reward with a review signal (see "A suspicious reward is held") and otherwise release the reward when the inviter has fewer than `REFERRAL_DAILY_CAP` rewards whose `released_at` falls on the current calendar day in `REFERRAL_CAP_TIMEZONE`, and, as defence in depth (it matters only when `REFERRAL_LIFETIME_CAP` is lowered by configuration after rewards were created, since qualify time already enforces the cap), fewer than `REFERRAL_LIFETIME_CAP` `RELEASED` rewards. Releasing SHALL set the reward to `RELEASED` with `released_at = now`, the referral to `REWARDED`, and write an outbox row `ReferralRewardReleased{reward_id, referrer_id, referee_id, amount_xu, released_at}`. A due reward whose inviter is at the daily cap SHALL stay `PENDING` and be retried on the next sweep until the day changes. The reward amount SHALL be released in xu as stored and never converted. Several sweeper instances SHALL be safe: a reward is released at most once.

#### Scenario: A due reward is released and announced
- **WHEN** the order of a `PENDING` reward of 10000 was closed 10 seconds ago and a sweep runs
- **THEN** the reward is `RELEASED` with `released_at` set, the referral is `REWARDED`, `released_xu` of the inviter is 10000, and `referral.events` carries one `ReferralRewardReleased` with `amount_xu` 10000
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestSweepReleasesDueReward`

#### Scenario: A reward whose window has not ended stays pending
- **WHEN** a sweep runs for a `PENDING` reward whose window has not ended, and for one whose `release_at` passed an hour ago and whose order is not closed, because a return is open
- **THEN** both stay `PENDING`, no outbox row is written, and each is released once its order is closed
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestSweepKeepsTheRewardOfAnOpenOrder`

#### Scenario: The daily cap defers the sixth release to the next day
- **WHEN** an inviter has 6 due `PENDING` rewards, `REFERRAL_DAILY_CAP=5`, and a sweep runs, then a sweep runs after midnight in `Asia/Ho_Chi_Minh`
- **THEN** after the first sweep 5 are `RELEASED` and 1 is `PENDING`, and after the second sweep the sixth is `RELEASED`
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestSweepDailyCapDefersToNextDay`

#### Scenario: The day boundary follows the configured timezone
- **WHEN** 5 rewards were released at 16:59 UTC (23:59 in `Asia/Ho_Chi_Minh`) and a sixth is due at 17:01 UTC (00:01 the next day there)
- **THEN** the sixth is released at the 17:01 UTC sweep
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestDailyCapUsesConfiguredTimezone`

#### Scenario: A lowered lifetime cap stops releases
- **WHEN** an inviter has 3 `RELEASED` rewards and a due `PENDING` reward, and the service now runs with `REFERRAL_LIFETIME_CAP=3`
- **THEN** the sweep releases nothing for that inviter
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestSweepLifetimeCap`

#### Scenario: Two sweepers release a reward once
- **WHEN** two sweeps run concurrently over one due reward
- **THEN** exactly one `ReferralRewardReleased` outbox row exists for it
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestConcurrentSweepReleasesOnce`

#### Scenario: A failed release leaves the reward pending
- **WHEN** the outbox insert fails while the sweeper releases a due reward
- **THEN** the transaction rolls back, the reward stays `PENDING`, the referral stays `QUALIFIED`, and the next sweep retries it
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestReleaseRollsBackWithOutbox`

#### Scenario: A sweep releases within twice the interval
- **WHEN** the stack runs with `REFERRAL_RELEASE_SWEEP_INTERVAL=1s` and `RETURN_WINDOW=3s`, and the first order of an invitee completes and is closed
- **THEN** the inviter's reward is `RELEASED` within 2 seconds of the closing and `released_xu` shows 10000 through `GetMyReferral`
- **VERIFIED BY**: `contexts/growth/referral/internal/referral/sweeper_test.go` `TestSweepReleasesDueReward`, `TestSweepKeepsTheRewardOfAnOpenOrder`; `contexts/growth/referral/internal/store/attribution_pg_test.go` `TestConcurrentSweepReleasesOnce`; `contexts/growth/referral/internal/app/reward_release_test.go` `TestAppReleasesADueRewardWithinTwiceTheInterval`

#### Scenario: The sweep can use its index
- **WHEN** the query of the sweep is explained with a generic plan
- **THEN** it uses `idx_referral_rewards_status_closed`
- **VERIFIED BY**: `contexts/growth/referral/internal/store/index_plan_pg_test.go` `TestTheReleaseSweepCanUseItsIndexInAGenericPlan`

### Requirement: The service publishes through the outbox and runs consumers and the sweeper under the lifecycle

`internal/app.Run` SHALL, after the Postgres pool opens, start under `lifecycle.Run` the go-sdk outbox relayer over `referral_outbox_events` (`OUTBOX_POLL_INTERVAL`, `OUTBOX_BATCH_SIZE`, `OUTBOX_CLAIM_LOCK`), a `kafkax` consumer per source topic (`identity.events`, `order.events`) with its own group and dead-letter topic, and the reward sweeper, and SHALL stop all of them on shutdown. Running calls SHALL keep the whole `SHUTDOWN_GRACE`; the workers and then the closers SHALL each get 2 s more, so the closers never run while a call is served. The service SHALL return an error from `app.Run` before opening the gRPC listener when the broker cannot be configured, SHALL NOT offer an in-memory or no-op substitute for Kafka or the outbox, and SHALL write `referral.events` only through the outbox in the same transaction as the state change. Logs of consumers, relayer and sweeper SHALL carry only `principal_fp` / `key_fp` fingerprints and SHALL NOT contain a raw user id, referral code or order id.

#### Scenario: An outbox row is published to referral.events
- **WHEN** a `ReferralAttributed` outbox row is committed
- **THEN** within 5 seconds a record with envelope type `platform.referral.v1.ReferralAttributed` and key equal to the referee id is on `referral.events` and the row is marked published
- **VERIFIED BY**: `contexts/growth/referral/internal/events` `TestRelayerPublishesReferralEvents`

#### Scenario: Shutdown stops consumers and the sweeper
- **WHEN** the context passed to `app.Run` is cancelled with `SHUTDOWN_GRACE=2s`
- **THEN** `app.Run` returns within 3 seconds and no consumer or sweeper goroutine remains
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestShutdownStopsWorkers`

#### Scenario: An unreachable broker does not lose events
- **WHEN** Kafka is unreachable while a referral is attributed
- **THEN** the outbox row stays unpublished, the referral row exists, and the row is published once Kafka is back
- **VERIFIED BY**: `contexts/growth/referral/internal/events` `TestOutboxSurvivesBrokerOutage`

#### Scenario: Logs carry no raw ids or codes
- **WHEN** a signup is attributed, an order qualifies a reward and the sweeper releases it, with log capture on
- **THEN** the captured logs contain none of the user ids, the referral code or the order id, and contain `principal_fp` or `key_fp` fields
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestLogsContainNoRawIdentifiers`

#### Scenario: The deploy files carry the Kafka and referral settings
- **WHEN** the `referral` service in `infra/compose/services.yaml` and `infra/gitops/services/referral.yaml` are read
- **THEN** compose sets `KAFKA_BROKERS`, any topic either file sets equals the code default, compose lists `redpanda-init` in `depends_on` and creates `referral.events` and both referral DLQ topics, and no file contains a removed `*_ENABLED` flag
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestDeployFilesCarryKafkaSettings`

#### Scenario: Invite attribution works end to end through the chain
- **WHEN** a visitor registers through the gateway with `referral_code` of `alice`, and then completes a first order
- **THEN** `ReferralAttributed` is observed on `referral.events` within 10 seconds of registering, and `alice`'s `GetMyReferral` shows `pending_xu` 10000 after the order completes
- **VERIFIED BY**: `e2e/tests/e2e/features/referral/referral_reward.feature` `A return before release voids the reward and the next order qualifies`; `contexts/growth/referral/internal/consumer/identity_test.go` `TestUserRegisteredAttributes`; `contexts/growth/referral/internal/consumer/order_test.go` `TestOrderCompletedCreatesPendingReward`, `TestSecondOrderDoesNotCreateSecondReward`; `contexts/growth/referral/internal/app/workers_test.go` `TestAppAttributesFromIdentityEventsAndDeadLettersMalformedOnes`

#### Scenario: A running call keeps the whole shutdown grace
- **WHEN** the service is stopped with `SHUTDOWN_GRACE=5s` while a call waits for a lock, and the lock is released 4.6 s later
- **THEN** the call succeeds and `app.Run` returns nil
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestShutdownLeavesTheWholeGraceToRunningCalls`

### Requirement: A referrer without a code row never blocks reward processing

`referral` SHALL treat a referrer whose `referral_codes` row does not exist as an erased referrer. For `OrderCompleted` it SHALL record the processed event id and the buyer's first completed-order time, SHALL create no reward and SHALL leave the referral row unchanged, and SHALL return success. For `OrderReturnsClosed` it SHALL store the closed order, change no reward and return success. The sweeper SHALL, for a due or not due `PENDING` reward whose referrer has no code row, set that reward to `VOID` in a transaction and SHALL NOT log a sweep failure for it, so rewards left `PENDING` by an erasure that ran before this change are cleaned up. None of these paths SHALL return `ErrCodeNotFound` to the consumer or the sweeper loop. A reward of a referrer that still has a code row SHALL be processed as before.

#### Scenario: An order of an erased referrer's referee creates no reward and no retry
- **GIVEN** the referrer of an `ATTRIBUTED` referral was erased (no code row)
- **WHEN** `OrderCompleted` for the referee is consumed
- **THEN** no reward is created, the referral stays `ATTRIBUTED`, the buyer's completed-order fact is stored, the handler returns success, and nothing is written to the DLQ
- **VERIFIED BY**: contexts/growth/referral/internal/consumer TestOrderCompletedForErasedReferrerIsNoOp

#### Scenario: A return for an erased referrer's reward is a no-op
- **GIVEN** a `RELEASED` reward whose referrer has no code row
- **WHEN** `OrderReturnsClosed` for its order is consumed
- **THEN** the reward stays `RELEASED`, the handler returns success and nothing is written to the DLQ
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/returns_closed_test.go` `TestAClosingForAnErasedReferrerIsNoOp`

#### Scenario: The sweeper voids a legacy pending reward of an erased referrer
- **GIVEN** a due `PENDING` reward whose referrer has no code row, and a due `PENDING` reward of another referrer with a code row
- **WHEN** a sweep runs
- **THEN** the first reward is `VOID` with no outbox row, the second is `RELEASED`, and the sweep logs no failure
- **VERIFIED BY**: contexts/growth/referral/internal/referral TestSweepVoidsRewardOfErasedReferrer

#### Scenario: A sweep of an erased referrer's reward does not repeat
- **GIVEN** the sweeper voided a reward of an erased referrer
- **WHEN** the next sweep runs
- **THEN** that reward is not selected again and no error is logged
- **VERIFIED BY**: contexts/growth/referral/internal/store TestVoidedRewardOfErasedReferrerIsNotReselected

#### Scenario: A referrer with a code row is processed as before
- **GIVEN** a referrer with a code row and a due `PENDING` reward
- **WHEN** a sweep runs
- **THEN** the reward is released exactly as in the existing sweeper requirement
- **VERIFIED BY**: contexts/growth/referral/internal/referral TestSweepReleasesDueReward

### Requirement: The schema is one initial migration that also holds the share links

The initial migration of `referral`, `contexts/growth/migrations/referral/0001_init`, SHALL create the referral tables, `referral_outbox_events` and `share_links` in `referral_db` with their defaults, checks and indexes. A database migrated by an older version SHALL be recreated; no upgrade path exists, because nothing runs in production.

#### Scenario: The initial migration sets defaults, checks and indexes
- **WHEN** the migration runs on an empty database, a referral and a reward are inserted without a status, and each status is then set to an unknown value
- **THEN** the referral is `ATTRIBUTED`, the reward is `PENDING`, both unknown values are refused, and the indexes on the reward release columns and on the share link target exist
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestInitialMigrationSetsDefaultsChecksAndIndexes`

### Requirement: The reward ledger and the summary show the reward state in xu

`ListReferralRewards` SHALL return the caller's rewards in status `PENDING` or `RELEASED`, newest first, each with `status`, `amount` in xu and `release_at`; `VOID` rewards SHALL be omitted. `GetMyReferral.pending_xu` and `released_xu` SHALL be computed from the caller's own rewards only. The summary SHALL NOT be derived from rows of another user.

#### Scenario: Pending and released totals are separate
- **WHEN** `alice` has one `PENDING` reward of 10000 and two `RELEASED` rewards of 10000 and calls `GetMyReferral`
- **THEN** `pending_xu` is 10000, `released_xu` is 20000 and `rewards_total` is 20000
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestSummarySplitsPendingAndReleased`

#### Scenario: A void reward is not listed
- **WHEN** `alice` has one `VOID`, one `PENDING` and one `RELEASED` reward and lists rewards
- **THEN** the response holds two rewards, with statuses `PENDING` and `RELEASED`, and no `VOID`
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestListRewardsOmitsVoid`

#### Scenario: Another user's rewards never appear in the summary
- **WHEN** `bob` calls `GetMyReferral` and `ListReferralRewards` while `alice` has pending and released rewards
- **THEN** `bob` sees `pending_xu` 0, `released_xu` 0 and an empty list
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSummaryScopedToPrincipal`

### Requirement: referral follows the ADR-0016 layout and the shared build files

`contexts/growth/referral` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). `cmd/server/main.go` SHALL only load settings and call `app.Run(ctx, settings)`. `internal/app.Run` SHALL build, in order, the logger (`logx`), telemetry (`otelx`), health (`healthx`), the Postgres pool with its health check, the gRPC server (`grpcx.NewServer` with the SDK interceptor chain) and the lifecycle (`lifecycle.Run`), and SHALL close what it opened in reverse order on shutdown and on an early failure. The root `Makefile` SHALL run its gate with `UNIT=contexts/growth/referral` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`.

#### Scenario: The Makefile uses the shared files
- **WHEN** the files of `referral` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestMakefileUsesSharedFiles`

#### Scenario: A failed start releases what was opened
- **WHEN** `app.Run` fails after the pool opened (for example the gRPC port is already bound)
- **THEN** it returns the error and the pool is closed, so a following `app.Run` on the same database starts
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestEarlyFailureClosesPool`

#### Scenario: Context cancellation stops the server within the grace period
- **WHEN** the context passed to `app.Run` is cancelled while a call is in flight and `SHUTDOWN_GRACE=2s`
- **THEN** `app.Run` returns within 3 seconds and the listener no longer accepts connections
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestShutdownWithinGrace`

#### Scenario: The service answers on its port after the migration
- **WHEN** the stack runs with the migrated image and a buyer creates a referral code through the gateway
- **THEN** the call succeeds; the service has no Docker healthcheck, its gRPC health is verified by `TestHealthReportsDatabaseDown` and the other health scenarios, and removed flags are refused by "Compose and gitops carry no removed flag"
- **VERIFIED BY**: `e2e/tests/e2e/features/services/new_services.feature` scenario "A buyer reaches the service through the gateway"

### Requirement: Dead-letter topics of referral are named after the topic they serve

The dead-letter topic of `order.events` SHALL be `order.events.referral.dlq` and the one of sign-ups on `identity.events` SHALL be
`identity.events.referral-signup.dlq`, because `identity.events.referral.dlq` holds the erasure events.

#### Scenario: Default names of the dead-letter topics
- **WHEN** `referral` loads its settings without the keys of the dead-letter topics
- **THEN** the names are `order.events.referral.dlq` and `identity.events.referral-signup.dlq`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestReferralSettingsDefaults`

### Requirement: A suspicious reward is held

When the sweep reaches a due `PENDING` reward without a resolution, `referral` SHALL compute four signals under the lock on the inviter's code row, and SHALL set the reward to `HELD` with the found signals instead of releasing it when at least one is true:
`self_shop`: the order was bought in the inviter's own shop;
`same_shop`: at least `REFERRAL_HOLD_SAME_SHOP_ORDERS` (default 3) invited first orders of the inviter, and more than half of them, were bought in the shop of this order, where an order counts unless its reward is `VOID` without a decision of an admin;
`signup_burst`: the invited account registered in a span of 24 hours in which at least `REFERRAL_HOLD_SIGNUP_BURST` (default 5) accounts invited by the same inviter registered;
`small_order`: the money paid for the order is less than the reward.
A held reward SHALL publish no event, SHALL leave the referral `QUALIFIED`, SHALL count for the lifetime cap and SHALL be part of `pending_xu`. `ListReferralRewards` SHALL return it with the status `HELD` and without the signals. Both limits SHALL be checked at start. For the signals `ApplyOrderCompleted` SHALL store the seller and the total of the order with the reward.

#### Scenario: Referral review: Each signal holds at its limit and not below it
- **WHEN** the signals are computed at the limit of each signal and one step below it
- **THEN** exactly that signal is found at the limit and none below it
- **VERIFIED BY**: `contexts/growth/referral/internal/store/hold_signals_test.go` `TestEachSignalIsFoundAtItsLimitAndNotBelow`

#### Scenario: Referral review: A first order in the inviter's own shop is held
- **WHEN** a seller invites a buyer, the first order of that buyer is in the shop of the seller, and the sweep runs after the return window
- **THEN** the reward is `HELD` with the signal `self_shop`, no `ReferralRewardReleased` is written and the referral stays `QUALIFIED`
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAFirstOrderInTheInvitersShopIsHeld`

#### Scenario: Referral review: The signals see the orders and accounts of the inviter
- **WHEN** three invited first orders are in one shop, or five invited accounts registered within 24 hours, and the sweep runs
- **THEN** the due rewards are `HELD` with `same_shop` or `signup_burst`, and the rewards of another inviter are released
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestTheSignalsSeeTheOrdersAndAccountsOfTheInviter`

#### Scenario: Referral review: Two sweeps give one state
- **WHEN** two sweeps run at the same time over a suspicious reward and an ordinary one
- **THEN** the first is `HELD` once without an event and the second is released once
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_pg_test.go` `TestTwoSweepsGiveOneState`

#### Scenario: Referral review: A held reward counts for the lifetime cap
- **WHEN** an inviter with a lifetime cap of 1 has one `HELD` reward and a second invitee completes an order
- **THEN** no reward is created, the referral of the second invitee is `CAPPED`, and `pending_xu` still holds the held reward
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAHeldRewardCountsForTheLifetimeCap`

#### Scenario: Referral review: An invalid limit stops the start
- **WHEN** `REFERRAL_HOLD_SAME_SHOP_ORDERS` is 1 or `REFERRAL_HOLD_SIGNUP_BURST` is 0
- **THEN** loading the settings fails and names the variable
- **VERIFIED BY**: `contexts/growth/referral/internal/config/hold_settings_test.go` `TestInvalidHoldLimitsAreRefused`

### Requirement: An admin resolves held rewards

`ReferralService` SHALL offer `ListHeldRewards(status, page)`, which lists the rewards that were held, newest first, with the inviter, the invited account, the order, the shop, the total of the order, the signals and the decision, and `ResolveHeldReward(reward_id, resolution, note)`. The first SHALL need `referral.view` and the second `referral.decide` of a user principal: a caller without a principal SHALL get `UNAUTHENTICATED` and any other caller `PERMISSION_DENIED`. An unspecified status SHALL mean `HELD`. A resolve SHALL need the resolution `RELEASE` or `VOID` and a note of 1 to 500 characters, else `INVALID_ARGUMENT`. It SHALL write the audit event `referral.reward_resolve` first and SHALL change nothing and answer `UNAVAILABLE` when that fails. It SHALL change the reward only from `HELD`, else `FAILED_PRECONDITION`, and SHALL store the decision, the admin, the time and the note. `RELEASE` SHALL set the reward back to `PENDING`; the sweep SHALL then release it under both caps without computing the signals. `VOID` SHALL end the reward and SHALL leave the referral `QUALIFIED`, so that a later order earns nothing. The service SHALL refuse to start without `UPSTREAM_AUDIT_ADDR`.

#### Scenario: Referral review: Only an admin lists and resolves
- **WHEN** a caller without a principal, a buyer and an admin call both RPCs
- **THEN** the first gets `UNAUTHENTICATED`, the second `PERMISSION_DENIED`, nothing changes for either, and the admin succeeds
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestOnlyAnAdminListsAndResolvesHeldRewards`

#### Scenario: Referral review: The queue shows the signals and the decision
- **WHEN** an admin lists held rewards page by page, and lists the voided ones after a decision
- **THEN** each page holds the next rewards with their signals, order and shop, and the voided reward carries the decision, the admin and the note
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestTheQueueShowsTheSignalsAndTheDecision`

#### Scenario: Referral review: A decision is audited first
- **WHEN** an admin resolves a held reward while audit answers, and another one while audit is down
- **THEN** the first writes one event `referral.reward_resolve` before the change, and the second answers `UNAVAILABLE` and leaves the reward `HELD`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestADecisionIsAuditedFirst`

#### Scenario: Referral review: An invalid decision is refused
- **WHEN** an admin resolves without a resolution, without a note, with a note of 501 characters, an unknown reward, or a reward that is not held
- **THEN** the answers are `INVALID_ARGUMENT` for the first three, `NOT_FOUND` and `FAILED_PRECONDITION`, and no audit event is written
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestAnInvalidDecisionIsRefused`

#### Scenario: Referral review: A released decision keeps the caps
- **WHEN** an admin releases a held reward whose inviter is at the daily cap, and the sweep runs on that day and on the next
- **THEN** the reward stays `PENDING` on that day, is `RELEASED` on the next with one event, and the signals do not hold it again
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAReleasedDecisionKeepsTheCapsAndSkipsTheSignals`

#### Scenario: Referral review: A voided reward is not earned again
- **WHEN** an admin voids a held reward and the invitee completes another order
- **THEN** no new reward exists and the referral is still `QUALIFIED`
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAVoidedRewardIsNotEarnedAgain`

#### Scenario: Referral review: Two admins decide at the same time
- **WHEN** two admins resolve one held reward at the same time with different decisions
- **THEN** one succeeds, the other is refused as not held, and the stored decision is the one of the first
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_pg_test.go` `TestTwoDecisionsGiveOneState`

#### Scenario: Referral review: An admin stops a self-made reward end to end
- **WHEN** a seller invites a buyer who buys first in the shop of the seller, the return window ends, and an admin voids the held reward through the gateway
- **THEN** the seller sees the reward as held and then no reward, no `ReferralRewardReleased` is published for it, and the audit log has one `referral.reward_resolve` of the admin
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/event_contract_test.go` `TestTheCompletedOrderThatOrderProducesIsHeldInTheInvitersOwnShop`; `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAFirstOrderInTheInvitersShopIsHeld`; `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAVoidedRewardLeavesTheInviterNothing`; `contexts/growth/referral/internal/app/reward_review_test.go` `TestAppAuditsTheVoidOfAHeldReward`

#### Scenario: Referral review: The service needs the audit address
- **WHEN** `referral` starts without `UPSTREAM_AUDIT_ADDR`
- **THEN** loading the settings fails and names the variable
- **VERIFIED BY**: `contexts/growth/referral/internal/config/hold_settings_test.go` `TestTheAuditAddressIsRequired`

### Requirement: An order returned in full voids the reward

`referral` SHALL consume `order.events` `platform.order.v1.OrderReturnsClosed`, which `order` sends once when an order can no longer be returned, and SHALL store the order with its closing time and `all_goods_undone`. When a reward linked to the order id is `PENDING` or `HELD` and all goods were undone, it SHALL set the reward to `VOID` and its referral back to `ATTRIBUTED` in one transaction, so a later `OrderCompleted` of the same invitee can qualify again. When not all goods were undone, it SHALL mark the reward with the closing time, which frees it for release. A request, a rejection or a partial return SHALL NOT void a reward. An event for an order with no reward, or whose reward is already `RELEASED` or `VOID`, SHALL change no reward. A void and a release of the same reward SHALL never both succeed: a release SHALL be conditional on the current status `PENDING` and on the mark, and a void on `PENDING` or `HELD`.

#### Scenario: A return voids a pending reward
- **WHEN** `OrderReturnsClosed` for order `o1` with `all_goods_undone` is consumed while its reward is `PENDING`
- **THEN** the reward is `VOID`, the referral is `ATTRIBUTED`, and `alice`'s `pending_xu` is 0
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/returns_closed_test.go` `TestAnOrderReturnedInFullVoidsItsReward`

#### Scenario: A partial return keeps the reward
- **WHEN** `OrderReturnsClosed` for order `o1` without `all_goods_undone` is consumed, and nothing was consumed for the return requests before it
- **THEN** the reward is `PENDING` with the closing time and is released by the next sweep
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/returns_closed_test.go` `TestAPartialReturnKeepsTheReward`

#### Scenario: The next order qualifies again after a void
- **WHEN** the reward of `o1` was voided and `OrderCompleted` for a new order `o3` of `bob` is consumed, while an order `o2` was completed before the void
- **THEN** a new `PENDING` reward exists for `o3` and none for `o2`, and the referral is `QUALIFIED`
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/order_test.go` `TestRequalifyAfterVoid`

#### Scenario: A return after release changes nothing
- **WHEN** `OrderReturnsClosed` for order `o1` is delivered again after its reward was `RELEASED`
- **THEN** the reward stays `RELEASED` and `alice`'s `released_xu` is unchanged
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/returns_closed_test.go` `TestAClosingAfterTheReleaseIsIgnored`

#### Scenario: A return for an unrelated order is ignored
- **WHEN** `OrderReturnsClosed` is consumed for an order that has no reward
- **THEN** the order is stored as closed, no reward changes and no event is written
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/returns_closed_test.go` `TestAClosingWithoutARewardIsRemembered`

#### Scenario: A completion that comes after the closing
- **WHEN** the `OrderCompleted` of an order was parked and is sent again after its `OrderReturnsClosed`, once with `all_goods_undone` and once without, also when both events are handled at the same time
- **THEN** the first order gets no reward and its referral stays `ATTRIBUTED`, and the reward of the second is freed at once
- **VERIFIED BY**: `contexts/growth/referral/internal/store/attribution_pg_test.go` `TestACompletionAfterTheClosingIsNotStuck`

#### Scenario: A release and a void racing on one reward end in exactly one state
- **WHEN** the sweeper release and an `OrderReturnsClosed` with `all_goods_undone` for the same reward run concurrently
- **THEN** the reward ends `VOID` with no `ReferralRewardReleased` outbox row, because it had no mark to be released
- **VERIFIED BY**: `contexts/growth/referral/internal/store/attribution_pg_test.go` `TestReleaseAndVoidAreMutuallyExclusive`

#### Scenario: Referral review: A return ends a held reward
- **WHEN** `OrderReturnsClosed` with `all_goods_undone` for order `o1` is consumed while its reward is `HELD`
- **THEN** the reward is `VOID`, the referral is `ATTRIBUTED` and the next completed order of the invitee creates a new reward
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAReturnEndsAHeldReward`

#### Scenario: Referral: The order returned in full in the browser stack
- **WHEN** the first order of an invitee is returned in full and settled, and he completes another one after the closing
- **THEN** the inviter lists one PENDING reward, that of the second order
- **VERIFIED BY**: `e2e/tests/e2e/features/referral/referral_reward.feature` `A return before release voids the reward and the next order qualifies`

### Requirement: Referral refusals name their cause and the age limit is sent

`RedeemReferral` SHALL answer `NOT_ELIGIBLE` with `max_account_age_seconds` for an account that is too old, `ALREADY_PURCHASED` for one with a completed order and `REGISTRATION_PENDING` for one whose registration has not arrived. `GetMyReferral` SHALL send the age limit.

#### Scenario: Refusal causes: Each redeem refusal names its cause
- **WHEN** an old account, a buyer with an order and an unknown account redeem a code
- **THEN** each redeem is refused with a reason of its own, not a shared one, the old one with the age limit
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/refusal_causes_test.go` `TestEachRedeemRefusalNamesItsCause`

#### Scenario: Refusal causes: The summary sends the age limit
- **WHEN** a user reads the referral summary
- **THEN** it holds `redeem_max_account_age_seconds`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/refusal_causes_test.go` `TestMyReferralSendsTheAgeLimit`
