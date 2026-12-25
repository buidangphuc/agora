# recsys

Offline recommendation training job (bounded context: recommendation model artifacts). It reads
the governed `als_interactions` dataset, trains an implicit-feedback ALS model with PySpark, evaluates it on a
leakage-free holdout, registers it in the MLflow model registry (via `modelregistry`) where the
promotion gate decides, and only when the run is promotable publishes item/user vectors to **Qdrant** and precomputed Top-N lists to **Redis**.

**Status:** a batch job, not a service, plus two long-running Kafka consumers (section 2). No gRPC/HTTP surface, no database of its own.
The container entrypoint is the job (`python -m recsys`). Qdrant (`:6333`) and Redis (`:6379`) are
shared external dependencies it writes to, not ports it owns. It is in the root compose behind the
`jobs` profile; nothing schedules it locally.

It owns: the ALS training recipe, the evaluation protocol, its registered models in MLflow
(`recsys-als`, `recsys-gbdt`, `recsys-two-tower`; the registry service itself is `mlflow` in `infra/compose/infra.yaml` and `infra/gitops/platform/mlflow`), the `item_als_vectors` / `user_als_vectors` Qdrant collections and the `recs:v1:*` Redis keys.
`ai` (`serve-recommendations-teamai`) reads those artifacts.

## 1. Contract

There are no served RPCs or endpoints, so there is no authorization rule. The contract is data in and
data out.

**Consumes**

| What | Source | Detail |
|---|---|---|
| Governed dataset `als_interactions@v3` | Written by `featurestore` (`python -m featurestore dataset`) as `<DATASET_DIR>/as_of=<YYYYMMDDTHHMMSSZ>.parquet` plus `as_of=<stamp>.manifest.json`; the root compose mounts the `featurestore_data` volume read-only at `/features` | Columns `user_key`, `listing_id`, `weight` (double), `interactions` (int), `last_occurred_at` (timestamp). Manifest keys: `name`, `version`, `as_of`, `window_days`, `rows`, `users`, `items`, `definition_sha256`, `input_watermark`, `file_sha256`, `file`. |

Resolution (`recsys/dataset.py`): `DATASET_PATH` (an explicit file; its manifest is the same name with
`.parquet` replaced by `.manifest.json`) wins, otherwise the lexically latest `as_of=*.parquet` under
`DATASET_DIR` that has a manifest. **With no dataset the job exits 2**, logs `no governed dataset under
DATASET_DIR=...`, and registers nothing; there is no fallback to raw events.

Triples: `user_key`, `listing_id` and `weight` are used **as given** (identity stitching, event weights,
favourites and reviews are the featurestore's job). Only rows with an empty key or a weight <= 0 are
dropped. The offline evaluation split uses `last_occurred_at`.

**Lineage:** every ALS and GBDT version the job registers carries the tags `lineage.dataset` (`<name>@v<version>`),
`lineage.dataset_as_of` and `lineage.dataset_sha256` copied from its dataset's manifest (`sha256` is the manifest's
`file_sha256`); two-tower versions carry the tags of their feature snapshots. The run summary has the ALS dataset as
`dataset` (`name`, `version`, `as_of`, `sha256`).

**Produces (only for a promoted run)**

