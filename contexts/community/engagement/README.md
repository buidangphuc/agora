# engagement

Community, trust and post-order engagement service (Go, gRPC). It owns `engagement_db` (Postgres, Rule 3: nobody else connects to it) and serves `platform.engagement.v1.EngagementService` on `:50054`.

Bounded context: favorites, listing view/favorite stats and recently-viewed history, reviews and ratings (listing and shop level), wishlist collections, product Q&A, order disputes, and seller follows. Deployed: yes, in the root compose (`engagement` plus the one-shot `engagement-migrate`). Reached only through `gateway`.

---

## 1. Contract

Defined in `contracts/platform/engagement/v1/engagement.proto`. Authorization is checked in `internal/rpc` with the SDK `auth` package on the principal that the gateway forwards in `x-principal-id` / `x-principal-type` / `x-principal-scopes` metadata (ADR-0003; no token or secret in this service). A call with no principal is `Unauthenticated`; a missing scope is `PermissionDenied`. The report and review moderation calls (`ListReports`, `ResolveReport`, `HideReview`, `UnhideReview`, `ListHiddenReviews`, `ListDisputes`, `ResolveDispute`) ask a principal of type `user` for the staff permission of the table: a service and the scope `admin` alone open none of them. "Self" means the handler reads the user id from the principal, never from the request.

