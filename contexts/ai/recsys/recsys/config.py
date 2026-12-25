"""Env-driven configuration with an `.env.example` drift gate.

Mirrors the reflection-style config used across the platform (analytics'
`internal/config` struct tags, ai's pydantic Settings): every setting
declares its env var name and default in ONE place — the ``_FIELDS`` table —
which is the single source of truth for BOTH loading the environment AND the
`.env.example` drift test (``env_names()`` vs the file's keys, both directions).

Pure stdlib (dataclasses) so it loads and unit-tests without PySpark, Qdrant, or
Redis on the host.
"""

from __future__ import annotations

import os
from collections.abc import Callable
from dataclasses import dataclass, fields
from typing import Any


class ConfigError(ValueError):
    """A run cannot start because a required input is missing (the job exits 2)."""


def _as_bool(v: str) -> bool:
    return v.strip().lower() in ("1", "true", "yes", "on")


def _as_int(v: str) -> int:
    return int(v.strip())


def _as_float(v: str) -> float:
    return float(v.strip())


def _as_str(v: str) -> str:
    return v


LOCAL_TOMBSTONE_SECRET = "local-dev-erasure-tombstone-secret"

# (attr, env, default_str, caster). default_str is the exact literal that must
# appear in .env.example, so the drift gate compares like-for-like.
_FIELDS: list[tuple[str, str, str, Callable[[str], Any]]] = [
    # ── Runtime ──────────────────────────────────────────────────────────────
    ("env", "ENV", "local", _as_str),
    ("log_level", "LOG_LEVEL", "info", _as_str),
    # ── Spark ────────────────────────────────────────────────────────────────
    # Local dev / CI runs in-process local mode; a real cluster overrides this.
    ("spark_master", "SPARK_MASTER", "local[*]", _as_str),
    ("spark_app_name", "SPARK_APP_NAME", "recsys-als", _as_str),
    # ── Governed training dataset (written by featurestore) ─────────
    # The ALS job reads ONLY this: DATASET_PATH (an explicit file) wins over the
    # latest as_of=*.parquet snapshot under DATASET_DIR. Never raw tracking events.
    ("dataset_dir", "DATASET_DIR", "/features/datasets/als_interactions/v3", _as_str),
    ("dataset_path", "DATASET_PATH", "", _as_str),
    # ── Interactions ─────────────────────────────────────────────────────────
    ("min_interactions_per_user", "MIN_INTERACTIONS_PER_USER", "1", _as_int),
    ("min_interactions_per_item", "MIN_INTERACTIONS_PER_ITEM", "1", _as_int),
    # ── ALS hyperparameters (Spark MLlib) ────────────────────────────────────
    ("als_rank", "ALS_RANK", "64", _as_int),
    ("als_reg_param", "ALS_REG_PARAM", "0.05", _as_float),
    ("als_alpha", "ALS_ALPHA", "40.0", _as_float),
    ("als_max_iter", "ALS_MAX_ITER", "15", _as_int),
    # ── Outputs ──────────────────────────────────────────────────────────────
    ("top_n", "TOP_N", "50", _as_int),
    # Qdrant (:6333 — the instance ai targets via RECS_QDRANT_URL).
    ("qdrant_url", "QDRANT_URL", "http://localhost:6333", _as_str),
    # Item-vector collection: MUST equal the consumer's RECS_QDRANT_COLLECTION
    # default (serve-recommendations-teamai) so producer and reader agree.
    ("qdrant_item_collection", "QDRANT_ITEM_COLLECTION", "item_als_vectors", _as_str),
    ("qdrant_user_collection", "QDRANT_USER_COLLECTION", "user_als_vectors", _as_str),
    # Redis (:6379) precomputed cache.
    ("redis_host", "REDIS_HOST", "localhost", _as_str),
    ("redis_port", "REDIS_PORT", "6379", _as_int),
    ("redis_password", "REDIS_PASSWORD", "", _as_str),
    ("redis_db", "REDIS_DATABASE", "0", _as_int),
    # Cache key schema — MUST match the consumer's RECS_CACHE_PREFIX +
    # schema version so keys line up: `recs:v1:user:{id}` etc.
    ("cache_prefix", "RECS_CACHE_PREFIX", "recs", _as_str),
    ("cache_schema_version", "RECS_SCHEMA_VERSION", "v1", _as_str),
    # TTL a bit longer than the batch cadence (nightly) so a missed run degrades
    # gracefully rather than emptying the cache. Default 48h.
    ("cache_ttl_seconds", "RECS_CACHE_TTL_SECONDS", "172800", _as_int),
    # ── Two-Tower candidate retrieval stage (optional) ───────────────────────
    ("enable_two_tower", "ENABLE_TWO_TOWER", "false", _as_bool),
    ("qdrant_two_tower_collection", "QDRANT_TWO_TOWER_COLLECTION", "item_two_tower_vectors", _as_str),
    ("two_tower_dim", "TWO_TOWER_DIM", "32", _as_int),
    # Governed feature snapshots written by featurestore (`materialize`): the stage trains
    # on these only. *_PATH (an explicit file) wins over the latest as_of=*.parquet under *_DIR.
    ("item_features_dir", "ITEM_FEATURES_DIR", "/features/item_popularity/v2", _as_str),
    ("item_features_path", "ITEM_FEATURES_PATH", "", _as_str),
    ("user_features_dir", "USER_FEATURES_DIR", "/features/user_activity/v3", _as_str),
    ("user_features_path", "USER_FEATURES_PATH", "", _as_str),
    # Attribute snapshots (item_attributes@v1: category, price; user_preferences@v2: preferred categories).
    # Optional: without an item snapshot the towers read category/price/preferences as 0, unless
    # TWO_TOWER_REQUIRE_ATTRIBUTES makes a missing item_attributes snapshot a configuration error (exit 2).
    ("item_attributes_dir", "ITEM_ATTRIBUTES_DIR", "/features/item_attributes/v1", _as_str),
    ("item_attributes_path", "ITEM_ATTRIBUTES_PATH", "", _as_str),
    ("item_attributes_v2_dir", "ITEM_ATTRIBUTES_V2_DIR", "/features/item_attributes/v2", _as_str),
    ("item_attributes_v2_path", "ITEM_ATTRIBUTES_V2_PATH", "", _as_str),
    ("user_preferences_dir", "USER_PREFERENCES_DIR", "/features/user_preferences/v2", _as_str),
    ("user_preferences_path", "USER_PREFERENCES_PATH", "", _as_str),
    ("two_tower_require_attributes", "TWO_TOWER_REQUIRE_ATTRIBUTES", "false", _as_bool),
    # The category vocabulary is built from the item_attributes snapshot (most frequent first), capped here.
    ("two_tower_max_categories", "TWO_TOWER_MAX_CATEGORIES", "64", _as_int),
    # In-batch softmax training on the dataset's pairs (sampled to TWO_TOWER_MAX_PAIRS).
    ("two_tower_epochs", "TWO_TOWER_EPOCHS", "5", _as_int),
    ("two_tower_lr", "TWO_TOWER_LR", "0.05", _as_float),
    ("two_tower_batch_size", "TWO_TOWER_BATCH_SIZE", "256", _as_int),
    ("two_tower_temperature", "TWO_TOWER_TEMPERATURE", "0.1", _as_float),
    ("two_tower_max_pairs", "TWO_TOWER_MAX_PAIRS", "200000", _as_int),
    # ── GBDT ranker trainer (optional; change recsys-gbdt-trainer) ───────────
    # Trains a LambdaRank GBDT on the governed rank_training@v2 impressions and, when the gate promotes it,
    # publishes it as recs:v1:gen:<generation>:ranker. Features come from the featurestore snapshots under
    # ITEM_FEATURES_DIR (item_popularity@v2, every as_of kept) and ITEM_ATTRIBUTES_DIR (item_attributes@v1).
    ("enable_gbdt", "ENABLE_GBDT", "false", _as_bool),
    ("rank_dataset_dir", "RANK_DATASET_DIR", "/features/datasets/rank_training/v2", _as_str),
    ("rank_dataset_path", "RANK_DATASET_PATH", "", _as_str),
    ("gbdt_trees", "GBDT_TREES", "40", _as_int),
    ("gbdt_max_depth", "GBDT_MAX_DEPTH", "3", _as_int),
    ("gbdt_learning_rate", "GBDT_LEARNING_RATE", "0.1", _as_float),
    ("gbdt_min_leaf", "GBDT_MIN_LEAF", "10", _as_int),
    # The latest share of impressions (by time) is the holdout the gate evaluates on.
    ("gbdt_holdout_fraction", "GBDT_HOLDOUT_FRACTION", "0.2", _as_float),
    # Bounds on the training set: items per impression (lowest positions) and impressions (latest).
    ("gbdt_max_list", "GBDT_MAX_LIST", "30", _as_int),
    ("gbdt_max_lists", "GBDT_MAX_LISTS", "50000", _as_int),
    # An item needs this many other train impressions for the debiased CTR (else the snapshot's ctr_7d).
    ("gbdt_ctr_min_impressions", "GBDT_CTR_MIN_IMPRESSIONS", "3", _as_int),
    # Optional Parquet file with every training row (features, label, ctr_source) for audit.
    ("gbdt_rows_path", "GBDT_ROWS_PATH", "", _as_str),
    # ── Nearline signal consumer (python -m recsys.nearline) ─────────────────
    # A long-running consumer of analytics.events that keeps the recs:nearline:* keys fresh.
    ("kafka_brokers", "KAFKA_BROKERS", "localhost:19092", _as_str),
    ("kafka_analytics_topic", "KAFKA_ANALYTICS_TOPIC", "analytics.events", _as_str),
    ("nearline_consumer_group", "NEARLINE_CONSUMER_GROUP", "recsys.nearline", _as_str),
    # Where a group with no committed offset starts: "latest" (production) or "earliest".
    ("nearline_start_offset", "NEARLINE_START_OFFSET", "latest", _as_str),
    # Lifetime of every nearline key and the age past which an event is ignored (24 h window).
    ("nearline_ttl_seconds", "NEARLINE_TTL_SECONDS", "86400", _as_int),
    # 0 = run until stopped. >0 = exit 0 after this many seconds without a message (drain mode, e2e).
    ("nearline_idle_exit_seconds", "NEARLINE_IDLE_EXIT_SECONDS", "0", _as_int),
    # ── Erasure consumer (python -m recsys.erasure) ──────────────────────────
    ("identity_events_topic", "IDENTITY_EVENTS_TOPIC", "identity.events", _as_str),
    ("erasure_consumer_group", "ERASURE_CONSUMER_GROUP", "recsys.erasure", _as_str),
    ("erasure_dlq_topic", "ERASURE_DLQ_TOPIC", "identity.events.recsys.dlq", _as_str),
    ("erasure_tombstone_secret", "ERASURE_TOMBSTONE_SECRET", LOCAL_TOMBSTONE_SECRET, _as_str),
    # ── Drift monitoring (against the generation being replaced; observational) ──
    ("drift_alert_threshold", "DRIFT_ALERT_THRESHOLD", "0.25", _as_float),
    # Optional Prometheus text file (node-exporter textfile collector) for each run's drift report.
    ("drift_metrics_path", "DRIFT_METRICS_PATH", "", _as_str),
    # ── Model registry (MLflow; modelregistry decides promotion) ──────────
    # Required for training (validate_for_training); empty is a configuration error (exit 2).
    ("mlflow_tracking_uri", "MLFLOW_TRACKING_URI", "", _as_str),
    # Reject a dataset snapshot older than this many minutes; 0 = guard off.
    ("max_dataset_age_minutes", "MAX_DATASET_AGE_MINUTES", "0", _as_int),
    # The latest share of the Two-Tower pairs is the holdout its gate evaluates on.
    ("two_tower_holdout_fraction", "TWO_TOWER_HOLDOUT_FRACTION", "0.1", _as_float),
    # ── Structural gate (before the metric gate; recsys-generations) ─────────
    # Reject a degenerate candidate: too few users with a list, too little of the catalogue
    # in any list, lists that are nearly identical across users. NaN/inf factors always reject.
    ("gate_min_user_coverage", "GATE_MIN_USER_COVERAGE", "0.5", _as_float),
    ("gate_min_item_coverage", "GATE_MIN_ITEM_COVERAGE", "0.05", _as_float),
    ("gate_max_list_overlap", "GATE_MAX_LIST_OVERLAP", "0.9", _as_float),
    # Compatibility shim for one release: also write the unscoped recs:v1:{user,item,popular}
    # keys so a reverted ai keeps serving the latest generation. Follow-up removes it.
    ("write_legacy_keys", "RECS_WRITE_LEGACY_KEYS", "true", _as_bool),
    # Provenance stamped on every artifact; empty ⇒ derive from the run clock.
    ("model_version", "MODEL_VERSION", "", _as_str),
]


