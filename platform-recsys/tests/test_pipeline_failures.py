"""A refused or failed run is reported as such and keeps the serving generation alive (RAT-48..RAT-52)."""

from __future__ import annotations

import pytest

pytest.importorskip("pyspark")

from recsys import registry_client  # noqa: E402
from recsys.config import ConfigError, Settings  # noqa: E402
from recsys.pipeline import evaluate_generation, run  # noqa: E402
from recsys.publish import publish_generation  # noqa: E402
from tests.dataset_fixture import write_dataset  # noqa: E402
from tests.fakes import FakeQdrantClient, FakeRedis  # noqa: E402
from tests.pipeline_fixture import (  # noqa: E402
    ALS,
    als_rows,
    outcome,
    registered_models,
    requires_spark,
    run_main,
    seed_weak,
    settings,
)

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


class _QdrantPruneFailing(FakeQdrantClient):
    def delete_collection(self, collection_name):
        raise ConnectionError("qdrant went away")


class _RedisCleanupFailing(FakeRedis):
    def delete(self, *keys):
        raise ConnectionError("redis went away")

    def expire(self, key, seconds):
        raise ConnectionError("redis went away")


class _RedisPointerReadFailing(FakeRedis):
    def get(self, key):
        if self.evals and self.store.get("recs:v1:serving") == "g3":
            raise ConnectionError("redis went away")
        return super().get(key)


@requires_spark
@pytest.mark.parametrize(
    ("redis_cls", "qdrant_cls"),
    [
        (FakeRedis, _QdrantPruneFailing),
        (_RedisCleanupFailing, FakeQdrantClient),
        (_RedisPointerReadFailing, FakeQdrantClient),
    ],
)
def test_a_cleanup_failure_after_the_switch_does_not_reject_the_generation(
    tmp_path, reg, caplog, redis_cls, qdrant_cls
):
    # RAT-51
    write_dataset(tmp_path, als_rows())
    old = seed_weak(reg, ALS)[ALS]
    r, q = _serving_redis(redis_cls), qdrant_cls()
    for name in ("item_als_vectors__g0", "user_als_vectors__g0"):
        q.collections[name] = {}
    r.set("recs:v1:gen:g0:popular", "[]", ex=5)

    summary = run(settings(tmp_path, "g3", reg), redis_client=r, qdrant_client=q)

    assert summary["decision"] == "promoted"
    assert summary["serving"] == "g3" and summary["previous"] == "g2"
    assert r.store["recs:v1:serving"] == "g3"
    champion = reg.aliases(ALS)["champion"]
    assert champion != old and outcome(reg, ALS, champion) == "promoted"
    assert "is serving but" in caplog.text


def test_a_failed_prune_still_refreshes_the_kept_generations():
    # RAT-51
    cfg = Settings(write_legacy_keys=False, als_rank=2)
    r, q = _serving_redis(), _QdrantPruneFailing()
    q.collections["item_als_vectors__g0"] = {}

    published = publish_generation(
        cfg,
        "g3",
        {"u1": [("l1", 1.0)]},
        {},
        [("l1", 1.0)],
        item_rows=[("l1", [1.0, 0.0])],
        user_rows=[("u1", [1.0, 0.0])],
        redis_client=r,
        qdrant_client=q,
        attributes={},
    )

    assert published["serving"] == "g3" and published["dropped_collections"] == []
    assert r.ttl("recs:v1:gen:g2:popular") == cfg.cache_ttl_seconds