| RPC | Authorization | Notes |
|---|---|---|
| `AddFavorite`, `RemoveFavorite` | `engagement:write` | Self. Maintains `listing_stats.favorite_count`. |
| `IsFavorite`, `ListFavorites` | `engagement:read` | Self. Cursor paging. |
| `RecordView` | public (anonymous allowed) | Increments `view_count`; writes `view_history` only when a user id is present. |
| `GetListingStats` | public | |
| `GetRecentlyViewed` | none (self-scoped) | Anonymous callers get an empty list, no error. |
| `CreatePictureUpload` | `engagement:write` | A signed `PUT` address for one picture of a review or dispute form: `image/jpeg`, `image/png` or `image/webp`, 1 byte to 5 MiB (`PICTURE_TYPE_NOT_ALLOWED`, `PICTURE_SIZE`), valid 10 minutes, one write, sent with `If-None-Match: *`; at most 30 addresses per user that no posted review or dispute uses and the sweep has not removed (`PICTURE_UPLOAD_LIMIT`). |
| `CreateReview` | `engagement:write` | Rating 1-5. `order_id` is required and the purchase must verify: see below. One verified review per (order, listing), else `AlreadyExists`. A comment with a phone number, a link, an email address or a word of `packages/go/pkg/textcheck/words.txt` is `InvalidArgument` with the reason `REVIEW_TEXT_REFUSED` (domain `engagement`); the text is never logged. No RPC changes a posted review. |
| `ReplyToReview` | `engagement:write` | One final reply of 1 to 500 characters by the seller stored on the review (`PermissionDenied` for others and for a review without a seller), with the same text check. Unknown or hidden review `NotFound`, second reply `AlreadyExists`. `ListReviews` returns it as `reply`. |
| `ListReviews`, `GetListingRatingSummary`, `GetShopRatingSummary` | public | Shop summary aggregates by the denormalised `reviews.seller_id`. |
| `MarkReviewHelpful` | `engagement:write` | Idempotent per `(review_id, user_id)`. |
| `CreateCollection`, `AddToCollection`, `RemoveFromCollection` | `engagement:write` | |
| `ListCollections`, `ListCollectionItems` | `engagement:read` | |
| `AskQuestion` | `engagement:write` | |
| `AnswerQuestion` | `engagement:write` | `is_shop_reply` is honoured only when the caller owns the question's listing (per the `seller_listings` projection); otherwise it is stored as `false`. |
| `ListQuestionsByListing` | public | `page.cursor` is a decimal row offset (as `ListReviews`; malformed or negative is `InvalidArgument` `invalid page cursor`); `next_cursor` is the next offset while rows remain and empty on the last page; page size default 20, maximum 100. |
| `CreateDispute` | `engagement:write` | Self as the buyer; `order_id` and `return_id` are required (1 to 64 characters), `reason_code` is required, `reason` is at most 1000 characters and required with `OTHER`, at most 5 `evidence_urls` that are keys the caller got for evidence (see Pictures), all checked before any money is held. `AlreadyExists` (`DISPUTE_OPEN`) while the caller has an `OPEN` or `INVESTIGATING` dispute of the return. Then `order` `OpenDisputeHold` holds the seller's money and names the seller (the defendant) and the award limit: `NotFound` for an unknown return, another order or another buyer, `FailedPrecondition` (`DISPUTE_NOT_ALLOWED`) when it cannot be disputed, `Unavailable` otherwise. Hold and write go on when the caller leaves; a hold without a stored dispute is taken over by the next try. |
| `GetDispute` | `engagement:read` | Only the claimant or the defendant, or a user with `dispute.view`, who needs no `engagement:read`; anyone else gets `NotFound`. The defendant gets `reason_code` and `reason`, with `evidence_urls`, `evidence_links` and `resolution` empty; the claimant and `dispute.view` get one signed 5-minute link per key in `evidence_links`. |
| `ResolveDispute` | `dispute.decide` | Sets status plus a resolution text of at most 1000 characters and an optional `ruling` (`BUYER_FAVOUR` or `SELLER_FAVOUR`). Transitions: `OPEN` to `INVESTIGATING` or `REJECTED`; `INVESTIGATING` to `INVESTIGATING` (note update), `RESOLVED` or `REJECTED`; every other move, including `OPEN` to `RESOLVED`, is `FailedPrecondition`. `ruling` (buyer or seller) is required for `RESOLVED` and is `InvalidArgument` with any other status. `awarded_value` is 1 to the award limit for the buyer (exactly the limit when it is fixed) and 0 otherwise, else `InvalidArgument` (`AWARD_INVALID` with `award_limit` and `award_fixed`). `order` is not asked. The `dispute.resolve` audit entry is written first; every change of status emits one `DisputeChanged`. Every status change, including the `INVESTIGATING` update, is a compare-and-set on the status the service read: a stale write changes nothing and is `FailedPrecondition` (`ErrDisputeNotInState`), so a dispute another staff member just resolved is never reopened. |
| `ListOrderDisputes` | `engagement:read` | The order's disputes, newest first. Callable by the order's buyer, the order's seller or a user with `dispute.view`, who needs no `engagement:read` (others `PermissionDenied`). The seller gets `evidence_urls` and `resolution` empty; empty `order_id` is `InvalidArgument`. |
| `ListDisputes` | `dispute.view` | Oldest first, optional status filter (unspecified means all) and optional `user_id` (claimant or defendant; the list is then newest first). A read, not audited. |
| `HideReview` | `review.hide` | Hides a review (audited first; idempotent). Hidden reviews drop out of listings and ratings. |
| `UnhideReview` | `review.hide` | Shows a hidden review again, with a reason (audited first as `review.unhide`; idempotent). |
| `ListHiddenReviews` | `review.view` | Hidden reviews of one listing, latest hide first, with time and reason; not who hid them. |
| `CreateReport` | authenticated, `engagement:write` | Reports a listing with a `listing.v1.ModerationReason` (not `DUPLICATE`, `SELLER_ENFORCEMENT` or `SHOP_NOT_ACTIVE`); idempotent per (reporter, target) while `OPEN`; 20 `OPEN` reports per reporter cap. |
| `ListReports`, `ResolveReport` | `report.view`, `report.decide` | `ResolveReport` writes a `report.resolve` audit entry first (it names the reporter in `erasure_reporter_id`, for the erasure alone) and moves the report to `ACTIONED` or `DISMISSED`. |
| `FollowSeller`, `UnfollowSeller` | `engagement:write` | Cannot follow yourself. |
| `ListFollowedSellers`, `IsFollowing`, `ListFollowedListings` | `engagement:read` | The feed is newest first (`created_at` then listing id, descending) with an opaque keyset cursor; a malformed cursor is `InvalidArgument`. Needs the listing consumer (see Events). |

Verified purchase (`CreateReview`): an empty `order_id` is `InvalidArgument`. The service calls `order` `GetOrder` (`internal/upstream/order.go`; `UPSTREAM_ORDER_ADDR` is required at startup). A review is accepted only when the order's `buyer_id` equals the caller, its status is `ORDER_STATUS_COMPLETED` and it contains the listing; otherwise the call is `FailedPrecondition`. A failed upstream call is `Unavailable` (logged as a warning) and nothing is saved. Every new review has `verified_purchase = true` and the order's `seller_id`.

