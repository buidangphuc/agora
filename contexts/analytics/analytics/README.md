# analytics

Analytics bounded context: a Go worker that consumes `analytics.events`, `order.events` and `engagement.events` from Kafka, appends them to a warehouse (embedded DuckDB locally, BigQuery as a write-only prod adapter), and serves the read-only `AnalyticsQueryService` over gRPC on `:50059`. It owns the `tracking_events`, `order_facts` and `engagement_facts` tables (plus the `favorites_current` and `follows_current` views), the seller funnel, revenue breakdown, the demand forecast (read from the `forecast` Redis keys), the admin order summaries, and the Parquet export that `recsys` trains from. Status: deployed in the root compose as `analytics`.

## 1. Contract

Served: `platform.analytics.v1.AnalyticsQueryService` (`contracts/platform/analytics/v1/analytics.proto`), plus the standard gRPC Health service and optional reflection. The query service is registered only when `WAREHOUSE_DRIVER=duckdb`; with `bigquery` only Health is served (`cmd/consumer/main.go`).

| RPC | Authorization (`internal/query/service.go`) |
|---|---|
| `GetSellerFunnel` | `requireSellerAccess`: no or anonymous principal -> `Unauthenticated`; `admin` scope -> allowed; a `user` principal whose id equals `seller_id` -> allowed; otherwise `PermissionDenied` |
| `GetRevenueBreakdown` | same as above |
| `GetDemandForecast` | same as above |
| `GetPlatformOrderSummary` | `admin` scope only (`RequireScopes`) |
| `ListRecentOrders` | `admin` scope only |
| `GetRecommendationPerformance` | Admin only. Over a trailing `window_hours` (1 to 168, default 24; outside it -> `InvalidArgument`), one row per (`placement_id`, `model_version`) seen on impression events. An impression is the triple (`impression_id`, `placement_id`, `model_version`), so a reused id keeps its placements apart. A click counts only on a listing the impression showed, at or before the click, and goes to exactly one impression (latest event; the click's own placement/model must match if it carries them). Add-to-carts (beacons) and purchases (PAID `order_facts` lines whose `buyer_id` is the click's `user_key`; purchase beacons are ignored) are credited once, to the earliest click at most `RECS_ATTRIBUTION_WINDOW_HOURS` earlier. `ctr` = clicks / item impressions; `conversion_rate` = purchases credited to *mature* clicks / mature clicks (a click is mature when its attribution window closed by the report end; 0 without mature clicks, so use a `window_hours` above the attribution window). Also the per-placement share of impressions with `model_version` `serving-fallback`. DuckDB only. |
| `GetTrackingQualityReport` | `admin` scope only |
| `GetChannelFunnel` | `admin` scope only, enforced even when `seller_id` is set |
| `GetSearchPerformance` | Admin only, enforced before the window is validated or the repository is read |
| `GetRetentionCohorts`, `GetExperimentReadout`, `GetAiSurfaceReport` | Admin only. Retention takes `weeks` (default 12, max 26, else InvalidArgument) and returns per-cohort ratios; the readout needs `flag` (1 to 64 chars) and returns a per-variant rate with a 95% Wilson interval over a 7-day conversion window; the AI report returns per-surface and model counts. Windows default to the last 30 days and span at most 366 days; an inverted window is InvalidArgument; a warehouse without the capability answers `Unavailable`; responses carry no identifiers |

Trust model (ADR-0003): the gateway verifies the token and forwards a resolved Principal as gRPC metadata `x-principal-id`, `x-principal-type` (`user`/`service`/`anonymous`), `x-principal-scopes` (comma-separated). `internal/interceptor/auth.go` reads these headers and does no verification, so the service trusts any caller that can reach `:50059` (see Known gaps).

