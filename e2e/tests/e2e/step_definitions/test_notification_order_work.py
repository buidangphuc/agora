# ruff: noqa: F811
"""Binds notification/order_work.feature (notification-order-work, q10-order-lifecycle).

Black box through the gateway with real, distinct users: orders are driven through the order service,
and each user's feed is read with ListNotifications. Every "no notification" assertion sits in a
scenario that also asserts the positive notification for the same event, so it cannot pass
vacuously.
"""

from __future__ import annotations

import re

from pytest_bdd import parsers, scenarios, then, when

from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401  (fixture)
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import order_work_support as nw

scenarios("notification/order_work.feature")

_METHOD = {"MOCK_MOMO": "PAYMENT_METHOD_MOCK_MOMO", "COD": "PAYMENT_METHOD_COD"}


def _link(oic, template: str) -> str:
    return template.replace("{order_id}", oic.orders.get("order", ""))


@when(parsers.parse('"{b}" places a {method} order for {qty:d} of "{listing}"'))
def when_place(oic, b, method, qty, listing):
    buyer = oic.actors[b]
    oic.orders["order"] = ol.place(oic, buyer, listing, qty, _METHOD[method])
    oic.data["order:buyer"] = buyer


@when(parsers.parse('"{b}" pays the order'))
def when_pays(oic, b):
    buyer = oic.actors[b]
    tx_id = s.open_payment(oic, buyer, oic.orders["order"])
    s.ok(s.settle_payment(oic, buyer, tx_id))
    s.wait_status(oic, buyer, oic.orders["order"], s.PAID)


@when(parsers.parse('"{seller}" ships the order'))
def when_ships(oic, seller):
    ol.ship(oic, oic.orders["order"], oic.actors[seller])


# ── feeds ────────────────────────────────────────────────────────────────
@then(
    parsers.parse(
        '"{who}" has exactly one "{title}" notification linking to "{link}"',
    )
)
def then_exactly_one(oic, who, title, link):
    actor, url = oic.actors[who], _link(oic, link)
    found = nw.wait_count(oic, actor, title=title, link=url, timeout=nw.APPEAR_S)
    assert found, f'{who} never received "{title}" -> {url}; feed={nw.feed(oic, actor)}'
    found = nw.settle(oic, actor, title=title, link=url)
    assert len(found) == 1, f"{who}: expected exactly one {title!r} for {url}, got {found}"
    oic.data["notification"] = found[0]


@then(parsers.parse('"{who}" has exactly one shipped notice with the parcel code of the order'))
def then_shipped_notice(oic, who):
    actor, order_id = oic.actors[who], oic.orders["order"]
    want = {"code": nw.SHIPPED_BUYER, "order_id": order_id}
    found = nw.wait_count(oic, actor, timeout=nw.APPEAR_S, **want)
    assert found, f"{who} has no shipped notice of {order_id}; feed={nw.feed(oic, actor)}"
    found = nw.settle(oic, actor, **want)
    assert len(found) == 1, f"{who}: expected one shipped notice of {order_id}, got {found}"
    parcel_code = s.get_order(oic, actor, order_id).get("trackingNumber", "")
    assert re.fullmatch(r"CC[0-9]{10}", parcel_code), parcel_code
    assert found[0].get("params", {}).get("trackingCode") == parcel_code, found[0]


@then(parsers.parse('"{who}" has no "{title}" notification linking to "{link}"'))
def then_none_titled_linked(oic, who, title, link):
    url = _link(oic, link)
    found = nw.settle(oic, oic.actors[who], title=title, link=url)
    assert found == [], f"{who} unexpectedly has {title!r} for {url}: {found}"
