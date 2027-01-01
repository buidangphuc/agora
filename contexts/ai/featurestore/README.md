# featurestore

**Status: batch job** (`python -m featurestore materialize`), introduced by the OpenSpec change
`featurestore-materialization` (AI-first 4/7). It is not a server: no port, no proto, no events, no database.
It reads the warehouse Parquet exports and writes an offline snapshot plus an online copy in Redis (DB 2).
ai reads the online item features from that Redis DB when `RECS_FEATURESTORE_REDIS_URL` is set (the root
compose sets it to `redis://redis:6379/2`); when it is empty the feature store is off for ai.

## Contract

**Inputs** (read-only, `FEATURESTORE_INPUT_DIR`, written by `analytics`): `tracking_events_resolved.parquet`
(`tracking_events` columns plus `user_key`), `engagement_facts.parquet`, `order_facts.parquet` (with `buyer_id`; `ordered_at` is read as NULL when the export lacks it). Optional: `listing_sellers.parquet` (`listing_id`,
`seller_id`, `updated_at`, `category_id`, `price`; the table of `ListingChanged` snapshots). Without it the attribute views
are empty and the job warns (and fails parity if the previous run had rows for them); with it but without `category_id` or `price` the job exits 2 naming the column.

**Registry** (`registry/features.yaml`, SQL in `registry/sql/`, hashes in `registry/features.lock`):

| View | Entity | Features |
| --- | --- | --- |
| `user_activity@v4` | `user_key` | `views_7d`, `clicks_7d`, `add_to_cart_7d`, `favorites_current`, `follows_current`, `paid_orders_30d` |
| `item_popularity@v3` | `listing_id` | `views_7d`, `clicks_7d`, `add_to_cart_7d`, `favorites_current`, `review_count`, `avg_rating`, `ctr_7d` (hidden reviews are excluded from `review_count` and `avg_rating`) |
| `item_attributes@v1` | `listing_id` | `seller_id`, `category_id` (strings), `price` (int, minor units); null when unknown |
| `item_attributes@v2` | `listing_id` | `seller_id`, `category_id`, `price` as v1, plus `status` (string, the `ListingStatus` enum name such as `LISTING_STATUS_PUBLISHED`); null when unknown |
| `user_preferences@v2` | `user_key` | `preferred_categories`: up to three category ids, comma-joined |

`item_attributes@v1` is the latest recorded change of each listing with `updated_at <= AS_OF` (a listing edited later is
absent from that snapshot). `user_preferences@v2` ranks categories by the user's views (1), clicks (2) and add-to-carts (5) on
listings with a known category in `(AS_OF - 30d, AS_OF]`, weight descending then name; users with none have no row.
`item_attributes@v2` adds `status`, read from an optional `status` column of `listing_sellers.parquet`. When the column is
absent the job still succeeds, `status` is null for every listing and a warning naming `status` goes to stderr;
`LISTING_STATUS_UNSPECIFIED` and unrecognised names are written as null. `fs:item_attributes:current` is 2; v1 keys stay readable.
Feature types are `int`, `float` and `string`.

`paid_orders_30d` is the number of distinct paid orders (`order_facts.status = 'PAID'`) whose `buyer_id` is the user,
with `occurred_at` in `(AS_OF - 30d, AS_OF]`. A completed cash order is a paid order from its completion. Order lines without a `buyer_id` (rows ingested before the column
existed) count for nobody. Refunds and cancellations do not lower it: the job reads only the `PAID` rows of `order_facts`,
because a `CANCELLED` or `REFUNDED` row carries the time of the sale and would leak into an earlier `AS_OF`. The job exits 2 if
`order_facts.parquet` has no `buyer_id` column (upgrade `analytics` first, wait one export cycle).

**Consent.** Every per-user view and dataset counts an event only with personalisation consent: `consent_personalization`
true, `consent_version > 0`, and after the user's latest event with `consent_personalization` false. A missing value or column
counts as refused. `user_activity@v4` applies the same boundary to favourites, follows and paid orders, and ignores favourites
and follows older than 13 months. A cash order is judged against the latest refusal by `ordered_at`, the time it was
placed (`occurred_at` when the column is NULL or missing from the export). A user without a consented event has no row in any of them. The `item_*` views are
per-listing totals without a user key and are not filtered by consent.