| RPC | Behavior |
|---|---|
| `GetSellerFunnel` | Returns `impressions`, `views`, `adds`, `begin_checkouts`, `purchases` (counts from `tracking_events`, joined to `listing_sellers` so only events on the seller's own listings count; events on listings with no known seller are excluded, including events with no `listing_id` such as a cart-level `begin_checkout`) and `orders` (distinct `order_id` from `order_facts` for the seller). Window: optional `from`/`to`, open-ended when omitted. |
| `GetRevenueBreakdown` | Per-day revenue and order count, plus the top 10 SKUs by revenue (`SUM(quantity * unit_price)`), from `order_facts`. |
| `GetDemandForecast` | Reads one Redis key `fc:v1:seller:<seller_id>:<listing_id>` written by `forecast` (`internal/forecaststore`, `FORECAST_REDIS_URL`); no warehouse query. `seller_id` and `listing_id` must match `^[A-Za-z0-9_-]{1,128}$`, else `InvalidArgument` with no Redis read. Returns the stored points, `model_version`, `generated_at` and `is_cold_start` unchanged, truncated to the horizon (default 14, capped at 28; never padded). No key -> `is_cold_start` true with no points, reorder point 0, safety stock 0 and no `generated_at`. An unset store, a failed or timed-out read (`FORECAST_READ_TIMEOUT_MS`) or a payload that fails validation (bad JSON, trailing data, over 64 KiB, unparseable `generated_at`, missing/negative/non-finite quantity, `p10 > p50` or `p50 > p90`) -> `Unavailable` with no numbers. Defaults: lead time 3 days, service level 0.95. `z` is 2.33 for service level >= 0.99, 1.28 for 0.90 to below 0.95, else 1.65. `safety_stock = z * mean(P90 - P50 over lead time)`, `reorder_point = sum(P50 over lead time) + safety_stock`. |
| `GetPlatformOrderSummary` | Distinct paid orders and GMV over the trailing window (default 24h), all sellers. |
| `ListRecentOrders` | Latest orders, newest first; default 10, max 100; no buyer PII. |
| `GetTrackingQualityReport` | Health of the tracking stream over a trailing `window_hours` (1 to 168, default 24; outside it -> `InvalidArgument`). Per event type: events, distinct `user_key` visitors (from `tracking_events_resolved`) and, for `view`/`click`/`add_to_cart`/`impression`, the share of events with an empty `listing_id`. Also ingest lag p50/p95 (`ingested_at - occurred_at`, rows with null `ingested_at` excluded), the latest `ingested_at`, and the summed `decode_failures` and `duplicates_skipped`. `status` is `OK` or `DEGRADED` with sorted `reasons`: `stale` (no event in the window, or latest ingest older than `TRACKING_STALE_AFTER_SECONDS`), `lagging` (p95 lag above `TRACKING_LAG_P95_MAX_SECONDS`), `incomplete` (a listing-scoped missing ratio above `TRACKING_MISSING_LISTING_MAX_RATIO`). DuckDB only. |
| `GetChannelFunnel` | Funnel counts (`impression`, `view`, `add_to_cart`, `begin_checkout`; distinct `transaction_id` for `purchase`) per (`source`, `medium`, `campaign`) over `[from, to]`, read from `tracking_events_attributed`. Empty `seller_id` aggregates every seller; otherwise it narrows to that seller's listings. `from` after `to` -> `InvalidArgument`. DuckDB only. |
| `GetSearchPerformance` | Admin only. The `GetRecommendationPerformance` report restricted to impressions with `placement_id = search_results`: one row per `model_version` over a trailing `window_hours` (0 -> 24, above 168 -> `InvalidArgument`), with the same impression, click, add-to-cart and purchase attribution, `ctr` and `conversion_rate`, and no fallback share. Rows are empty when the window has no search impressions. DuckDB only. |
| `GetRetentionCohorts`, `GetExperimentReadout`, `GetAiSurfaceReport` | Admin only; implemented on the DuckDB warehouse, `Unavailable` elsewhere. |

Callers: `gateway` (`UPSTREAM_ANALYTICS_ADDR=analytics:50059`). Upstream RPCs consumed: none. Data consumed: the two Kafka topics below.

## 2. Events

| Direction | Topic | Envelope `type` | Effect |
|---|---|---|---|
| Consume | `analytics.events` (`KAFKA_ANALYTICS_TOPIC`) | `platform.analytics.v1.TrackingEvent` | One row in `tracking_events`, `event_id` = envelope `event_id` |
| Consume | `order.events` (`KAFKA_ORDER_TOPIC`) | `platform.order.v1.OrderPaidEvent` | One `order_facts` row per line item, `event_id` = `<envelope event_id>-<item index>`, status `PAID`, `buyer_id` = `OrderPaidEvent.buyer_id` (empty -> NULL), currency defaults to `VND` |
| Consume | `listing.events` (`KAFKA_LISTING_TOPIC`) | `platform.listing.v1.ListingChanged` | Idempotent upsert of `listing_id -> seller_id, category_id, price, status` in `listing_sellers` (DuckDB only). Deletes keep the row with status `LISTING_STATUS_DELETED`. |
| Consume | `engagement.events` (`ENGAGEMENT_EVENTS_TOPIC`) | `platform.engagement.v1.FavoriteAdded`, `FavoriteRemoved`, `SellerFollowed`, `SellerUnfollowed`, `ReviewCreated`, `ReviewHidden` | One `engagement_facts` row per envelope, `event_id` = envelope `event_id`, `fact` = `favorite_added`, `favorite_removed`, `seller_followed`, `seller_unfollowed` or `review_created` or `review_hidden`. Other envelope types (e.g. `ListingRatingChanged`, `DisputeResolved`) are skipped silently. Own group `analytics.engagement` (`ENGAGEMENT_CONSUMER_GROUP`). DuckDB only. |
| Consume | `listing.events` (`listing-replay` one-off, group `KAFKA_LISTING_REPLAY_GROUP`) | `platform.listing.v1.ListingChanged` | Separate `cmd/listing-replay` job: same upsert into `listing_sellers` as the live consumer, from the earliest offset up to the end offsets captured at start, then exits. It never commits offsets, so every run starts from the beginning. Undecodable records are logged and skipped; no DLQ. |
| Consume | `identity.events` (`IDENTITY_EVENTS_TOPIC`) | `platform.identity.v1.UserErased` | Purges the user from the warehouse in one transaction (see section 3) and inserts a tombstone. Other envelope types (e.g. `UserStatusChanged`) are skipped silently. Own group `analytics.user-erasure` (`ERASURE_CONSUMER_GROUP`), starts at the earliest offset, commits only after the purge. DuckDB only; with `bigquery` it is not started. |
| Produce | `identity.events.analytics.dlq` (`ERASURE_DLQ_TOPIC`) | the original record, with an `error` header | Only for an undecodable envelope or payload, or a `UserErased` with an empty `user_id`; a failed purge is retried, never dead-lettered. |
| Produce | `engagement.events.analytics.dlq` (`ENGAGEMENT_DLQ_TOPIC`) | the original record, with an `error` header | Only for an undecodable engagement record; the consumer then commits past it. |
| Produce | `analytics.events.dlq` (`KAFKA_DLQ_TOPIC`), `listing.events.analytics.dlq` (`KAFKA_LISTING_DLQ_TOPIC`) | the original record with the SDK `dlq-*` headers | An undecodable tracking, order or listing record, after the good records of its batch are stored; or every record of a batch whose write failed for 25 s. Both go through `RedactingDLQ`: no `ga_client_id` without analytics consent, no payload of a tracking event that cannot be decoded. A value that is not an envelope is copied as it is, so it may hold personal data for the 7 days that the topics keep a record. |
| Consume | `analytics.events`, `order.events` (`ga4-relay` worker, group `GA4_RELAY_CONSUMER_GROUP`) | `TrackingEvent`, `OrderPaidEvent` | Separate `cmd/ga4-relay` worker: purchases go to the GA4 Measurement Protocol (`GA4_ENDPOINT`). Disabled unless `GA4_API_SECRET` and `GA4_MEASUREMENT_ID` are both set. |
| Produce | `analytics.ga4-relay.dlq` (`GA4_RELAY_DLQ_TOPIC`) | records the relay cannot process | Dead-letter topic of the GA4 relay. |
| Consume | `identity.events` (`IDENTITY_EVENTS_TOPIC`, `ga4-relay` worker, group `GA4_RELAY_ERASURE_CONSUMER_GROUP`) | `platform.identity.v1.UserErased` | Deletes the erased user's row in `ga4_relay_client_map` (the relay's own DuckDB file, out of reach of the warehouse writer's erasure consumer); an `OrderPaidEvent` of that buyer then finds no mapping and sends nothing. The same transaction writes a tombstone to `ga4_relay_erased`, so a consented tracking event that is read later writes no mapping. Starts at the earliest offset, commits only after the delete, other envelope types are skipped, no log record carries the user id. Started only when the relay is enabled. |
| Produce | `identity.events.analytics-relay.dlq` (`GA4_RELAY_ERASURE_DLQ_TOPIC`) | the original record, with an `error` header | Only for an undecodable envelope or a `UserErased` with an empty `user_id`; a failed delete is retried, never dead-lettered. |

The code does not use the Kafka record key.

- `analytics.events` and `order.events` are read by one consumer group (`KAFKA_CONSUMER_GROUP`). `listing.events` is read by its own group (`KAFKA_LISTING_CONSUMER_GROUP`) that starts from the earliest offset, so listings created before the consumer existed are backfilled (`internal/consumer/listing.go`); records are upserted, then offsets are committed. Envelopes of any other type are skipped; an undecodable record goes to the dead-letter topic of its consumer and the rest of its batch is stored (`internal/events/handlers.go`).
- `engagement.events` is read by its own group (`internal/consumer/engagement.go`). Each polled batch is mapped, bad records are republished to the DLQ, good rows are written in one transaction (idempotent on `event_id`, `ingested_at` set at write time), then offsets are committed. A failed write or DLQ publish retries the batch and commits nothing.
- Tracking event types mapped (`internal/events/tracking.go:96`): `view`, `click`, `add_to_cart`, `impression`, `remove_from_cart`, `begin_checkout`, `apply_promotion`, `search_filter`, `favorite`, `share`, `view_cart`, `add_shipping_info`, `add_payment_info`, `purchase`, `sign_up`, `login`, `follow_seller`, `referral_redeem`, `daily_check_in`, `alert_subscribe`, `experiment_exposure`, `ai_interaction`; anything else is stored as `unspecified`.
- Delivery is at-least-once: auto-commit is off and offsets are committed only after a successful batch write. Batches flush at `BATCH_MAX_SIZE` rows or every `BATCH_FLUSH_INTERVAL_SECONDS`, and on shutdown (best effort, 5s). A failed flush keeps the records in memory for retry.
- GA4 relay ledger (`ga4_relay_sent`, 90 days): the relay claims an `order_id` (row state `claimed`, written before the send) and sends only when its own claim created the row; the row becomes `sent` after the 2xx. An order with a row in either state is never sent again, so each order is sent at most once. A definite failure (4xx other than 429, or retries exhausted) deletes the claim before the record goes to `GA4_RELAY_DLQ_TOPIC`, so replaying that record can send. A crash between the claim and the 2xx, or a ledger failure after the 2xx, leaves the row `claimed`. Redeliveries that meet a claim are counted in `ga4_relay_skipped_total{reason="claimed"}`.
- Stuck claims: on every hourly purge tick the relay sets the gauge `ga4_relay_stuck_claims` to the number of `claimed` rows older than 5 minutes and logs one WARN with that count (no order id). A stuck claim is not sent again and is not deleted before its 90-day expiry. To resend such an order after checking in GA4 that no purchase with that `transaction_id` exists, delete its `claimed` row from `ga4_relay_sent` (`DELETE FROM ga4_relay_sent WHERE order_id = ? AND state = 'claimed'`) and replay the `OrderPaidEvent`.
- Appends are idempotent on `event_id`: the DuckDB writer inserts with an anti-join (`INSERT ... SELECT ... WHERE NOT EXISTS (same event_id)`), one transaction per batch, so redelivered events and duplicates inside a batch are skipped (`internal/warehouse/duckdb/duckdb.go`). An anti-join is used rather than a unique index because existing volumes may already hold duplicates. The BigQuery adapter passes `event_id` as the insert id, which is best-effort deduplication only.

## 3. Data

Database-per-service; there are no SQL migration files.

| Object | Notes |
|---|---|
| `tracking_events` | Columns defined in `internal/warehouse/warehouse.go` (`Schema`): event and session ids, `event_type`, `listing_id`, `occurred_at`, principal id/type, `properties` JSON, placement/impression/model_version, GA4-style commerce fields (`currency`, `value`, `price`, `quantity`, `transaction_id`, `coupon`, `item_*`, `shipping_tier`, `payment_type`) |
| `order_facts` | `event_id`, `order_id`, `listing_id`, `variant_id`, `seller_id`, `quantity`, `unit_price`, `currency`, `occurred_at`, `status`, `buyer_id` (nullable; NULL for rows ingested before the column existed) |
| `engagement_facts` | `event_id`, `fact`, `user_id`, `listing_id`, `seller_id`, `review_id`, `rating` (NULL except `review_created`), `occurred_at`, `ingested_at`. DuckDB only. |
| `favorites_current` | View: `user_id`, `listing_id`, `occurred_at` for the pairs whose latest favourite fact is `favorite_added`. Ties on `occurred_at` resolve by `event_id` order. |
| `follows_current` | View: `user_id`, `seller_id`, `occurred_at` for the pairs whose latest follow fact is `seller_followed`. Same tie rule. |
| `listing_sellers` | `listing_id` (primary key), `seller_id`, `updated_at`, `category_id`, `price` (minor units; both NULL when unknown or recorded before the columns existed), `status` (last column; the `ListingStatus` enum name, e.g. `LISTING_STATUS_PUBLISHED`; `LISTING_STATUS_DELETED` once a delete event is consumed, and it is terminal: no later event changes it, and a replay re-derives it only while the delete event is still on the topic; NULL when unspecified, an unknown enum number, or the row predates the column; replay the listing events to backfill existing rows). Maps a listing to its owner so tracking events (which carry only a listing id) can be attributed to a seller, and carries the listing's attributes for the featurestore (`item_attributes@v1`, `user_preferences@v2`). An older event never overwrites a newer row; on an equal `updated_at` the later-consumed event wins. Exported as `listing_sellers.parquet` beside the other feature inputs. DuckDB only. |
| `erased_users` | Tombstone of erased users: `user_hmac` (primary key, HMAC-SHA256 of the user id keyed by `ERASURE_TOMBSTONE_SECRET`; no clear id), `pseudonym` (`erased:<32 hex>` from `crypto/rand`, one per erasure), `erased_at`. DuckDB only. |
| `tracking_ingest_counters` | `hour` (UTC hour, primary key), `decode_failures`, `duplicates_skipped`. The sink adds to it: one upsert per written batch that skipped a duplicate `event_id`, and one per batch with undecodable messages, after the batch is written. A counter write failure is logged and never blocks ingestion. DuckDB only. |
| `ga4_relay_client_map` | In the relay's own DuckDB file: `buyer_id` (primary key), `client_id`, `expires_micros` (30 days after the last consented event). A denied event deletes the row. |
| `ga4_relay_erased` | In the relay's own DuckDB file: `user_hmac` (primary key, HMAC-SHA256 of the user id keyed by `ERASURE_TOMBSTONE_SECRET`; no clear id), `erased_at`. A user in it never gets a mapping again. |
| `ga4_events` | DuckDB view over `tracking_events` that renames event types to GA4 names (`view` -> `view_item`, `click` -> `select_item`, `impression` -> `view_item_list`) |
| `ga4_sessions`, `ga4_events_daily`, `ga4_import_runs` | GA4 export import tables (DuckDB only), written by the daily import that runs inside `cmd/consumer` at `GA4_IMPORT_AT` |
| `tracking_events_attributed` | View: each tracking event joined to the GA4 session window of its `ga_client_id`, giving `source`, `medium`, `campaign` and `landing_page` (`(none)` when unmatched) |

- Schema is applied at boot by the writer: `CREATE TABLE IF NOT EXISTS`, then `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` for every schema column (additive only), then `CREATE OR REPLACE VIEW ga4_events`. The BigQuery adapter creates its tables at boot and treats "already exists" as success. `warehouse.Schema` and `OrderFactsSchema` are the single source for both adapters.
- DuckDB is an embedded file (`DUCKDB_PATH`, default `/data/analytics.duckdb`) on the `analytics_data` volume in the root compose. The query service reuses the writer's `*sql.DB` because DuckDB holds an exclusive file lock.
- Parquet export (`internal/export`): DuckDB only. At start and then every `PARQUET_EXPORT_INTERVAL_SECONDS`, seven files are written into the directory of `PARQUET_EXPORT_PATH`: `tracking_events.parquet` (the path itself), `tracking_events_resolved.parquet` (stitched `user_key`, `ingested_at`), `engagement_facts.parquet`, `order_facts.parquet`, `listing_sellers.parquet` (including `status`), `ga4_sessions.parquet` and `tracking_events_attributed.parquet`. Each is written to `<file>.tmp` and renamed over the target, so readers never see a partial file. A failure on one file is logged and does not block the others; the previous version of that file is kept. Enabled only when the path is non-empty and the interval is positive. In the root compose it writes `/data/*.parquet` every 300s; `recsys` (profile `jobs`) and `featurestore` (profile `featurestore`) mount the volume read-only and read it.
- Retention (`PurgeTracking`, `internal/warehouse/duckdb/retention.go`): at start and then once a day the consumer deletes `tracking_events` rows by `occurred_at` and `ga4_sessions` rows by session start when they are older than `TRACKING_RETENTION_MONTHS`, in one transaction. The next Parquet export no longer holds them. `order_facts`, `engagement_facts`, the daily GA4 totals and the import ledger are not purged. An old GA4 day that is imported by hand loses its sessions at the next run. A failed run is logged and tried again a day later or at the next start.
- User erasure (`EraseUser`, `internal/warehouse/duckdb/erase.go`): one transaction re-keys, never deletes, the facts of an erased user so aggregates stay stable. `tracking_events` rows with `principal_type='user'` and that id get `principal_id`, `session_id`, `anonymous_id` set to the pseudonym and `ga_client_id`, `properties` set to NULL; anonymous rows sharing one of the user's `anonymous_id` values get `anonymous_id` set to the pseudonym and `ga_client_id` NULL. `order_facts.buyer_id`/`seller_id`, `engagement_facts.user_id`/`seller_id` and `listing_sellers.seller_id` are re-keyed. Favourite and follow facts of the user are deleted. The tombstone is inserted in the same transaction; a redelivery is a no-op. The writers of `tracking_events`, `order_facts` and `engagement_facts` look up the tombstone in the insert transaction and write the pseudonym for a late event of an erased user. The next Parquet export cycle writes clean files.
- BigQuery (`WAREHOUSE_DRIVER=bigquery`) is write-only: no query path and no Parquet export; it is only unit/parity-tested.

## 4. Configuration

Loaded by reflection from the `env`/`default` tags in `internal/config/config.go`. `.env.example` must list exactly these keys: `make check-env UNIT=contexts/analytics/analytics` (`TestEnvExampleInSync`) fails on drift in either direction.

| Variable | Default | Notes |
|---|---|---|
| `ENV` | required | `local`, `test`, `staging` or `prod`; staging and prod are strict |
| `LOG_LEVEL` | `info` | `debug`, `warn`, `error`, else info |
| `LOG_JSON` | `true` | JSON vs text slog output |
| `GRPC_HOST` | `0.0.0.0` | |
| `GRPC_PORT` | required (`.env.example` sets `50059`) | 1 to 65535 |
| `GRPC_REFLECTION_ENABLED` | `false` | Refused when ENV is not local or test |
| `SHUTDOWN_GRACE` | `10s` | Go duration |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | Go duration |
| `LOG_KEY_FP_SECRET` | local value for local/test | Required when ENV is staging or prod; keys the Kafka key fingerprint in logs |
| `MOCK_DATA` | empty | Fixture adapters; must be empty when ENV is staging or prod |
| `KAFKA_BROKERS` | `localhost:9092` for local/test | Comma-separated; required when ENV is staging or prod |
| `KAFKA_CONSUMER_GROUP` | `analytics.tracking` | |
| `KAFKA_ANALYTICS_TOPIC` | `analytics.events` | |
| `KAFKA_ORDER_TOPIC` | `order.events` | |
| `KAFKA_DLQ_TOPIC` | `analytics.events.dlq` | Dead-letter topic of the analytics and order consumer |
| `KAFKA_LISTING_DLQ_TOPIC` | `listing.events.analytics.dlq` | Dead-letter topic of the listing consumer |
| `ENGAGEMENT_EVENTS_TOPIC` | `engagement.events` | Source of `engagement_facts`; must not be empty |
| `ENGAGEMENT_DLQ_TOPIC` | `engagement.events.analytics.dlq` | Dead-letter topic for undecodable engagement records; must not be empty |
| `ENGAGEMENT_CONSUMER_GROUP` | `analytics.engagement` | Own group; must not be empty |
| `KAFKA_LISTING_TOPIC` | `listing.events` | Source of the `listing_sellers` mapping |
| `KAFKA_LISTING_CONSUMER_GROUP` | `analytics.listing-attrs` | Own group, earliest offset. Renamed when `category_id` and `price` were added so the topic is replayed once and existing rows are backfilled; keep an explicit override in step |
| `KAFKA_LISTING_REPLAY_GROUP` | `analytics.listing-replay` | Group of `cmd/listing-replay`; must not be empty and must differ from `KAFKA_LISTING_CONSUMER_GROUP` |
| `IDENTITY_EVENTS_TOPIC` | `identity.events` | Source of `UserErased`; must not be empty |
| `ERASURE_CONSUMER_GROUP` | `analytics.user-erasure` | Own group; must not be empty |
| `ERASURE_DLQ_TOPIC` | `identity.events.analytics.dlq` | Dead-letter topic for undecodable erasure records; must not be empty |
| `ERASURE_TOMBSTONE_SECRET` | local value for local/test | Required when ENV is staging or prod; keys the HMAC of erased user ids, in the consumer and in the GA4 relay; must not be empty. After a change the tombstones written before no longer match |
| `WAREHOUSE_DRIVER` | `duckdb` | `duckdb` or `bigquery` |
| `DUCKDB_PATH` | `/data/analytics.duckdb` | Required for `duckdb` |
| `BIGQUERY_PROJECT` | empty | Required for `bigquery` |
| `BIGQUERY_DATASET` | `analytics` | Required for `bigquery` |
| `BIGQUERY_TABLE` | `tracking_events` | Tracking table; order facts go to `order_facts` in the same dataset |
| `PARQUET_EXPORT_PATH` | empty | Export disabled when empty; the other six files go beside it |
| `PARQUET_EXPORT_INTERVAL_SECONDS` | `0` | 0 disables; must be >= 0 |
| `BATCH_MAX_SIZE` | `500` | Must be > 0 |
| `BATCH_FLUSH_INTERVAL_SECONDS` | `2` | 0 disables the interval flush (size and shutdown flush only) |
| `TRACKING_RETENTION_MONTHS` | `13` | Age in months after which tracking events and GA4 sessions are deleted; must be > 0 |
| `TRACKING_STALE_AFTER_SECONDS` | `900` | Report is `DEGRADED` (`stale`) when the latest ingest is older; must be > 0 |
| `TRACKING_LAG_P95_MAX_SECONDS` | `300` | `DEGRADED` (`lagging`) when p95 ingest lag exceeds it; must be > 0 |
| `TRACKING_MISSING_LISTING_MAX_RATIO` | `0.05` | `DEGRADED` (`incomplete`) when a listing-scoped type's share of events without `listing_id` exceeds it; 0 to 1 |
| `METRICS_ADDR` | `:9109` | HTTP listen address of `GET /metrics` (Prometheus text) and the GA4 import trigger; empty disables both |
| `GA4_EXPORT_DATASET` | empty | Required when ENV is staging or prod; the GA4 import is a no-op while empty locally. BigQuery dataset holding the GA4 `events_YYYYMMDD` tables (`dataset` or `project.dataset`) |
| `GA4_EXPORT_FIXTURE_DIR` | empty | Directory of Parquet fixtures (`events_YYYYMMDD.parquet`) |
| `GA4_IMPORT_AT` | `03:30` | Daily UTC `HH:MM` at which the consumer imports yesterday's GA4 export |
| `GA4_IMPORT_TRIGGER_URL` | `http://localhost:9109/internal/ga4import` | Endpoint `cmd/ga4import` calls to trigger an import |
| `GA4_RECONCILE_MAX_DIFF_RATIO` | `0.35` | GA4 vs first-party divergence threshold for the reconciliation report; must be >= 0 |
| `GA4_API_SECRET` | empty | Secret for the GA4 Measurement Protocol relay; set it via the secret store, never commit it. Required when ENV is staging or prod; locally the relay is disabled unless set with `GA4_MEASUREMENT_ID` |
| `GA4_MEASUREMENT_ID` | empty | GA4 measurement id for the purchase relay |
| `GA4_ENDPOINT` | `https://www.google-analytics.com/mp/collect` | Measurement Protocol endpoint |
| `GA4_RELAY_CONSUMER_GROUP` | `analytics.ga4-relay` | Consumer group of the GA4 relay |
| `GA4_RELAY_DLQ_TOPIC` | `analytics.ga4-relay.dlq` | Dead-letter topic of the GA4 relay |
| `GA4_RELAY_ERASURE_CONSUMER_GROUP` | `analytics.ga4-relay-erasure` | Consumer group of the relay's `identity.events` erasure consumer; must not be empty while the relay is enabled |
| `GA4_RELAY_ERASURE_DLQ_TOPIC` | `identity.events.analytics-relay.dlq` | Dead-letter topic of the relay's erasure consumer; must not be empty while the relay is enabled |
| `RECS_ATTRIBUTION_WINDOW_HOURS` | `24` | `GetRecommendationPerformance` and `GetSearchPerformance` credit an add-to-cart or purchase to a click made at most this many hours earlier; must be > 0 |
| `FORECAST_REDIS_URL` | empty | Redis URL (DB 3) of the read-only forecast store (keys `fc:v1:seller:<seller_id>:<listing_id>`); optional, unset means forecast reads return `Unavailable` |
| `FORECAST_READ_TIMEOUT_MS` | `25` | Per-read timeout of the forecast store in milliseconds |
| `OTEL_ENABLED` | `false` | |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty in code (`.env.example` sets `http://localhost:4317`) | |
| `OTEL_SERVICE_NAME` | `analytics` | |

## 5. Run locally

Root stack (preferred), from the repo root:

```bash
docker compose up -d --build                                # whole stack
docker compose --profile jobs run --rm recsys      # trains from the Parquet export
```

The `analytics` service in `infra/compose/services.yaml` sets `KAFKA_BROKERS=redpanda:9092`, `PARQUET_EXPORT_PATH=/data/tracking_events.parquet`, `PARQUET_EXPORT_INTERVAL_SECONDS=300`, `FORECAST_REDIS_URL=redis://redis:6379/3` and mounts the `analytics_data` volume at `/data`, where the default `DUCKDB_PATH` is. It publishes no host port; the gateway reaches it at `analytics:50059`. Topics, groups and dead-letter topics run on the code defaults.

The `ga4-relay` service in `infra/compose/services.yaml` runs the GA4 purchase relay (`/ga4-relay`) with no `GA4_API_SECRET`, so it stays disabled; locally, `make run UNIT=contexts/analytics/analytics BIN=ga4-relay` runs it without Docker.

Without Docker: `cp contexts/analytics/analytics/.env.example contexts/analytics/analytics/.env`, `make proto`, then `make run UNIT=contexts/analytics/analytics` (needs CGO and a C toolchain for DuckDB, and a writable `DUCKDB_PATH`; the default `/data/...` usually is not).

## 6. Build, test and lint

| Command | What it does |
|---|---|
| `make proto` | `buf generate` of the whole contract into `packages/go/gen` (needs `buf`, and network for the remote plugins) |
| `make tidy` | `go mod tidy` in the root module |
| `make run UNIT=contexts/analytics/analytics` | Runs the analytics consumer (`go run ./cmd/consumer`) |
| `make run UNIT=contexts/analytics/analytics BIN=ga4-relay` | Runs the GA4 purchase relay (`go run ./cmd/ga4-relay`) |
| `make run UNIT=contexts/analytics/analytics BIN=listing-replay` | One-off replay of `listing.events` from the start up to the end offsets captured at start (`go run ./cmd/listing-replay`; in the image run `/listing-replay` with `--entrypoint`, the default entrypoint is `/consumer`); backfills `listing_sellers.status`. Stop the live consumer first (DuckDB lock), run once at deploy, then restart it |
| `make check UNIT=contexts/analytics/analytics` | Merge gate: `check-env`, `gofmt -l` (fails on unformatted files), `go vet ./...`, `go test ./...` |
| `make check-env UNIT=contexts/analytics/analytics` | `.env.example` vs `internal/config` drift gate |
| `make test UNIT=contexts/analytics/analytics` | `go test ./...` |
| `docker build -t agora-analytics:latest .` | `golang:1.26`, `CGO_ENABLED=1`, runs on `distroless/cc-debian12:nonroot`; `/data` is pre-created and owned by nonroot |

There is no CI workflow in this directory; `make check UNIT=contexts/analytics/analytics` is the gate. Go is 1.26 (root `go.mod`, ADR-0023). The image is built by `contexts/analytics/analytics/Dockerfile` from the repository root.

## 7. Spec and verification

- Feature manifest: `FEATURES.yaml` (owner `analytics-team`). The warehouse-sink, driver-swap and batch-write features are `not-testable` (no UI; covered by unit tests and data-layer checks). The order-facts, revenue and seller-access features are `automated`. The `analytics.demand-forecast*` features (analytics-forecast-serving) are `planned` e2e in `forecast_serving.feature` or `not-testable` with a `VERIFIED BY` unit test.
- e2e: `e2e/tests/e2e/features/analytics/order_facts_buyer.feature`, `forecast_serving.feature` and `seller_analytics_access.feature`. Verify with `make -C e2e features-check` and, for an OpenSpec change, `make -C e2e spec-check CHANGE=<id>`.
- Changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC. The access rules here come from `secure-seller-analytics-and-admin-seed`.

## 8. Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- DuckDB needs CGO. The image is glibc-based distroless, not the static image the pure-Go services use. The data volume must be writable by `nonroot`.
- Only one process can open the DuckDB file; read the Parquet export instead of opening `analytics.duckdb` from outside.
- `*.duckdb` and `*.parquet` are gitignored.
- Readiness (health service name `""`): the consumer on DuckDB answers query RPCs, so it follows the DuckDB ping only. The GA4 relay, and the consumer with `WAREHOUSE_DRIVER=bigquery`, only consume, so they are also not ready while Kafka is unreachable. `liveness` follows neither.
- `internal/query/memory.go` is an in-memory repository used by unit tests only; it is not wired into the binary.

## 9. Known gaps

- Trusted principal metadata: any caller that reaches `:50059` can set `x-principal-*` and act as a seller or admin. Protection relies on network policy (ADR-0010); this service does no token or mTLS check.
- BigQuery has no query path and no Parquet export; with `WAREHOUSE_DRIVER=bigquery` the query RPCs are not registered (Health only).
- Deduplication on `event_id` is exact in DuckDB only; BigQuery relies on best-effort insert-id deduplication.
- The `internal/interceptor` package comment mentions a `tracing.go` that does not exist.
- Root `AGENTS.md` and `.env.example` still say this service has "no business RPC, health only"; the code serves `AnalyticsQueryService`. Out of scope for this README and needs a separate fix.
- After a withdrawal of consent, a paid order can still be sent to GA4 until the relay reads the next denied event of that buyer. This lag is accepted.
- README paths that no longer exist in the tree (stale since before docs-ai-data): `internal/query/service.go` (README.md:9), `internal/interceptor/auth.go` (README.md:22), `internal/consumer/{consumer,listing,engagement}.go` (README.md:53-54), `internal/query/memory.go` (README.md:183). The code now lives under `internal/app`, `internal/rpc`, `internal/events` and `internal/query`; the sections need a path pass.

## 10. Links

- Root rules: `../../../AGENTS.md`, `../../../README.md` (ASDLC).
- ADRs in `docs/adr/`: `0001-proto-distribution.md`, `0002-async-broker.md`, `0003-auth-model.md`, `0010-service-zero-trust.md`, `0013-seller-demand-forecasting.md`.
