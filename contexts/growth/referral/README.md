# referral

Go gRPC service for the **referral program** and the **short share links** of the Promotion & Growth context
(ADR-0022 merged the former sharing service into it). Referrals: per-user referral codes, redemption of
someone else's code (each user can be referred at most once), and an inviter reward ledger in xu.
Invitees are attributed asynchronously from `identity.events`; the inviter reward is `PENDING` when the
invitee's first order completes and is released by a sweeper after that order can no longer be returned, unless
all its goods were taken back, or it looks suspicious: then it is `HELD` until an admin decides. Share links: a short code per creator, target and set of UTM parameters,
counted on every resolve. It owns the `referral_db` Postgres database; no other service writes these tables. Rewards are
accounting intent only: no wallet or money movement happens here. Deployed in the local compose stack
on gRPC port **50062**; reached from clients through `gateway` (`UPSTREAM_REFERRAL_ADDR`,
default `referral:50062`).

## Contract

Services on one port: `platform.referral.v1.ReferralService` (`contracts/platform/referral/v1/referral.proto`)
and `platform.sharing.v1.SharingService` (`contracts/platform/sharing/v1/sharing.proto`).
Also registers gRPC health (see Health) and gRPC reflection when `GRPC_REFLECTION_ENABLED=true` (refused unless `ENV` is `local` or `test`).

### ReferralService

Authorization rule (same for every `ReferralService` RPC): the handler resolves the caller from the `x-principal-id` gRPC
metadata via the `packages/go` auth interceptor (`auth.RequirePrincipal` in `internal/rpc`) and **never from the request body**.
Every RPC acts only on the caller's own data, except the two review RPCs, which need a staff permission of a user: `referral.view` to list and `referral.decide` to resolve.
A missing or empty `x-principal-id` returns `Unauthenticated`, and so does the gateway's anonymous principal (`x-principal-id` equal to `anonymous` or `x-principal-type` equal to `anonymous`).

| RPC | Behavior | Errors |
|---|---|---|
| `CreateReferralCode` | Returns the caller's code, minting one (`REF` + 8 chars of a UUID, upper case) if none exists. Idempotent. | `Unauthenticated`; `NotFound` erased caller |
| `GetMyReferral` | Caller's code (minted on first read), `invited_count`, `pending_xu` (rewards that are `PENDING` or `HELD`), `released_xu` and `rewards_total` (equal to `released_xu`), all xu. | `Unauthenticated`; `NotFound` erased caller |
| `RedeemReferral` | Caller redeems `code` owned by another user: attributes the caller as referee (status `ATTRIBUTED`, `ReferralAttributed` in the same transaction) and credits nothing. Only an account younger than `REFERRAL_REDEEM_MAX_ACCOUNT_AGE` with a stored registration and no completed order may redeem. The refusals are `NOT_ELIGIBLE` (too old; metadata `max_account_age_seconds`), `ALREADY_PURCHASED` and `REGISTRATION_PENDING`; `GetMyReferral` sends the age limit as `redeem_max_account_age_seconds`. | `InvalidArgument` empty code; `NotFound` unknown code or erased caller; `FailedPrecondition` with an English message and a reason of domain `referral`: `SELF_REFERRAL`, `ALREADY_REDEEMED`, `NOT_ELIGIBLE` or `REFERRER_CAPPED`; `Unauthenticated` |
| `ListReferralRewards` | Caller's own `PENDING`, `HELD` and `RELEASED` rewards (`VOID` omitted) with `status`, `reward_reason`, `amount` in xu and `release_at`, newest first. Cursor is a decimal row offset; default page size 20, max 100. `page.total` is the length of the returned page, not the full count. | `Unauthenticated` |
| `ListHeldRewards` | User with `referral.view`. Rewards that the sweeper held, of one status (unspecified means `HELD`), newest first, with ids, order total, signals and the decision. Cursor and page sizes as above; `page.total` is the full count. | `Unauthenticated`; `PermissionDenied`; `InvalidArgument` unknown status |
| `ResolveHeldReward` | User with `referral.decide`. `RELEASE` sets a `HELD` reward back to `PENDING`, and the next sweep releases it under both caps without computing the signals; `VOID` ends it, and the referral stays `QUALIFIED`, so a later order earns nothing. Writes the audit event `referral.reward_resolve` first (`internal/referral/review.go`). | `InvalidArgument` no resolution or a note outside 1 to 500 characters; `NotFound`; `FailedPrecondition` not `HELD`; `Unavailable` audit down, nothing changes |