**One version per name.** A replaced definition is deleted with its SQL and its lock entry, so no reader can keep an old one.
Only `item_attributes` has two versions, both in use.

**Point in time.** Everything is computed as of `AS_OF` (RFC 3339 with offset; empty or unset means now, UTC). The SQL
only sees the views `events` and `facts` (`ingested_at <= AS_OF`), `orders` (`occurred_at <= AS_OF`) and `listings` (`updated_at <= AS_OF`), created by
the job. 7-day windows are `(AS_OF - 7d, AS_OF]`. Current favourites/follows use the latest fact per pair
(`occurred_at`, then `event_id`).

**Offline output.** `<offline dir>/<view>/v<ver>/as_of=<YYYYMMDDTHHMMSSZ>.parquet` (entity column plus feature columns)
and `<offline dir>/runs/<YYYYMMDDTHHMMSSZ>/manifest.json` (`as_of`, `materialized_at`, `input_watermark`, per-view
`rows`/`definition_sha256`/`snapshot`, input files with size and mtime, `max_row_drop_pct`, `row_counts_refused`,
`row_count_refusals`). Earlier runs are kept. A refused run (see Parity) writes only its manifest, with `snapshot` null;
when it repeats an `AS_OF` that was accepted, that manifest goes to `refused.json` beside the accepted `manifest.json`.

**Online output.** `fs:<view>:v<ver>:<entity_id>` = flat JSON `{feature: value}` with TTL; then `fs:<view>:current`
(the version) and `fs:<view>:meta` (JSON `as_of`, `materialized_at`, `input_watermark`), written last. Timestamps are
RFC 3339 UTC ending in `Z`. The old `fs:u:` / `fs:i:` keys are gone.

**Parity.** After writing, a deterministic sample per view is read back from Redis and compared with the snapshot
(`isclose` 1e-9, equality otherwise). `python -m featurestore parity` repeats this on the latest manifest.

