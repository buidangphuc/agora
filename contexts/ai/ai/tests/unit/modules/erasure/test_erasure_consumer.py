"""AUE-28..AUE-32: ai erasure consumer over fakeredis and fake Kafka source and DLQ sink.

Contract the implementation must offer:

    app.modules.messaging.erasure.consumer.ErasureConsumer(
        source, dlq, redis, *, chat_prefix, quota_prefix, rate_limit_prefix, sleep=asyncio.sleep)
    await .run(): consumes until the source raises; commits via source.commit(record) only after the
    deletions (or the DLQ send); a Redis error is retried on the same record after sleep(delay) and
    never commits or parks the record meanwhile.
"""

from __future__ import annotations

import json
from collections.abc import AsyncIterator
from dataclasses import dataclass
from pathlib import Path
from typing import Any, cast
from urllib.parse import quote

import pytest
from fakeredis import FakeAsyncRedis
from langchain_core.messages import AIMessageChunk
from loguru import logger
from redis.exceptions import ConnectionError as RedisConnectionError

from app.modules.ai.llm.prompt import PromptProvider
from app.modules.ai.llm.runtime import LLMInstance
from app.modules.ai.llm.session import InMemorySessionStore
from app.modules.business.chat.factory import CHAT_QUOTA_RESOURCE
from app.modules.business.chat.service import LLMChatService
from app.modules.messaging.erasure.consumer import ErasureConsumer
from app.modules.messaging.kafka.consumer import KafkaRecord
from app.modules.platform.quota.factory import (
    build_quota_service,
    build_redis_quota_store,
)
from app.modules.platform.quota.models import QuotaPolicy

USER = "user-7f3a-secret-id"
OTHER = "user-9b21"
CHAT = "chat:session"
QUOTA = "quota"
RATE = "rate-limit"
DLQ_TOPIC = "identity.events.ai.dlq"
PRODUCED = (
    Path(__file__).resolve().parents[6]
    / "identity/identity/internal/identity/testdata/user_erased.golden.json"
)
WINDOW_SECONDS = 86400
MARGIN_SECONDS = 3600
POLICY = QuotaPolicy(
    resource=CHAT_QUOTA_RESOURCE, limit=100, window_seconds=WINDOW_SECONDS
)


def _varint(n: int) -> bytes:
    out = bytearray()
    while True:
        b = n & 0x7F
        n >>= 7
        out.append(b | (0x80 if n else 0))
        if not n:
            return bytes(out)


def _ld(number: int, value: bytes) -> bytes:
    return _varint(number << 3 | 2) + _varint(len(value)) + value


def envelope(type_: str, payload: bytes) -> bytes:
    return _ld(1, b"evt-1") + _ld(2, type_.encode()) + _ld(7, payload)


def user_erased(user_id: str) -> bytes:
    payload = _ld(1, user_id.encode()) if user_id else b""
    return envelope("platform.identity.v1.UserErased", payload)


GARBAGE = b"\x0a\x05ab"
STATUS_CHANGED = envelope(
    "platform.identity.v1.UserStatusChanged", _ld(1, USER.encode())
)


def record(value: bytes, offset: int = 0) -> KafkaRecord:
    return KafkaRecord(
        topic="identity.events", partition=0, offset=offset, key=None, value=value
    )


class _Drained(Exception):
    pass


class Source:
    def __init__(self, values: list[bytes]) -> None:
        self.records = [record(v, i) for i, v in enumerate(values)]
        self.commits: list[int] = []

    async def start(self) -> None: ...

    async def stop(self) -> None: ...

    async def getone(self) -> KafkaRecord:
        if not self.records:
            raise _Drained
        return self.records.pop(0)

    async def commit(self, rec: KafkaRecord) -> None:
        self.commits.append(rec.offset)


class Dlq:
    def __init__(self) -> None:
        self.sent: list[tuple[bytes, str]] = []

    async def start(self) -> None: ...

    async def stop(self) -> None: ...

    async def send(self, rec: KafkaRecord, *, error_type: str) -> None:
        self.sent.append((rec.value, error_type))


class FlakyRedis:
    """fakeredis whose mutating and scanning calls raise while ``failures`` > 0."""

    def __init__(self, failures: int = 0) -> None:
        self.inner = FakeAsyncRedis(decode_responses=True)
        self.failures = failures
        self.failed = 0

    def __getattr__(self, name: str):
        attr = getattr(self.inner, name)
        if name not in {"scan", "scan_iter", "delete", "unlink"}:
            return attr

        def guarded(*args, **kwargs):
            if self.failures > 0:
                self.failures -= 1
                self.failed += 1
                raise RedisConnectionError("redis down")
            return attr(*args, **kwargs)

        return guarded


