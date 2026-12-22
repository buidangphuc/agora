"""A refused or failed run is reported as such and keeps the serving generation alive (RAT-48..RAT-52)."""

from __future__ import annotations

import pytest

pytest.importorskip("pyspark")

from recsys import registry_client  # noqa: E402
from recsys.config import ConfigError  # noqa: E402
from recsys.pipeline import evaluate_generation, run  # noqa: E402
from tests.dataset_fixture import write_dataset  # noqa: E402
from tests.fakes import FakeQdrantClient, FakeRedis  # noqa: E402
from tests.pipeline_fixture import (
    als_rows,
    registered_models,
    requires_spark,
    run_main,
    settings,
)  # noqa: E402

GENERATION_KEYS = [
    "recs:v1:gen:g2:popular",
    "recs:v1:gen:g2:user:u1",
    "recs:v1:gen:g1:popular",
]


def _serving_redis(cls=FakeRedis) -> FakeRedis:
    r = cls()
    r.set("recs:v1:serving", "g2")
    r.set("recs:v1:previous", "g1")
    for key in GENERATION_KEYS:
        r.set(key, "[]", ex=5)
    return r


def _ttls(r: FakeRedis) -> set[int]:
    return {r.ttl(key) for key in GENERATION_KEYS}


def test_refused_run_without_a_dataset_refreshes_the_serving_ttl(tmp_path, reg):
    # RAT-48
    r = _serving_redis()
    cfg = settings(tmp_path / "absent", "g3", reg)

    with pytest.raises(ConfigError, match="no governed dataset"):
        run(cfg, redis_client=r, qdrant_client=FakeQdrantClient())

    assert _ttls(r) == {cfg.cache_ttl_seconds}
    assert r.store["recs:v1:serving"] == "g2" and r.store["recs:v1:previous"] == "g1"


def test_run_with_the_registry_down_refreshes_the_serving_ttl(tmp_path, reg, monkeypatch):
    # RAT-48
    def down():
        raise registry_client.RegistryUnavailable("registry unavailable: down")

    write_dataset(tmp_path, als_rows())
    monkeypatch.setattr(registry_client, "preflight", down)
    r = _serving_redis()
    cfg = settings(tmp_path, "g3", reg)

    assert run_main(monkeypatch, cfg, r, FakeQdrantClient()) == 1

    assert _ttls(r) == {cfg.cache_ttl_seconds}


@requires_spark
def test_failed_training_refreshes_the_serving_ttl(tmp_path, reg, monkeypatch):
    # RAT-49
    def boom(*_a, **_k):
        raise RuntimeError("trainer exploded")

    write_dataset(tmp_path, als_rows())
    monkeypatch.setattr("recsys.pipeline.train_als", boom)
    r = _serving_redis()
    cfg = settings(tmp_path, "g3", reg)

    with pytest.raises(RuntimeError, match="trainer exploded"):
        run(cfg, redis_client=r, qdrant_client=FakeQdrantClient())

    assert _ttls(r) == {cfg.cache_ttl_seconds}


def test_a_failed_refresh_does_not_replace_the_run_error(tmp_path, reg):
    class Down(FakeRedis):
        def scan_iter(self, match="*", count=None):
            raise ConnectionError("redis is down")

    with pytest.raises(ConfigError, match="no governed dataset"):
        run(
            settings(tmp_path / "absent", "g3", reg),
            redis_client=_serving_redis(Down),
            qdrant_client=FakeQdrantClient(),
        )


class _UnreadableTimestamps:
    def collect(self):
        raise RuntimeError("cannot resolve last_occurred_at")


def test_a_timestamp_read_error_is_not_an_empty_holdout(tmp_path, reg, monkeypatch):
    # RAT-50
    monkeypatch.setattr("recsys.pipeline.timestamped_interactions", lambda _events: _UnreadableTimestamps())

    with pytest.raises(RuntimeError, match="cannot resolve last_occurred_at"):
        evaluate_generation(object(), settings(tmp_path, "g3", reg))


@requires_spark
def test_a_run_that_cannot_read_its_timestamps_exits_1(tmp_path, reg, monkeypatch):
    # RAT-50
    write_dataset(tmp_path, als_rows())
    monkeypatch.setattr("recsys.pipeline.timestamped_interactions", lambda _events: _UnreadableTimestamps())
    r = _serving_redis()
    cfg = settings(tmp_path, "g3", reg)

    assert run_main(monkeypatch, cfg, r, FakeQdrantClient()) == 1

    assert "recsys-als" not in registered_models(reg)
    assert r.store["recs:v1:serving"] == "g2"
    assert _ttls(r) == {cfg.cache_ttl_seconds}