| Store | Name | Content |
|---|---|---|
| Qdrant | `item_als_vectors__<model_version>` | One generation's L2-normalised item factors, cosine, dim = `ALS_RANK`. Payload `listing_id`, `model_version`, `updated_at` plus, when the `item_attributes@v2` snapshot knows them, `seller_id`, `category_id` and `visible` (`status == LISTING_STATUS_PUBLISHED`; an unknown attribute is absent, a value over 128 characters counts as unknown). The two-tower item collection carries the same. User points carry none. Created fresh by each publish. |
| Qdrant | `user_als_vectors__<model_version>` | Same for users; payload `user_key`. |
| Qdrant | alias `QDRANT_ITEM_COLLECTION` (`item_als_vectors`) | Alias, not a collection: points at the serving generation's item collection. Deprecated compatibility shim (serving-switch-atomicity): ai names `<alias>__<recs:v1:serving>` itself, so one pointer decides Redis and Qdrant; the alias is only for readers that predate that and for a deployment with no pointer yet. |
| Qdrant | alias `QDRANT_USER_COLLECTION` (`user_als_vectors`) | Same for users. |
| Qdrant | `item_two_tower_vectors__<model_version>` (`QDRANT_TWO_TOWER_COLLECTION` + `__` + generation) | Only when `ENABLE_TWO_TOWER=true`: L2-normalised item vectors, dim `TWO_TOWER_DIM`, written with the generation before the switch, retired with it, no alias (name it from `recs:v1:serving`). Needs the `item_popularity@v2` and `user_activity@v3` featurestore snapshots under `/features` (else exit 2). Also reads `item_attributes@v1` (category, price; attribute-only listings join the catalogue) and `user_preferences@v2` (preferred categories) when present; `TWO_TOWER_REQUIRE_ATTRIBUTES=true` makes a missing item snapshot exit 2. |
| Redis | `recs:v1:gen:<model_version>:user:{user_key}` | JSON `[{listing_id, score}]`, capped at `TOP_N`; each entry also carries the `seller_id` / `category_id` / `visible` it has in the `item_attributes@v2` snapshot (same for the item, popular and legacy `recs:v1:*` entries) |
| Redis | `recs:v1:gen:<model_version>:item:{listing_id}` | Similar items, same shape |
| Redis | `recs:v1:gen:<model_version>:popular` | Popularity fallback (summed weight), same shape |
| Redis | `recs:v1:gen:<model_version>:ranker` | Only when `ENABLE_GBDT=true` and the GBDT candidate was promoted: the trained ranker as JSON (`agora-gbdt/1`: feature list, defaults, trees, learning rate, metrics), written before the switch, TTL-refreshed and retired with its generation. A rejected candidate leaves the generation without one. Format and loader contract: change `recsys-gbdt-trainer` design D7. |
| Redis | `recs:erased_users` | Set of erased users: hex HMAC-SHA256 of the user id keyed by `ERASURE_TOMBSTONE_SECRET`, no clear id. No TTL. Written by the erasure consumer, read by the nearline consumer and by a publish |
| Redis | `recs:v1:serving` | The generation being served. No TTL. Moved last, by one Lua script |
| Redis | `recs:v1:previous` | The generation `serving` replaced (rollback target). No TTL. Same script |
| Redis | `recs:v1:model_version` | Mirrors `serving` (same script) for readers that predate generations |
| Redis | `recs:v1:user:{user_key}`, `:item:{listing_id}`, `:popular` | Unscoped compatibility copies of the latest generation. Written while `RECS_WRITE_LEGACY_KEYS=true` (default); to be removed in a follow-up release |

All generation and unscoped cache keys carry TTL `RECS_CACHE_TTL_SECONDS` (172800 s); the three
pointers do not. Every run (promoted, rejected, skipped, refused or failed) refreshes the TTL of the serving and previous
generations, so they do not expire while runs keep failing and a rollback never lands on expired keys. Only a run whose
settings cannot be parsed does not. Where the job is started by hand (local compose) the served lists expire 48 h after
the last run: run it again or raise `RECS_CACHE_TTL_SECONDS`. Qdrant point id is
`uuid5(namespace, source_id)` (`recsys/load/qdrant.py`), pinned by `tests/test_point_id.py`; consumers
depend on it.

Producer/consumer agreements that must hold: `QDRANT_ITEM_COLLECTION` = ai `RECS_QDRANT_COLLECTION`;
`RECS_CACHE_PREFIX` / `RECS_SCHEMA_VERSION` = ai `RECS_CACHE_PREFIX` / `RECS_CACHE_SCHEMA_VERSION`.

## 2. Events

The batch job produces and consumes none (the dataset reaches it as a file on a shared volume). The separate
**nearline consumer** (`python -m recsys.nearline`, change `add-recsys-nearline-signals`) consumes Kafka
`analytics.events` as consumer group `recsys.nearline` and keeps the `recs:nearline:*` Redis keys
(recents, category affinity, co-views, position-debiased CTR; 24 h TTL, not generation-scoped) fresh for
ai. An event without personalisation consent is counted and dropped. It is a long-running process, not part of `python -m recsys`; the key layout ai reads is in
`openspec/changes/archive/2026-10-10-add-recsys-nearline-signals/design.md`. Offsets are committed after the Redis write; a
Redis failure exits 1 and the restart replays (idempotent by event id). Settings: `KAFKA_BROKERS`,
`KAFKA_ANALYTICS_TOPIC`, `NEARLINE_CONSUMER_GROUP`, `NEARLINE_START_OFFSET`, `NEARLINE_TTL_SECONDS`,
`NEARLINE_IDLE_EXIT_SECONDS`, `ERASURE_TOMBSTONE_SECRET`. An event of an erased user writes nothing and is counted
(`erased_user` in the counters it logs when it stops): the look-up in `recs:erased_users` is watched together with the write, so an erasure in between
makes the write start again and find the user.