Consumes: `order` `GetOrder` (scope `order.read`) and `OpenDisputeHold` (scope `order.dispute_hold`, which no other call carries) over gRPC, as the service principal `service-engagement` (type `service`; `order` requires a principal). Also calls `audit` (`UPSTREAM_AUDIT_ADDR`, required) through `internal/upstream/audit.go` to write audit entries before moderation and dispute resolutions.

## 2. Events

Produces engagement facts (`FavoriteAdded`, `FavoriteRemoved`, `SellerFollowed`, `SellerUnfollowed`, `ReviewCreated`, `ReviewHidden`, `ReviewUnhidden`, `DisputeChanged`; no free text) to `engagement.events` through a transactional outbox (`engagement_outbox_events`) and the SDK `outbox` relayer that publishes in `seq` order, keyed by listing id (seller id for follows); an hourly job owned by `internal/app` deletes published rows older than 7 days; an idempotent no-op writes no fact (an already-hidden `HideReview` writes no `ReviewHidden`, an `UnhideReview` of a visible review no `ReviewUnhidden`). `DisputeChanged` (dispute, order and return id, status and previous status, `ruling`, `awarded_value`, `whole_award`, `version`, resolver id, change time) is written in the same transaction as the opening of a dispute and every change of its status, keyed by order id, with no principal in the envelope. Deploy order for `ReviewHidden` and `ReviewUnhidden`: deploy `analytics` before `engagement`, so the consumer understands the fact before it is published. Consumes `listing.events` (`platform.events.v1.EventEnvelope`) with the SDK `consume` loop; the consumer and relayer always run (no enable flags, Kafka and Postgres are required); it is the only writer of `seller_listings` (the follow-feed source). `platform.engagement.v1.ListingRatingChanged` (key = listing id, no principal in the envelope; average rating and count of verified, visible reviews) is written in the same transaction as every `CreateReview` and every `HideReview` or `UnhideReview` that changes a review, under a per-listing advisory lock (`pg_advisory_xact_lock`), so summaries for one listing are enqueued in commit order; an already-hidden `HideReview` writes none. `search` consumes it (indexer group `search.indexer`) to project `rating_avg` and `review_count`.

- `ListingChanged` with a `PUBLISHED` listing (created or updated): upsert `(seller_id, listing_id)`. `created_at` is the envelope's `occurred_at` and is kept on redelivery and later updates, so editing a listing does not bump it in the feed. A listing has one owning seller.
- `ListingChanged` `DELETED`, or any non-published status: remove the row. Every other type is ignored.
- An event older than the last applied one of its listing changes nothing, so a replay cannot bring a deleted listing back. An event without `occurred_at` counts only while no time is stored.
- Delivery is at-least-once with idempotent writes. A failing record is retried with backoff for a 25 s budget (one record per poll), then parked on `<topic>.dlq`; if it cannot be parked the service exits without committing. A record without a listing id, or published without a seller id, takes the same path; an undecodable envelope or payload is parked at once.
- Erasure: a second consumer reads `platform.identity.v1.UserErased` from `IDENTITY_EVENTS_TOPIC` (group `KAFKA_ERASURE_CONSUMER_GROUP`) and, in one transaction, anonymises the user's reviews, questions and answers (author id `erased`, fixed display name), anonymises their disputes (below), empties the resolution of the disputes they are part of and the resolution note of reports about their listings and deletes their review replies as a seller, helpful votes, favorites, follows (as follower and as followed seller), reports, collections and view history, and takes the user id off their picture uploads (the objects go first, see Pictures); idempotent. `listing_stats.favorite_count` and `reviews.helpful_count` stay as they were. Disputes: as claimant the user's `claimant_id` becomes `erased` and `reason` and `evidence_urls` are blanked; as defendant `defendant_id` becomes `erased`; the row, status, `order_id`, `return_id`, `resolution` and `ruling` stay in every status, so an open dispute can still be resolved and `DisputeChanged` facts already written, which name neither party, are not touched. A malformed record goes to `<topic>.engagement.dlq` (`internal/events/identity.go`, `internal/store/erase_pg.go`).
- A new consumer group starts from the earliest offset, which backfills the feed. The consumer runs inside the server process (`cmd/server`), not as a separate binary. Consumer logs carry keys as `key_fp` (HMAC with `LOG_KEY_FP_SECRET`), never raw ids. `internal/events` holds the envelope builder and the listing and identity handlers.

