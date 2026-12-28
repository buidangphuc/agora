from __future__ import annotations

import asyncio
import shutil
import socket
import subprocess
import threading
import uuid
from contextlib import AsyncExitStack
from pathlib import Path

import pytest
import yaml
from aiokafka import AIOKafkaConsumer, AIOKafkaProducer, TopicPartition
from aiokafka.admin import AIOKafkaAdminClient, NewTopic
from fakeredis import FakeAsyncRedis
from redis.exceptions import ConnectionError as RedisConnectionError

from app.bootstrap.addons.erasure import ErasureAddon
from app.bootstrap.resources import ApplicationResources
from tests.factories import build_test_settings
from tests.unit.modules.erasure.test_erasure_consumer import user_erased

pytestmark = pytest.mark.skipif(shutil.which("docker") is None, reason="needs Docker")

INFRA = Path(__file__).resolve().parents[5] / "infra" / "compose" / "infra.yaml"
IMAGE = yaml.safe_load(INFRA.read_text())["services"]["redpanda"]["image"]
START_SECONDS = 120
WAIT_SECONDS = 60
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
        started = any("Successfully started Redpanda!" in line for line in logs.stdout)
        watchdog.cancel()
        logs.kill()
        logs.wait()
        logs.stdout.close()
        assert started, f"{IMAGE} did not start"
        yield f"127.0.0.1:{port}"
    finally:
        subprocess.run(["docker", "stop", "-t", "2", name], capture_output=True)


class RedisDownFor(FakeAsyncRedis):
    refused = ""

    def scan_iter(self, match=None, **kwargs):
        if self.refused in match:
            self.reached.set()
            raise RedisConnectionError("redis down")
        return super().scan_iter(match=match, **kwargs)


async def _committed(admin: AIOKafkaAdminClient, group: str, topic: str) -> int:
    offsets = await admin.list_consumer_group_offsets(group)
    return offsets[TopicPartition(topic, 0)].offset


async def test_a_restarted_erasure_consumer_replays_only_the_unhandled_records(brokers):
    settings = build_test_settings(KAFKA_BROKERS=brokers)
    topic, group = settings.ERASURE_TOPIC, settings.ERASURE_GROUP
    redis = RedisDownFor(decode_responses=True)
    resources = ApplicationResources()
    resources.redis = redis  # type: ignore[assignment]

    async def run_until_redis_refuses(user: str) -> None:
        redis.refused, redis.reached = user, asyncio.Event()
        async with AsyncExitStack() as stack:
            await ErasureAddon().open(resources, settings, stack)
            await asyncio.wait_for(redis.reached.wait(), WAIT_SECONDS)

    admin = AIOKafkaAdminClient(bootstrap_servers=brokers)
    await admin.start()
    await admin.create_topics(
        [NewTopic(topic, 1, 1), NewTopic(settings.ERASURE_DLQ_TOPIC, 1, 1)]
    )
    producer = AIOKafkaProducer(bootstrap_servers=brokers)
    await producer.start()
    await producer.send_and_wait(topic, POISON, key=b"poison-key")
    for user in ("user-a", "user-b", "user-c"):
        await producer.send_and_wait(topic, user_erased(user), key=user.encode())
        await redis.set(f"chat:session:{user}:s1", "history")
    await producer.stop()

    await run_until_redis_refuses("user-b")
    assert await _committed(admin, group, topic) == 2
    assert sorted(await redis.keys()) == [
        "chat:session:user-b:s1",
        "chat:session:user-c:s1",
    ]

    await redis.set("chat:session:user-a:later", "history")
    await run_until_redis_refuses("user-c")
    assert await _committed(admin, group, topic) == 3
    assert sorted(await redis.keys()) == [
        "chat:session:user-a:later",
        "chat:session:user-c:s1",
    ]
    await admin.close()

    dlq = TopicPartition(settings.ERASURE_DLQ_TOPIC, 0)
    reader = AIOKafkaConsumer(bootstrap_servers=brokers, auto_offset_reset="earliest")
    await reader.start()
    try:
        reader.assign([dlq])
        parked = await asyncio.wait_for(reader.getone(), WAIT_SECONDS)
        end = (await reader.end_offsets([dlq]))[dlq]
    finally:
        await reader.stop()
    assert (parked.key, parked.value) == (b"poison-key", POISON)
    assert parked.headers == (("x-error-type", b"UndecodableEventError"),)
    assert end == 1
