# listing

Go gRPC service that owns the marketplace **listing write-model**: listings and variants, categories, featured products of shops, bundles, and stock reservations. It is the bounded context behind `platform.listing.v1.ListingService` (CQRS write side, ADR-0005). Every listing write also records a `ListingChanged` event in a transactional outbox (ADR-0002) that a background relayer publishes to Kafka for read models such as `search`.

Status: deployed service (root `infra/compose/services.yaml`, `listing:50051`). Only this service connects to its Postgres `listing_db`.

## Contract

Served: `platform.listing.v1.ListingService` (`contracts/platform/listing/v1/listing.proto`), port `50051` (`GRPC_PORT`). The principal comes from gateway-forwarded metadata `x-principal-id`, `x-principal-type`, `x-principal-scopes` (ADR-0003); this service does no JWT verification. Handlers enforce scopes with `RequireScopes`, `RequireScopesAllowAnonymous` and `RequireService` of `packages/go/pkg/auth`. An anonymous principal passes the `listing.read` RPCs when it holds that scope. No principal gives `Unauthenticated`; a missing scope gives `PermissionDenied`.

| RPC | Authorization | Notes |
|---|---|---|
| `GetListing`, `ListListings`, `ListCategories`, `GetCategory` | `listing.read` | `NotFound` for an unknown id, and for a non-published listing unless the caller is its owner, a user with `moderation.view` or a service principal. `ListListings` returns published listings; another `status` needs `moderation.view` or a service principal (`PermissionDenied`). It returns the newest listing first (`created_at`, then `id`, descending); its cursor is opaque and a malformed one is `InvalidArgument` |
| `ListBrands` | `listing.read` (anonymous allowed) | the seeded brand list, `NO_BRAND` included, by name |
| `BatchGetListings` | `listing.read` | at most 100 ids (repeats included), else `InvalidArgument`. Request order, a repeated id once; unknown ids and listings the caller may not see are left out. `description` is always empty |
| `ListMyListings` | `listing.write` | caller's own listings; optional `statuses` (OR-ed; `LISTING_STATUS_UNSPECIFIED` gives `InvalidArgument`) and `query` (trimmed, case-insensitive title match, blank ignored, over 100 runes gives `InvalidArgument`, never logged) |
| `CreateListing` | `listing.write` | seller id forced from the principal; a client-supplied `listing.id` is ignored (always a new uuid). Title (trimmed, 1 to 200 characters), price (1 to 1,000,000,000,000), stock and variant stock (0 to 2,147,483,647) and variant price (0 to 1,000,000,000,000, `0` means "use the listing price") are validated before any write: `InvalidArgument` otherwise, after the scope check. Every variant needs one or two `options`, at most one per group (colour, size): a value that `contracts/variant-options/options.json` lists for the category, or a custom text of 1 to 50 characters without control characters (`InvalidArgument` otherwise). The variant name is built from their labels ("Đỏ / L"); a name sent by the client is ignored. Title and SKU are stored trimmed; description is at most 5,000 characters; currency is VND (empty is stored as VND); a non-empty SKU matches `[A-Za-z0-9._-]{1,64}` and is unique per seller (`SKU_TAKEN`); a named category must exist; a variant image is empty or an upload key. Optional attributes: `brand_code` (a code of `ListBrands`, else `BRAND_UNKNOWN`), `brand_other` (at most 50 characters, shown, never a filter), `origin_country` (ISO 3166-1 alpha-2) and `weight_grams` (1 to 1,000,000, 0 for none); an update replaces them. Custom option texts, SKUs and the brand text are screened with the title. Every refusal for a state or a limit carries an `ErrorInfo` reason of domain `listing` with the limit as metadata (`contracts/testdata/refusal-reasons.json`). A bundle title is 1 to 120 characters and passes the same screen (`BUNDLE_TITLE_REFUSED`; `Unavailable` when the screen does not answer). Capped by the seller plan `max_listings` (`promotion` `GetEntitlements`; every status counts, an unlimited allowance has no cap): at the cap `ResourceExhausted` with `ErrorInfo` reason `PLAN_LISTING_LIMIT`; a seller without a shop is `FailedPrecondition` `SHOP_REQUIRED` (also for bundles; `Unavailable` when the copy has no shop and `shop` does not answer), and creating as published while the seller may not sell is `FailedPrecondition` `SHOP_NOT_SELLING`; entitlements down, slow or malformed is `Unavailable` (fail closed) |
| `UpdateListing`, `DeleteListing` | `listing.write`, owner only (no scope or staff permission opens the listing of somebody else; neither call is audited) | `PermissionDenied` "not the listing owner"; delete is a hard `DELETE`. Update validates title, price, variant price and variant options like create. Stock is written only by the signed deltas `stock_delta` (base) and `variant_stock_deltas` (per existing variant, one entry per id): `Listing.stock` and `Variant.stock` of an existing row are ignored, so a stale form never restores sold units. Each delta is one conditional statement in the update's transaction; a result below zero (which includes units held by active reservations, because reserve already subtracts them) is `FailedPrecondition`, above 2147483647 less the units of reservations that are not released (active or committed) and have not come back `InvalidArgument`, so units that come back always fit, and either rolls back the whole update. Variants are upserted by id (options, name, sku, price, image; stock untouched); a variant without an id is inserted with its `stock` as initial stock; a variant id of another listing, an unknown id or a repeated delta id is `InvalidArgument`; a stored variant missing from the request is removed unless it has an active reservation (`FailedPrecondition`). A write applies only if the listing's status and `updated_at` are unchanged since the service read it (`FailedPrecondition` otherwise, reload and retry), so it never lifts a ban or a hold that came in between. Banned and held listings refuse a stock delta, unless the listing is held only for its shop. Publishing a draft while the seller may not sell is `SHOP_NOT_SELLING` |
| `BatchUpdateOffers` | `listing.write` | price and stock of 1 to 50 own listings or variants, nothing else; an admin follows the owner rule. One transaction and one `ListingChanged` per listing, so its updates are applied together and listings do not affect each other. One result per update with the stored values: `CONFLICT` (the stored price is not `expected_price`), `STOCK_BELOW_ZERO`, `LOCKED` (banned, or held for the account), `NOT_FOUND` (also a foreign listing), `INVALID`, `NOT_APPLIED` (another update of the listing was refused). `idempotency_key` names one save: its results are stored per listing in the same transaction for a day, and a repeat returns them. No review starts |
| `GetImageUploadUrl` | `listing.write` | `Unavailable` if no object store. `content_type` must be `image/jpeg`, `image/png`, `image/webp` or `image/gif` (`InvalidArgument` otherwise, empty included); the object key extension comes from the content type (the filename is ignored). `size_bytes` must be 1 to 10485760 (10 MB, `InvalidArgument` otherwise). The presigned URL signs the `content-type` and `content-length` headers (`X-Amz-SignedHeaders=content-length;content-type;host`), so storage refuses a PUT with another content type or another length |
| `SetFeaturedListings` | `listing.write`, and the caller owns the shop | replaces the featured products of a shop in the given order; empty clears. An id that is not the owner's, an empty or a repeated id is `InvalidArgument`; more ids than the plan `featured_listings` are `ResourceExhausted` with `PLAN_FEATURED_LIMIT`, and a failed plan lookup is `Unavailable`. A shop missing from the copy is looked up in `shop`: `NotFound` when there is none, `Unavailable` when `shop` does not answer. Another caller is `PermissionDenied` |
| `ListFeaturedListings` | `listing.read`, visitors included | ids in order: all for the owner of the shop, only published ones for others; an unknown shop has none |
| `CreateBundle` | `listing.write` | owner-scoped; 2 to 10 distinct own non-variant listings, price above 0 and below their sum (foreign or unknown listing: PermissionDenied; other rule breaks: InvalidArgument) |
| `GetBundle`, `ListBundlesBySeller` | `listing.read` | |
| `ModerateListing`, `ListModerationQueue` | a user with `moderation.decide` / `moderation.view` (`PermissionDenied` otherwise, also for the `admin` scope alone and for services). `ModerateListing` writes a `listing.moderate` audit entry first (`Unavailable` with no change and the message `audit trail unavailable` if `audit` is down). `reason` is a `ModerationReason`, required on REJECT and BAN; `SELLER_ENFORCEMENT` and `SHOP_NOT_ACTIVE` are refused, only the service sets them. A held listing may be rejected or banned but not approved; approving while the seller may not sell stores `held`. Queue items carry `flags` (source, reason or keyword) |
| `ReserveStock`, `ReleaseStock`, `CommitReservation`, `ReturnStock`, `BatchGetReservations` | **SERVICE principal** (type `service`) holding `listing.write` | internal RPCs; `order` calls them as `service-order`. A user, even a seller with the scope, gets `PermissionDenied` |