def chat_key(user: str, session: str) -> str:
    return f"{CHAT}:{quote(user, safe='')}:{quote(session, safe='')}"


class _ReplyLLM:
    async def astream(self, input: Any, **kwargs: Any) -> AsyncIterator[Any]:
        yield AIMessageChunk(content="ok")


@dataclass(frozen=True)
class Seeded:
    keys: frozenset[str]
    reservation: str

    @property
    def erasable(self) -> set[str]:
        return set(self.keys) - {self.reservation}


async def seed_user(redis: FlakyRedis, user: str) -> Seeded:
    before = await all_keys(redis)
    for key in (
        chat_key(user, "s1"),
        chat_key(user, "s2"),
        chat_key(user, "s3"),
        f"{RATE}:user:{user}:29000",
        f"{RATE}:user:{user}",
    ):
        await redis.inner.set(key, "x")
    quota = build_quota_service(build_redis_quota_store(redis.inner, prefix=QUOTA))
    service = LLMChatService(
        cast(LLMInstance, _ReplyLLM()),
        first_token_timeout=1.0,
        quota=quota,
        quota_policy=POLICY,
        sessions=InMemorySessionStore(ttl_seconds=100, max_turns=5, max_chars=1000),
        prompts=PromptProvider(None),
    )
    async for _ in service.stream(
        "hi", session_id="", principal_id=user, request_id="r", deadline_seconds=None
    ):
        pass
    new = await all_keys(redis) - before
    [reservation] = [k for k in new if k.startswith(f"{QUOTA}:r:")]
    return Seeded(frozenset(new), reservation)


async def seed(redis: FlakyRedis, *users: str) -> dict[str, Seeded]:
    return {u: await seed_user(redis, u) for u in users}


async def all_keys(redis: FlakyRedis) -> set[str]:
    return {k async for k in redis.inner.scan_iter(match="*")}


async def no_sleep(_: float) -> None: ...


def build(
    source: Source, dlq: Dlq, redis: FlakyRedis, sleep=no_sleep
) -> ErasureConsumer:
    return ErasureConsumer(
        source,
        dlq,
        redis,
        chat_prefix=CHAT,
        quota_prefix=QUOTA,
        rate_limit_prefix=RATE,
        sleep=sleep,
    )


async def run(consumer: ErasureConsumer) -> None:
    with pytest.raises(_Drained):
        await consumer.run()


async def test_aue_28_chat_quota_rate_limit_keys_removed() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, USER, OTHER)
    source, dlq = Source([user_erased(USER)]), Dlq()

    await run(build(source, dlq, redis))

    keys = await all_keys(redis)
    assert keys == set(seeded[OTHER].keys) | {seeded[USER].reservation}
    assert source.commits == [0]
    assert dlq.sent == []


async def test_aue_28_redelivery_and_missing_keys_are_noops() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, OTHER)
    source, dlq = Source([user_erased(USER), user_erased(USER)]), Dlq()

    await run(build(source, dlq, redis))

    assert await all_keys(redis) == set(seeded[OTHER].keys)
    assert source.commits == [0, 1]
    assert dlq.sent == []


async def test_aue_28_other_envelope_types_are_skipped_and_committed() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, USER)
    source, dlq = Source([STATUS_CHANGED]), Dlq()

    await run(build(source, dlq, redis))

    assert await all_keys(redis) == set(seeded[USER].keys)
    assert source.commits == [0]
    assert dlq.sent == []


async def test_aue_29_prefix_sharing_id_is_not_matched() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, "abc", "abcd")

    await run(build(Source([user_erased("abc")]), Dlq(), redis))

    assert await all_keys(redis) == set(seeded["abcd"].keys) | {
        seeded["abc"].reservation
    }


async def test_aue_29_glob_characters_in_id_match_literally() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, "a*c", "abc", "a?c", "a[b]c")

    await run(build(Source([user_erased("a*c")]), Dlq(), redis))

    expected = (
        set(seeded["abc"].keys)
        | set(seeded["a?c"].keys)
        | set(seeded["a[b]c"].keys)
        | {seeded["a*c"].reservation}
    )
    assert await all_keys(redis) == expected


async def test_aue_29_id_with_colon_does_not_hit_other_chat_principal() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, "a:b", "a")

    await run(build(Source([user_erased("a")]), Dlq(), redis))

    assert await all_keys(redis) == set(seeded["a:b"].keys) | {seeded["a"].reservation}