The **erasure consumer** (`python -m recsys.erasure`, change `analytics-user-erasure`) consumes Kafka
`identity.events` (`IDENTITY_EVENTS_TOPIC`) as group `ERASURE_CONSUMER_GROUP` (`recsys.erasure`) and, on
`platform.identity.v1.UserErased`, deletes the user's Redis keys (`recs:v1:user:*`, every generation's
`recs:v1:gen:*:user:*`, `recs:nearline:user:*`, and `recs:nearline:session:<id>:items`, which an event without a session id uses) and the points whose `user_key` matches in every user Qdrant
collection. Before the deletes it remembers the user in the Redis set `recs:erased_users`. Deletes are idempotent and the offset is committed after them; a Redis or Qdrant failure exits 1 and the
restart replays. A poison record (undecodable, or no user id) is published to `ERASURE_DLQ_TOPIC`
(`identity.events.recsys.dlq`) before the commit. The user id is never logged. It runs as the long-running
`recsys-erasure` service in the root `infra/compose/services.yaml`; it has no cluster manifest (Known gaps).

## 3. Data

No relational DB and no migrations. Serving state lives in Qdrant and Redis (section 1). The model
registry is **MLflow** (`MLFLOW_TRACKING_URI`, e.g. `http://mlflow:5050`) through `recsys/registry_client.py`,
the only module that talks to `modelregistry`. Each model (`recsys-als`, `recsys-gbdt`, `recsys-two-tower`)
has versions with metrics and lineage plus the `champion` / `previous` aliases. Training needs the registry:
with `MLFLOW_TRACKING_URI` empty the job exits 2, and with MLflow unreachable it exits 1 before training. There
is no in-memory fallback and no champion state in Redis any more (`recs:model:*` keys are no longer written).

## 4. Pipeline, evaluation and promotion gate

Flow (`recsys/pipeline.py`): read the dataset, build triples, index, fit ALS (`implicitPrefs=true`,
Spark MLlib), collect factors and L2-normalise, precompute Top-N, record drift, run the structural gate, **evaluate and gate in the registry**, run the
optional GBDT and two-tower stages, publish the generation, then **apply** (move each model's `champion` alias to
the published version).

**Evaluation protocol `leave-last-new-item-v1`** (`recsys/evals/holdout.py`):

- For each user with at least two distinct listings, the held-out target is the listing the user
  discovered most recently (latest first interaction). A user whose listings were all first seen at the same
  moment is skipped. Anonymous rows are never held out.
- A **second ALS model** is fitted on training data that, per test user, keeps only events strictly
  before that discovery. The published model is trained on all events; it is not the one scored.
- Each test user's already-seen items are excluded from the ranking. Metrics: Recall, NDCG, MRR,
  coverage at K = 5, 10, 20 (e.g. `ndcg@10`, `coverage@10`), stamped with `eval_protocol`.
- The registry never compares metrics across protocols: if the champion's `eval_protocol` differs from
  the candidate's (`lineage.eval_protocol`), the candidate is promotable as incomparable.
- `recsys/evals/split.py` (`temporal_train_test_split`, global time ratio) is not what the pipeline uses.

**Run outcomes** (`decision` in the returned and logged summary):

| decision | When | Effect |
|---|---|---|
| `skipped` | The interactions were read and the split yields no test events (no usable holdout); a read error fails the run (exit 1) | Nothing registered, gate not consulted, nothing published |
| `promoted` | Structural gate passed and: no champion yet (first run bootstraps), or protocol mismatch, or the registry gate passes | Published as a generation (summary adds `serving`, `previous`), then applied as the registry `champion` (the old one becomes `previous`); optional GBDT and two-tower stages |
| `rejected` | Structural gate fails (`gate: structural`), or the metric gate fails against the same-protocol champion | Candidate recorded as rejected with the reason; the serving generation is untouched, nothing published |