Reservation lifecycle (spec `inventory-reservations`, ADR-0008): `active → committed | released`, `committed → released`. Only `active` reservations expire; stock is restored once, when a reservation becomes `released`, by the quantity stored on it less the units that came back before. Units of a `committed` reservation can also come back in parts, which changes neither its status nor its quantity; over its life a reservation never gives back more than it took.

- `ReserveStock` requires `reservation_id` (`InvalidArgument` when empty; there is no ledger-less decrement). A new reservation needs the listing to be `published` (any other status, held included, is `FailedPrecondition`); the status is read under a row lock held until the reservation commits, so a concurrent ban is ordered with it. The id of an `active`/`committed` reservation is an idempotent success for the same listing, variant and quantity and `FailedPrecondition` for different ones; the id of a `released` one is `FailedPrecondition` (reserve under a new id). Out of stock returns OK with `success=false, message="insufficient stock"` (not an error code). Unknown listing or variant gives `NotFound`.
- `BatchGetReservations` reads status, quantity and returned units of 1 to 200 reservations; unknown ids are left out. `order` compares them with its orders every night.
- `CommitReservation` makes an `active` reservation `committed` (never swept). Repeat: OK. Released: `FailedPrecondition`. Unknown: `NotFound`. Empty id: `InvalidArgument`.
- `ReleaseStock` is keyed by `reservation_id` only (`InvalidArgument` when empty); `listing_id`, `variant_id` and `quantity` are ignored. It restores the stored quantity of an `active` or `committed` reservation, less the returned units, exactly once; a repeated, already swept or unknown id is a successful no-op (WARN log).
- `ReturnStock` adds units of `committed` reservations to the stock of their listing or variant, for all items or none, once per `return_key` (1 to 200 bytes; 1 to 200 different reservations, each quantity above 0, else `InvalidArgument`). A repeat with the same items is OK and changes nothing; the same key with other items, an `active` or `released` reservation, or more units than are left is `FailedPrecondition`; an unknown reservation is `NotFound`. The listing's status is not read or changed. A deleted listing or variant takes no stock: the return is recorded and succeeds.

