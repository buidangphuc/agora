# ruff: noqa: F811
"""Binds order/order_receipt_completion.feature (order-receipt-completion, q10-order-lifecycle).

Black box through the gateway with real, distinct users; the completion and return facts are read
off ``order.events``. Reuses the oic actor/listing steps, the plp payment helpers and the prm
return helpers; the timers come from compose/order-inventory.override.yaml (auto-complete 12s,
return window 20s, return auto-approve 30s, ship-by 60s, sweep 2s).
"""

from __future__ import annotations

import time

from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401  (fixture)
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r

scenarios("order/order_receipt_completion.feature")

_SLOT = {"order": "order", "control order": "control", "paid order": "paid"}
_RET = {"return": "return", "control return": "control"}
_SLOTS = r"(?P<slot>order|control order|paid order)"
_METHOD = {"MOCK_MOMO": "PAYMENT_METHOD_MOCK_MOMO", "COD": "PAYMENT_METHOD_COD"}
_RST = {
    "PENDING": r.PENDING,
    "APPROVED": r.APPROVED,
    "REJECTED": r.REJECTED,
    "REFUNDED": r.REFUNDED,
}


def any_step(pattern):
    """Register one function as a Given, When and Then step (the feature may use And)."""

    def deco(fn):
        for kind in (given, when, then):
            kind(pattern, stacklevel=2)(fn)
        return fn

    return deco


# ── helpers ──────────────────────────────────────────────────────────────
def _oid(w, slot):
    return w.orders[_SLOT.get(slot, slot)]


def _buyer(w, slot):
    return w.data[f"{_SLOT.get(slot, slot)}:buyer"]


def _seller(w, slot):
    return w.data[f"{_SLOT.get(slot, slot)}:seller"]


def _order(w, slot="order") -> dict:
    return s.get_order(w, _buyer(w, slot), _oid(w, slot))


def _rid(w, which="return"):
    return w.data[f"ret:{_RET[which]}"]


def _register(w, slot, order_id, buyer, seller):
    key = _SLOT.get(slot, slot)
    w.orders[key] = order_id
    w.data[f"{key}:buyer"] = buyer
    w.data[f"{key}:seller"] = seller


def _place_cod(w, buyer, listing):
    return ol.place(w, buyer, listing, 1, "PAYMENT_METHOD_COD")


def _ship(w, slot, order_id, seller):
    ol.ship(w, order_id, seller)
    w.data[f"{_SLOT.get(slot, slot)}:shipped_t"] = time.time()


# ── catalogue and orders ─────────────────────────────────────────────────
@given(parsers.parse('a seller "{name}" with a listing "{listing}" priced {price:d}'))
def given_seller_priced(oic, name, listing, price):
    seller = oic.actors.get(name) or s.register(oic, name, "seller")
    s.create_listing(oic, listing, seller, 50, price=price)


@any_step(
    parsers.re(
        r'"(?P<b>\w+)" has (?P<which>a|a second|a third) '
        r'(?P<kind>shipped order paid online|shipped order|paid online order) for "(?P<l>\w+)"'
    )
)
def has_order(oic, b, which, kind, l):  # noqa: E741
    slot = {"a": "order", "a second": "control", "a third": "paid"}[which]
    buyer = oic.actors[b]
    seller = oic.listings[l]["seller"]
    if kind == "shipped order":
        order_id = _place_cod(oic, buyer, l)
        _register(oic, slot, order_id, buyer, seller)
        _ship(oic, slot, order_id, seller)
        return
    order_id, _tx = p.place_and_pay(oic, buyer, l)
    _register(oic, slot, order_id, buyer, seller)
    if kind == "shipped order paid online":
        _ship(oic, slot, order_id, seller)


@any_step(parsers.parse('"{b}" places a {method} order for {qty:d} of "{listing}"'))
def places_order(oic, b, method, qty, listing):
    buyer = oic.actors[b]
    order_id = ol.place(oic, buyer, listing, qty, _METHOD[method])
    _register(oic, "order", order_id, buyer, oic.listings[listing]["seller"])


@any_step(parsers.parse('"{b}" pays the order'))
def pays_order(oic, b):
    buyer = oic.actors[b]
    tx_id = s.open_payment(oic, buyer, oic.orders["order"])
    s.ok(s.settle_payment(oic, buyer, tx_id))
    s.wait_status(oic, buyer, oic.orders["order"], s.PAID)


# ── confirm receipt ──────────────────────────────────────────────────────
@any_step(parsers.re(rf'"(?P<a>\w+)" confirms receipt of the {_SLOTS}'))
def confirms(oic, a, slot):
    oic.responses["last"] = s.post(
        oic, oic.actors[a], s.ORDER, "ConfirmReceipt", {"id": _oid(oic, slot)}
    )


