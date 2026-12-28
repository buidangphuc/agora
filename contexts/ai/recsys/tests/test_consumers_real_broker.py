from __future__ import annotations

import contextlib
import shutil
import socket
import subprocess
import threading
import time
import uuid
from pathlib import Path

import pytest
import yaml
from confluent_kafka import Consumer, Producer, TopicPartition
from confluent_kafka.admin import AdminClient, NewTopic

from recsys.config import Settings
from recsys.erasure.consumer import ErasureConsumer, make_kafka_producer
from recsys.erasure.consumer import make_kafka_source as erasure_source
from recsys.nearline.consumer import NearlineConsumer
from recsys.nearline.consumer import make_kafka_source as nearline_source
from recsys.nearline.signals import NearlineSignalAggregator, NearlineSignalStore
from tests import test_erasure as erasure
from tests.test_nearline_consent import consent, event
from tests.test_nearline_faults import FailingRedis

pytestmark = pytest.mark.skipif(shutil.which("docker") is None, reason="needs Docker")

INFRA = Path(__file__).resolve().parents[4] / "infra" / "compose" / "infra.yaml"
IMAGE = yaml.safe_load(INFRA.read_text())["services"]["redpanda"]["image"]
START_SECONDS = 120
IDLE_SECONDS = 30
NOTHING_COMMITTED = -1001


@pytest.fixture(scope="module")
def brokers():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
    name = f"recsys-test-{uuid.uuid4().hex[:12]}"
    command = ["docker", "run", "-d", "--rm", "--name", name, "-p", f"127.0.0.1:{port}:{port}", IMAGE]
    command += ["redpanda", "start", "--smp=1", "--memory=512M", "--overprovisioned", "--node-id=0"]
    command += ["--check=false", "--set", "redpanda.auto_create_topics_enabled=false"]
    command += [f"--kafka-addr=0.0.0.0:{port}", f"--advertise-kafka-addr=127.0.0.1:{port}"]
    subprocess.run(command, check=True, capture_output=True)
    try:
        logs = subprocess.Popen(
            ["docker", "logs", "-f", name], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True
        )
        watchdog = threading.Timer(START_SECONDS, logs.kill)
        watchdog.start()
        started = any("Successfully started Redpanda!" in line for line in logs.stdout)
        watchdog.cancel()
        logs.kill()
        logs.wait()
        logs.stdout.close()
        assert started, f"{IMAGE} did not start"
        yield f"127.0.0.1:{port}"
    finally:
        subprocess.run(["docker", "stop", "-t", "2", name], check=False, capture_output=True)


def _create_topics(brokers, *topics):
    admin = AdminClient({"bootstrap.servers": brokers})
    for future in admin.create_topics([NewTopic(t, 1, 1) for t in topics]).values():
        future.result(30)


def _produce(brokers, topic, *records):
    producer = Producer({"bootstrap.servers": brokers})
    for key, value in records:
        producer.produce(topic, key=key, value=value)
    assert producer.flush(30) == 0


def _committed(brokers, group, topic):
    with contextlib.closing(Consumer({"bootstrap.servers": brokers, "group.id": group})) as consumer:
        return consumer.committed([TopicPartition(topic, 0)], timeout=30)[0].offset


def test_a_restarted_erasure_consumer_replays_only_the_unhandled_records(brokers):
    settings = Settings(kafka_brokers=brokers)
    topic, group = settings.identity_events_topic, settings.erasure_consumer_group
    first, second = "user-first", "user-second"
    _create_topics(brokers, topic, settings.erasure_dlq_topic)
    _produce(
        brokers,
        topic,
        (b"poison-key", erasure.GARBAGE),
        (b"k1", erasure.user_erased(first)),
        (b"k2", erasure.user_erased(second)),
    )

    class DownForSecond(erasure.Redis):
        def scan_iter(self, match="*", count=None):
            if self.fail and second in match:
                raise ConnectionError("redis down")
            return super().scan_iter(match, count)

        def _check(self):
            pass

    redis = DownForSecond(erasure.user_keys(first) + erasure.user_keys(second), fail=True)

    def consumer():
        return ErasureConsumer(
            erasure_source(settings),
            redis,
            erasure.Qdrant({}),
            make_kafka_producer(settings),
            settings,
            idle_exit_seconds=IDLE_SECONDS,
        )

    with pytest.raises(ConnectionError):
        consumer().run()
    assert sorted(redis.store) == sorted(erasure.user_keys(second))
    assert _committed(brokers, group, topic) == 2

    redis.fail = False
    redis.store.update(dict.fromkeys(erasure.user_keys(first), "later"))
    restarted = consumer()
    stats = restarted.run(should_stop=lambda: restarted.stats.erased == 1)
    assert (stats.erased, stats.poison) == (1, 0)
    assert sorted(redis.store) == sorted(erasure.user_keys(first))
    assert _committed(brokers, group, topic) == 3

    reader = Consumer({"bootstrap.servers": brokers, "group.id": "dlq", "auto.offset.reset": "earliest"})
    with contextlib.closing(reader):
        reader.subscribe([settings.erasure_dlq_topic])
        parked = reader.poll(IDLE_SECONDS)
        _, end = reader.get_watermark_offsets(TopicPartition(settings.erasure_dlq_topic, 0), timeout=30)
    assert parked is not None and parked.error() is None
    assert (parked.key(), parked.value()) == (b"poison-key", erasure.GARBAGE)
    assert [name for name, reason in parked.headers() if reason] == ["dlq-error"]
    assert end == 1


def test_a_restarted_nearline_consumer_applies_the_records_the_crash_left(brokers):
    settings = Settings(kafka_brokers=brokers, nearline_start_offset="earliest")
    topic, group = settings.kafka_analytics_topic, settings.nearline_consumer_group
    now = int(time.time())
    _create_topics(brokers, topic)

    def view(n):
        return b"k", event("u1", f"l-{n}", consent_bytes=consent(True), at=now + n, event_id=f"evt-{n}")

    client = FailingRedis(decode_responses=True)
    store = NearlineSignalStore(client)

    def consumer():
        aggregator = NearlineSignalAggregator(store)
        return NearlineConsumer(nearline_source(settings), aggregator, idle_exit_seconds=IDLE_SECONDS)

    def run_until_handled(count):
        running = consumer()
        return running.run(should_stop=lambda: running.stats.applied + running.stats.ignored == count)

    probe = FailingRedis(decode_responses=True)
    NearlineConsumer(None, NearlineSignalAggregator(NearlineSignalStore(probe))).handle(view(1)[1])
    client.fail_at = probe.calls + 1

    _produce(brokers, topic, view(1), view(2))
    with pytest.raises(ConnectionError):
        consumer().run()
    assert store.get_recent_items("u1") == ["l-1"]
    assert _committed(brokers, group, topic) == NOTHING_COMMITTED

    replayed = run_until_handled(2)
    assert (replayed.applied, replayed.ignored) == (1, 1)
    assert store.get_recent_items("u1") == ["l-2", "l-1"]
    assert store.get_category_affinities("u1") == {"books": 2.0}
    assert _committed(brokers, group, topic) == 2

    _produce(brokers, topic, view(3))
    later = run_until_handled(1)
    assert (later.applied, later.ignored) == (1, 0)
    assert store.get_recent_items("u1") == ["l-3", "l-2", "l-1"]
    assert _committed(brokers, group, topic) == 3