Also serves gRPC health, and reflection when `GRPC_REFLECTION_ENABLED=true` (refused unless `ENV` is `local` or `test`).

Callers (root compose): `gateway` (`UPSTREAM_LISTING_ADDR`), `order`, `promotion` and `chat` (`UPSTREAM_LISTING_ADDR`), and `ai` (`ASSISTANT_LISTING_ADDR`). Upstream calls: `audit` (`UPSTREAM_AUDIT_ADDR`), ai `ScreenListing` (`UPSTREAM_AI_ADDR`, fails safe to no verdict) and `promotion` `SubscriptionService/GetEntitlements` (`UPSTREAM_PROMOTION_ADDR`, service principal `service-listing`, scope `promotion.read`, fails closed) and `shop` `ShopService/GetShop` (`UPSTREAM_SHOP_ADDR`, scope `shop.read`, asked only when the copy has no shop).

## Who may sell

One function decides it under the lock of the seller: the account must not be held and the copy of the shop must exist and be active. A blocked account holds `published` and `pending_review` listings (`seller_enforcement`), a blocked shop only `published` ones (`shop_not_active`); a listing returns when neither blocks it.

## Events

| Direction | Topic | Type | Key |
|---|---|---|---|
| Produces | `listing.events` (`KAFKA_LISTING_TOPIC`) | `platform.listing.v1.ListingChanged` (`CHANGE_TYPE_CREATED/UPDATED/DELETED`) in a `platform.events.v1.EventEnvelope` | listing id |
| Produces | `listing.events` | `platform.listing.v1.ListingStockChanged` in a `platform.events.v1.EventEnvelope` | listing id |
| Consumes | `identity.events` (`KAFKA_IDENTITY_TOPIC`, group `KAFKA_IDENTITY_GROUP`, DLQ `identity.events.dlq`) | `platform.identity.v1.UserStatusChanged` (holds or restores the seller's listings; a listing whose shop is not active stays held) | user id |
| Consumes | `shop.events` (`KAFKA_SHOP_TOPIC`, group `KAFKA_SHOP_GROUP`, from the start, DLQ `shop.events.listing.dlq`) | `platform.shop.v1.ShopChanged` (copies the shop, and holds or releases listings by the selling rule) and `ShopErased` (deletes the copy and featured products) | shop id |
| Consumes | `identity.events` (own group `KAFKA_ERASURE_GROUP`, DLQ `identity.events.listing.dlq`) | `platform.identity.v1.UserErased` (erases the seller's listings, bundles, featured products and shop copy, and marks the seller) | user id |

Every `Listing` in a response or in a `ListingChanged` carries `shop_id`, the stored shop of the listing; a `shop_id` sent on a write is ignored.

Every `Listing` in a response also carries `ship_from_province`, the province of the listing's shop in `shops_copy` at the time of the read (`PROVINCE_UNSPECIFIED` without a copy); it is ignored on writes and never set in a `ListingChanged`.

`server resend` writes one `ListingChanged` (`CHANGE_TYPE_UPDATED`) with the present values and a new event id for every listing, in all statuses, in batches of 100 in listing id order through the outbox; the running service sends the rows. It locks the listings and variants of a batch, so a change made at the same time is announced after the resent event. It changes no listing and prints `listings=<n>`. It can be repeated and stopped at any time. A writer that locks several of these listings or variants in another order can deadlock with it: PostgreSQL aborts the writer or the command. When the command fails that way, run it again. Use it to fill a new field in a read model. It takes the settings of the service. Each run makes `search` embed every listing again.

`ListingChanged` is emitted on Create/Update/Delete, on `ModerateListing`, and for every listing that `UserStatusChanged` or `ShopChanged` holds, releases or gives another reason (UPDATED) or `UserErased` deletes (DELETED); an update's stock delta is announced by its `ListingChanged`, which carries the stock as stored after the delta. `ListingStockChanged` is written to the outbox inside every reserve, release, return and TTL-sweep transaction that changes stock: one per affected listing, with the listing's stock after the change and only the variants that changed. The transaction holds the row lock of the listing (the sweep and a return lock their listings in id order) until it commits, also when only a variant changes, so the event with the newest `occurred_at` carries the stored stock. Idempotent no-ops (repeat reserve, repeated or unknown release, repeated return, commit) emit nothing.

Outbox: the listing write and its outbox row commit in one DB transaction. The relayer (`packages/go/pkg/outbox`) claims pending rows with `FOR UPDATE SKIP LOCKED`, produces the stored envelope, and marks rows `published`. Delivery is at-least-once; consumers dedupe on `EventEnvelope.event_id` (the outbox row id). Failures retry with exponential backoff (1s doubling, capped at 5m) and no attempt limit; only an error that is permanent for the record (for example too large) parks the row as `failed`, which blocks later events of the same listing. Published rows are deleted after 7 days. The relayer always runs.

## Data

Postgres `listing_db` (role `listing_app`, which reads and writes rows only). The migration `0001_init` in `contexts/catalog/migrations/listing` (golang-migrate, with a `.down.sql`) creates the schema, and `0003` makes `shop_id` of `listings` and `bundles` `NOT NULL` (it fails and changes nothing while a row lacks a shop), `0004` drops the unused table `storefronts` (its down migration recreates it empty), `0007` adds the text, code, SKU and category constraints after cleaning the rows (`listing_variants.seller_id`, `listings.category_ref`), `0008` adds the table `brands` and the attribute columns, and `0005` drops the unused column `shops_copy.featured_set`:

| Table | Holds |
|---|---|
| `listings` | the listing: `seller_id` (owner), `image_keys`, `category_id`, `stock`, moderation fields (`moderation_reason_code`, `moderation_note`, `screen_flags`, `moderation_decided_at`, `submitted_at`) and `held_prior_status`; indexes for the seller's filtered page (`seller_id, status, id`), the newest-first list (`status, created_at DESC, id DESC`) and the moderation queue (`status = 'pending_review'`) |
| `brands` | managed brand list (code, name), seeded by `0008` |
| `categories` | category tree; `0001_init` seeds the 8 top-level categories |
| `listing_variants` | variants with their own price and stock; `options` (JSONB array of group and value or custom text) and the `name` built from them |
| `offer_update_results` | results of `BatchUpdateOffers` per seller, idempotency key and listing; deleted after a day by the reservation sweeper and with the listing |
| `outbox_events` | SDK v1 outbox (status `pending/published/failed`, attempts, `available_at`, `locked_until`, `topic`, `traceparent`, `seq`) |
| `reservations` | stock reservations (idempotency key, `expires_at` TTL, `active/committed/released`) |
| `reservation_returns` | units that came back from a committed reservation, one row per reservation and return key |
| `shops_copy` | from `shop.events`: shop id, owner id, status, province and version of each shop; listings and bundles take their `shop_id` from it |
| `featured_listings` | the featured products of a shop, in order |
| `bundles` | bundle deals |
| `processed_events` | dedupe of `UserStatusChanged` and `UserErased`; rows are purged after 14 days |
| `seller_status_applied` | stale-event guard |
| `erased_sellers` | mark of an erased seller: SHA-256 of the user id (no key, no raw id) and the time; the reservation sweeper deletes it after 14 days |

The checks `reservations.status IN ('active','committed','released')`, `listings.stock >= 0` and `listing_variants.stock >= 0` are `NOT VALID`. Validate them by hand with `psql "$DATABASE_URL" -f scripts/validate_constraints.sql` (refuses unless every violation count is 0). It alters tables, so `DATABASE_URL` must use the login `listing_migrator`, not the one of the service.

The service holds no migration and never migrates. The image `agora-catalog-migrations` (`infra/docker/migrations.Dockerfile`, argument `listing`) applies the SQL as the role `listing_owner`, and exits non-zero on failure or a dirty state; in the root compose it runs as the one-shot `listing-migrate`, which the service waits for. A reservation sweeper (`internal/listing/sweeper.go`, tick `RESERVATION_SWEEP_INTERVAL`, TTL `RESERVATION_TTL`; defaults 1m / 15m) runs inside this service and restores stock for expired `active` reservations only (committed ones are never swept).

## Configuration

Read in `internal/config/config.go` (struct tags are the source of truth). `make check-env UNIT=contexts/catalog/listing` runs `TestEnvExampleInSync`, which fails if `.env.example` drifts from the declared fields in either direction.

| Var | Default |
|---|---|
| `ENV` | required: `local`, `test`, `staging` or `prod` |
| `LOG_LEVEL` | `info` |
| `LOG_JSON` | `true` |
| `GRPC_HOST` | `0.0.0.0` |
| `GRPC_PORT` | required (`.env.example`: `50051`) |
| `GRPC_REFLECTION_ENABLED` | `false` (root compose: `true`); refused unless `ENV` is `local` or `test` |
| `SHUTDOWN_GRACE` | `10s` (Go duration) |
| `SHUTDOWN_DRAIN_DELAY` | `0s` (Go duration) |
| `DATABASE_URL` | required |
| `DB_MAX_CONNS` | `10` |
| `STORAGE_ENDPOINT` | `localhost:9000` |
| `STORAGE_BUCKET` | `listing-images` |
| `STORAGE_ACCESS_KEY` / `STORAGE_SECRET_KEY` | `minioadmin` / `minioadmin`; the defaults are refused in staging and prod |
| `STORAGE_REGION` | `us-east-1` |
| `STORAGE_USE_SSL` | `false` |
| `STORAGE_PUBLIC_BASE_URL` | `http://localhost:9000/listing-images` (empty falls back to `<scheme>://STORAGE_ENDPOINT/STORAGE_BUCKET`) |
| `KAFKA_BROKERS` | `localhost:9092`, comma-separated; required in staging and prod |
| `KAFKA_LISTING_TOPIC` | `listing.events` |
| `KAFKA_IDENTITY_TOPIC` | `identity.events` |
| `KAFKA_IDENTITY_GROUP` | `listing.identity` |
| `KAFKA_ERASURE_GROUP` | `listing.erasure` |
| `KAFKA_SHOP_TOPIC` | `shop.events` |
| `KAFKA_SHOP_GROUP` | `listing.shop` |
| `OUTBOX_POLL_INTERVAL` | `1s` (Go duration) |
| `OUTBOX_BATCH_SIZE` | `100` |
| `OUTBOX_CLAIM_LOCK` | `60s` (Go duration) |
| `LOG_KEY_FP_SECRET` | local default; required in staging and prod. Keys the fingerprints that replace record keys in consumer logs |
| `RESERVATION_TTL` | `15m` (Go duration): how long an uncommitted (`active`) reservation holds stock before the sweeper restores it |
| `RESERVATION_SWEEP_INTERVAL` | `1m` (Go duration): sweeper period |
| `UPSTREAM_AUDIT_ADDR` | required: `audit` gRPC address (2 s per call, single attempt). `ModerateListing` is audited (`listing.moderate`) before applying and fails closed with `Unavailable` when audit is down; owner writes are never audited |
| `UPSTREAM_AI_ADDR` | required: ai gRPC address for listing auto-screening (`ScreenListing`, service principal `service-listing`, scope `ai.classify`). A failed call fails safe: the listing goes to `pending_review` |
| `UPSTREAM_PROMOTION_ADDR` | required: `promotion` gRPC address; `SubscriptionService.GetEntitlements` (service principal) supplies the seller plan limits `plan_limits.max_listings` / `featured_listings` (`unlimited` or a `count`). Missing or negative limits or a call over 2 s fail closed with `Unavailable` |
| `UPSTREAM_SHOP_ADDR` | required: `shop` gRPC address; `ShopService.GetShop` by owner (service principal `service-listing`, scope `shop.read`, 2 s) when a product is created and the copy has no shop. No shop refuses the creation, no answer is `Unavailable` with a fingerprint in the log; not a readiness check |
| `UPSTREAM_AI_TIMEOUT_SECONDS` | `2`: per-call screen timeout, single attempt, capped by the inbound deadline |
| `SCREEN_TERMS_FILE` | empty: embedded prohibited-terms list. When set, the file (one term per line, `#` comments) replaces it; a missing file stops start-up. A term matches as whole words; case, spaces and punctuation do not matter, and accents count unless the words or the term are typed without them |
| `OTEL_ENABLED` | `false` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty |
| `OTEL_SERVICE_NAME` | `listing` |

`RESERVATION_TTL` and `RESERVATION_SWEEP_INTERVAL` never fail boot: a missing, unparsable or non-positive value falls
back to the default with a WARN naming the variable. The sweeper logs `reservation sweeper started` with the effective
`reservation_ttl` and `sweep_interval` (e.g. `15m0s`, `1m0s`).

## Run locally

Full stack (from the repo root; `compose.yaml` includes `infra/compose` for Postgres and Redpanda plus `infra/compose/services.yaml`):

```
docker compose up -d --build listing
```

This builds the image, runs `listing-migrate`, and starts `listing` with `KAFKA_BROKERS=redpanda:9092`. The image is built by `infra/docker/go.Dockerfile` with `UNIT=contexts/catalog/listing` and needs `packages/go/gen`, so run `make proto` first. There is no `--profile jobs` component.

Standalone, from the repository root (`make` does not load the file, export its variables first):

```
cp contexts/catalog/listing/.env.example contexts/catalog/listing/.env
docker compose up -d postgres redpanda   # listing_db
make migrate UNIT=contexts/catalog/listing    # with DATABASE_URL of the login listing_migrator
make run UNIT=contexts/catalog/listing        # go run ./cmd/server (set KAFKA_BROKERS to a reachable broker)
```

Standalone, point `KAFKA_BROKERS` at a reachable broker (the local Redpanda exposes host port 19092).

## Build, test and lint

| Command | What it does |
|---|---|
| `make proto` | `buf generate` of the whole contract into `packages/go/gen` (needs `buf`, and network for the remote plugins) |
| `make test UNIT=contexts/catalog/listing` | `go test -race ./...` |
| `make check-env UNIT=contexts/catalog/listing` | `.env.example` drift gate |
| `make check UNIT=contexts/catalog/listing` | merge gate: `go vet`, `make lint UNIT=contexts/catalog/listing` (`packages/go/.golangci.yml`), `make test UNIT=contexts/catalog/listing`, `check-env` |

`make check UNIT=contexts/catalog/listing` is the declared gate; run it before a PR.

## Spec and verification

- `FEATURES.yaml` (this directory): 433 features, 15 `automated`, 418 `not-testable` (`grep -c '^  - id:'` and `grep -c 'status: <s>'` on `FEATURES.yaml`). For example `listing.create` is `automated`; `listing.edit`, `listing.delete`, `listing.stock-reservation` and `listing.event-durability` are `not-testable` (no e2e).
- E2E coverage lives in `e2e`: `make -C e2e features-check` and `make -C e2e spec-check CHANGE=<id>`.
- Behaviour changes go through OpenSpec (`openspec/changes/<id>` at the repo root), per the root README's ASDLC.

## Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- Postgres and Kafka are required; the service does not start without them.
- An erased seller stores no new listing, bundle or shop page with a token that is still valid: the write looks for the mark under the lock per seller that the erasure takes, and answers `PERMISSION_DENIED`.
- `UserStatusChanged` and `UserErased` have separate consumer groups and can arrive in any order. A status event of an erased seller is only recorded in `processed_events`; it writes no row to `seller_status_applied`.
- `ListingChanged` carries the full listing; `ListingStockChanged` is the only other event emitted.

## Known gaps

- No service-to-service authentication beyond trusting `x-principal-*` metadata: a caller that reaches port 50051 directly can forge a service principal (ADR-0010 adds only an interim NetworkPolicy).

## Links

- Root rules: `../../../AGENTS.md`
- ADRs (`../../../docs/adr/`): 0001 proto distribution, 0002 async broker / outbox, 0003 auth model, 0004 observability, 0005 search read model (CQRS), 0007 durable saga, 0008 inventory reservation, 0010 service zero-trust
