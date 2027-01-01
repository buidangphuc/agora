# analytics

Analytics bounded context: a Go worker that consumes `analytics.events`, `order.events`, `listing.events`, `engagement.events` and `identity.events` from Kafka, stores them to a warehouse (embedded DuckDB), and serves the read-only `AnalyticsQueryService` over gRPC on `:50059`. It owns the `tracking_events`, `order_facts` and `engagement_facts` tables (plus the `favorites_current` and `follows_current` views), the seller funnel, revenue breakdown, the demand forecast (read from the `forecast` Redis keys), the admin order summaries, and the Parquet export that `featurestore` and `forecast` read (`featurestore` builds the datasets that `recsys` trains from). Status: deployed in the root compose as `analytics`.

## 1. Contract

Served: `platform.analytics.v1.AnalyticsQueryService` (`contracts/platform/analytics/v1/analytics.proto`), plus the standard gRPC Health service and optional reflection.

| RPC | Authorization (`internal/rpc`) |
|---|---|
| `GetSellerFunnel` | `requireSellerAccess`: no or anonymous principal -> `Unauthenticated`; a `user` principal with `insight.view` -> allowed; a `user` principal whose id equals `seller_id` -> allowed; otherwise `PermissionDenied` |
| `GetRevenueBreakdown` | same as above |
| `GetDemandForecast` | same as above |
| `GetStockReport` | One row per sellable unit (a variant, or a listing without variants) of the published listings of the seller, from `stock_current`, `stock_spells` and `listing_sellers`: the stock, since when it is sold out, how long it was sold out in the last 720 hours and since when the unit is known. Sold out units first, the longest sold out before the others, then the lowest stock. `limit` 1 to 100, 0 = 20, else `InvalidArgument`; the counts cover all units. Sales beside the stock, from `order_facts_net` over the same 720 hours: net units and revenue, `days_of_cover` (the stock at the pace of the days with stock; unset without stock or sales, or below 7 days with stock), the ABC class of the revenue of this seller (A up to 80 percent, B up to 95, by where the revenue of the unit starts) and `unsold_30d` (in stock, known for 30 days, no net sale). The view `UNSOLD` answers only these, the highest stock first. Same access as `GetSellerFunnel`. |
| `GetPlatformOrderSummary` | user with `insight.view` only |
| `ListRecentOrders` | user with `insight.view` only |
| `GetRecommendationPerformance` | User with `insight.view` only. Over a trailing `window_hours` (1 to 168, default 168; above it -> `InvalidArgument`), one row per (`placement_id`, `model_version`) seen on impression events. An impression is the triple (`impression_id`, `placement_id`, `model_version`), so a reused id keeps its placements apart. A click counts only on a listing the impression showed, at or before the click, and goes to exactly one impression (latest event; the click's own placement/model must match if it carries them). Add-to-carts (beacons) and purchases (net order lines of `order_facts_net` whose `buyer_id` is the click's `user_key`; purchase beacons are ignored) are credited once, to the earliest click at most `RECS_ATTRIBUTION_WINDOW_HOURS` earlier. A purchase is matched on `ordered_at` (the payment of an online order, the placement of a cash order), and counts only if its sale (`occurred_at`) is not after the end of the report. `ctr` = clicks / item impressions; `conversion_rate` = purchases credited to *mature* clicks / mature clicks (a click is mature when its attribution window closed by the report end; 0 without mature clicks, so use a `window_hours` above the attribution window). Also the per-placement share of impressions served by the fallback: `model_version` is `<generation>/<tier>/<ranker>/<arm>`, and the tiers `popular` and `serving-fallback` count. |
| `GetTrackingQualityReport` | user with `insight.view` only |
| `GetChannelFunnel` | user with `insight.view` only, enforced even when `seller_id` is set |
| `GetSearchPerformance` | User with `insight.view` only, enforced before the window is validated or the repository is read |
| `GetRetentionCohorts`, `GetExperimentReadout`, `GetAiSurfaceReport` | User with `insight.view` only. Retention takes `weeks` (default 12, max 26, else InvalidArgument) and returns ratios per sign-up week, cut on Monday in Vietnam (`from` may be any moment of the first week); the readout needs `flag` (1 to 64 chars) and returns a per-variant rate with a 95% Wilson interval over a 7-day conversion window, judged by `ordered_at` of the order; the AI report returns per-surface and model counts, with the surface in `ai_surface` (the text `surface` is deprecated). Windows default to the last 30 days and span at most 366 days; an inverted window is InvalidArgument; a warehouse without the capability answers `Unavailable`; responses carry no identifiers |

Trust model (ADR-0003): the gateway verifies the token and forwards a resolved Principal as gRPC metadata `x-principal-id`, `x-principal-type` (`user`/`service`/`anonymous`), `x-principal-scopes` (comma-separated). `packages/go/pkg/auth` (installed by `grpcx.NewServer`) reads these headers and does no verification, so the service trusts any caller that can reach `:50059` (see Known gaps).

