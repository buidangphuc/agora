"""Steps for order/shipment_tracking_access.feature (change listing-stock-and-tracking-integrity)."""

from __future__ import annotations

import uuid

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import oic_order_support as s

KEYS = {
    "order id": lambda d: {"orderId": d["order_id"]},
    "shipment id": lambda d: {"shipmentId": d["shipment_id"]},
    "tracking code": lambda d: {"trackingCode": d["tracking_code"]},
}


def _read(oic, actor: s.Actor | None, key: str):
    return s.post(oic, actor, s.ORDER, "GetShipmentTracking", KEYS[key](oic.data))


@given(parsers.parse('"{seller}" ships the order with a tracking code'))
@when(parsers.parse('"{seller}" ships the order with a tracking code'))
def when_ship(oic, seller):
    code = f"SHA{uuid.uuid4().hex[:10]}"
    resp = s.post(
        oic,
        oic.actors[seller],
        s.ORDER,
        "CreateShipment",
        {"orderId": oic.orders["order"], "carrier": "SPX Express", "trackingCode": code},
    )
    shipment = s.ok(resp).get("shipment") or {}
    oic.data.update(
        order_id=oic.orders["order"],
        shipment_id=shipment.get("id", ""),
        tracking_code=code,
        reads=[],
    )
    assert oic.data["shipment_id"], resp.text


@when(parsers.parse('"{actor}" reads the shipment tracking by order id'))
def when_read_by_order(oic, actor):
    oic.data["reads"].append(_read(oic, oic.actors[actor], "order id"))


@when(parsers.parse('"{actor}" reads the shipment tracking by tracking code'))
def when_read_by_code(oic, actor):
    oic.data["reads"].append(_read(oic, oic.actors[actor], "tracking code"))


@when(
    parsers.parse(
        '"{actor}" reads the shipment tracking by order id, by shipment id and by tracking code'
    )
)
def when_read_by_every_key(oic, actor):
    oic.data["reads"] = [
        _read(oic, oic.actors[actor], key) for key in ("order id", "shipment id", "tracking code")
    ]


@when("an anonymous caller reads the shipment tracking by tracking code")
def when_anonymous_read(oic):
    oic.responses["last"] = _read(oic, None, "tracking code")


@then("both reads return the shipment of the order")
def then_both_read(oic):
    reads = oic.data["reads"]
    assert len(reads) == 2, reads
    for resp in reads:
        shipment = s.ok(resp).get("shipment") or {}
        assert shipment.get("trackingCode") == oic.data["tracking_code"], resp.text


@then(parsers.parse('each read fails with "{code}" and carries no shipment data'))
def then_each_denied(oic, code):
    assert len(oic.data["reads"]) == 3
    for resp in oic.data["reads"]:
        assert s.code_of(resp) == code, f"HTTP {resp.status_code}: {resp.text[:300]}"
        body = resp.json() if resp.content else {}
        assert not body.get("shipment"), resp.text
        for leaked in (oic.data["tracking_code"], "SPX Express"):
            assert leaked not in resp.text, resp.text