Gate (`modelregistry` evaluate, called from `registry_client.evaluate`; thresholds are per model in modelregistry
`policies.yaml`, not env vars): for `recsys-als` the primary metric `ndcg@10` must improve by at least 0.01 relative
to the champion and, when both runs report it, `coverage@10` must stay at least 0.8 of the champion's. Summary keys:
`model_version`, `dataset`, `decision`, `reason`, `metrics` (absent after a structural rejection), `drift`, `items`,
`users`, `popular`, `gbdt` and `two_tower` when those stages ran, plus `qdrant`/`cache` counts, `serving`, `previous`
(and `two_tower_items`) when published. See ADR-0014.

**`PROMOTION_FORCE` is removed** (RAT-35): nothing promotes or publishes a run that the gate rejects. The first
run with an empty registry bootstraps on its own; with a champion present, the gate decides.

**Structural gate** (`recsys/structural_gate.py`, spec `recsys-generations`) runs on the candidate's
own Top-N lists and factors *before* evaluation and the metric gate. The first failing check rejects:

| Check | Rejects when | Setting (default) |
|---|---|---|
| Factors | any NaN or infinite value in the user or item factors | none, always on |
| User coverage | users with at least one recommendation / dataset users is below | `GATE_MIN_USER_COVERAGE` (0.5) |
| Item coverage | distinct items in any user's top-N / dataset items is below | `GATE_MIN_ITEM_COVERAGE` (0.05) |
| List overlap | mean Jaccard of users' top-N lists (all pairs, or a deterministic sample of 500) is above | `GATE_MAX_LIST_OVERLAP` (0.9) |

A rejection registers the version with the tags `gate.outcome` = `rejected` and `gate.reason`, returns `decision: rejected` with
`gate: structural`, and publishes nothing. Nothing bypasses it. A catalogue no larger
than `TOP_N` gives every user the same list, so it trips the overlap check; lower `TOP_N` or raise
`GATE_MAX_LIST_OVERLAP` for such toy datasets.

