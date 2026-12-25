from __future__ import annotations

import hashlib
import hmac
import logging
import time

import fakeredis
import pytest

from recsys.config import ConfigError, load_settings
from recsys.nearline import __main__ as nearline_main
from tests import containers
from tests import test_erasure as wire
from tests.test_erasure_compose import COMPOSE, _env
from tests.test_nearline_consent import consent, event
from tests.test_nearline_consumer import FakeSource
from tests.test_nearline_consumer import Msg as TrackingMsg

SECRET = "recsys-test-secret"
GONE = "user-7f3a-secret-id"
HERE = "user-9b21"
ERASED_KEY = "recs:erased_users"


def user_hmac(user: str) -> str:
    return hmac.new(SECRET.encode(), user.encode(), hashlib.sha256).hexdigest()


def view(user: str, listing: str, event_id: str) -> TrackingMsg:
    return TrackingMsg(
        event(user, listing, consent_bytes=consent(True), at=int(time.time()), event_id=event_id)
    )


def erase(redis, *users: str):
    messages = [wire.Msg(wire.user_erased(u, f"er-{n}")) for n, u in enumerate(users)]
    log = wire.Log()
    source, producer = wire.Source(messages, log), wire.Producer(log)
    consumer = wire.ErasureConsumer(
        source,
        redis,
        wire.seeded_qdrant(),
        producer,
        load_settings({"ERASURE_TOMBSTONE_SECRET": SECRET}),
        idle_exit_seconds=3,
        clock=wire.Clock(),
    )
    consumer.run()
    assert source.commits == len(users) and producer.sent == []


def run_nearline(monkeypatch, redis, *messages) -> FakeSource:
    source = FakeSource(messages)
    monkeypatch.setenv("ERASURE_TOMBSTONE_SECRET", SECRET)
    monkeypatch.setenv("NEARLINE_IDLE_EXIT_SECONDS", "1")
    monkeypatch.setattr(nearline_main, "make_kafka_source", lambda settings: source)
    monkeypatch.setattr(nearline_main.redis_cache, "connect", lambda settings: redis)
    assert nearline_main.main() == 0
    return source


@pytest.fixture(scope="module")
def redis_port():
    with containers.redis_server() as port:
        yield port


def test_a_late_event_of_an_erased_user_writes_nothing_and_is_committed(monkeypatch, caplog):
    redis = fakeredis.FakeRedis(decode_responses=True)
    erase(redis, GONE)
    before = set(redis.scan_iter(match="*"))
    with caplog.at_level(logging.DEBUG):
        source = run_nearline(monkeypatch, redis, view(GONE, "l-gone", "evt-1"))
    assert set(redis.scan_iter(match="*")) == before
    assert source.commits == 1
    assert "erased_user 1" in caplog.text
    assert GONE not in caplog.text and user_hmac(GONE) not in caplog.text


def test_events_of_other_users_in_the_same_batch_are_applied(monkeypatch):
    redis = fakeredis.FakeRedis(decode_responses=True)
    erase(redis, GONE)
    run_nearline(
        monkeypatch,
        redis,
        view(HERE, "l-1", "evt-1"),
        view(GONE, "l-gone", "evt-2"),
        view(HERE, "l-2", "evt-3"),
    )
    assert set(redis.zrange(f"recs:nearline:user:{HERE}:items", 0, -1)) == {"l-1", "l-2"}
    assert not [k for k in redis.scan_iter(match="*") if GONE in k or "l-gone" in k]


def test_the_erasure_deletes_the_session_state_of_events_without_a_session(monkeypatch):
    redis = fakeredis.FakeRedis(decode_responses=True)
    stamp = {"consent_bytes": consent(True), "at": int(time.time()), "session": ""}
    messages = [TrackingMsg(event(u, "l-1", event_id=f"evt-{u}", **stamp)) for u in (GONE, HERE, f"{GONE}-2")]
    run_nearline(monkeypatch, redis, *messages)
    kept = [k for k in redis.scan_iter(match="*") if not k.startswith(f"recs:nearline:user:{GONE}:")]
    kept.remove(f"recs:nearline:session:{GONE}:items")
    erase(redis, GONE)
    assert set(redis.scan_iter(match="*")) == {*kept, ERASED_KEY}


def test_an_erased_user_is_remembered_once_by_keyed_hash_without_expiry():
    redis = fakeredis.FakeRedis(decode_responses=True)
    erase(redis, GONE, GONE)
    erase(redis, GONE)
    assert redis.smembers(ERASED_KEY) == {user_hmac(GONE)}
    assert redis.ttl(ERASED_KEY) == -1


def test_the_user_is_remembered_before_the_keys_are_deleted():
    class ScanFails(fakeredis.FakeRedis):
        def scan_iter(self, *args, **kwargs):
            raise ConnectionError("redis down")

    server = fakeredis.FakeServer()
    with pytest.raises(ConnectionError):
        erase(ScanFails(server=server, decode_responses=True), GONE)
    reader = fakeredis.FakeRedis(server=server, decode_responses=True)
    assert reader.smembers(ERASED_KEY) == {user_hmac(GONE)}


def test_an_erasure_during_the_write_of_an_event_wins_on_a_real_redis(monkeypatch, redis_port):
    import redis as redis_lib  # noqa: PLC0415

    plain = redis_lib.Redis(host="127.0.0.1", port=redis_port, decode_responses=True)
    plain.flushdb()

    class ErasedMeanwhile(redis_lib.Redis):
        overtaken = 0

        def zrevrange(self, *args, **kwargs):
            if not self.overtaken:
                self.overtaken += 1
                erase(plain, GONE)
            return super().zrevrange(*args, **kwargs)

    racing = ErasedMeanwhile(host="127.0.0.1", port=redis_port, decode_responses=True)
    run_nearline(monkeypatch, racing, view(GONE, "l-1", "evt-1"))
    assert racing.overtaken == 1
    assert set(plain.scan_iter(match="*")) == {ERASED_KEY}


@pytest.mark.parametrize("env", ["local", "staging", "prod"])
def test_the_secret_is_never_empty_and_never_the_local_value_in_a_strict_env(env):
    for value in ("", "  "):
        with pytest.raises(ConfigError, match="ERASURE_TOMBSTONE_SECRET"):
            load_settings({"ENV": env, "ERASURE_TOMBSTONE_SECRET": value}).validate_for_erasure()
    load_settings({"ENV": env, "ERASURE_TOMBSTONE_SECRET": SECRET}).validate_for_erasure()
    unset = load_settings({"ENV": env})
    if env == "local":
        unset.validate_for_erasure()
    else:
        with pytest.raises(ConfigError, match="ERASURE_TOMBSTONE_SECRET"):
            unset.validate_for_erasure()


def test_compose_gives_the_consumers_and_the_job_the_same_secret():
    import yaml  # noqa: PLC0415

    services = yaml.safe_load(COMPOSE.read_text())["services"]
    secrets = {
        _env(services[name]).get("ERASURE_TOMBSTONE_SECRET")
        for name in ("recsys-nearline", "recsys-erasure", "recsys")
    }
    assert len(secrets) == 1 and secrets != {None}
