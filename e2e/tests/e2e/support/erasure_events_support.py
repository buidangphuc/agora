"""Black-box helpers for change commerce-user-erasure (initiative trust-legal).

`platform.identity.v1.UserErased` is produced to the real `identity.events` topic as a
hand-encoded `EventEnvelope` (the same encoding `c2_identity_events` uses for SessionRevoked).

Everything else (seeding, reading masked data) goes through the gateway. Names come from the
environment with the compose defaults:

    STACK_NETWORK              docker network of the stack (default agora_default)
    KAFKA_BROKERS              host-side broker (default localhost:9092; the local stack uses 19092)
    PLP_REDPANDA_CONTAINER     redpanda container used for `rpk group describe`
"""

from __future__ import annotations

import time
import uuid

from tests.e2e.support import c2_identity_events as ide
from tests.e2e.support import plp_stack as stack

TOPIC = ide.TOPIC
USER_ERASED_TYPE = "platform.identity.v1.UserErased"
MASK = "Đã xóa"

ORDER_GROUP = "order.erasure"
PAYMENT_GROUP = "payment.erasure"
PROMOTION_GROUP = "promotion.erasure"
REFERRAL_GROUP = "referral.erasure"
ENGAGEMENT_GROUP = "engagement.erasure"
CHAT_GROUP = "chat.erasure"
NOTIFICATION_GROUP = "notification.erasure"

ORDER_DLQ = "identity.events.order.dlq"
PAYMENT_DLQ = "identity.events.payment.dlq"
PROMOTION_DLQ = "identity.events.promotion.dlq"
REFERRAL_DLQ = "identity.events.referral.dlq"
ENGAGEMENT_DLQ = "identity.events.engagement.dlq"
CHAT_DLQ = "identity.events.chat.dlq"
NOTIFICATION_DLQ = "identity.events.notification.dlq"

CONSUME_WAIT_S = 40.0
POLL_S = 0.5


# ── UserErased events ────────────────────────────────────────────────────
def encode_user_erased(user_id: str, event_id: str, roles: tuple[str, ...] = ("buyer",)) -> bytes:
    payload = ide._ld(1, user_id.encode()) if user_id else b""
    for role in roles:
        payload += ide._ld(2, role.encode())
    payload += ide._ld(3, ide._timestamp(time.time()))
    return (
        ide._ld(1, event_id.encode())
        + ide._ld(2, USER_ERASED_TYPE.encode())
        + ide._ld(3, ide._timestamp(time.time()))
        + ide._ld(7, payload)
    )


def new_event_id() -> str:
    return f"e2e-erase-{uuid.uuid4()}"


def publish_user_erased(
    user_id: str, event_id: str | None = None, roles: tuple[str, ...] = ("buyer",)
) -> str:
    """Produce one UserErased envelope to identity.events (key = user id); returns its event id."""
    eid = event_id or new_event_id()
    stack.produce(TOPIC, key=user_id.encode(), value=encode_user_erased(user_id, eid, roles))
    return eid


# ── consumer progress and DLQs ───────────────────────────────────────────
def wait_group_caught_up(group: str, timeout: float = CONSUME_WAIT_S) -> None:
    """The erasure consumer group exists and has no lag (it has handled what was produced)."""
    stack.wait_group_caught_up(group, timeout=timeout)


def topic_exists(topic: str) -> bool:
    out = stack.rpk("topic", "list", check=False).stdout
    return any(line.split()[:1] == [topic] for line in out.splitlines())


def assert_dlq_empty(topic: str, needle: bytes) -> None:
    assert topic_exists(topic), f"DLQ topic {topic} does not exist on the broker"
    found = stack.find_records(topic, needle, timeout_s=6.0, settle_s=1.0)
    assert not found, f"{topic} holds {len(found)} record(s) mentioning {needle!r}"


def wait_for(fn, ok, what: str, timeout: float = CONSUME_WAIT_S):
    """Poll `fn()` until `ok(value)`; returns the value, failing with `what` at the deadline."""
    deadline = time.monotonic() + timeout
    value = fn()
    while not ok(value) and time.monotonic() < deadline:
        time.sleep(POLL_S)
        value = fn()
    assert ok(value), f"{what} (last seen: {value!r})"
    return value