async def test_aue_30_redis_failure_retries_without_commit() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, USER, OTHER)
    redis.failures = 2
    source, dlq = Source([user_erased(USER)]), Dlq()
    commits_seen_during_retry: list[list[int]] = []

    async def sleep(_: float) -> None:
        commits_seen_during_retry.append(list(source.commits))

    await run(build(source, dlq, redis, sleep=sleep))

    assert redis.failed == 2
    assert commits_seen_during_retry
    assert all(c == [] for c in commits_seen_during_retry)
    assert await all_keys(redis) == set(seeded[OTHER].keys) | {seeded[USER].reservation}
    assert source.commits == [0]
    assert dlq.sent == []


async def test_aue_30_persistent_redis_failure_never_commits_or_parks() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, USER)
    redis.failures = 10_000
    source, dlq = Source([user_erased(USER)]), Dlq()
    sleeps = 0

    class _Stop(Exception):
        pass

    async def sleep(_: float) -> None:
        nonlocal sleeps
        sleeps += 1
        if sleeps == 5:
            raise _Stop

    with pytest.raises(_Stop):
        await build(source, dlq, redis, sleep=sleep).run()

    assert source.commits == []
    assert dlq.sent == []
    assert set(seeded[USER].keys) <= await all_keys(redis)


async def test_aue_31_poison_records_go_to_dlq_and_offsets_advance() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, USER, OTHER)
    values = [GARBAGE, user_erased("")]
    source, dlq = Source(values), Dlq()

    await run(build(source, dlq, redis))

    assert [v for v, _ in dlq.sent] == values
    assert all(error_type for _, error_type in dlq.sent)
    assert source.commits == [0, 1]
    assert await all_keys(redis) == set(seeded[USER].keys) | set(seeded[OTHER].keys)


async def test_aue_32_erasure_logs_carry_no_raw_id() -> None:
    redis = FlakyRedis()
    await seed(redis, USER)
    redis.failures = 1
    lines: list[str] = []
    sink = logger.add(
        lambda m: lines.append(str(m)), level="DEBUG", format="{message} {extra}"
    )
    try:
        await run(
            build(Source([user_erased(USER), GARBAGE, user_erased("")]), Dlq(), redis)
        )
    finally:
        logger.remove(sink)

    assert lines
    assert not [line for line in lines if USER in line or quote(USER, safe="") in line]


def _counter_and_idempotency(keys: frozenset[str] | set[str], user: str) -> set[str]:
    return {
        k
        for k in keys
        if k.startswith((f"{QUOTA}:c:user:{user}:", f"{QUOTA}:i:user:{user}:"))
    }


async def test_aue_33_real_quota_writer_keys_are_removed() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, USER, OTHER)
    written = _counter_and_idempotency(seeded[USER].keys, USER)
    assert len(written) == 2
    assert not any(k.startswith(f"{QUOTA}:c:{USER}:") for k in seeded[USER].keys)

    await run(build(Source([user_erased(USER)]), Dlq(), redis))

    keys = await all_keys(redis)
    assert not written & keys
    assert _counter_and_idempotency(seeded[OTHER].keys, OTHER) <= keys


async def test_aue_35_reservation_hash_expires_by_ttl() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, USER)
    reservation = seeded[USER].reservation

    await run(build(Source([user_erased(USER)]), Dlq(), redis))

    assert await redis.inner.exists(reservation) == 1
    ttl = await redis.inner.ttl(reservation)
    assert 0 < ttl <= WINDOW_SECONDS + MARGIN_SECONDS


async def test_aue_36_prefix_sharing_quota_subject_kept() -> None:
    redis = FlakyRedis()
    seeded = await seed(redis, "abc", "abcd")
    kept = _counter_and_idempotency(seeded["abcd"].keys, "abcd")
    assert len(kept) == 2

    await run(build(Source([user_erased("abc")]), Dlq(), redis))

    assert kept <= await all_keys(redis)


async def test_the_erasure_that_identity_produces_removes_the_keys_of_that_user() -> (
    None
):
    golden = json.loads(PRODUCED.read_text())
    payload = golden["payload"]
    body = _ld(1, payload["userId"].encode())
    body += b"".join(_ld(2, role.encode()) for role in payload["roles"])
    body += _ld(3, b"\x08\x01")
    redis = FlakyRedis()
    seeded = await seed(redis, payload["userId"], OTHER)
    source, dlq = Source([envelope(golden["envelope"]["type"], body)]), Dlq()

    await run(build(source, dlq, redis))

    assert await all_keys(redis) == set(seeded[OTHER].keys) | {
        seeded[payload["userId"]].reservation
    }
    assert source.commits == [0]
    assert dlq.sent == []
