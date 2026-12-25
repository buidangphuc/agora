# ruff: noqa: F811
"""Binds notification/order_work.feature (notification-order-work, q10-order-lifecycle).

Black box through the gateway with real, distinct users: orders are driven through the order service,
and each user's feed is read with ListNotifications. Every "no notification" assertion sits in a
scenario that also asserts the positive notification for the same event, so it cannot pass
vacuously.
"""

from __future__ import annotations

import time

from pytest_bdd import parsers, scenarios, then, when

from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401  (fixture)
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import order_work_support as nw

scenarios("notification/order_work.feature")

SHIP_BY_MAX_S = 180.0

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


@when("the ship-by date of the order passes")
def when_ship_by_passes(oic):
    order = s.get_order(oic, oic.data["order:buyer"], oic.orders["order"])
    left = ol.ts(order.get("shipBy")) - time.time()
    assert order.get("shipBy") and left < SHIP_BY_MAX_S, f"ship-by is not short: {order}"
    time.sleep(max(0.0, left))


@when(parsers.parse('"{seller}" ships the order without a tracking code'))
def when_ships_without_code(oic, seller):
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


@then("that notification does not mention a tracking code")
def then_no_tracking_code(oic):
    body = oic.data["notification"].get("body", "")
    assert body and "Mã vận đơn" not in body, oic.data["notification"]


@then(parsers.parse('"{who}" has no "{title}" notification linking to "{link}"'))
def then_none_titled_linked(oic, who, title, link):
    url = _link(oic, link)
    found = nw.settle(oic, oic.actors[who], title=title, link=url)
    assert found == [], f"{who} unexpectedly has {title!r} for {url}: {found}"