## 3. Layout and data

Packages (ADR-0016): `cmd/server` (entrypoint), `internal/app` (wiring, lifecycle), `internal/config` (settings), `internal/store` (Postgres repositories and outbox), `internal/engagement` (domain rules), `internal/upstream` (`order` and `audit` clients), `internal/rpc` (gRPC handlers), `internal/events` (listing and identity consumers, envelope builder).

Own Postgres `engagement_db`, role `engagement_app`, which reads and writes rows only. The migrations in `contexts/community/migrations/engagement` (golang-migrate, each with a `.down.sql`) are `0001_init`, which creates the schema, and `0003_codes_and_limits`, which adds the hide and dispute reason codes and the CHECKs on codes, text lengths and picture keys after cleaning stored rows, `0004_picture_uploads`, which adds the upload grants, `0005_picture_location`, which adds where the pictures of a review are, `0006_listing_owners`, which keeps the seller of each listing after a take-down, and `0002_dispute_awards`, which gives disputes `awarded_value`, `award_limit`, `award_fixed` and `version`, requires a return and deletes the disputes that had none or were still open:

| Tables | Purpose |
|---|---|
| `favorites`, `listing_stats` | favourites and per-listing counters |
| `reviews`, `review_helpful_votes` | reviews (media, seller, helpful count, `hidden_at`, `hidden_by`, `hide_reason`); at most one verified review per (order, listing) |
| `review_replies` | the one reply of the seller per review |
| `product_questions`, `product_answers` | product Q&A |
| `disputes` | order disputes of a return, with `ruling`, award, award limit and version |
| `collections`, `collection_items` | wishlist collections |
| `view_history` | recently viewed listings |
| `follows`, `seller_listings` | follow graph and the newest-first follow feed |
| `listing_owners` | seller of each listing that was published, kept after a take-down; ties a report and its note to the seller; the rows of a seller are deleted on erasure |
| `seller_listing_events` | `occurred_at` of the last applied event per listing, also of removed ones; never purged |
| `picture_uploads` | the key, owner, purpose, type and size of each upload address |
| `reports` | listing reports; `reason_code` is the lower-case name of a report reason (CHECK) |
| `engagement_outbox_events` | engagement facts (SDK v1 outbox) |
| `outbox` | legacy outbox; nothing writes or reads it |

The service holds no migration and never migrates at boot. The image `agora-community-migrations` (`infra/docker/migrations.Dockerfile`) applies the SQL as the role `engagement_owner`, and exits non-zero on failure or a dirty state. Root compose: the `engagement-migrate` one-shot runs it before `engagement`. Standalone: `make migrate UNIT=contexts/community/engagement`.

## Typed text and codes

Limits in characters: question and answer 1000, review comment 2000, reply and moderation or report note 500, dispute reason and resolution 1000, collection name 80. Questions, answers, review comments and replies pass the contact screen. `HideReview` and `UnhideReview` take a `reason_code`; `reason` is the note, required with `OTHER`, as is the note of a report of `OTHER`. Review `media_urls` are at most 5 upload keys.

## Pictures

A key is accepted only from the user who got it, for the purpose it was given for (`PICTURE_NOT_YOURS`), once the object exists (`PICTURE_NOT_UPLOADED`) with the type and size asked for (`PICTURE_OBJECT_MISMATCH`, and the object is deleted). The bucket of review pictures allows `s3:GetObject` and no listing, and `Review.media_links` holds the public address of each key once the object is there. The bucket of dispute evidence is private and encrypted and is read only through `Dispute.evidence_links`. Erasing an account deletes the evidence of the disputes it claimed and its uploads that no review holds, before the keys are emptied; pictures of its reviews stay with the anonymised review. A key is taken until 30 minutes after its address expired. Every 10 minutes a sweep removes the grants of addresses that expired an hour ago, and before that the object of each that no review or dispute holds. Hiding a review moves its pictures to the private, encrypted bucket of hidden pictures and showing it moves them back: `reviews.picture_location` records `PUBLIC`, `MOVING`, `PRIVATE` or `CLEARING` (public again, private copies still to delete) and `hidden_at` says where they belong. The move runs right after the decision with at most 2 seconds; one that fails leaves the decision in place, and a job that runs every minute and at start repeats it under one advisory lock per review. A key belongs to one review. The sweep deletes a public object written again under the key of a private picture, and keeps the grant while a move is not finished. `ListHiddenReviews` gives signed links of 5 minutes for private pictures and no link while a move is not finished. A browser may keep a copy of a picture it already loaded: the store sends no `Cache-Control`, and nothing else copies the object. State and limit refusals carry an `ErrorInfo` reason of the domain `engagement`.