| RPC | Behavior |
|---|---|
| `GetSellerFunnel` | Returns `impressions`, `views`, `adds`, `begin_checkouts`, `purchases` (counts from `tracking_events`, joined to `listing_sellers` so only events on the seller's own listings count; events on listings with no known seller are excluded, including events with no `listing_id` such as a cart-level `begin_checkout`; `begin_checkouts` and `purchases` count distinct `transaction_id` values plus the events without one) and `orders` (distinct `order_id` from `order_facts_net` for the seller, so a fully cancelled or refunded order does not count). Window: optional `from`/`to`, open-ended when omitted. |
| `GetRevenueBreakdown` | Revenue and order count per Vietnam day, plus the top 10 SKUs by revenue (`SUM(line_amount)`), from `order_facts_net`. A cancel or a refund lowers the figures of the day of the sale. |
| `GetDemandForecast` | Reads one Redis key `fc:v1:seller:<seller_id>:<listing_id>` written by `forecast` (`internal/forecaststore`, `FORECAST_REDIS_URL`); no warehouse query. `seller_id` and `listing_id` must match `^[A-Za-z0-9_-]{1,128}$`, else `InvalidArgument` with no Redis read. Returns the stored points, `model_version`, `generated_at` and `is_cold_start` unchanged, truncated to the horizon (default 14, capped at 28; never padded). No key -> `is_cold_start` true with no points, reorder point 0, safety stock 0 and no `generated_at`. An unset store, a failed or timed-out read (`FORECAST_READ_TIMEOUT_MS`) or a payload that fails validation (bad JSON, trailing data, over 64 KiB, unparseable `generated_at`, missing/negative/non-finite quantity, `p10 > p50` or `p50 > p90`) -> `Unavailable` with no numbers. Defaults: lead time 3 days, service level 0.95 (when it is 0). Any other service level below 0.90 is `InvalidArgument` with no Redis read. `z` is 1.28 from 0.90, 1.65 from 0.95 and 2.33 from 0.99. `safety_stock = z * mean(P90 - P50 over lead time)`, `reorder_point = sum(P50 over lead time) + safety_stock`, both over the stored points, whatever the horizon. |
| `GetPlatformOrderSummary` | Distinct sales (paid online, or a cash order completed) and GMV over the trailing window (default 24h), all sellers, net of cancelled and refunded sales. |
| `ListRecentOrders` | Latest orders with their net total, newest first, without fully cancelled or refunded ones; default 10, max 100 (a larger limit falls back to 10); no buyer PII. |
| `GetTrackingQualityReport` | Health of the tracking stream over a trailing `window_hours` (1 to 168, default 24; above it -> `InvalidArgument`). Per event type: events, distinct `user_key` visitors (from `tracking_events_resolved`) and, for `view`/`click`/`add_to_cart`/`impression`, the share of events with an empty `listing_id`. Also ingest lag p50/p95 (`ingested_at - occurred_at`, rows with null `ingested_at` excluded), the latest `ingested_at`, and the summed `decode_failures` and `duplicates_skipped`. `status` is `OK` or `DEGRADED` with sorted `reasons`: `stale` (no event in the window, or latest ingest older than `TRACKING_STALE_AFTER_SECONDS`), `lagging` (p95 lag above `TRACKING_LAG_P95_MAX_SECONDS`), `incomplete` (a listing-scoped missing ratio above `TRACKING_MISSING_LISTING_MAX_RATIO`), `ga4_divergence` (for yesterday UTC, a GA4 count differs from the first-party count by more than `GA4_RECONCILE_MAX_DIFF_RATIO`). The reason `ga4_missing` (no GA4 import ran for yesterday) is listed but does not make the status `DEGRADED`. The typed fields `health`, `issues` and `tracked_type` say the same; the text fields `status`, `reasons` and `event_type` are deprecated and stay filled. |
| `GetChannelFunnel` | Funnel counts (`impression`, `view`, `add_to_cart`, `begin_checkout`; distinct `transaction_id` for `purchase`) per (`source`, `medium`, `campaign`) over `[from, to]`, read from `tracking_events_attributed`. Empty `seller_id` aggregates every seller; otherwise it narrows to that seller's listings. `from` after `to` -> `InvalidArgument`. |
| `GetSearchPerformance` | User with `insight.view` only. The `GetRecommendationPerformance` report restricted to impressions with `placement_id = search_results`: one row per `model_version` over a trailing `window_hours` (0 -> 24, above 168 -> `InvalidArgument`), with the same impression, click, add-to-cart and purchase attribution, `ctr` and `conversion_rate`, and no fallback share. Rows are empty when the window has no search impressions. |
| `GetRetentionCohorts`, `GetExperimentReadout`, `GetAiSurfaceReport` | User with `insight.view` only; implemented on the DuckDB warehouse, `Unavailable` elsewhere. |

Callers: `gateway` (`UPSTREAM_ANALYTICS_ADDR=analytics:50059`). Upstream RPCs consumed: none. Data consumed: the Kafka topics below.

## 2. Events

| Direction | Topic | Envelope `type` | Effect |
|---|---|---|---|
| Consume | `analytics.events` (`KAFKA_ANALYTICS_TOPIC`) | `platform.analytics.v1.TrackingEvent` | One row in `tracking_events`, `event_id` = envelope `event_id` |
| Consume | `order.events` (`KAFKA_ORDER_TOPIC`) | `platform.order.v1.OrderPaidEvent` | One `order_facts` row per line item, `event_id` = `<envelope event_id>-<item index>`, status `PAID`, `buyer_id` = `OrderPaidEvent.buyer_id` (empty -> NULL), `line_amount` = quantity * unit price, currency defaults to `VND` |
| Consume | `order.events` (`KAFKA_ORDER_TOPIC`) | `platform.order.v1.UndoDecided` | The only source of corrections, but for what was undone of a cash order before its completion. With `sale_paid_at`, or `cash_sale_at` for a cash order that is completed: one row per line that changes, status `CANCELLED` for a cancel and `REFUNDED` for a return or goodwill refund. `line_amount` is minus the share of the line value between `goods_undone - goods_value` and `goods_undone`, measured against `goods_paid`; the quantity is reversed only by the undo that reaches `goods_paid`. With `goods_paid` 0 (vouchers paid all goods) the whole lines are reversed once, by the undo that has `closes_goods`. Without `sale_paid_at`: nothing |
| Consume | `order.events` (`KAFKA_ORDER_TOPIC`) | `platform.order.v1.OrderCompleted` | The sale of an order that was not paid online, dated on its completion: one `PAID` row per line, and in the same batch a `REFUNDED` row (`<envelope id>-undone-<line>`) for the part of a line that was undone before. The `PAID` rows carry `ordered_at` = `placed_at` of the event. An order paid online gives no row. A cash completion without lines is skipped with a warning and counted as a decode failure. |
| Consume | `listing.events` (`KAFKA_LISTING_TOPIC`) | `platform.listing.v1.ListingChanged` | Idempotent upsert of `listing_id -> seller_id, category_id, price, status` in `listing_sellers` (DuckDB only). Deletes keep the row with status `LISTING_STATUS_DELETED`. |
| Consume | `engagement.events` (`ENGAGEMENT_EVENTS_TOPIC`) | `platform.engagement.v1.FavoriteAdded`, `FavoriteRemoved`, `SellerFollowed`, `SellerUnfollowed`, `ReviewCreated`, `ReviewHidden`, `ReviewUnhidden` | One `engagement_facts` row per envelope, `event_id` = envelope `event_id`, `fact` = `favorite_added`, `favorite_removed`, `seller_followed`, `seller_unfollowed`, `review_created`, `review_hidden` or `review_unhidden`. Other envelope types (e.g. `ListingRatingChanged`, `DisputeResolved`) are skipped silently. Own group `analytics.engagement` (`ENGAGEMENT_CONSUMER_GROUP`). |
| Consume | `listing.events` (`listing-replay` one-off, group `KAFKA_LISTING_REPLAY_GROUP`) | `platform.listing.v1.ListingChanged` | Separate `cmd/listing-replay` job: same writes into `listing_sellers` and `stock_facts` as the live consumer (also from `ListingStockChanged`), from the earliest offset up to the end offsets captured at start, then exits. It never commits offsets, so every run starts from the beginning. Undecodable records are logged and skipped; no DLQ. |
| Consume | `listing.events` (`KAFKA_LISTING_TOPIC`) | `platform.listing.v1.ListingStockChanged`, `platform.listing.v1.ListingChanged` | One `stock_facts` row per variant that the event names, or one for a listing without variants; a deleted listing adds none. A negative stock, a stock change without a listing id or an event without an event id goes to the dead-letter topic. |
| Consume | `identity.events` (`IDENTITY_EVENTS_TOPIC`) | `platform.identity.v1.UserErased` | Purges the user from the warehouse in one transaction (see section 3) and inserts a tombstone. Other envelope types (e.g. `UserStatusChanged`) are skipped silently. Own group `analytics.user-erasure` (`ERASURE_CONSUMER_GROUP`), starts at the earliest offset, commits only after the purge. |
| Produce | `identity.events.analytics.dlq` (`ERASURE_DLQ_TOPIC`) | the original record, with a `dlq-error` header | An undecodable envelope or payload, a `UserErased` with an empty `user_id`, or a purge that still fails after 25 s of retries. |
| Produce | `engagement.events.analytics.dlq` (`ENGAGEMENT_DLQ_TOPIC`) | the original record, with a `dlq-error` header | An undecodable engagement record, one without an `event_id`, or a write that still fails after 25 s of retries; the consumer then commits past it. |
| Produce | `analytics.events.dlq` (`KAFKA_DLQ_TOPIC`), `listing.events.analytics.dlq` (`KAFKA_LISTING_DLQ_TOPIC`) | the original record with the SDK `dlq-*` headers | An undecodable tracking, order or listing record, after the good records of its batch are stored; or every record of a batch whose write failed for 25 s. Both go through `RedactingDLQ`: no `ga_client_id` without analytics consent, no payload of a tracking event that cannot be decoded. A value that is not an envelope is copied as it is, so it may hold personal data for the 7 days that the topics keep a record. |
| Consume | `analytics.events`, `order.events` (`ga4-relay` worker, group `GA4_RELAY_CONSUMER_GROUP`) | `TrackingEvent`, `OrderPaidEvent` | Separate `cmd/ga4-relay` worker: purchases go to the GA4 Measurement Protocol (`GA4_ENDPOINT`). Disabled unless `GA4_API_SECRET` and `GA4_MEASUREMENT_ID` are both set. |
| Produce | `analytics.ga4-relay.dlq` (`GA4_RELAY_DLQ_TOPIC`) | records the relay cannot process | Dead-letter topic of the GA4 relay. |
| Consume | `identity.events` (`IDENTITY_EVENTS_TOPIC`, `ga4-relay` worker, group `GA4_RELAY_ERASURE_CONSUMER_GROUP`) | `platform.identity.v1.UserErased` | Deletes the erased user's row in `ga4_relay_client_map` (the relay's own DuckDB file, out of reach of the warehouse writer's erasure consumer); an `OrderPaidEvent` of that buyer then finds no mapping and sends nothing. The same transaction writes a tombstone to `ga4_relay_erased`, so a consented tracking event that is read later writes no mapping. Starts at the earliest offset, commits only after the delete, other envelope types are skipped, no log record carries the user id. Started only when the relay is enabled. |
| Produce | `identity.events.analytics-relay.dlq` (`GA4_RELAY_ERASURE_DLQ_TOPIC`) | the original record, with a `dlq-error` header | An undecodable envelope or payload, a `UserErased` with an empty `user_id`, or a delete that still fails after 25 s of retries. |

The code uses the Kafka record key only for a keyed fingerprint in logs (`LOG_KEY_FP_SECRET`).

- `analytics.events` and `order.events` are read by one consumer group (`KAFKA_CONSUMER_GROUP`). `listing.events` is read by its own group (`KAFKA_LISTING_CONSUMER_GROUP`) that starts from the earliest offset, so listings created before the consumer existed are backfilled (`ListingSpec` in `internal/events/handlers.go`); records are upserted, then offsets are committed. Envelopes of any other type are skipped; an undecodable record goes to the dead-letter topic of its consumer and the rest of its batch is stored (`internal/events/handlers.go`).
- `engagement.events` is read by its own group, one record at a time (`EngagementOptions`, `NewEngagementHandler` in `internal/events/handlers.go`). A bad record is republished to the DLQ; a good row is written in one transaction (idempotent on `event_id`, `ingested_at` set at write time), then the offset is committed. A failed write is retried for 25 s, then the record goes to the DLQ. A failed DLQ publish is retried and commits nothing.
- Tracking event types mapped (`eventTypeName` in `internal/events/tracking.go`): `view`, `click`, `add_to_cart`, `impression`, `remove_from_cart`, `begin_checkout`, `apply_promotion`, `search_filter`, `favorite`, `share`, `view_cart`, `add_shipping_info`, `add_payment_info`, `purchase`, `sign_up`, `login`, `follow_seller`, `referral_redeem`, `daily_check_in`, `alert_subscribe`, `experiment_exposure`, `ai_interaction`; anything else is stored as `unspecified`.
- Delivery is at-least-once: auto-commit is off and offsets are committed only after a successful batch write. A batch is one fetch: at most `BATCH_MAX_SIZE` records, and the broker holds an empty fetch for at most `BATCH_FLUSH_INTERVAL_SECONDS`. A failed write retries the same batch with backoff and commits nothing; after 25 s the whole batch goes to the dead-letter topic and is committed (`packages/go/pkg/consume`).
- GA4 relay ledger (`ga4_relay_sent`, 90 days): the relay claims an `order_id` (row state `claimed`, written before the send) and sends only when its own claim created the row; the row becomes `sent` after the 2xx. An order with a row in either state is never sent again, so each order is sent at most once. A definite failure (4xx other than 429, or retries exhausted) deletes the claim before the record goes to `GA4_RELAY_DLQ_TOPIC`, so replaying that record can send. A crash between the claim and the 2xx, or a ledger failure after the 2xx, leaves the row `claimed`. Redeliveries that meet a claim are counted in process under the reason `claimed` (`Relay.SkippedCount`); the count is not exported (see Known gaps).
- Stuck claims: at start and on every hourly purge tick the relay counts the `claimed` rows older than 5 minutes and, when there are any, logs one WARN `ga4 relay stuck claims` with that count (no order id). A stuck claim is not sent again and is not deleted before its 90-day expiry. To resend such an order after checking in GA4 that no purchase with that `transaction_id` exists, delete its `claimed` row from `ga4_relay_sent` (`DELETE FROM ga4_relay_sent WHERE order_id = ? AND state = 'claimed'`) and replay the `OrderPaidEvent`.
- Appends are idempotent on `event_id`, one transaction per batch. The tracking and order-fact writes read the stored ids of the batch with one query, drop stored and repeated ids (the first one wins) and insert the rest (`newRows` in `internal/warehouse/duckdb/duckdb.go`), so a batch scans the table once. This is safe only while one consumer writes each table: the main batch handler is the only caller and DuckDB allows one writing process; a second writer would need a check per row again. Engagement facts, written one record at a time, use an anti-join (`INSERT ... SELECT ... WHERE NOT EXISTS (same event_id)`). There is no unique index because existing volumes may already hold duplicates.

## 3. Data

Database-per-service; there are no SQL migration files.

| Object | Notes |
|---|---|
| `tracking_events` | Columns defined in `internal/warehouse/warehouse.go` (`Schema`): event and session ids, `event_type`, `listing_id`, `occurred_at`, `ingested_at`, principal id/type, `properties` JSON, placement/impression/model_version, `ga_client_id` (empty without analytics consent), the `consent_*` columns, GA4-style commerce fields (`currency`, `value`, `price`, `quantity`, `transaction_id`, `coupon`, `item_*`, `shipping_tier`, `payment_type`; these two come from `delivery_tier` and `payment_method`, or from the deprecated text of the same event) |
| `order_facts` | `event_id`, `order_id`, `listing_id`, `variant_id`, `seller_id`, `quantity`, `unit_price`, `currency`, `occurred_at` (time of the sale, also on a correction), `status` (`PAID`, `CANCELLED`, `REFUNDED`), `buyer_id` (nullable; NULL for rows ingested before the column existed), `line_amount`, `recorded_at` (time of the event), `ordered_at` (the placement of a cash order, on the `PAID` rows of its sale; NULL on every other row). Append-only; only the Parquet export reads it directly |
| `order_facts_net` | View: net sales per `order_id`, `listing_id`, `variant_id`: `seller_id`, `buyer_id`, first `occurred_at`, summed `quantity` and `line_amount`, `ordered_at` (the placement of a cash order, else the time of the sale). A group is in it only when one of the two sums is above 0. Every report reads order lines from it |
| `engagement_facts` | `event_id`, `fact`, `user_id`, `listing_id`, `seller_id`, `review_id`, `rating` (NULL except `review_created`), `occurred_at`, `ingested_at`. |
| `favorites_current` | View: `user_id`, `listing_id`, `occurred_at` for the pairs whose latest favourite fact is `favorite_added`. Ties on `occurred_at` resolve by `event_id` order. |
| `follows_current` | View: `user_id`, `seller_id`, `occurred_at` for the pairs whose latest follow fact is `seller_followed`. Same tie rule. |
| `listing_sellers` | `listing_id` (primary key), `seller_id`, `updated_at`, `category_id`, `price` (minor units; both NULL when unknown or recorded before the columns existed), `status` (last column; the `ListingStatus` enum name, e.g. `LISTING_STATUS_PUBLISHED`; `LISTING_STATUS_DELETED` once a delete event is consumed, and it is terminal: no later event changes it, and a replay re-derives it only while the delete event is still on the topic; NULL when unspecified, an unknown enum number, or the row predates the column; replay the listing events to backfill existing rows). Maps a listing to its owner so tracking events (which carry only a listing id) can be attributed to a seller, and carries the listing's attributes for the featurestore (`item_attributes@v1`, `user_preferences@v2`). An older event never overwrites a newer row; on an equal `updated_at` the later-consumed event wins. Exported as `listing_sellers.parquet` beside the other feature inputs. |
| `stock_facts` | Append-only: the absolute stock of a unit after each change. `event_id` (`<envelope id>/<variant id>`), `listing_id`, `variant_id` (empty for a listing without variants), `stock` (what can be sold, without the units that a checkout holds), `full_listing` (the event named every variant), `occurred_at`, `ingested_at`. It names no seller: join `listing_sellers`. Not exported. |
| `stock_current` | View: `listing_id`, `variant_id`, `stock`, `occurred_at`. The newest fact of each unit by event time. Once a listing has a full event, only the units of its newest full event are in it, so a removed variant leaves the view. Deleted listings stay in it; take the status from `listing_sellers`. |
| `stock_spells` | View: `listing_id`, `variant_id`, `stock`, `started_at`, `ended_at`: how long each fact lasted. `ended_at` is NULL for the newest one. Neighbours with the same stock are not merged. |
| `erased_users` | Tombstone of erased users: `user_hmac` (primary key, HMAC-SHA256 of the user id keyed by `ERASURE_TOMBSTONE_SECRET`; no clear id), `pseudonym` (`erased:<32 hex>` from `crypto/rand`, one per erasure), `erased_at`. |
| `tracking_ingest_counters` | `hour` (UTC hour, primary key), `decode_failures`, `duplicates_skipped`. The sink adds to it: one upsert per written batch that skipped a duplicate `event_id`, and one per batch with undecodable messages, after the batch is written. An undo of a sale without order lines is skipped, not dead-lettered, and also counts as a decode failure; one whose `goods_undone` is below its `goods_value` or above `goods_paid`, or any order event without an `event_id`, is dead-lettered and counted. A counter write failure is logged and never blocks ingestion. |
| `ga4_relay_client_map` | In the relay's own DuckDB file: `buyer_id` (primary key), `client_id`, `expires_micros` (30 days after the last consented event). A denied event deletes the row. |
| `ga4_relay_erased` | In the relay's own DuckDB file: `user_hmac` (primary key, HMAC-SHA256 of the user id keyed by `ERASURE_TOMBSTONE_SECRET`; no clear id), `erased_at`. A user in it never gets a mapping again. |
| `tracking_identity`, `tracking_events_resolved` | Views. The first maps an `anonymous_id` to the user it was seen with, only when that is exactly one user. The second adds `user_key` to each tracking event: the user id, else the mapped user id, else `anon:<anonymous_id>`. |
| `ga4_events` | View over `tracking_events` that renames event types to GA4 names (`view` -> `view_item`, `click` -> `select_item`, `impression` -> `view_item_list`, `favorite` -> `add_to_wishlist`), the names that the web package sends |
| `ga4_sessions`, `ga4_events_daily`, `ga4_import_runs` | GA4 export import tables, written by the import that runs inside `cmd/consumer`. `ga4_import_runs` gets its row only when a day succeeded, also for an empty export |
| `tracking_events_attributed` | View: each tracking event joined to the GA4 session window of its `ga_client_id`, giving `source`, `medium`, `campaign` and `landing_page` (`(none)` when unmatched) |
| `ga4_relay_sent`, `ga4_relay_client_map` | Tables of the GA4 relay in its own DuckDB file: the send ledger (90 days) and the buyer to GA client id mapping (30 days after the last consented event; deleted on an event without analytics consent). |

### Days

Times are stored in UTC. A business day is a calendar day in Vietnam (UTC+7 all year): the revenue days, and the days and weeks of the
retention cohorts. In SQL `vietnamTime` (`internal/query/vietnam_time.go`) shifts the column, in Go `packages/go/pkg/vntime` gives the day and
the Monday. `forecast`, the check-in and the xu expiry of `promotion` and the reward caps of `referral` use Vietnam days too. These days stay UTC:

| Day | Where | Why it stays UTC |
|---|---|---|
| GA4 import day and comparison day | `internal/ga4import/importer.go`, `internal/query/ga4_reconcile.go`, `internal/rpc/ga4_reconcile.go` | A GA4 export day follows the time zone of the property, and there is no real property yet. Read the zone from the property when there is one. |
| Ingest counters (per hour) and the retention cutoff | `internal/warehouse/duckdb/tracking_events.go`, `internal/app/retention.go` | Technical: an hour is the same in both, and the cutoff is a moment months ago. |
| Daily charts and judge agreement of `eval` | `contexts/ai/eval` | Technical charts, read next to traces that are in UTC. |
| Training snapshots of `featurestore` and `recsys` | `contexts/ai/featurestore`, `contexts/ai/recsys` | They are cut at a moment (`AS_OF`), not at a day. |

- Schema is applied at boot by the writer: `CREATE TABLE IF NOT EXISTS`, then `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` for every schema column (additive only), then `CREATE OR REPLACE VIEW` for each view. `warehouse.Schema` and `OrderFactsSchema` are the single source of the columns.
- DuckDB is an embedded file (`DUCKDB_PATH`, default `/data/analytics.duckdb`) on the `analytics_data` volume in the root compose. The query service reuses the writer's `*sql.DB` because DuckDB holds an exclusive file lock.
- Parquet export (`internal/export`): at start and then every `PARQUET_EXPORT_INTERVAL_SECONDS`, seven files are written into the directory of `PARQUET_EXPORT_PATH`: `tracking_events.parquet` (the path itself), `tracking_events_resolved.parquet` (stitched `user_key`, `ingested_at`), `engagement_facts.parquet`, `order_facts.parquet`, `listing_sellers.parquet` (including `status`), `ga4_sessions.parquet` and `tracking_events_attributed.parquet`. Each is written to `<file>.tmp` and renamed over the target, so readers never see a partial file. A failure on one file is logged and does not block the others; the previous version of that file is kept. Enabled only when the path is non-empty and the interval is positive. In the root compose it writes `/data/*.parquet` every 300s; `featurestore` and `featurestore-dataset` (profile `featurestore`) and `forecast` (profile `forecast`) mount the volume read-only and read it. `recsys` reads the `featurestore` output instead. `tracking_events.parquet` also carries `session_source`, `session_medium` and `session_campaign` from the latest GA4 session. `eval` mounts it too and reads `tracking_events.parquet`; its contract is `internal/export/testdata/assistant_cards.parquet`, written again with `go test ./contexts/analytics/analytics/internal/export -run AssistantCards -update`.
- GA4 import (`Importer.CatchUp`, `internal/ga4import/importer.go`): at start and then every hour the consumer imports each of the last 7 UTC days that has no row in `ga4_import_runs`, oldest first; yesterday counts from `GA4_IMPORT_AT` on. A day gets 8 minutes, because the BigQuery client retries a 5xx until its context ends. A failed day does not stop the others and is tried again an hour later; one WARN per pass lists the days that are still missing. In the first week after a GA4 property is linked, and with fixtures, older days do not exist and the WARN is normal. For an older day, or to import a day again, run `/ga4import --date YYYY-MM-DD` in the consumer container; it refuses today and later dates, because an unfinished day would count as imported.
- Retention (`PurgeTracking`, `internal/warehouse/duckdb/retention.go`): at start and then once a day the consumer deletes `tracking_events` rows by `occurred_at` and `ga4_sessions` rows by session start when they are older than `TRACKING_RETENTION_MONTHS`, in one transaction. The next Parquet export no longer holds them. `order_facts`, `engagement_facts`, the daily GA4 totals and the import ledger are not purged. An old GA4 day that is imported by hand loses its sessions at the next run. A failed run is logged and tried again a day later or at the next start.
- User erasure (`EraseUser`, `internal/warehouse/duckdb/erase.go`): one transaction re-keys the facts of an erased user, so aggregates stay stable, and deletes only their favourite and follow facts. `tracking_events` rows with `principal_type='user'` and that id get `principal_id`, `session_id`, `anonymous_id` set to the pseudonym and `ga_client_id`, `properties` set to NULL; anonymous rows sharing one of the user's `anonymous_id` values get `anonymous_id` set to the pseudonym and `ga_client_id` NULL. `order_facts.buyer_id`/`seller_id`, `engagement_facts.user_id`/`seller_id` and `listing_sellers.seller_id` are re-keyed. The tombstone is inserted in the same transaction; a redelivery is a no-op. The writers of `tracking_events`, `order_facts`, `engagement_facts` and `listing_sellers` look up the tombstone in the insert transaction and write the pseudonym for a late event of an erased user (`engagement_facts` only for `user_id`, see Known gaps). The next Parquet export cycle writes clean files.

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
| `MOCK_DATA` | empty | Fixture adapters (`ga4export`: import from `GA4_EXPORT_FIXTURE_DIR`); must be empty when ENV is staging or prod |
| `KAFKA_BROKERS` | `localhost:9092` for local/test | Comma-separated; required when ENV is staging or prod |
| `KAFKA_CONSUMER_GROUP` | `analytics.tracking` | |
| `KAFKA_ANALYTICS_TOPIC` | `analytics.events` | |
| `KAFKA_ORDER_TOPIC` | `order.events` | |
| `KAFKA_DLQ_TOPIC` | `analytics.events.dlq` | Dead-letter topic of the analytics and order consumer |
| `KAFKA_LISTING_DLQ_TOPIC` | `listing.events.analytics.dlq` | Dead-letter topic of the listing consumer |
| `ENGAGEMENT_EVENTS_TOPIC` | `engagement.events` | Source of `engagement_facts`; must not be empty |
| `ENGAGEMENT_DLQ_TOPIC` | `engagement.events.analytics.dlq` | Dead-letter topic of the engagement consumer; must not be empty |
| `ENGAGEMENT_CONSUMER_GROUP` | `analytics.engagement` | Own group; must not be empty |
| `KAFKA_LISTING_TOPIC` | `listing.events` | Source of the `listing_sellers` mapping |
| `KAFKA_LISTING_CONSUMER_GROUP` | `analytics.listing-attrs` | Own group, earliest offset. Renamed when `category_id` and `price` were added so the topic is replayed once and existing rows are backfilled; keep an explicit override in step |
| `KAFKA_LISTING_REPLAY_GROUP` | `analytics.listing-replay` | Group of `cmd/listing-replay`; must not be empty and must differ from `KAFKA_LISTING_CONSUMER_GROUP` |
| `IDENTITY_EVENTS_TOPIC` | `identity.events` | Source of `UserErased`; must not be empty |
| `ERASURE_CONSUMER_GROUP` | `analytics.user-erasure` | Own group; must not be empty |
| `ERASURE_DLQ_TOPIC` | `identity.events.analytics.dlq` | Dead-letter topic of the erasure consumer; must not be empty |
| `ERASURE_TOMBSTONE_SECRET` | local value for local/test | Required when ENV is staging or prod; keys the HMAC of erased user ids, in the consumer and in the GA4 relay; must not be empty. After a change the tombstones written before no longer match |
| `DUCKDB_PATH` | `/data/analytics.duckdb` | Must not be empty |
| `PARQUET_EXPORT_PATH` | empty | Export disabled when empty; the other six files go beside it |
| `PARQUET_EXPORT_INTERVAL_SECONDS` | `0` | 0 disables; must be >= 0 |
| `BATCH_MAX_SIZE` | `500` | Most records in one batch of the analytics and order consumer; must be > 0 |
| `BATCH_FLUSH_INTERVAL_SECONDS` | `2` | Longest wait of one Kafka fetch of the analytics and order consumer; keep it at 1 or more (`0` stops the start, see Known gaps) |
| `TRACKING_RETENTION_MONTHS` | `13` | Age in calendar months after which tracking events and GA4 sessions are deleted (a day the target month lacks becomes its last day); must be > 0 |
| `TRACKING_STALE_AFTER_SECONDS` | `900` | Report is `DEGRADED` (`stale`) when the latest ingest is older; must be > 0 |
| `TRACKING_LAG_P95_MAX_SECONDS` | `300` | `DEGRADED` (`lagging`) when p95 ingest lag exceeds it; must be > 0 |
| `TRACKING_MISSING_LISTING_MAX_RATIO` | `0.05` | `DEGRADED` (`incomplete`) when a listing-scoped type's share of events without `listing_id` exceeds it; 0 to 1 |
| `METRICS_ADDR` | `:9109` | HTTP listen address of `GET /metrics` (Prometheus text); empty disables it |
| `BIGQUERY_PROJECT` | empty | Billing project of the GA4 export import. When empty, the project in `GA4_EXPORT_DATASET` is used |
| `GA4_EXPORT_DATASET` | empty | Required when ENV is staging or prod; the GA4 import is a no-op while empty locally. BigQuery dataset holding the GA4 `events_YYYYMMDD` tables (`dataset` or `project.dataset`) |
| `GA4_EXPORT_FIXTURE_DIR` | empty | Directory of Parquet fixtures (`events_YYYYMMDD.parquet`), read when `MOCK_DATA` holds `ga4export` |
| `GA4_IMPORT_AT` | `03:30` | UTC `HH:MM` from which yesterday's GA4 export counts as missing; the next hourly pass imports it. Another format stops the start |
| `GA4_IMPORT_TRIGGER_ADDR` | `127.0.0.1:9110` | Address of `POST /internal/ga4import`: the consumer listens on it and `cmd/ga4import` calls it. Must be a loopback IP address with a port, so only a process in the same container can start an import |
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
docker compose --profile featurestore run --rm featurestore          # features from the Parquet export
docker compose --profile featurestore run --rm featurestore-dataset  # datasets for recsys
docker compose --profile jobs run --rm recsys                        # trains from those datasets
```

The `analytics` service in `infra/compose/services.yaml` sets `KAFKA_BROKERS=redpanda:9092`, `PARQUET_EXPORT_PATH=/data/tracking_events.parquet`, `PARQUET_EXPORT_INTERVAL_SECONDS=300`, `FORECAST_REDIS_URL=redis://redis:6379/3` and mounts the `analytics_data` volume at `/data`, where the default `DUCKDB_PATH` is. It publishes no host port; the gateway reaches it at `analytics:50059`. Topics, groups and dead-letter topics run on the code defaults.

The `ga4-relay` service in `infra/compose/services.yaml` runs the GA4 purchase relay (`/ga4-relay`) with no `GA4_API_SECRET`, so it stays disabled; locally, `make run UNIT=contexts/analytics/analytics BIN=ga4-relay` runs it without Docker.

Without Docker: `cp contexts/analytics/analytics/.env.example contexts/analytics/analytics/.env`, remove the `ERASURE_TOMBSTONE_SECRET=` line or give it a value (set but empty is an error), load the file into the shell (`set -a; . contexts/analytics/analytics/.env; set +a`; the binary does not read `.env`), `make proto`, then `make run UNIT=contexts/analytics/analytics` (needs CGO and a C toolchain for DuckDB, and a writable `DUCKDB_PATH`; the default `/data/...` usually is not).

## 6. Build, test and lint

| Command | What it does |
|---|---|
| `make proto` | `buf generate` of the whole contract into `packages/go/gen` (needs `buf`, and network for the remote plugins) |
| `make tidy` | `go mod tidy` in the root module |
| `make run UNIT=contexts/analytics/analytics` | Runs the analytics consumer (`go run ./cmd/consumer`) |
| `make run UNIT=contexts/analytics/analytics BIN=ga4-relay` | Runs the GA4 purchase relay (`go run ./cmd/ga4-relay`) |
| `make run UNIT=contexts/analytics/analytics BIN=listing-replay` | One-off replay of `listing.events` from the start up to the end offsets captured at start (`go run ./cmd/listing-replay`; in the image run `/listing-replay` with `--entrypoint`, the default entrypoint is `/consumer`); backfills `listing_sellers.status` and `stock_facts`. Stop the live consumer first (DuckDB lock), run once at deploy, then restart it. It always ends: when no record came for 20 s and the broker still answers, it logs one WARN per partition that is short of its end offset (a transaction marker, a compacted offset, or a slow broker) and exits 0; run it again if the broker was slow. A broker that does not answer, a lost group session, or no partition assignment within 2 minutes, is an error |
| `make check UNIT=contexts/analytics/analytics` | Merge gate: `go vet ./...`, `golangci-lint` with `packages/go/.golangci.yml`, `go test -race ./...` (the Docker tests must run, not skip) and `check-env` |
| `make check-env UNIT=contexts/analytics/analytics` | `.env.example` vs `internal/config` drift gate |
| `make test UNIT=contexts/analytics/analytics` | `go test -race ./...` |
| `make docker UNIT=contexts/analytics/analytics` | Image `agora-analytics:dev`: `golang:1.26`, `CGO_ENABLED=1`, runs on `distroless/cc-debian12:nonroot`; `/data` is pre-created and owned by nonroot |

The gate is `make check UNIT=contexts/analytics/analytics`. Go is 1.26 (root `go.mod`, ADR-0023). The image is built by `contexts/analytics/analytics/Dockerfile` from the repository root.

## 7. Spec and verification

- Feature manifest: `FEATURES.yaml` (owner `analytics-team`). The warehouse-sink, driver-swap and batch-write features are `not-testable` (no UI; covered by unit tests and data-layer checks). Every other feature is `automated` (with a `covered_by` e2e scenario) or `not-testable`; none is `planned`.
- e2e: the feature files in `e2e/tests/e2e/features/analytics/`. Verify with `make -C e2e features-check` and, for an OpenSpec change, `make -C e2e spec-check CHANGE=<id>`.
- Changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC. The access rules here come from `secure-seller-analytics-and-admin-seed`.

## 8. Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- DuckDB needs CGO. The image is glibc-based distroless, not the static image the pure-Go services use. The data volume must be writable by `nonroot`.
- Only one process can open the DuckDB file; read the Parquet export instead of opening `analytics.duckdb` from outside.
- `*.duckdb` and `*.parquet` are gitignored.
- Readiness (health service name `""`): the consumer answers query RPCs, so it follows the DuckDB ping only. The GA4 relay only consumes, so it is also not ready while Kafka is unreachable. `liveness` follows neither.
- `internal/query/querytest/memory.go` is an in-memory repository used by unit tests only; it is not wired into the binary.

## 9. Known gaps

- Trusted principal metadata: any caller that reaches `:50059` can set `x-principal-*` and act as a seller or admin. Protection relies on network policy (ADR-0010); this service does no token or mTLS check.
- After a withdrawal of consent, a paid order can still be sent to GA4 until the relay reads the next denied event of that buyer. This lag is accepted.
- `order_facts` rows written before `line_amount` existed are not converted: reset the `analytics_data` volume.
- `BATCH_FLUSH_INTERVAL_SECONDS=0` passes `Settings.Validate` (`internal/config/config.go`) but reaches `kgo.FetchMaxWait` (`MainOptions`, `internal/app/consumer.go`), and franz-go rejects a wait under 10 ms, so the consumer does not start.
- The GA4 relay keeps its counters (failed, skipped, stuck claims) in memory only: `RunGA4Relay` (`internal/app/relay.go`) starts no metrics listener. Watch the logs instead.
- A late engagement event that names an erased user as `seller_id` is stored with the clear id: `WriteEngagementFacts` (`internal/warehouse/duckdb/facts.go`) looks up the tombstone of `user_id` only.

## 10. Links

- Root rules: `../../../AGENTS.md`, `../../../README.md` (ASDLC).
- ADRs in `docs/adr/`: `0001-proto-distribution.md`, `0002-async-broker.md`, `0003-auth-model.md`, `0010-service-zero-trust.md`, `0013-seller-demand-forecasting.md`.