**Two-tower gate.** The stage trains on featurestore snapshots and the dataset's pairs and is published with the generation. A
zero vector is refused, and if none is usable the candidate is rejected (nothing published). `recsys-two-tower` keeps the
`coverage@10` guard (0.8 of the champion's) and a trivial `recall@10` floor (0.000001); coverage has no floor. Its primary metric is
`recall@10` (at least 0.005 relative improvement). With fewer than 10 pairs, or no held-out pair on a catalogue item, the stage is
`skipped` and the generation ships without two-tower vectors.

**Generations.** A promoted model is published as one generation (its `model_version`):
1. its Redis keys and Qdrant collections are written (invisible to readers);
2. the Qdrant aliases move to them, then one Lua script sets `recs:v1:previous` to the old `serving`,
   `recs:v1:serving` to the new one and mirrors `recs:v1:model_version` (the switch);
3. every generation that is neither serving nor previous is deleted (keys and collections).
Erased users are left out before step 1, and right before the pointer moves the publish deletes what it wrote for users erased since then.
A crash before step 2 leaves serving as it was. The first publish on a deployment with plain
`item_als_vectors` / `user_als_vectors` collections copies them to `<name>__legacy`, deletes them and
lets the aliases take the names; retention drops `__legacy` after the first switch.

**Candidate attributes**: a publish reads the latest `as_of=<stamp>.parquet` under `ITEM_ATTRIBUTES_V2_DIR` (default `/features/item_attributes/v2`; `ITEM_ATTRIBUTES_V2_PATH` names one file and wins) and writes `seller_id`, `category_id` and `visible` into the item points and the Redis entries. The snapshot is resolved before the dataset is read: a missing or corrupt one is logged as `attributes=missing` and the run exits 2 before Spark and MLflow start, with no store write and the serving pointer untouched; a snapshot older than 24 hours is used with one warning naming its `as_of`. `in_stock` is never written. `python -m recsys backfill-attributes` patches the serving and previous generations in place (Qdrant `set_payload` in batches of 256, Redis entries rewritten with their remaining TTL, legacy keys included): exit 0, 2 with nothing written when the snapshot is missing or corrupt, 1 when Redis or Qdrant fails; no serving generation is exit 0 with no writes.

**Rollback** (registry first): `python -m recsys rollback` checks its preconditions before moving anything
(a previous generation with Redis keys and Qdrant collections, a `previous` registry version with an artifact for every
model both generations carry, and `serving` and the registry in step). It then swaps `champion` and `previous` in the
registry for each carried model (ALS, then GBDT, then two-tower), moves the Qdrant aliases and finally swaps the
`serving` / `previous` pointers. A failure part-way swaps the registry back and re-aligns the aliases. A crash before the
pointer swap leaves serving unchanged and a retry finishes the job. Exit 0 on success; exit 2, changing nothing, on a
refused precondition (no previous generation, keys or collections gone, registry and serving out of step, serving
changed meanwhile); exit 1 when Redis or the registry is unavailable. Running it twice goes forward again. The next
training run compares against the restored champion.

**Migrating the registry**: `python -m recsys migrate-registry` seeds each registered model once from the old Redis
champions (`recs:model:champion`, `recs:model:champion:gbdt`, read with their `recs:model:meta:<version>` JSON) as
version 1 with the stored numeric metrics and `lineage.eval_protocol`, no artifact. A model that already has a version
is left alone (`skipped`), a champion with no or invalid meta is skipped with a warning, two-tower never had a Redis
champion, and the Redis keys and the serving pointer are never touched. Run it once per deployment before the first
training run of this version. Exit 0 with the per-model outcome logged; exit 1 when Redis or the registry is unavailable.

`MODEL_VERSION` overrides the stamp; otherwise `als-<UTC yyyymmddThhmmssZ>`.

**Drift** (`recsys/monitoring/generation.py`, change `add-recsys-drift-monitoring`). Before the structural
gate every run summarises four distributions as quantile sketches (`weight` of the dataset pairs,
`user_items`, `item_users`, and each user's best recommendation score `top_score`), computes PSI against the
champion's stored sketches (the generation it would replace) and records the verdict on the MLflow run: the params
`drift.status` (no_baseline/ok/drifted), `drift.baseline_version`, `drift.<feature>.psi` and `drift.<feature>.level`, and,
for a candidate that reaches the registry gate, the artifact `drift_sketches.json` (the next run's baseline) and the metric
`drift_psi_max`. It also writes the summary's `drift`, a log line
(WARNING when flagged) and, with `DRIFT_METRICS_PATH`, a Prometheus text file. A feature is flagged at
`DRIFT_ALERT_THRESHOLD` (0.25). It is observational: it never changes `decision`. ALS factors are not compared
(they are only defined up to a rotation).

## 5. Configuration

All settings are read in `recsys/config.py` (`_FIELDS`, the single source of truth); `.env.example`
mirrors it. `make check-env` (`tests/test_env_drift.py`) fails if the two drift, in either direction.

| Group | Variables (default) |
|---|---|
| Runtime | `ENV` (local), `LOG_LEVEL` (info) |
| Spark | `SPARK_MASTER` (local[*]), `SPARK_APP_NAME` (recsys-als) |
| Registry | `MLFLOW_TRACKING_URI` (empty; required for training, exit 2 without it) |
| Dataset | `DATASET_DIR` (/features/datasets/als_interactions/v3), `DATASET_PATH` (empty; an explicit file, overrides `DATASET_DIR`), `MAX_DATASET_AGE_MINUTES` (0 = guard off; rejects an older snapshot) |
| Interactions | `MIN_INTERACTIONS_PER_USER` (1), `MIN_INTERACTIONS_PER_ITEM` (1) |
| ALS | `ALS_RANK` (64), `ALS_REG_PARAM` (0.05), `ALS_ALPHA` (40.0), `ALS_MAX_ITER` (15) |
| Outputs | `TOP_N` (50), `QDRANT_URL` (http://localhost:6333), `QDRANT_ITEM_COLLECTION`, `QDRANT_USER_COLLECTION`, `REDIS_HOST` (localhost), `REDIS_PORT` (6379), `REDIS_PASSWORD` (empty), `REDIS_DATABASE` (0), `RECS_CACHE_PREFIX` (recs), `RECS_SCHEMA_VERSION` (v1), `RECS_CACHE_TTL_SECONDS` (172800) |
| Two-Tower | `ENABLE_TWO_TOWER` (false), `QDRANT_TWO_TOWER_COLLECTION` (item_two_tower_vectors), `TWO_TOWER_DIM` (32), `ITEM_FEATURES_DIR` (/features/item_popularity/v2), `ITEM_FEATURES_PATH`, `USER_FEATURES_DIR` (/features/user_activity/v3), `USER_FEATURES_PATH`, `ITEM_ATTRIBUTES_DIR` (/features/item_attributes/v1), `ITEM_ATTRIBUTES_PATH`, `USER_PREFERENCES_DIR` (/features/user_preferences/v2), `USER_PREFERENCES_PATH`, `TWO_TOWER_REQUIRE_ATTRIBUTES` (false), `TWO_TOWER_MAX_CATEGORIES` (64), `TWO_TOWER_EPOCHS` (5), `TWO_TOWER_LR` (0.05), `TWO_TOWER_BATCH_SIZE` (256), `TWO_TOWER_TEMPERATURE` (0.1), `TWO_TOWER_MAX_PAIRS` (200000), `TWO_TOWER_HOLDOUT_FRACTION` (0.1; seeded random share of pairs the gate evaluates on) |
| GBDT ranker | `ENABLE_GBDT` (false), `RANK_DATASET_DIR` (/features/datasets/rank_training/v2), `RANK_DATASET_PATH`, `GBDT_TREES` (40), `GBDT_MAX_DEPTH` (3), `GBDT_LEARNING_RATE` (0.1), `GBDT_MIN_LEAF` (10), `GBDT_HOLDOUT_FRACTION` (0.2), `GBDT_MAX_LIST` (30), `GBDT_MAX_LISTS` (50000), `GBDT_CTR_MIN_IMPRESSIONS` (3), `GBDT_ROWS_PATH` (empty). Features: every `as_of` snapshot under `ITEM_FEATURES_DIR` and `ITEM_ATTRIBUTES_DIR` |
| Candidate attributes | `ITEM_ATTRIBUTES_V2_DIR` (/features/item_attributes/v2), `ITEM_ATTRIBUTES_V2_PATH` (empty; an explicit file, overrides the dir) |
| Nearline | `KAFKA_BROKERS` (localhost:19092), `KAFKA_ANALYTICS_TOPIC` (analytics.events), `NEARLINE_CONSUMER_GROUP` (recsys.nearline), `NEARLINE_START_OFFSET` (latest), `NEARLINE_TTL_SECONDS` (86400), `NEARLINE_IDLE_EXIT_SECONDS` (0 = run until stopped) |
| Erasure | `IDENTITY_EVENTS_TOPIC` (identity.events), `ERASURE_CONSUMER_GROUP` (recsys.erasure), `ERASURE_DLQ_TOPIC` (identity.events.recsys.dlq), `ERASURE_TOMBSTONE_SECRET` (a local value; required when `ENV` is staging or prod, never empty, the same for the batch job, the nearline and the erasure consumer) |
| Drift | `DRIFT_ALERT_THRESHOLD` (0.25), `DRIFT_METRICS_PATH` (empty: no Prometheus file) |
| Gate | `MODEL_VERSION` (empty). Promotion thresholds are not env vars: they live in modelregistry `policies.yaml` |
| Structural gate | `GATE_MIN_USER_COVERAGE` (0.5), `GATE_MIN_ITEM_COVERAGE` (0.05), `GATE_MAX_LIST_OVERLAP` (0.9) |
| Compatibility | `RECS_WRITE_LEGACY_KEYS` (true): also write the unscoped `recs:v1:{user,item,popular}` keys |

Removed with the raw-events ALS path: `WAREHOUSE_PARQUET_PATH`, `INTERACTION_WINDOW_DAYS`,
`EVENT_WEIGHTS_JSON` (the weights and window now live in the featurestore dataset definition), plus
the now-unused `WAREHOUSE_DRIVER`, `BIGQUERY_*` and `RECENCY_HALF_LIFE_DAYS`. `recsys/weights.py`
is still in the tree but only its test imports it.

## 6. Run locally

**Primary (root compose)**, from the workspace root:

```bash
docker compose up -d --build        # stack incl. qdrant, redis, analytics
# build the dataset first (featurestore `dataset` command), then:
docker compose --profile jobs run --rm recsys
```

The job service (`infra/compose/services.yaml`) builds from the monorepo root (`context: .`,
`dockerfile: contexts/ai/recsys/Dockerfile`; `Dockerfile.dockerignore` keeps the context to `contexts/ai/recsys` and
`packages/python/modelregistry`), mounts `featurestore_data` at `/features:ro`, and sets
`QDRANT_URL=http://qdrant:6333`, `REDIS_HOST=redis`, `REDIS_PORT`, `MLFLOW_TRACKING_URI=http://mlflow:5050`,
`ENABLE_GBDT=true` and `ENABLE_TWO_TOWER=true`; it depends on `qdrant`, `redis` and `mlflow`. The dataset and snapshot paths
are the defaults of `config.py`, not repeated in a deployment file. The nearline service uses the same build. The CronJob in `infra/gitops/platform/recsys` sets
the same variables plus `DATASET_DIR`, which its freshness guard reads, `MAX_DATASET_AGE_MINUTES` (1500) and the ALS, `TOP_N` and
cache defaults, has `activeDeadlineSeconds: 3600` and egress to `mlflow:5050`. Run
order: the featurestore builds the dataset, then the job. When the featurestore refuses a run for its row counts it
publishes no snapshot, so this job resolves the last accepted ones; the cluster then builds no dataset either, and the
job trains again on the previous one while it is within `MAX_DATASET_AGE_MINUTES`. Until the job has run and been promoted,
`ai` Recommend answers empty.

**Standalone**

```bash
make sample SAMPLE=./data/datasets/als_interactions/v3      # tiny governed dataset (parquet + manifest)
make run-local SAMPLE=./data/datasets/als_interactions/v3   # needs PySpark, Java, local Qdrant + Redis, and the two settings below
make docker-build && make docker-run   # both build from the monorepo root
# by hand, from the monorepo root: docker build -f contexts/ai/recsys/Dockerfile -t agora-recsys .
```

The sample is only the dataset. A run also needs `MLFLOW_TRACKING_URI` and an `item_attributes@v2` snapshot
(`ITEM_ATTRIBUTES_V2_DIR` or `ITEM_ATTRIBUTES_V2_PATH`); without either it exits 2. `make docker-run` sets neither, so it
exits 2 as written.

## 7. Build, test and lint

| Command | Does |
|---|---|
| `make install` | `.venv` from `uv.lock` (`uv sync --frozen --all-extras --python 3.11`); the other targets use it |
| `make compile` | byte-compile `recsys sample_data tests` |
| `make lint` | `ruff check` + `black --check` (line length 110) |
| `make check-env` | `.env.example` drift gate |
| `make test-host` | the test files of the gate: the PySpark-free ones (config, dataset, weights, recommend, env drift, evals, registry, nearline, ranker, point id, structural gate, generations, erasure compose wiring), plus the registry privacy and dataset contract tests, which fail without Java, the two consumers on a Redpanda container and the erasure tests on real Redis, Qdrant and Redpanda containers, which fail without Docker. The Lua pointer tests need `fakeredis` + `lupa` (in the `dev` extra) and skip without them |
| `make test` | full pytest; Spark-gated tests skip without PySpark and run in the image |
| `make eval` | `python -m recsys.evals` offline evaluation CLI on built-in sample interactions |

The gate (`UNITS=recsys tools/asdlc/ci_local.sh python`, Python 3.10): `uv sync --frozen --all-extras`,
then `make compile`, `make lint`, `make check-env`, `make test-host`, `make eval`. Run those five
locally before pushing.

Runtime image: `python:3.11-slim-bookworm` + `openjdk-17-jre-headless` (PySpark 3.5.1 bundles Spark;
Java is required; the former bitnami/spark base is gone). `pyproject.toml` requires Python >= 3.10.

## 8. Spec and verification

- `FEATURES.yaml` has 193 entries: 2 `automated` (each with a `covered_by` e2e scenario) and 191 `not-testable`.
- Coverage is verified from the workspace root with `make -C e2e features-check` and, for a
  change, `make -C e2e spec-check CHANGE=<id>`.
- Changes go through OpenSpec in the root `openspec/changes/<id>` (this repo has no `openspec/` of its
  own), per the root README's ASDLC.

## 9. Gotchas

- Java must be on `PATH` for PySpark (the image has it).
- `data/` and `*.parquet` are gitignored; generate a sample with `make sample`.
- Collection and key names are a contract with `ai`; change them on both sides.
- The registry champion is applied after the publish step: a crash mid-publish leaves serving and the registry
  untouched (the versions stay promotable). See the apply-failure gap in Known gaps for the opposite case.
- After the pointer switch, a failure while dropping old generations or refreshing TTLs is logged and does not fail the
  run; the next publish drops what is left.
- Nothing is published unless the run is `promoted`. After resetting Qdrant/Redis while the registry
  still names a champion, the next run may be rejected or skipped, and nothing forces a publish (`PROMOTION_FORCE` is removed).

## 10. Known gaps

- **Apply-failure gap**: the champion alias moves only after the generation is published. If `apply` fails (MLflow
  goes away right after the switch) the new generation is serving but the registry champion still names the old
  version; the job logs the models left unmoved, raises and exits 1. The versions stay promotable and the next run
  re-evaluates against the old champion; `rollback` refuses while serving and the registry are out of step.
- A user with fewer than two distinct listings is never a test user; with no test users the run is
  `skipped` and nothing is published, so very small datasets never publish.
- `recsys-erasure` runs only in compose: `infra/gitops/platform/recsys` has the batch CronJob and the nearline Deployment, so on
  the cluster a `UserErased` event deletes nothing here.

## 11. Links

- Root rules: [`../../../AGENTS.md`](../../../AGENTS.md)
- [ADR-0014 Model registry and promotion gate](../../../docs/adr/0014-model-registry-promotion.md),
  [ADR-0011 Model serving](../../../docs/adr/0011-model-serving.md)
- OpenSpec (archived): `../../../openspec/changes/archive/2026-10-10-serve-trained-recs-locally` and
  `../../../openspec/changes/archive/2026-09-20-wire-pipeline-eval-registry`. `add-recsys-offline-eval` is in neither
  `openspec/changes/` nor `openspec/changes/archive/`.

## GBDT ranker (optional, `ENABLE_GBDT=true`)

`recsys/ranker/` trains a LambdaRank gradient-boosted tree model (numpy, no new dependency; the artifact is JSON a
service scores in pure Python) on the governed `rank_training@v2` impressions (featurestore `dataset`). The input
vector is `contract.RANKING_FEATURES`: the seven `item_popularity@v2` features in registry order, then
`item_attributes@v1.price`, from the featurestore snapshot in force at each impression (rows older than every snapshot are
dropped). The `ctr_7d` slot is replaced by a position-debiased CTR over the TRAIN rows (the row's own outcome removed), recorded per row as
`ctr_source` `debiased` or `fallback`; `GBDT_ROWS_PATH` writes every row for audit. The latest `GBDT_HOLDOUT_FRACTION` of
impressions is the holdout: the candidate is evaluated on graded NDCG@10 and gated by the registry against the
`recsys-gbdt` champion (separate from ALS) by the `recsys-gbdt` policy (`min_relative_improvement` 0.005 and a `recall@10` guard of 0.95 of the champion's, in `policies.yaml`). The stage runs after the ALS promotion decision and before the publish; a rejected candidate does
not block the generation. With no dataset or no `item_popularity` snapshot the run exits 2 before Spark starts.

Before the registry policy runs, a candidate whose holdout NDCG@10 is below the fixed-weight baseline
(`0.15 * popularity + 0.10 * ctr`) x 1.01 is registered as rejected (`gate.reason` starts `below fixed-weight baseline`, with
both values) and no artifact is produced; otherwise the policy judges it against the GBDT champion. `pipeline.py` calls the
stage only when `ENABLE_GBDT=true`. There is no online reranker here and `lightgbm` is not a dependency.

A promotable run fits two models: one on the training part of the split, which is scored on the holdout, and one on every row,
which is published. Session source, medium and campaign are not training features. An earlier version compared a variant with
them and could never publish it, because the serving ranker in `ai` accepts exactly `RANKING_FEATURES`, `rank_training@v2` has no
session columns, and each run numbered the campaigns anew. The tracking export of `analytics` still carries the three columns. A
later version needs:

- real sessions with campaigns in that export, and a `rank_training` version that carries the columns;
- a fixed campaign vocabulary, with a value for unknown campaigns, that is stored in the model artifact;
- a request field that carries the campaign to the serving ranker, and a serving ranker that accepts the longer feature list.
