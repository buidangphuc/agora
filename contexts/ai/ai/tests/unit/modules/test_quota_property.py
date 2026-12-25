import random
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta

import pytest
from fakeredis import aioredis

from app.modules.platform.quota.adapters.memory import MemoryQuotaStore
from app.modules.platform.quota.adapters.redis import RedisQuotaStore
from app.modules.platform.quota.models import QuotaUsageQuery, ReserveQuota
from app.modules.platform.quota.store import QuotaStore

RESET_AT = datetime.now(UTC) + timedelta(hours=1)
STEPS = 40


@dataclass
class Charge:
    cost: int
    key: str | None
    state: str = "reserved"


class Model:
    def __init__(self, limit: int) -> None:
        self.limit = limit
        self.charges: dict[str, Charge] = {}

    @property
    def used(self) -> int:
        return sum(c.cost for c in self.charges.values() if c.state != "refunded")

    def reserve(self, reservation_id: str, cost: int, key: str | None) -> str | None:
        for known, charge in self.charges.items():
            if key is not None and charge.key == key and charge.state != "refunded":
                return known
        if self.used + cost > self.limit:
            return None
        self.charges[reservation_id] = Charge(cost, key)
        return reservation_id

    def settle(self, reservation_id: str, state: str) -> str:
        charge = self.charges.get(reservation_id)
        if charge is None:
            return "KeyError"
        if charge.state not in ("reserved", state):
            return "ValueError"
        charge.state = state
        return "ok"


async def _reserve(
    store: QuotaStore, limit: int, reservation_id: str, cost: int, key: str | None
) -> str | None:
    reservation = await store.reserve(
        ReserveQuota("u1", "chat", "w1", limit, cost, RESET_AT, reservation_id, key)
    )
    return reservation and reservation.id


async def _settle(store: QuotaStore, reservation_id: str, state: str) -> str:
    settle = store.finalize if state == "finalized" else store.refund
    try:
        await settle(reservation_id)
    except (KeyError, ValueError) as error:
        return type(error).__name__
    return "ok"


@pytest.mark.parametrize("seed", range(25))
async def test_both_stores_charge_exactly_the_reservations_that_were_not_refunded(
    seed: int,
) -> None:
    rng = random.Random(seed)
    limit = rng.randint(1, 12)
    model = Model(limit)
    stores = [
        MemoryQuotaStore(),
        RedisQuotaStore(aioredis.FakeRedis(decode_responses=True)),
    ]
    history: list[tuple[object, ...]] = [("limit", limit)]
    for step in range(STEPS):
        if rng.random() < 0.5 or not model.charges:
            cost, key = rng.randint(1, 4), rng.choice([None, "k1", "k2"])
            history.append(("reserve", f"r{step}", cost, key))
            expected = model.reserve(f"r{step}", cost, key)
            got = [await _reserve(s, limit, f"r{step}", cost, key) for s in stores]
        else:
            target = rng.choice([*model.charges, "unknown"])
            state = rng.choice(["finalized", "refunded", "refunded"])
            history.append((state, target))
            expected = model.settle(target, state)
            got = [await _settle(s, target, state) for s in stores]
        assert got == [expected, expected], history
        query = QuotaUsageQuery("u1", "chat", "w1", limit, RESET_AT)
        used = [(await s.get_usage(query)).used for s in stores]
        assert used == [model.used, model.used], history
        assert model.used <= limit


@pytest.mark.parametrize("kind", ["memory", "redis"])
async def test_a_retry_after_a_refund_is_charged_again(kind: str) -> None:
    store: QuotaStore = (
        MemoryQuotaStore()
        if kind == "memory"
        else RedisQuotaStore(aioredis.FakeRedis(decode_responses=True))
    )
    await _reserve(store, 5, "first", 3, "request-1")
    await store.refund("first")

    assert await _reserve(store, 5, "retry", 3, "request-1") == "retry"
    assert await _reserve(store, 5, "again", 3, "request-1") == "retry"
    usage = await store.get_usage(QuotaUsageQuery("u1", "chat", "w1", 5, RESET_AT))
    assert usage.used == 3
