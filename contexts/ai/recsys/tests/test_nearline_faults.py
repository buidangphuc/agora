from __future__ import annotations

import time

import fakeredis
import pytest
from redis.exceptions import WatchError

from recsys.nearline.signals import NearlineSignalAggregator, NearlineSignalStore, RawInteraction


class FailingRedis(fakeredis.FakeRedis):
    calls = 0
    fail_at = 0

    def _call(self):
        self.calls += 1
        if self.calls == self.fail_at:
            raise ConnectionError("redis down")

    def execute_command(self, *args, **options):
        self._call()
        return super().execute_command(*args, **options)

    def pipeline(self, *args, **kwargs):
        pipe = super().pipeline(*args, **kwargs)
        pipe.execute = self._counted(pipe.execute)
        pipe.immediate_execute_command = self._counted(pipe.immediate_execute_command)
        return pipe

    def _counted(self, call):
        def counted(*args, **kwargs):
            self._call()
            return call(*args, **kwargs)

        return counted


def dump(client) -> dict:
    read = {"zset": lambda k: client.zrange(k, 0, -1, withscores=True), "hash": client.hgetall}
    return {k: read.get(client.type(k), client.get)(k) for k in client.scan_iter(match="*")}


def _clients():
    server = fakeredis.FakeServer()
    return FailingRedis(server=server, decode_responses=True), fakeredis.FakeRedis(
        server=server, decode_responses=True
    )


EVENT_TYPES = ["impression", "click", "view", "add_to_cart"]


def _events(event_type):
    now = time.time()
    first = RawInteraction("u1", "l-1", "view", "s1", "books", 1, now, "evt-1")
    return first, RawInteraction("u1", "l-2", event_type, "s1", "books", 4, now + 1, "evt-2")


@pytest.mark.parametrize("event_type", EVENT_TYPES)
def test_an_event_cut_by_a_redis_failure_is_applied_once_by_its_redelivery(event_type):
    first, event = _events(event_type)
    healthy, reader = _clients()
    whole = NearlineSignalAggregator(NearlineSignalStore(healthy))
    whole.process_interaction(first)
    before = healthy.calls
    whole.process_interaction(event)
    calls = healthy.calls - before
    want = dump(reader)

    assert calls >= 1
    for fail_at in range(1, calls + 1):
        client, reader = _clients()
        aggregator = NearlineSignalAggregator(NearlineSignalStore(client))
        aggregator.process_interaction(first)
        client.fail_at = client.calls + fail_at
        with pytest.raises(ConnectionError):
            aggregator.process_interaction(event)
        assert aggregator.process_interaction(event) is True, f"failure at call {fail_at} of {calls}"
        assert dump(reader) == want, f"failure at call {fail_at} of {calls}"
        assert aggregator.process_interaction(event) is False
        assert dump(reader) == want


def test_an_event_taken_by_a_parallel_consumer_is_ignored():
    first, event = _events("view")
    client, reader = _clients()
    NearlineSignalAggregator(NearlineSignalStore(client)).process_interaction(first)
    other = NearlineSignalAggregator(NearlineSignalStore(reader))
    after_other = {}

    class OvertakenRedis(fakeredis.FakeRedis):
        def zrevrange(self, *args, **kwargs):
            assert other.process_interaction(event) is True
            after_other.update(dump(reader))
            return super().zrevrange(*args, **kwargs)

    server = client.connection_pool.connection_kwargs["server"]
    overtaken = OvertakenRedis(server=server, decode_responses=True)
    assert NearlineSignalAggregator(NearlineSignalStore(overtaken)).process_interaction(event) is False
    assert after_other
    assert dump(reader) == after_other


class DroppingRedis(fakeredis.FakeRedis):
    drops = 1
    down = False

    def pipeline(self, *args, **kwargs):
        pipe = super().pipeline(*args, **kwargs)
        execute, watch = pipe.execute, pipe.watch

        def dropped(*a, **k):
            if self.drops:
                self.drops -= 1
                raise WatchError("A ConnectionError occurred on while watching one or more keys")
            return execute(*a, **k)

        def refused(*a, **k):
            if self.down and self.drops < DroppingRedis.drops:
                raise ConnectionError("redis down")
            return watch(*a, **k)

        pipe.execute, pipe.watch = dropped, refused
        return pipe


@pytest.mark.parametrize("event_type", EVENT_TYPES)
def test_a_connection_dropped_inside_the_transaction_does_not_lose_the_event(event_type):
    _, event = _events(event_type)
    client = DroppingRedis(server=fakeredis.FakeServer(), decode_responses=True)
    assert NearlineSignalAggregator(NearlineSignalStore(client)).process_interaction(event) is True
    whole = fakeredis.FakeRedis(server=fakeredis.FakeServer(), decode_responses=True)
    NearlineSignalAggregator(NearlineSignalStore(whole)).process_interaction(event)
    assert dump(client) == dump(whole)


def test_a_redis_that_stays_down_after_the_drop_fails_the_event():
    _, event = _events("view")
    client = DroppingRedis(server=fakeredis.FakeServer(), decode_responses=True)
    client.down = True
    with pytest.raises(ConnectionError):
        NearlineSignalAggregator(NearlineSignalStore(client)).process_interaction(event)