### Review signals

The sweeper computes them for a due `PENDING` reward without a decision, under the lock on the inviter's code row and before the caps
(`internal/store/hold.go`). One is enough to hold the reward:

| Signal | When |
|---|---|
| `self_shop` | The order was bought in the inviter's own shop. |
| `same_shop` | At least `REFERRAL_HOLD_SAME_SHOP_ORDERS` invited first orders, and more than half of those with a known shop, are in the shop of this order. A reward voided by a return does not count, one voided by an admin does. |
| `signup_burst` | The invited account registered in a span of 24 hours with at least `REFERRAL_HOLD_SIGNUP_BURST` accounts of the same inviter. |
| `small_order` | The money paid (`OrderCompleted.total_amount`) is less than the reward. |

A held reward counts for the lifetime cap and publishes no event. The inviter sees `HELD` and never the signals.

### SharingService

`CreateShareLink` and `ResolveShareLink` need no principal and no scope; anonymous callers are accepted. The other two act on the links of the
authenticated caller only.

| RPC | Behavior | Errors |
|---|---|---|
| `CreateShareLink(target_kind, target_id, utm)` | Returns the link that the same creator already has for this target and these `utm` pairs, which counts as a use; else mints a 7-character base62 `short_code` (crypto/rand, up to 5 tries on a collision). Callers without a principal share one link per target and `utm`. The id of an authenticated principal is stored as `created_by`; without a principal, or with the gateway's anonymous one, it is `''`. | `InvalidArgument`: unspecified or unknown `target_kind` (`ShareTargetType`: `LISTING`, `SHOP`, `SELLER`, `REFERRAL`), empty `target_id` or one over 128 runes, `utm` over 10 keys, a key over 32 runes or a value over 128. The message names the field, never the value. `NotFound` erased caller. |
| `ResolveShareLink(short_code)` | Atomically increments `click_count`, stores the time of the use and returns the target, `utm`, `og_meta` and the new `click_count`. | `InvalidArgument` empty code; `NotFound` unknown code |
| `ListMyShareLinks` | The caller's links with target, clicks and creation time, newest first, invites included. Cursor is a decimal row offset; default page size 20, max 100. | `Unauthenticated` |
| `DeleteShareLink(short_code)` | Deletes an own link; its code stops resolving. | `Unauthenticated`; `InvalidArgument` empty code; `NotFound` unknown code or a link of another user; `FailedPrecondition` a `REFERRAL` link, because invites were already sent |

Consumes: `audit` `AuditService/WriteAuditEvent` as the service principal `service-referral` (scope `audit.write`). Postgres and Kafka. A share link's target is not checked against the service that owns it.

## Events

Consumed (envelope `platform.events.v1.EventEnvelope`, durable consumer groups, idempotent through
`referral_processed_events`, malformed payloads go to the dead-letter topic):

| Topic | Envelope type | Effect |
|---|---|---|
| `identity.events` | `platform.identity.v1.UserRegistered` | Stores the registration time; a non-empty `referral_code` creates an `ATTRIBUTED` referral or a rejection. DLQ `identity.events.referral-signup.dlq`. |
| `order.events` | `platform.order.v1.OrderCompleted` | Stores the buyer's completed-order fact; the first completed order of an `ATTRIBUTED` referral creates a `PENDING` reward with `release_at = return_window_ends_at`, or marks the referral `CAPPED`. DLQ `order.events.referral.dlq`. |
| `identity.events` | `platform.identity.v1.UserErased` | Own group `referral.erasure`, DLQ `identity.events.referral.dlq`. In one transaction first sets the user's `PENDING` and `HELD` rewards (as referrer) to `VOID` and empties the `note` of the rewards the user is referrer, referee or seller of, clears the user as `seller_id` and `resolved_by` of any reward, then deletes the user's `referral_codes`, `referral_accounts` and `referral_buyer_orders` rows (the code stops resolving) and sets `share_links.created_by` to `''` and clears `dedupe_key` on the user's links, which keep their code, target and `click_count`; deletes every link of the kind `shop` or `seller` whose target is the user, whoever made it; `referrals` and `referral_rewards` stay as the ledger, and `RELEASED` and `VOID` rewards are never changed. Idempotent; a user without data is a no-op; malformed events are parked. The `UserRegistered` consumer skips this type. |
| `order.events` | `platform.order.v1.OrderReturnsClosed` | Stores the order with its closing time. With `all_goods_undone` it voids a `PENDING` or `HELD` reward of that order and returns the referral to `ATTRIBUTED`; else it frees the reward for release. An `OrderCompleted` that comes later gets no reward, or a freed one. A referrer with no `referral_codes` row is treated as erased: `OrderCompleted` stores the buyer's fact and creates no reward, `OrderReturnsClosed` changes no reward, and neither returns an error. |

