from __future__ import annotations

import pytest
from qdrant_client import QdrantClient

from recsys import publish
from recsys.config import ConfigError, load_settings
from recsys.load import redis_cache
from tests import containers
from tests.test_late_events import ERASED_KEY, GONE, HERE, SECRET, user_hmac, wire

VEC = [1.0, 0.0, 0.0, 0.0]


@pytest.fixture(scope="module")
def stores():
    with containers.redis_server() as port, containers.qdrant_server() as url:
        yield port, url


def erase(settings, redis, qdrant):
    log = wire.Log()
    source, producer = wire.Source([wire.Msg(wire.user_erased(GONE))], log), wire.Producer(log)
    consumer = wire.ErasureConsumer(source, redis, qdrant, producer, settings)
    consumer.run(should_stop=lambda: consumer.stats.erased == 1)


def points_of(qdrant, user: str) -> int:
    found = 0
    for collection in qdrant.get_collections().collections:
        points, _ = qdrant.scroll(collection.name, limit=1000, with_payload=True)
        found += sum(p.payload.get("user_key") == user for p in points)
    return found


@pytest.mark.parametrize(
    ("module", "step"),
    [
        (None, "the dataset was read"),
        ("redis_cache", "load_cache"),
        ("qdrant_load", "load_vectors"),
        ("redis_cache", "load_legacy_cache"),
    ],
)
def test_a_user_erased_between_the_read_and_the_switch_is_not_published(monkeypatch, stores, module, step):
    port, url = stores
    settings = load_settings(
        {
            "ALS_RANK": "4",
            "REDIS_HOST": "127.0.0.1",
            "REDIS_PORT": str(port),
            "QDRANT_URL": url,
            "ERASURE_TOMBSTONE_SECRET": SECRET,
        }
    )
    redis, qdrant = redis_cache.connect(settings), QdrantClient(url=url, timeout=30)
    redis.flushdb()
    for collection in qdrant.get_collections().collections:
        qdrant.delete_collection(collection.name)

    if module is None:
        erase(settings, redis, qdrant)
    else:
        target = getattr(publish, module)
        original = getattr(target, step)

        def erased_first(*args, **kwargs):
            erase(settings, redis, qdrant)
            return original(*args, **kwargs)

        monkeypatch.setattr(target, step, erased_first)

    users = [GONE, HERE]
    publish.publish_generation(
        settings,
        "g1",
        {u: [("l1", 0.9)] for u in users},
        {"l1": [("l2", 0.7)]},
        [("l1", 5.0)],
        [("l1", VEC), ("l2", VEC)],
        zip(users, [VEC, VEC], strict=True),
        redis_client=redis,
        qdrant_client=qdrant,
        attributes={},
    )

    assert redis.smembers(ERASED_KEY) == {user_hmac(GONE)}
    assert [k for k in redis.scan_iter(match="*") if GONE in k] == []
    assert points_of(qdrant, GONE) == 0
    assert redis.exists(f"recs:v1:gen:g1:user:{HERE}", f"recs:v1:user:{HERE}") == 2
    assert points_of(qdrant, HERE) == 1
    assert redis.get("recs:v1:serving") == "g1"


def test_a_training_run_needs_the_secret_of_the_consumers():
    env = {"ENV": "prod", "MLFLOW_TRACKING_URI": "http://mlflow:5050"}
    with pytest.raises(ConfigError, match="ERASURE_TOMBSTONE_SECRET"):
        load_settings(env).validate_for_training()
    load_settings({**env, "ERASURE_TOMBSTONE_SECRET": SECRET}).validate_for_training()
