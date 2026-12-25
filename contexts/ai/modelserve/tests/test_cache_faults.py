"""Expiry, damaged entries and Redis faults of the embedding cache."""

from __future__ import annotations

import asyncio

from modelserve.cache import EmbeddingCache
from modelserve.config import Settings
from modelserve.model_version import make_embedding_cache_key
from tests.test_cache import FakePipeline, FakeRedis


class RecordingRedis(FakeRedis):
    def __init__(self) -> None:
        super().__init__()
        self.pipelines: list[FakePipeline] = []
        self.reads = 0

    async def mget(self, keys: list[str]) -> list[str | None]:
        self.reads += 1
        return await super().mget(keys)

    def pipeline(self) -> FakePipeline:
        pipe = super().pipeline()
        self.pipelines.append(pipe)
        return pipe


class RefusingPipeline(FakePipeline):
    async def execute(self) -> list[bool]:
        raise ConnectionError("connection refused")


class RefusingRedis(FakeRedis):
    async def mget(self, keys: list[str]) -> list[str | None]:
        raise ConnectionError("connection refused")

    def pipeline(self) -> FakePipeline:
        return RefusingPipeline(self)


def _cache(redis: FakeRedis, **overrides) -> EmbeddingCache:
    settings = Settings(**{"embed_cache_enabled": True, "model_version": "v1", **overrides})
    return EmbeddingCache(settings, redis_client=redis)


def test_each_vector_expires_after_the_configured_time() -> None:
    redis = RecordingRedis()
    asyncio.run(_cache(redis, embed_cache_ttl_seconds=60).set_many(["a", "b"], [[1.0], [2.0]]))
    (pipe,) = redis.pipelines
    assert [(key, ex) for key, _, ex in pipe.ops] == [
        (make_embedding_cache_key("v1", "a"), 60),
        (make_embedding_cache_key("v1", "b"), 60),
    ]


def test_a_damaged_entry_is_a_miss_for_its_own_text_only() -> None:
    async def _run() -> None:
        redis = FakeRedis()
        cache = _cache(redis)
        await cache.set_many(["a", "b", "c"], [[1.0], [2.0], [3.0]])
        redis.store[make_embedding_cache_key("v1", "b")] = "not json"
        assert await cache.get_many(["a", "b", "c"]) == [[1.0], None, [3.0]]

    asyncio.run(_run())


def test_a_refusing_redis_is_a_miss_and_does_not_fail_the_store() -> None:
    async def _run() -> None:
        cache = _cache(RefusingRedis())
        assert await cache.get_many(["a", "b"]) == [None, None]
        await cache.set_many(["a"], [[1.0]])

    asyncio.run(_run())


def test_a_disabled_cache_makes_no_redis_call() -> None:
    async def _run() -> None:
        redis = RecordingRedis()
        cache = _cache(redis, embed_cache_enabled=False)
        await cache.set_many(["a"], [[1.0]])
        assert await cache.get_many(["a"]) == [None]
        assert (redis.reads, redis.pipelines) == (0, [])

    asyncio.run(_run())


def test_no_texts_make_no_redis_call() -> None:
    async def _run() -> None:
        redis = RecordingRedis()
        cache = _cache(redis)
        await cache.set_many([], [])
        assert await cache.get_many([]) == []
        assert (redis.reads, redis.pipelines) == (0, [])

    asyncio.run(_run())


def test_a_vector_of_another_model_version_is_a_miss() -> None:
    async def _run() -> None:
        cache = _cache(FakeRedis())
        await cache.set_many(["a"], [[1.0]])
        assert await cache.get_many(["a"], model_version="v2") == [None]
        assert await cache.get_many(["a"], model_version="v1") == [[1.0]]

    asyncio.run(_run())