The erasure also remembers the user in `referral_erased_users`, in the same transaction and under a lock per user that
`UserRegistered` and `OrderCompleted` share. A `UserRegistered` or `OrderCompleted` of a remembered user stores and publishes nothing, so its
referrer gets no reward: it is logged without the user (`event of an erased user skipped`) and its offset is committed.
An `OrderReturnsClosed` is still applied, because it only ends or frees the referrer's reward.
The calls that store something for their caller (`CreateReferralCode`, `GetMyReferral`, `RedeemReferral`, `CreateShareLink`) take the same lock and
answer `NotFound` (`user not found`, as identity does) when the caller was erased but the access token is still valid.

Produced through the `referral_outbox_events` outbox relayer on `referral.events`, keyed by referee id,
with a stable event id:

| Envelope type | When |
|---|---|
| `platform.referral.v1.ReferralAttributed` | A referral row is created (signup or manual redeem). |
| `platform.referral.v1.ReferralRejected` | A signup code is unknown, the user's own, or its owner is at the lifetime cap. |
| `platform.referral.v1.ReferralRewardReleased` | The sweeper releases a due reward under the daily and lifetime caps. |

A sweeper runs every `REFERRAL_RELEASE_SWEEP_INTERVAL`, releases the `PENDING` rewards of closed orders, oldest closing first
(daily cap counted per calendar day in `REFERRAL_CAP_TIMEZONE`), voids any `PENDING` reward whose referrer has no code row (left by an erasure that ran before rewards were voided on erasure, no outbox row) and purges processed-event and closed-order rows older than 7 days.

A daily job, which also runs at start, deletes the share links with an empty `created_by` that were not used for 180 days
(`internal/sharelink/dedupe.go` `UnusedRetention`). Links with an owner and `referral` links stay.

## Data

Database `referral_db` (role `referral_app`, which reads and writes rows only), three migrations in `contexts/growth/migrations/referral`: `0001_init` creates the schema, `0002_returns_closed` adds the closing of orders, `0003_referee_note_index` indexes the referee of a reward with a note for the erasure.

| Table | Purpose |
|---|---|
| `referral_codes` | One code per user (`user_id` PK, `code` unique, trimmed upper case; every lookup normalises the code). |
| `referrals` | `referrer_id`, `referee_id` (unique, so a user is referred once), `code`, `status` (`ATTRIBUTED`, `QUALIFIED`, `REWARDED`, `CAPPED`), `attributed_at`; index on `referrer_id`. |
| `referral_rewards` | Reward ledger: `id`, `user_id`, `amount` (BIGINT xu), `reason` (`invitee_first_order`), `status` (`PENDING`, `HELD`, `RELEASED`, `VOID`), `release_at` (earliest date, for display), `returns_closed_at`, `released_at`, `order_id` (unique when set), `referee_id`, `seller_id`, `order_total` (money paid), `signals`, `resolution` (empty, `RELEASE`, `VOID`), `resolved_by`, `resolved_at`, `note`; indexes `(user_id, created_at DESC)`, `(status, returns_closed_at, id)`, `(user_id, released_at)`. |
| `referral_closed_orders` | `order_id` PK, `closed_at`, `all_goods_undone`: one row per `OrderReturnsClosed`, no user id. |
| `referral_accounts` | `user_id` PK, `registered_at`: the earliest time a `UserRegistered` gave. |
| `referral_buyer_orders` | `buyer_id` PK, `first_completed_at` from `OrderCompleted`. |
| `referral_processed_events` | `event_id` PK, `processed_at`; consumer idempotency, purged after 7 days. |
| `referral_erased_users` | Erased users: `user_hmac` PK (hex HMAC-SHA256 of the user id keyed by `ERASURE_TOMBSTONE_SECRET`; no clear id), `erased_at`; never purged. |
| `referral_outbox_events` | Outbox rows published to `referral.events`. |
| `share_links` | One row per short code: `short_code` PK, `target_type` (CHECK: `listing`, `shop`, `seller`, `referral`), `target_id`, `utm`, `og_title`, `og_description`, `og_image_url`, `click_count`, `created_at`, `created_by` (`''` = anonymous), `dedupe_key` (unique hash over creator, target and `utm`; empty for links made before `0006` and for links of erased users), `last_used_at`; index `idx_share_links_target` on the target. |

