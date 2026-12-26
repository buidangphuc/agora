"""Shared actors of the chat scenarios: a seller with a listing and a buyer, made through the gateway."""

from __future__ import annotations

from pytest_bdd import given, parsers

from tests.e2e.support import erasure_events_support as ev
from tests.e2e.support import oic_order_support as s

GROUPS = {
    "engagement": ev.ENGAGEMENT_GROUP,
    "chat": ev.CHAT_GROUP,
    "notification": ev.NOTIFICATION_GROUP,
}
DLQS = {
    "engagement": ev.ENGAGEMENT_DLQ,
    "chat": ev.CHAT_DLQ,
    "notification": ev.NOTIFICATION_DLQ,
}


def _buyer(oic, name: str) -> s.Actor:
    return oic.actors.get(name) or s.register(oic, name, "buyer")


# ── shared actors ────────────────────────────────────────────────────────
@given(parsers.parse('a seller "{name}" with a listing "{listing}"'))
def given_seller_listing(oic, name: str, listing: str) -> None:
    seller = oic.actors.get(name) or s.register(oic, name, "seller")
    s.create_listing(oic, listing, seller, 200, price=100_000)


@given(parsers.re(r'a buyer "(?P<name>[^"]+)"'))
def given_buyer(oic, name: str) -> None:
    _buyer(oic, name)