# ── order reads ──────────────────────────────────────────────────────────
@then(
    "the order reads Completed with completed_at set, no auto_complete_at and the configured "
    "return window"
)
def order_completed_window(oic):
    o = _order(oic)
    assert o.get("status") == s.COMPLETED, o
    assert o.get("completedAt"), o
    assert not o.get("autoCompleteAt"), o
    gap = ol.ts(o.get("returnWindowEndsAt")) - ol.ts(o["completedAt"])
    assert abs(gap - ol.RETURN_WINDOW_S) <= 1.5, f"window {gap}s, want {ol.RETURN_WINDOW_S}: {o}"


@then("the order reads Completed with completed_at set and no auto_complete_at")
def order_completed_plain(oic):
    s.wait_status(
        oic, _buyer(oic, "order"), oic.orders["order"], s.COMPLETED, timeout=ol.STATUS_WAIT_S
    )
    o = _order(oic)
    assert o.get("completedAt"), o
    assert not o.get("autoCompleteAt"), o


@when("the auto-complete window passes without a confirm")
def auto_complete_passes(oic):
    s.wait_status(
        oic, _buyer(oic, "order"), oic.orders["order"], s.COMPLETED, timeout=ol.STATUS_WAIT_S
    )


# ── returns ──────────────────────────────────────────────────────────────
@any_step(parsers.re(rf'"(?P<b>\w+)" requests a return of (?P<amt>\d+) on the {_SLOTS}'))
def requests_return(oic, b, amt, slot):
    resp = r.request_return(oic, oic.actors[b], _oid(oic, slot), int(amt))
    oic.responses["last"] = resp
    if resp.status_code == 200:
        oic.data[f"ret:{'control' if slot == 'control order' else 'return'}"] = (
            resp.json().get("returnRequest", {}).get("id", "")
        )


def _return_json(w, actor, which="return") -> dict:
    resp = s.post(w, actor, s.ORDER, "GetReturnRequest", {"id": _rid(w, which)})
    return s.ok(resp).get("returnRequest", {})


@then(parsers.re(r'the return reads (?P<st>[A-Z]+) for "(?P<a>\w+)"'))
def return_reads(oic, st, a):
    got = _return_json(oic, oic.actors[a]).get("status")
    assert got == _RST[st], f"return reads {got!r}, want {_RST[st]!r}"


# ── order.events ─────────────────────────────────────────────────────────
@then(
    parsers.re(
        rf"exactly one OrderCompleted is published for the {_SLOTS} "
        r"with completed_by (?P<who>BUYER|SELLER|SYSTEM)"
    )
)
def one_completed(oic, slot, who):
    evs = ol.payloads_for(_oid(oic, slot), ol.COMPLETED_TYPE, wait_s=30)
    assert len(evs) == 1, f"expected one OrderCompleted, got {len(evs)}"
    assert ol.pb_int(evs[0], 6) == ol.COMPLETED_BY[who], ol.pb(evs[0])
    assert ol.pb_str(evs[0], 1) == _oid(oic, slot)
    oic.data["completed_evt"] = evs[0]


@then(
    "that OrderCompleted carries the order total, completed_at, return_window_ends_at and "
    "paid_online true"
)
def completed_fields(oic):
    evt, o = oic.data["completed_evt"], _order(oic)
    assert ol.pb_int(evt, 4) == int(o["totalAmount"]), (ol.pb(evt), o)
    assert ol.pb_ts(evt, 7) == int(ol.ts(o["completedAt"])), (ol.pb(evt), o)
    assert ol.pb_ts(evt, 8) == int(ol.ts(o["returnWindowEndsAt"])), (ol.pb(evt), o)
    assert ol.pb_int(evt, 9) == 1, ol.pb(evt)


@then(
    parsers.re(
        rf"exactly one ReturnRequested is published for the {_SLOTS} with the buyer, the seller "
        r"and refund_amount (?P<amt>\d+)"
    )
)
def one_return_requested(oic, slot, amt):
    evs = ol.payloads_for(_oid(oic, slot), ol.RETURN_REQUESTED_TYPE, wait_s=30)
    assert len(evs) == 1, f"expected one ReturnRequested, got {len(evs)}"
    e = evs[0]
    assert ol.pb_str(e, 2) == _oid(oic, slot)
    assert ol.pb_str(e, 3) == _buyer(oic, slot).user_id
    assert ol.pb_str(e, 4) == _seller(oic, slot).user_id
    assert ol.pb_int(e, 5) == int(amt), ol.pb(e)


# ── ship_by ──────────────────────────────────────────────────────────────
