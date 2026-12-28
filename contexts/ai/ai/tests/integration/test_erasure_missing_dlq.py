from __future__ import annotations

import asyncio
import shutil
import socket
import subprocess
import threading
import uuid
from pathlib import Path

import pytest
import yaml
from aiokafka import AIOKafkaConsumer, AIOKafkaProducer, TopicPartition
from aiokafka.admin import AIOKafkaAdminClient, NewTopic
from aiokafka.errors import KafkaError
from fakeredis import FakeAsyncRedis

from app.modules.messaging.erasure.consumer import ErasureConsumer, build_topic_dlq
from app.modules.messaging.kafka.consumer import build_aiokafka_consumer
from tests.factories import build_test_settings

pytestmark = pytest.mark.skipif(shutil.which("docker") is None, reason="needs Docker")

INFRA = Path(__file__).resolve().parents[5] / "infra" / "compose" / "infra.yaml"
IMAGE = yaml.safe_load(INFRA.read_text())["services"]["redpanda"]["image"]
READY = "Successfully started Redpanda!"
START_SECONDS = 120
POISON = b"\x0a\x05ab"


@pytest.fixture(scope="module")
def brokers():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
    name = f"ai-test-{uuid.uuid4().hex[:12]}"
    subprocess.run(
        [
            *("docker", "run", "-d", "--rm", "--name", name),
            *("-p", f"127.0.0.1:{port}:{port}", IMAGE, "redpanda", "start"),
            *("--smp=1", "--memory=512M", "--overprovisioned", "--node-id=0"),
            *("--check=false", "--set", "redpanda.auto_create_topics_enabled=false"),
            f"--kafka-addr=0.0.0.0:{port}",
            f"--advertise-kafka-addr=127.0.0.1:{port}",
        ],
        check=True,
        capture_output=True,
    )
    try:
        logs = subprocess.Popen(
            ["docker", "logs", "-f", name],
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
        )
        assert logs.stdout is not None
        watchdog = threading.Timer(START_SECONDS, logs.kill)
        watchdog.start()
        started = any(READY in line for line in logs.stdout)
        watchdog.cancel()
        logs.kill()
        logs.wait()
        logs.stdout.close()
        assert started, f"{IMAGE} did not start"
        yield f"127.0.0.1:{port}"
    finally:
        subprocess.run(["docker", "stop", "-t", "2", name], capture_output=True)


async def _create_topic(brokers: str, topic: str) -> None:
    admin = AIOKafkaAdminClient(bootstrap_servers=brokers)
    await admin.start()
    try:
        await admin.create_topics([NewTopic(topic, 1, 1)])
    finally:
        await admin.close()


async def _committed(brokers: str, topic: str, group: str) -> int | None:
    admin = AIOKafkaAdminClient(bootstrap_servers=brokers)
    await admin.start()
    try:
        offsets = await admin.list_consumer_group_offsets(group)
    finally:
        await admin.close()
    found = offsets.get(TopicPartition(topic, 0))
    return found.offset if found else None


async def test_aue34_a_poison_record_without_a_dlq_topic_is_never_committed(brokers):
    settings = build_test_settings()
    topic, group = settings.ERASURE_TOPIC, settings.ERASURE_GROUP

    def consumer() -> ErasureConsumer:
        return ErasureConsumer(
            build_aiokafka_consumer(brokers=brokers, topic=topic, group=group),
            build_topic_dlq(brokers=brokers, topic=settings.ERASURE_DLQ_TOPIC),
            FakeAsyncRedis(decode_responses=True),
            chat_prefix="chat:session",
            quota_prefix="quota",
            rate_limit_prefix="rate-limit",
        )

    await _create_topic(brokers, topic)
    producer = AIOKafkaProducer(bootstrap_servers=brokers)
    await producer.start()
    await producer.send_and_wait(topic, POISON, key=b"poison-key")
    await producer.stop()

    with pytest.raises(KafkaError):
        await asyncio.wait_for(consumer().run(), 120)
    assert await _committed(brokers, topic, group) is None

    await _create_topic(brokers, settings.ERASURE_DLQ_TOPIC)
    replay = asyncio.create_task(consumer().run())
    parked = AIOKafkaConsumer(
        settings.ERASURE_DLQ_TOPIC,
        bootstrap_servers=brokers,
        auto_offset_reset="earliest",
    )
    await parked.start()
    try:
        message = await asyncio.wait_for(parked.getone(), 60)
    finally:
        await parked.stop()
        replay.cancel()
        await asyncio.gather(replay, return_exceptions=True)
    assert (message.key, message.value) == (b"poison-key", POISON)