The service holds no migration and never migrates. The image `agora-growth-migrations`
(`infra/docker/migrations.Dockerfile`, argument `referral`) applies the SQL as the role `referral_owner`, and exits
non-zero on failure or a dirty state; the `referral-migrate` job in the root `infra/compose/services.yaml` runs it.

## Configuration

Settings are loaded by `internal/config` through `packages/go/pkg/config`. `.env.example` lists exactly the settings; `make check-env UNIT=contexts/growth/referral` verifies it.

| Variable | Default | Notes |
|---|---|---|
| `REFERRAL_ERASURE_CONSUMER_GROUP` | `referral.erasure` | `UserErased` consumer group on `identity.events`. |
| `REFERRAL_ERASURE_DLQ_TOPIC` | `identity.events.referral.dlq` | Dead-letter topic of the erasure consumer. |
| `ERASURE_TOMBSTONE_SECRET` | local value for local/test | Required when ENV is staging or prod, never empty. Key of the HMAC under which erased users are remembered (`referral_erased_users`). After a change the users erased before are no longer recognised. |
| `ENV` | none | Required: `local`, `test`, `staging` or `prod`. |
| `LOG_LEVEL` | `info` | Log level. |
| `LOG_JSON` | `true` | JSON logs. |
| `GRPC_HOST` | `0.0.0.0` | gRPC bind host. |
| `GRPC_PORT` | none | Required. gRPC port (`.env.example`: `50062`). |
| `GRPC_REFLECTION_ENABLED` | `false` | gRPC reflection (`.env.example` and compose set `true`). |
| `SHUTDOWN_GRACE` | `10s` | Time running calls get to finish; the workers and the closers get up to 2 s each after it. |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | Delay before draining on shutdown. |
| `DATABASE_URL` | none | Required. `.env.example` points at `localhost:5444`; the compose Postgres is `localhost:5432` from the host and `postgres:5432` inside compose. |
| `DB_MAX_CONNS` | `10` | Postgres pool size. |
| `OTEL_ENABLED` | `false` | Enable OpenTelemetry. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | OTLP endpoint (`.env.example`: `localhost:4317`). |
| `OTEL_SERVICE_NAME` | `referral` | OTel service name. |
| `KAFKA_BROKERS` | `localhost:9092` | Broker list; required in staging and production. |
| `OUTBOX_POLL_INTERVAL` | `1s` | Outbox relayer poll interval. |
| `OUTBOX_BATCH_SIZE` | `100` | Outbox rows per relay pass. |
| `OUTBOX_CLAIM_LOCK` | `60s` | Outbox row lease. |
| `REFERRAL_REWARD_XU` | `10000` | Reward per qualified invitee, in xu; must be positive. |
| `REFERRAL_DAILY_CAP` | `5` | Rewards released per inviter per calendar day; must be positive. |
| `REFERRAL_LIFETIME_CAP` | `50` | Rewards per inviter over a lifetime; must be positive. |
| `REFERRAL_HOLD_SAME_SHOP_ORDERS` | `3` | Limit of the signal `same_shop`; must be above 1. |
| `REFERRAL_HOLD_SIGNUP_BURST` | `5` | Limit of the signal `signup_burst`; must be above 1. |
| `UPSTREAM_AUDIT_ADDR` | none | Required. `audit` gRPC address (`audit:50066` in compose). |
| `REFERRAL_REDEEM_MAX_ACCOUNT_AGE` | `168h` | Oldest account that may redeem manually. |
| `REFERRAL_RELEASE_SWEEP_INTERVAL` | `1m` | Sweeper interval. |
| `REFERRAL_CAP_TIMEZONE` | `Asia/Ho_Chi_Minh` | Timezone of the daily cap day. |
| `IDENTITY_EVENTS_TOPIC` | `identity.events` | Consumed topic for `UserRegistered`. |
| `ORDER_EVENTS_TOPIC` | `order.events` | Consumed topic for `OrderCompleted` and `OrderReturnsClosed`. |
| `REFERRAL_EVENTS_TOPIC` | `referral.events` | Produced topic. |
| `REFERRAL_IDENTITY_CONSUMER_GROUP` | `referral.identity` | Consumer group for `identity.events`. |
| `REFERRAL_ORDER_CONSUMER_GROUP` | `referral.order` | Consumer group for `order.events`. |
| `REFERRAL_IDENTITY_DLQ_TOPIC` | `identity.events.referral-signup.dlq` | Dead-letter topic for `identity.events`. |
| `REFERRAL_ORDER_DLQ_TOPIC` | `order.events.referral.dlq` | Dead-letter topic for `order.events`. |
| `LOG_KEY_FP_SECRET` | none (`.env.example`: `local-dev-log-key-fp-secret`) | Optional key of the fingerprints that replace record keys and principal ids in logs. Unset: a random key per process for record keys, and for principal ids outside a local `ENV`. |