## 4. Configuration

Loaded by `internal/config/config.go` through the SDK `config` package; `.env.example` is the template. There are no enable flags and no in-memory fallbacks: a missing required value stops startup.

| Variable | Default | Meaning |
|---|---|---|
| `ENV` | required | Environment name: `local`, `test`, `staging`, `stage`, `prod` or `production`; any other value fails startup naming `ENV` |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_JSON` | `true` | JSON logs (else text) |
| `GRPC_HOST` | `0.0.0.0` | Bind host |
| `GRPC_PORT` | required | Bind port (`50054`) |
| `GRPC_REFLECTION_ENABLED` | `false` | gRPC reflection; refused unless `ENV` is `local` or `test` (root compose: `true`) |
| `SHUTDOWN_GRACE` | `10s` | Graceful stop timeout |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | Delay between failing readiness and stopping |
| `DATABASE_URL` | required | Standalone `postgresql://engagement_app:engagement_app_pass@localhost:5432/engagement_db`; in root compose the host is `postgres:5432` |
| `DB_MAX_CONNS` | `10` | pgx pool size |
| `KAFKA_BROKERS` | `localhost:9092` | Comma-separated seed brokers (root compose: `redpanda:9092`); required in staging and prod |
| `LOG_KEY_FP_SECRET` | local default | Required in staging and prod. HMAC secret for the `key_fp` log fields |
| `UPSTREAM_ORDER_ADDR` | required | `order` gRPC address (root compose: `order:50055`) |
| `UPSTREAM_IDENTITY_ADDR` | required | `identity` gRPC address: `CreateReview` stores the display name of the author (`GetPublicProfiles`, 300 ms, scope `identity.read`); without a name the review stores none |
| `UPSTREAM_AUDIT_ADDR` | required | `audit` gRPC address; `HideReview`, `UnhideReview`, `ResolveDispute` (`dispute.resolve`) and `ResolveReport` (`report.resolve`) write their audit record there before mutating and return `Unavailable` when the write fails (root compose: `audit:50066`) |
| `STORAGE_ENDPOINT` | required | S3 endpoint the service calls (`minio:9000`) |
| `STORAGE_PUBLIC_ENDPOINT` | `STORAGE_ENDPOINT` | Host of the signed and public addresses a browser gets |
| `STORAGE_ACCESS_KEY`, `STORAGE_SECRET_KEY` | required | S3 login; `minioadmin` is refused when `ENV` is staging or prod |
| `STORAGE_REGION`, `STORAGE_USE_SSL` | `us-east-1`, `false` | Signing region; scheme of an endpoint without one |
| `STORAGE_REVIEW_BUCKET`, `STORAGE_EVIDENCE_BUCKET` | `review-pictures`, `dispute-evidence` | Buckets of the two purposes |
| `STORAGE_HIDDEN_REVIEW_BUCKET` | `hidden-pictures` | Private bucket of the pictures of hidden reviews |
| `KAFKA_CONSUMER_GROUP` | `engagement.feed` | Consumer group |
| `KAFKA_LISTING_TOPIC` | `listing.events` | Topic; the DLQ is `<topic>.dlq` |
| `ENGAGEMENT_EVENTS_TOPIC` | `engagement.events` | Topic the outbox relayer publishes facts to |
| `IDENTITY_EVENTS_TOPIC` | `identity.events` | Erasure source topic (must be non-empty) |
| `KAFKA_ERASURE_CONSUMER_GROUP` | `engagement.erasure` | Erasure consumer group (must be non-empty) |
| `OUTBOX_POLL_INTERVAL` | `1s` | Outbox relay poll interval |
| `OUTBOX_BATCH_SIZE` | `100` | Outbox relay batch size |
| `OUTBOX_CLAIM_LOCK` | `60s` | Outbox claim lock duration |
| `REPORT_RETENTION_DAYS` | `730` | Closed reports older than this many days are pseudonymised (must be > 0) |
| `REPORT_SWEEP_INTERVAL` | `24h` | How often the retention sweep runs, also once at startup (must be > 0) |
| `OTEL_ENABLED` | `false` | Tracing |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty (`.env.example` sets `http://localhost:4317`) | OTLP endpoint |
| `OTEL_SERVICE_NAME` | `engagement` | Service name in traces |