@dataclass
class Settings:
    env: str = "local"
    log_level: str = "info"
    spark_master: str = "local[*]"
    spark_app_name: str = "recsys-als"
    dataset_dir: str = "/features/datasets/als_interactions/v3"
    dataset_path: str = ""
    min_interactions_per_user: int = 1
    min_interactions_per_item: int = 1
    als_rank: int = 64
    als_reg_param: float = 0.05
    als_alpha: float = 40.0
    als_max_iter: int = 15
    top_n: int = 50
    qdrant_url: str = "http://localhost:6333"
    qdrant_item_collection: str = "item_als_vectors"
    qdrant_user_collection: str = "user_als_vectors"
    enable_two_tower: bool = False
    qdrant_two_tower_collection: str = "item_two_tower_vectors"
    two_tower_dim: int = 32
    item_features_dir: str = "/features/item_popularity/v2"
    item_features_path: str = ""
    user_features_dir: str = "/features/user_activity/v3"
    user_features_path: str = ""
    item_attributes_dir: str = "/features/item_attributes/v1"
    item_attributes_path: str = ""
    item_attributes_v2_dir: str = "/features/item_attributes/v2"
    item_attributes_v2_path: str = ""
    user_preferences_dir: str = "/features/user_preferences/v2"
    user_preferences_path: str = ""
    two_tower_require_attributes: bool = False
    two_tower_max_categories: int = 64
    two_tower_epochs: int = 5
    two_tower_lr: float = 0.05
    two_tower_batch_size: int = 256
    two_tower_temperature: float = 0.1
    two_tower_max_pairs: int = 200000
    enable_gbdt: bool = False
    rank_dataset_dir: str = "/features/datasets/rank_training/v2"
    rank_dataset_path: str = ""
    gbdt_trees: int = 40
    gbdt_max_depth: int = 3
    gbdt_learning_rate: float = 0.1
    gbdt_min_leaf: int = 10
    gbdt_holdout_fraction: float = 0.2
    gbdt_max_list: int = 30
    gbdt_max_lists: int = 50000
    gbdt_ctr_min_impressions: int = 3
    gbdt_rows_path: str = ""
    kafka_brokers: str = "localhost:19092"
    kafka_analytics_topic: str = "analytics.events"
    nearline_consumer_group: str = "recsys.nearline"
    nearline_start_offset: str = "latest"
    nearline_ttl_seconds: int = 86400
    nearline_idle_exit_seconds: int = 0
    identity_events_topic: str = "identity.events"
    erasure_consumer_group: str = "recsys.erasure"
    erasure_dlq_topic: str = "identity.events.recsys.dlq"
    erasure_tombstone_secret: str = LOCAL_TOMBSTONE_SECRET
    drift_alert_threshold: float = 0.25
    drift_metrics_path: str = ""
    redis_host: str = "localhost"
    redis_port: int = 6379
    redis_password: str = ""
    redis_db: int = 0
    cache_prefix: str = "recs"
    cache_schema_version: str = "v1"
    cache_ttl_seconds: int = 172800
    mlflow_tracking_uri: str = ""
    max_dataset_age_minutes: int = 0
    two_tower_holdout_fraction: float = 0.1
    gate_min_user_coverage: float = 0.5
    gate_min_item_coverage: float = 0.05
    gate_max_list_overlap: float = 0.9
    write_legacy_keys: bool = True
    model_version: str = ""

    # ── Derived helpers ──────────────────────────────────────────────────────
    @property
    def is_prod(self) -> bool:
        return self.env.strip().lower() in ("prod", "production")

    def user_cache_key(self, user_key: str) -> str:
        return f"{self.cache_prefix}:{self.cache_schema_version}:user:{user_key}"

    def item_cache_key(self, listing_id: str) -> str:
        return f"{self.cache_prefix}:{self.cache_schema_version}:item:{listing_id}"

    @property
    def popular_cache_key(self) -> str:
        return f"{self.cache_prefix}:{self.cache_schema_version}:popular"

    @property
    def model_version_cache_key(self) -> str:
        return f"{self.cache_prefix}:{self.cache_schema_version}:model_version"

    # Generation-scoped keys (recsys-generations): everything one model_version published.
    @property
    def _prefix(self) -> str:
        return f"{self.cache_prefix}:{self.cache_schema_version}"

    @property
    def gen_key_prefix(self) -> str:
        return f"{self._prefix}:gen:"

    def gen_user_key(self, gen: str, user_key: str) -> str:
        return f"{self.gen_key_prefix}{gen}:user:{user_key}"

    def gen_item_key(self, gen: str, listing_id: str) -> str:
        return f"{self.gen_key_prefix}{gen}:item:{listing_id}"

    def gen_popular_key(self, gen: str) -> str:
        return f"{self.gen_key_prefix}{gen}:popular"

    def gen_ranker_key(self, gen: str) -> str:
        """The GBDT ranker artifact of a generation (JSON, ``agora-gbdt/1``)."""
        return f"{self.gen_key_prefix}{gen}:ranker"

    @property
    def serving_key(self) -> str:
        return f"{self._prefix}:serving"

    @property
    def previous_key(self) -> str:
        return f"{self._prefix}:previous"

    def validate_for_training(self) -> None:
        """Inputs a training run cannot start without (the job exits 2)."""
        if not self.mlflow_tracking_uri.strip():
            raise ConfigError("MLFLOW_TRACKING_URI is required for training")
        self.validate_for_erasure()

    def validate_for_erasure(self) -> None:
        if not self.erasure_tombstone_secret.strip():
            raise ConfigError("ERASURE_TOMBSTONE_SECRET must not be empty")
        strict = self.env.strip().lower() in ("stage", "staging", "prod", "production")
        if strict and self.erasure_tombstone_secret == LOCAL_TOMBSTONE_SECRET:
            raise ConfigError("ERASURE_TOMBSTONE_SECRET is required when ENV is staging or prod")

    def validate(self) -> None:
        if self.max_dataset_age_minutes < 0:
            raise ValueError(f"MAX_DATASET_AGE_MINUTES must be >= 0: {self.max_dataset_age_minutes}")
        if not 0.0 < self.two_tower_holdout_fraction < 1.0:
            raise ValueError(
                f"TWO_TOWER_HOLDOUT_FRACTION must be within (0, 1): {self.two_tower_holdout_fraction}"
            )
        if self.als_rank <= 0:
            raise ValueError(f"ALS_RANK must be > 0: {self.als_rank}")
        if self.als_max_iter <= 0:
            raise ValueError(f"ALS_MAX_ITER must be > 0: {self.als_max_iter}")
        if self.top_n <= 0:
            raise ValueError(f"TOP_N must be > 0: {self.top_n}")
        if self.nearline_start_offset not in ("latest", "earliest"):
            raise ValueError(
                f"NEARLINE_START_OFFSET must be latest or earliest: {self.nearline_start_offset}"
            )
        if self.two_tower_dim <= 0:
            raise ValueError(f"TWO_TOWER_DIM must be > 0: {self.two_tower_dim}")
        if self.two_tower_epochs < 0:
            raise ValueError(f"TWO_TOWER_EPOCHS must be >= 0: {self.two_tower_epochs}")
        if self.two_tower_batch_size < 2:
            raise ValueError(f"TWO_TOWER_BATCH_SIZE must be >= 2: {self.two_tower_batch_size}")
        if self.two_tower_max_categories <= 0:
            raise ValueError(f"TWO_TOWER_MAX_CATEGORIES must be > 0: {self.two_tower_max_categories}")
        if self.two_tower_temperature <= 0:
            raise ValueError(f"TWO_TOWER_TEMPERATURE must be > 0: {self.two_tower_temperature}")
        if self.gbdt_trees <= 0 or self.gbdt_max_depth <= 0 or self.gbdt_min_leaf <= 0:
            raise ValueError("GBDT_TREES, GBDT_MAX_DEPTH and GBDT_MIN_LEAF must be > 0")
        if self.gbdt_learning_rate <= 0:
            raise ValueError(f"GBDT_LEARNING_RATE must be > 0: {self.gbdt_learning_rate}")
        if not 0.0 < self.gbdt_holdout_fraction < 1.0:
            raise ValueError(f"GBDT_HOLDOUT_FRACTION must be within (0, 1): {self.gbdt_holdout_fraction}")
        if self.gbdt_max_list < 2 or self.gbdt_max_lists < 1 or self.gbdt_ctr_min_impressions < 1:
            raise ValueError("GBDT_MAX_LIST must be >= 2, GBDT_MAX_LISTS and GBDT_CTR_MIN_IMPRESSIONS >= 1")
        if self.drift_alert_threshold < 0:
            raise ValueError(f"DRIFT_ALERT_THRESHOLD must be >= 0: {self.drift_alert_threshold}")
        if self.nearline_ttl_seconds <= 0:
            raise ValueError(f"NEARLINE_TTL_SECONDS must be > 0: {self.nearline_ttl_seconds}")
        for name in ("gate_min_user_coverage", "gate_min_item_coverage", "gate_max_list_overlap"):
            v = getattr(self, name)
            if not 0.0 <= v <= 1.0:
                raise ValueError(f"{name.upper()} must be within [0, 1]: {v}")


def env_names() -> list[str]:
    """Ordered env var names declared by the config — the drift-gate anchor."""
    return [env for (_attr, env, _default, _caster) in _FIELDS]


def _defaults_map() -> dict[str, str]:
    return {env: default for (_attr, env, default, _caster) in _FIELDS}


def load_settings(environ: dict[str, str] | None = None) -> Settings:
    """Read the environment into Settings, applying declared defaults."""
    src = os.environ if environ is None else environ
    kwargs: dict[str, Any] = {}
    for attr, env, default, caster in _FIELDS:
        raw = src.get(env)
        kwargs[attr] = caster(raw if raw is not None else default)
    known = {f.name for f in fields(Settings)}
    kwargs = {k: v for k, v in kwargs.items() if k in known}
    s = Settings(**kwargs)
    s.validate()
    return s
