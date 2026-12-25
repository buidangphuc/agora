import asyncio

import pytest

from app.modules.messaging.kafka.consumer import build_aiokafka_consumer, supervise


async def test_supervisor_rebuilds_a_crashed_consumer_until_cancelled() -> None:
    built = 0

    class Boom:
        async def run(self) -> None:
            nonlocal built
            built += 1
            if built < 3:
                raise ConnectionError("broker gone")
            await asyncio.Event().wait()

    task = asyncio.create_task(
        supervise(lambda: Boom(), restart_delay_seconds=0)  # type: ignore[arg-type,return-value]
    )
    for _ in range(50):
        if built >= 3:
            break
        await asyncio.sleep(0)
    task.cancel()
    await asyncio.gather(task, return_exceptions=True)
    assert built == 3 and task.cancelled()


async def test_aiokafka_source_commits_only_by_hand() -> None:
    pytest.importorskip("aiokafka")
    source = build_aiokafka_consumer(brokers="redpanda:9092", topic="t", group="g")
    consumer = source._consumer  # type: ignore[attr-defined]
    assert consumer._enable_auto_commit is False
    assert consumer._group_id == "g"