## Health

The overall gRPC health status (`""`, readiness) is `NOT_SERVING` while the database does not answer and while the
service drains, and `SERVING` again after recovery. The separate `liveness` service does not depend on the database; the
GitOps chart points the liveness probe at it. A Kafka outage changes neither.

## Run locally

Root stack (from the repo root):

```
docker compose up -d --build            # whole stack incl. postgres, referral-migrate, referral
docker compose up -d --build referral   # this service + its migrate job, Postgres and Redpanda
```

`referral` has no published host port in compose; reach it via `gateway`. There is no
`--profile jobs` component for this service.

Standalone: `make run UNIT=contexts/growth/referral` (`go run ./cmd/server`) needs generated code (see Gotchas) and a Postgres
reachable at `DATABASE_URL` with the migrations applied and a Kafka broker at `KAFKA_BROKERS`.

## Build, test, lint

Layout follows ADR-0016 on `packages/go`, in the root module (ADR-0023): `cmd/server` (entry), `internal/app` (wiring), `internal/config` (settings), `internal/rpc` (gRPC handlers), `internal/referral` (referral logic and sweeper), `internal/sharelink` (share link logic), `internal/store` (Postgres store, `internal/store/fake` for tests), `internal/consumer` (Kafka consumers), `internal/events` (outbox envelopes), `internal/upstream` (audit client).

| Command | Does |
|---|---|
| `make proto` | `buf generate` of the whole contract into `packages/go/gen` (needs `buf`, and network for the remote plugins) |
| `make build UNIT=contexts/growth/referral` / `make test UNIT=contexts/growth/referral` | `go build ./...` / `go test -race ./...`. |
| `make check UNIT=contexts/growth/referral` | vet + lint + test + check-env. |

Go 1.26 (root `go.mod`). The image is built by `infra/docker/go.Dockerfile` with `UNIT=contexts/growth/referral`.

## Spec and verification

- `FEATURES.yaml` lists the scenarios of both parts (`referral*` and `sharing*` ids); the buyer screens are in
  `apps/buyer/FEATURES.yaml`. Specs: `openspec/specs/referral-*` and `openspec/specs/sharing-service`.
- E2E coverage is verified in `e2e`: `make -C e2e features-check` (CI gate) and
  `make -C e2e spec-check CHANGE=<id>`.
- Behavior changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC.

## Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- A share link stores no preview: `og_meta` has an empty title, description and image URL. The web page that a link
  opens writes its own preview. The `utm` map is stored and returned as sent; it is not appended to any URL.

## Known gaps

- **Trusts `x-principal-id` from any caller that can reach the port.** There is no mTLS or service
  identity (ADR-0010 interim: network isolation only). The service does not verify that the caller is
  the gateway.
- The review limits are guesses without data. Accounts that share an address, a device or a phone are not seen, and an honest group that buys
  in one shop can be held.
- `ListReferralRewards` `page.total` is the page length, not the ledger size.
- Accepted: redeeming a code takes no lock on the referee; the unique `referee_id` refuses the second row. A reward is missed when the order event
  is read before the sign-up event, which needs an outage longer than the time from sign-up to a completed order.
- `CreateShareLink` is open to anonymous callers and this service has no rate limit. One row per target and `utm` bounds repeated clicks, but
  invented `utm` values still make new rows; the rate limit of the gateway and the 180 days bound those.
- Links with an empty `created_by` belong to nobody: all visitors who share one target share one click count, and none of them can delete the link. Nothing uses the index on the target of a share link yet.

## Links

- Root rules: [`../../../AGENTS.md`](../../../AGENTS.md) (service table row for `referral`).
- ADRs (`../../../docs/adr/`): `0021-one-proto-source.md`, `0003-auth-model.md`,
  `0006-rs256-jwks-auth.md`, `0010-service-zero-trust.md`, `0022-merge-sharing-into-referral.md`.