Health: `grpc.health.v1.Health` reports `liveness` and a `postgres` check.

Drift gate: `make check-env UNIT=contexts/community/engagement` (`TestEnvExampleInSync`) fails if `.env.example` and the config struct disagree. Add a variable to both.

## 5. Run locally

Whole stack (root `compose.yaml` includes `infra/compose` and `infra/compose/services.yaml`; one shared Postgres with a logical DB per service):

```bash
docker compose up -d --build        # from the repo root; migrate job runs first, then engagement
```

This service has no `--profile jobs` component.

Standalone, from the repository root with the shared Postgres on `:5432` (`make` does not load the file, export its variables first):

```bash
make proto   # writes packages/go/gen; once, and after a proto change
docker compose up -d postgres redpanda
cp contexts/community/engagement/.env.example contexts/community/engagement/.env
make migrate UNIT=contexts/community/engagement                                            # with DATABASE_URL of the login engagement_migrator
make run UNIT=contexts/community/engagement                                                # go run ./cmd/server
```

Set `KAFKA_BROKERS=localhost:19092`, the host port of the local Redpanda. `UPSTREAM_ORDER_ADDR` and `UPSTREAM_AUDIT_ADDR` must point at running `order` and `audit` instances.

## 6. Build, test, lint

| Command | What |
|---|---|
| `make proto` | `buf generate` of the whole contract into `packages/go/gen` (needs `buf`, and network for the remote plugins) |
| `make test UNIT=contexts/community/engagement` | `go test -race ./...` (plain `testing`, no testify) |
| `make check UNIT=contexts/community/engagement` | Merge gate (root `Makefile`): vet, lint, tests and the `.env.example` check, plus the layout and README gates in `internal/docs` |
| `make check-env UNIT=contexts/community/engagement` | `.env.example` drift test only |
| `make migrate UNIT=contexts/community/engagement`, `make run UNIT=contexts/community/engagement` | See above |

The gate is `make check UNIT=contexts/community/engagement`. Go 1.26 (root `go.mod`, ADR-0023); the image is built by `infra/docker/go.Dockerfile` with `UNIT=contexts/community/engagement`.

## 7. Spec and verification

- `FEATURES.yaml` in this directory lists 452 features (9 `automated`, 443 `not-testable`). The automated ones have a `covered_by` pointer into `e2e/tests/e2e/features/` (`engagement/` and `security/dispute_access.feature`).
- Verify coverage from the repo root: `make -C e2e features-check`, and for a change `make -C e2e spec-check CHANGE=<id>`.
- Changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC.
- Follows and recently-viewed are covered by the unit and Postgres tests in `internal/rpc` and `internal/store`; the follow feed also has an e2e scenario (`engagement/follow_feed.feature`).

## 8. Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- No in-memory fallback and no enable flags in the server binary; `internal/docs` scans `cmd` and `internal` for them.
- Public RPCs (`RecordView`, `GetListingStats`, the list/summary reads) accept anonymous callers; `GetRecentlyViewed` returns empty for them.

## 9. Known gaps

- **Follow feed depends on the consumer.** It is empty until the group has read `listing.events`.
- **Dispute creation fails closed.** `CreateDispute` opens only after `order` held the money (`UNAVAILABLE` when `order` is down or older than `OpenDisputeHold`). A hold whose dispute was not stored stays until the buyer tries again or staff close it in `order`.

## 10. Links

- Root rules: [`../../../AGENTS.md`](../../../AGENTS.md) (Rule 3 DB-per-service, Rule 4 contract is source of truth).
- ADRs (`../../../docs/adr/`): `0001-proto-distribution.md`, `0003-auth-model.md`, `0004-observability-otel.md`.
