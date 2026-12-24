"""Kafka source, dead-letter port and supervisor of the consumers.

Offsets are committed by hand, per record, so a record that was neither handled nor
parked is redelivered after a restart instead of lost.
"""

import asyncio
from collections.abc import Callable
from dataclasses import dataclass
from typing import Protocol

from loguru import logger


@dataclass(frozen=True, slots=True)
class KafkaRecord:
    topic: str
    partition: int
    offset: int
    key: bytes | None
    value: bytes


class RecordSource(Protocol):
    async def start(self) -> None: ...

    async def stop(self) -> None: ...

    async def getone(self) -> KafkaRecord: ...

    async def commit(self, record: KafkaRecord) -> None: ...


class DeadLetterSink(Protocol):
    async def start(self) -> None: ...

    async def stop(self) -> None: ...

    async def send(self, record: KafkaRecord, *, error_type: str) -> None: ...


class Consumer(Protocol):
    async def run(self) -> None: ...


async def supervise(
    build: Callable[[], Consumer], *, restart_delay_seconds: float = 5.0
) -> None:
    """Rebuild and rerun the consumer after any crash, until cancelled."""
    while True:
        try:
            await build().run()
        except Exception:
            logger.exception("kafka.consumer_crashed")
        await asyncio.sleep(restart_delay_seconds)


class _AIOKafkaSource:
    """``RecordSource`` over aiokafka; manual per-record commits."""

    def __init__(self, *, brokers: str, topic: str, group: str) -> None:
        from aiokafka import AIOKafkaConsumer

        self._consumer = AIOKafkaConsumer(
            topic,
            bootstrap_servers=brokers,
            group_id=group,
            enable_auto_commit=False,
            auto_offset_reset="earliest",
        )

    async def start(self) -> None:
        await self._consumer.start()

    async def stop(self) -> None:
        await self._consumer.stop()

    async def getone(self) -> KafkaRecord:
        message = await self._consumer.getone()
        return KafkaRecord(
            topic=message.topic,
            partition=message.partition,
            offset=message.offset,
            key=message.key,
            value=message.value or b"",
        )

    async def commit(self, record: KafkaRecord) -> None:
        from aiokafka import TopicPartition

        await self._consumer.commit(
            {TopicPartition(record.topic, record.partition): record.offset + 1}
        )


def build_aiokafka_consumer(*, brokers: str, topic: str, group: str) -> RecordSource:
    return _AIOKafkaSource(brokers=brokers, topic=topic, group=group)
