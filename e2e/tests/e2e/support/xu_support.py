from __future__ import annotations

import time
import uuid

from tests.e2e.support import oic_order_support as s
from tests.e2e.support import plp_stack as stack

XU = "/platform.promotion.v1.XuService"
TOPIC = "referral.events"
RELEASED = "platform.referral.v1.ReferralRewardReleased"


def _varint(value: int) -> bytes:
    out = bytearray()
    while value > 0x7F:
        out.append((value & 0x7F) | 0x80)
        value >>= 7
    out.append(value)
    return bytes(out)


def _bytes(number: int, value: bytes) -> bytes:
    return _varint(number << 3 | 2) + _varint(len(value)) + value


def _int(number: int, value: int) -> bytes:
    return _varint(number << 3) + _varint(value)


def publish_reward(reward_id: str, referrer_id: str, amount: int) -> None:
    referee = f"e2e-referee-{uuid.uuid4().hex[:8]}"
    now = _int(1, int(time.time()))
    payload = (
        _bytes(1, reward_id.encode())
        + _bytes(2, referrer_id.encode())
        + _bytes(3, referee.encode())
        + _int(4, amount)
        + _bytes(5, now)
    )
    envelope = (
        _bytes(1, uuid.uuid4().hex.encode()) + _bytes(2, RELEASED.encode()) + _bytes(7, payload)
    )
    stack.produce(TOPIC, key=referee.encode(), value=envelope)


def check_in(w: s.OicWorld, actor: s.Actor) -> dict:
    return s.ok(s.post(w, actor, XU, "CheckIn", {}))


def my_xu(w: s.OicWorld, actor: s.Actor) -> dict:
    return s.ok(s.post(w, actor, XU, "GetMyXu", {}))


def entries(w: s.OicWorld, actor: s.Actor) -> list[dict]:
    body = s.ok(s.post(w, actor, XU, "ListMyXuEntries", {"page": {"pageSize": 50}}))
    return body.get("entries", [])


def number(body: dict, key: str) -> int:
    return int(body.get(key) or 0)


def first_purchase(w: s.OicWorld, buyer: s.Actor) -> None:
    name = f"first-{uuid.uuid4().hex[:8]}"
    seller = s.register(w, name, "seller")
    s.create_listing(w, name, seller, 1, price=50000)
    order_id = s.place_order(w, buyer, name, 1)
    s.put_in_status(w, order_id, buyer, seller, s.COMPLETED)