Parity also checks the manifest's row counts and refuses the run (exit 3, `row count refused view=.. rows=.. previous=..
reason=..`) when `item_popularity` has no rows, or when an `item_*` view lost more than
`FEATURESTORE_MAX_ROW_DROP_PCT` percent of its rows (default 50; exactly 50 passes, 100 turns the check off) against the
previous manifest: the greatest earlier `as_of` that was not itself refused. Views keyed by `user_key` are exempt: they may
shrink to nothing when users withdraw consent, and a refusal would keep the online keys of those users. A broken export
is refused only when it also costs item rows. One that lost just the consent columns or the user keys is accepted and
deletes the online keys of every user; `materialize` then prints `warning: <view> has no rows, the previous run had <n>`
to stderr. The refusal is decided before anything is published: a refused run writes no
snapshot and touches no online key, so recsys and ai keep reading the last accepted run. Its manifest is marked `row_counts_refused`, so a retry does not accept the drop, and a refused
repeat of an accepted `AS_OF` leaves the accepted manifest as the baseline; a refused run that
died before its manifest leaves nothing behind. If the drop is real, run `materialize` once with `FEATURESTORE_MAX_ROW_DROP_PCT=100`; that run
becomes the new baseline. The manifest records the threshold as `max_row_drop_pct` and `parity` uses it, so `parity`
needs no override (a manifest without the field is judged by the environment); on a refused run it repeats the recorded
refusals. Refused runs do not renew the online keys: they expire `FEATURESTORE_ONLINE_TTL_SECONDS` after the last accepted
run.

| Command | Does |
| --- | --- |
| `materialize` | compute, write offline + online, parity gate |
| `parity` | compare Redis with the latest run's snapshots |
| `dataset` | build every registered governed dataset version (`als_interactions@v4`, `rank_training@v2`) as of `AS_OF` into `<offline>/datasets/<name>/v<n>/as_of=<stamp>.parquet` + `.manifest.json`; window `DATASET_WINDOW_DAYS` (default 30) |
| `lock` | regenerate `registry/features.lock` after a deliberate definition change |

Exit codes: 0 ok, 2 config/missing input, 3 parity mismatch or refused row counts (`parity mismatch view=.. entity=.. feature=..
online=.. offline=..`), 4 registry drift (a definition changed without a version bump, or a view missing from the lock).

**Ranking dataset.** `rank_training@v2` has one row per (`impression_id`, `listing_id`) of an `impression` event in the
window: `user_key`, `impression_id`, `listing_id`, `position`, `label`, `occurred_at`. `label` is 2 when an `add_to_cart`
with the same `impression_id` and `listing_id` happened at or after the impression, else 1 for a `click`, else 0. Registry
datasets may declare `columns:` (name to `string|int|float|timestamp`); without it the `als_interactions` columns apply.
recsys' GBDT trainer reads it (change `recsys-gbdt-trainer`).

A review whose latest moderation fact by `AS_OF` is a hide (`review_hidden`) counts neither in `als_interactions@v4` nor in
`item_popularity@v3`; after a `review_unhidden` it counts again. On equal times it stays hidden. The facts input `review_id` is nullable (null for non-review events, which are never excluded).

**Erasure.** Rows keyed `erased:<hex>` never become user features or `als_interactions` rows, and `materialize`
deletes `user_activity` and `user_preferences` online keys of users absent from the run before it writes the
`current` and `meta` pointers. A Redis failure there fails the run. A refused run deletes nothing, so the keys of a user
erased meanwhile stay until the next accepted run or their TTL.

## Configuration

| Variable | Default |
| --- | --- |
| `FEATURESTORE_INPUT_DIR` | `/data` |
| `FEATURESTORE_OFFLINE_DIR` | `/features` |
| `FEATURESTORE_REDIS_URL` | none; required by `materialize` and `parity` |
| `FEATURESTORE_ONLINE_TTL_SECONDS` | `172800` |
| `FEATURESTORE_PARITY_SAMPLE` | `200` |
| `FEATURESTORE_MAX_ROW_DROP_PCT` | `50` (integer 0 to 100) |
| `DATASET_WINDOW_DAYS` | `30` (read by `dataset`, must be positive) |
| `AS_OF` | now (UTC) |

## Run locally

```bash
docker build -t agora-featurestore .        # job image, entrypoint python -m featurestore
docker build --target test -t featurestore-test . && docker run --rm featurestore-test   # unit tests
docker run --rm -v analytics_data:/data:ro -v featurestore_data:/features \
  -e FEATURESTORE_REDIS_URL=redis://host:6379/2 agora-featurestore materialize
```

In the root compose (`infra/compose/services.yaml`, profile `featurestore`) `docker compose --profile featurestore run --rm featurestore` runs
`materialize` and `docker compose --profile featurestore run --rm featurestore-dataset` runs `dataset`. On the cluster the nightly CronJob
`infra/gitops/platform/featurestore` (02:15 UTC) runs `materialize`, `parity`, then `dataset`; a failed step stops the next ones.

## Build, test and lint

`make test` runs pytest over pyarrow fixture Parquet files with fakeredis; `make lint` runs `ruff check .`
(`make install` first: `uv sync --frozen --all-extras`). The CI, `checks` in `contexts/ai/ci.yaml`
from the repo root, runs pytest only.

## Gotchas

- Features are at most one export cycle behind the warehouse (`PARQUET_EXPORT_INTERVAL_SECONDS`).
- Users without a consented event before `AS_OF` have no row at all.
- An `AS_OF` before the first event gives an empty `item_popularity`: the run is refused, writes no snapshot and exits 3.
- `user_key` equals the user id for logged-in users and `anon:<id>` otherwise; engagement facts join on `user_id`.

## Links

Root `AGENTS.md`; change `openspec/changes/archive/2026-10-09-featurestore-materialization`; ADR-0015.
