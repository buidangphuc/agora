from __future__ import annotations

import os
import subprocess
import sys
from pathlib import Path

import pytest
import yaml
from confluent_kafka import Consumer, Producer, TopicPartition
from confluent_kafka.admin import AdminClient, NewTopic
from qdrant_client import QdrantClient

from recsys.config import Settings
from recsys.erasure.consumer import ErasureConsumer, make_kafka_producer, make_kafka_source
from recsys.load import qdrant as qdrant_load
from recsys.load import redis_cache
from recsys.publish import publish_generation
from tests import containers
from tests import test_erasure as wire

ROOT = Path(__file__).resolve().parents[4]
VICTIM = "user-7f3a"
NEIGHBOURS = ["user-9b21", "user-7f3a-2", "xuser-7f3a", "user-7f3", "USER-7F3A"]
GLOB_VICTIM = "u*[1]?"
GLOB_NEIGHBOURS = ["u-keep-1", "u*1x", "u*[1]x", "uu*[1]?"]
VEC = [1.0, 0.0, 0.0, 0.0]


@pytest.fixture(scope="module")
def redis_port():
    with containers.redis_server() as port:
        yield port


@pytest.fixture(scope="module")
def qdrant_url():
    with containers.qdrant_server() as url:
        yield url


@pytest.fixture(scope="module")
def brokers():
    with containers.redpanda_without_topic_creation() as address:
        yield address


def test_the_store_images_are_those_of_the_stack():
    services = yaml.safe_load((ROOT / "infra/compose/infra.yaml").read_text())["services"]
    assert services["redis"]["image"] == containers.REDIS_IMAGE
    assert services["qdrant"]["image"] == containers.QDRANT_IMAGE
    assert services["redpanda"]["image"] == containers.REDPANDA_IMAGE


def _users_with_points(qdrant) -> dict[str, list[str]]:
    out = {}
    for collection in qdrant.get_collections().collections:
        points, _ = qdrant.scroll(collection.name, limit=1000, with_payload=True)
        out[collection.name] = sorted(
            p.payload.get("user_key") or p.payload.get("listing_id") for p in points
        )
    return out


@pytest.mark.parametrize(
    ("victim", "neighbours"), [(VICTIM, NEIGHBOURS), (GLOB_VICTIM, GLOB_NEIGHBOURS)], ids=["plain", "glob"]
)
def test_erasing_a_user_leaves_every_other_user_in_the_real_stores(
    redis_port, qdrant_url, victim, neighbours
):
    settings = Settings(
        als_rank=4, top_n=3, redis_host="127.0.0.1", redis_port=redis_port, qdrant_url=qdrant_url
    )
    redis = redis_cache.connect(settings)
    redis.flushdb()
    qdrant = QdrantClient(url=qdrant_url, timeout=30)
    for collection in qdrant.get_collections().collections:
        qdrant.delete_collection(collection.name)

    users = [victim, *neighbours]
    for generation in ("g1", "g2"):
        publish_generation(
            settings,
            generation,
            {u: [("l1", 0.9)] for u in users},
            {"l1": [("l2", 0.7)]},
            [("l1", 5.0)],
            [("l1", VEC), ("l2", VEC)],
            [(u, VEC) for u in users],
            redis_client=redis,
            qdrant_client=qdrant,
            attributes={},
        )
    for user in users:
        redis.set(f"recs:nearline:user:{user}:items", "x")
        redis.set(f"recs:nearline:user:{user}:cats", "x")
    keys_of_victim = set(wire.user_keys(victim))
    keys_before = set(redis.scan_iter(match="*"))
    points_before = _users_with_points(qdrant)
    assert keys_of_victim <= keys_before
    for generation in ("g1", "g2"):
        collection = qdrant_load.generation_collection(settings.qdrant_user_collection, generation)
        assert points_before[collection] == sorted(users)

    log = wire.Log()
    source, producer = wire.Source([wire.Msg(wire.user_erased(victim))], log), wire.Producer(log)
    consumer = ErasureConsumer(source, redis, qdrant, producer, settings)
    consumer.run(should_stop=lambda: consumer.stats.erased == 1)

    assert set(redis.scan_iter(match="*")) == keys_before - keys_of_victim | {"recs:erased_users"}
    assert _users_with_points(qdrant) == {
        name: [owner for owner in owners if owner != victim] for name, owners in points_before.items()
    }
    assert source.commits == 1 and producer.sent == []


def _create_topic(brokers: str, topic: str) -> None:
    admin = AdminClient({"bootstrap.servers": brokers})
    for future in admin.create_topics([NewTopic(topic, 1, 1)]).values():
        future.result(30)


def _committed(brokers: str, settings: Settings) -> int:
    consumer = Consumer({"bootstrap.servers": brokers, "group.id": settings.erasure_consumer_group})
    try:
        (partition,) = consumer.committed([TopicPartition(settings.identity_events_topic, 0)], timeout=30)
        return partition.offset
    finally:
        consumer.close()


def test_aue34_a_poison_record_without_a_dlq_topic_stops_the_process_and_is_replayed(
    brokers, redis_port, qdrant_url
):
    settings = Settings(kafka_brokers=brokers)
    _create_topic(brokers, settings.identity_events_topic)
    producer = Producer({"bootstrap.servers": brokers})
    producer.produce(settings.identity_events_topic, value=wire.GARBAGE, key=b"poison-key")
    assert producer.flush(30) == 0

    stopped = subprocess.run(
        [sys.executable, "-m", "recsys.erasure"],
        env={
            **os.environ,
            "KAFKA_BROKERS": brokers,
            "REDIS_HOST": "127.0.0.1",
            "REDIS_PORT": str(redis_port),
            "QDRANT_URL": qdrant_url,
        },
        capture_output=True,
        text=True,
        timeout=120,
        check=False,
    )
    assert stopped.returncode == 1, stopped.stderr[-2000:]
    assert settings.erasure_dlq_topic in stopped.stderr
    assert _committed(brokers, settings) < 0

    _create_topic(brokers, settings.erasure_dlq_topic)
    consumer = ErasureConsumer(
        make_kafka_source(settings), None, None, make_kafka_producer(settings), settings, idle_exit_seconds=60
    )
    consumer.run(should_stop=lambda: consumer.stats.poison == 1)
    assert _committed(brokers, settings) == 1

    parked = Consumer(
        {"bootstrap.servers": brokers, "group.id": "dlq-reader", "auto.offset.reset": "earliest"}
    )
    parked.subscribe([settings.erasure_dlq_topic])
    message = parked.poll(60)
    parked.close()
    assert message is not None and message.error() is None
    assert (message.key(), message.value()) == (b"poison-key", wire.GARBAGE)
