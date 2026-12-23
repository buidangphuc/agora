"""Config defaults, env overrides, validation, and cache-key contract."""

import re
from pathlib import Path

import pytest
import yaml

from recsys import config
from recsys.ranker import contract
from recsys.two_tower import stage

REGISTRY = Path(__file__).resolve().parents[2] / "featurestore/registry"


def test_defaults_load_without_env():
    s = config.load_settings(environ={})
    assert s.dataset_dir == "/features/datasets/als_interactions/v1"
    assert s.dataset_path == ""
    assert s.als_rank == 64
    assert s.top_n == 50
    # Contract literals shared with serve-recommendations-teamai.
    assert s.qdrant_item_collection == "item_als_vectors"
    assert s.cache_prefix == "recs"
    assert s.cache_schema_version == "v1"


def test_env_override():
    s = config.load_settings(environ={"ALS_RANK": "32", "TOP_N": "10", "QDRANT_URL": "http://qdrant:6333"})
    assert s.als_rank == 32
    assert s.top_n == 10
    assert s.qdrant_url == "http://qdrant:6333"


def test_dataset_settings_from_env():
    s = config.load_settings(environ={"DATASET_DIR": "/d", "DATASET_PATH": "/d/as_of=x.parquet"})
    assert (s.dataset_dir, s.dataset_path) == ("/d", "/d/as_of=x.parquet")


def test_raw_event_als_settings_are_gone():
    names = set(config.env_names())
    assert not names & {"WAREHOUSE_PARQUET_PATH", "INTERACTION_WINDOW_DAYS", "EVENT_WEIGHTS_JSON"}


def test_cache_key_shapes_match_consumer_contract():
    s = config.load_settings(environ={})
    assert s.user_cache_key("user-1") == "recs:v1:user:user-1"
    assert s.item_cache_key("listing-a") == "recs:v1:item:listing-a"
    assert s.popular_cache_key == "recs:v1:popular"
    assert s.model_version_cache_key == "recs:v1:model_version"


def test_promotion_settings_are_removed():
    # RAT-35 / task 1.2: the registry decides; no env var can force a promotion.
    names = set(config.env_names())
    assert not {n for n in names if n.startswith("PROMOTION_")}
    s = config.load_settings(environ={"PROMOTION_FORCE": "true"})
    assert not any(a.startswith("promotion_") for a in vars(s))


def test_mlflow_uri_required():
    # RAT-21: unset or empty is a configuration error (the job exits 2 before Spark).
    ok = config.load_settings(environ={"MLFLOW_TRACKING_URI": "http://mlflow:5050"})
    assert ok.mlflow_tracking_uri == "http://mlflow:5050"
    for env in ({}, {"MLFLOW_TRACKING_URI": ""}, {"MLFLOW_TRACKING_URI": "  "}):
        with pytest.raises(config.ConfigError):
            config.load_settings(environ=env).validate_for_training()


def test_max_dataset_age_bounds():
    # RAT-48 (negative), RAT-24 (0 = guard off, the default)
    assert config.load_settings(environ={}).max_dataset_age_minutes == 0
    assert config.load_settings(environ={"MAX_DATASET_AGE_MINUTES": "0"}).max_dataset_age_minutes == 0
    assert config.load_settings(environ={"MAX_DATASET_AGE_MINUTES": "1500"}).max_dataset_age_minutes == 1500
    for bad in ("-5", "abc", "1.5"):
        with pytest.raises(ValueError):
            config.load_settings(environ={"MAX_DATASET_AGE_MINUTES": bad})


def test_holdout_fraction_bounds():
    # RAT-44: strictly inside (0, 1); default 0.1
    assert config.load_settings(environ={}).two_tower_holdout_fraction == 0.1
    assert (
        config.load_settings(environ={"TWO_TOWER_HOLDOUT_FRACTION": "0.25"}).two_tower_holdout_fraction
        == 0.25
    )
    for bad in ("0", "1", "1.5", "-0.1"):
        with pytest.raises(ValueError):
            config.load_settings(environ={"TWO_TOWER_HOLDOUT_FRACTION": bad})


@pytest.mark.parametrize(
    ("env", "value"),
    [
        ("TWO_TOWER_HOLDOUT_FRACTION", "0"),  # RAT-44: ValueError from validate()
        ("TWO_TOWER_HOLDOUT_FRACTION", "1.5"),
        ("MAX_DATASET_AGE_MINUTES", "-5"),  # RAT-48
        ("MAX_DATASET_AGE_MINUTES", "abc"),  # a non-numeric value fails while the environment is read
        ("MLFLOW_TRACKING_URI", ""),  # RAT-21: ConfigError from validate_for_training()
    ],
)
def test_config_errors_exit_2_before_spark(tmp_path, monkeypatch, env, value):
    # follow-up from group A: BOTH the ValueError of validate() and the ConfigError of validate_for_training()
    # end the job with exit 2, and Spark never starts (a started Spark raises a BaseException here)
    from recsys import __main__ as entry
    from tests.dataset_fixture import sample_rows, write_dataset
    from tests.pipeline_fixture import forbid_spark

    write_dataset(tmp_path, sample_rows())  # a valid dataset: only the setting under test is wrong
    monkeypatch.setenv("DATASET_DIR", str(tmp_path))
    monkeypatch.setenv("MLFLOW_TRACKING_URI", f"file:{tmp_path / 'store'}")
    monkeypatch.setenv(env, value)
    forbid_spark(monkeypatch)

    assert entry.main([]) == 2
    assert not (tmp_path / "store").exists()  # nothing was registered


def _default_sources() -> dict[str, tuple[str, int]]:
    """Every setting whose default is a featurestore directory: attr -> (view or dataset, version)."""
    found = {}
    for attr, _env, default, _cast in config._FIELDS:
        match = re.fullmatch(r"/features/(?:datasets/)?(\w+)/v(\d+)", default)
        if match:
            found[attr] = (match[1], int(match[2]))
    return found


def test_default_paths_name_registered_sources_and_users_need_consent():
    registry = yaml.safe_load((REGISTRY / "features.yaml").read_text())
    entries = {(e["name"], e["version"]): e for e in [*registry["views"], *registry["datasets"]]}
    sources = _default_sources()
    assert len(sources) == 7
    for attr, source in sources.items():
        assert source in entries, f"{attr} names {source}, which the registry does not hold"
        if entries[source].get("entity", "user_key") == "user_key":
            sql = (REGISTRY / entries[source]["sql"]).read_text()
            assert "consent_personalization IS TRUE" in sql, f"{attr} reads {source} without the consent rule"


def test_the_two_places_of_each_default_agree():
    assert config.load_settings(environ={}) == config.Settings()


def test_the_stages_record_the_versions_they_read():
    sources = _default_sources()
    assert sources["item_features_dir"] == (stage.ITEM_VIEW, stage.ITEM_VERSION)
    assert sources["user_features_dir"] == (stage.USER_VIEW, stage.USER_VERSION)
    assert sources["item_attributes_dir"] == (stage.ATTRIBUTES_VIEW, stage.ATTRIBUTES_VERSION)
    assert sources["user_preferences_dir"] == (stage.PREFERENCES_VIEW, stage.PREFERENCES_VERSION)
    assert contract.FEATURE_VIEWS == dict([sources["item_features_dir"], sources["item_attributes_dir"]])
