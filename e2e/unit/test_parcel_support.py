from __future__ import annotations

import httpx
import pytest

from tests.e2e.support import parcel_support as ps
from tests.e2e.support import prm_rma_support as rma
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.oic_order_support import Actor, OicWorld

SHIPPED = "ORDER_STATUS_SHIPPED"
COMPLETED = "ORDER_STATUS_COMPLETED"


def _state(name: str) -> str:
    return f"PARCEL_STATE_{name}"


class Fake:
    def __init__(self, routes: dict[str, str], status: str = SHIPPED, refusal: str = ""):
        self.routes = routes
        self.status = status
        self.refusal = refusal
        self.confirm_fails = False
        self.moves: list[list[dict]] = []
        self.states = {order: "AWAITING_PICKUP" for order in routes}

    def parcel(self, order: str) -> dict:
        state = self.states[order]
        allowed = {
            "AWAITING_PICKUP": ["PICKED_UP", "CANCELLED"],
            "PICKED_UP": ["IN_TRANSIT", "LOST"]
            + (["OUT_FOR_DELIVERY"] if self.routes[order] == "local" else []),
            "IN_TRANSIT": ["OUT_FOR_DELIVERY", "LOST"],
            "OUT_FOR_DELIVERY": ["DELIVERED", "DELIVERY_FAILED"],
            "DELIVERED": [],
            "DELIVERY_FAILED": ["OUT_FOR_DELIVERY", "RETURNING"],
            "RETURNING": ["RETURNED"],
            "RETURNED": [],
        }[state]
        return {
            "code": f"CC-{order}",
            "orderId": order,
            "direction": "PARCEL_DIRECTION_TO_BUYER",
            "state": _state(state),
            "version": "1",
            "allowedMoves": [_state(m) for m in allowed],
        }

    def call(self, path: str, body: dict | None = None, token: str | None = None):
        method = path.rsplit("/", 1)[-1]
        if method == "ListParcels":
            return httpx.Response(200, json={"parcels": [self.parcel(body["search"])]})
        if method == "MoveParcels":
            self.moves.append(body["moves"])
            results = []
            for move in body["moves"]:
                order = move["code"][3:]
                if self.refusal:
                    results.append({"code": move["code"], "refusal": self.refusal})
                    continue
                self.states[order] = move["toState"].removeprefix("PARCEL_STATE_")
                results.append({"code": move["code"], "parcel": self.parcel(order)})
            return httpx.Response(200, json={"results": results})
        if method == "GetOrder":
            order = {"id": body["id"], "status": self.status}
            if self.states.get(body["id"]) == "DELIVERED":
                order["deliveredAt"] = "2027-01-01T00:00:00Z"
            return httpx.Response(200, json={"order": order})
        if method == "ConfirmReceipt":
            if self.confirm_fails:
                return httpx.Response(400, json={"code": "failed_precondition"})
            return httpx.Response(200, json={})
        raise AssertionError(f"unexpected call {path}")

    def route_of(self, order: str) -> list[str]:
        return [
            m["toState"].removeprefix("PARCEL_STATE_")
            for moves in self.moves
            for m in moves
            if m["code"] == f"CC-{order}"
        ]


@pytest.fixture
def platform(monkeypatch):
    def build(routes, **kw) -> Fake:
        fake = Fake(routes, **kw)
        monkeypatch.setattr(ue, "call", fake.call)
        monkeypatch.setattr(ps, "staff_token", lambda: "staff")
        return fake

    return build


def test_a_parcel_follows_the_allowed_moves(platform):
    fake = platform({"far": "far", "near": "local"})
    ps.deliver(("far", "t"))
    ps.deliver(("near", "t"))
    assert fake.route_of("far") == ["PICKED_UP", "IN_TRANSIT", "OUT_FOR_DELIVERY", "DELIVERED"]
    assert fake.route_of("near") == ["PICKED_UP", "OUT_FOR_DELIVERY", "DELIVERED"]
    keys = [m["requestKey"] for moves in fake.moves for m in moves]
    assert len(set(keys)) == len(keys)


def test_several_orders_move_in_one_call(platform):
    fake = platform({"a": "far", "b": "far"})
    ps.deliver(("a", "t"), ("b", "t"))
    assert [len(moves) for moves in fake.moves] == [2, 2, 2, 2]


def test_a_refused_move_fails_with_its_reason(platform):
    platform({"a": "far"}, refusal="MOVE_REFUSAL_VERSION_CHANGED")
    with pytest.raises(AssertionError, match="MOVE_REFUSAL_VERSION_CHANGED"):
        ps.deliver(("a", "t"))


def test_a_receipt_after_the_timer_counts_as_done(platform):
    fake = platform({"a": "far"}, status=COMPLETED)
    fake.confirm_fails = True
    ps.receive(("a", "t"))


def test_a_refused_receipt_of_a_shipped_order_fails(platform):
    fake = platform({"a": "far"})
    fake.confirm_fails = True
    with pytest.raises(AssertionError, match="failed_precondition"):
        ps.receive(("a", "t"))


def test_a_parcel_that_never_arrives_goes_back(platform):
    fake = platform({"a": "far"})
    ps.send_back("a")
    assert fake.route_of("a") == [
        "PICKED_UP",
        "IN_TRANSIT",
        "OUT_FOR_DELIVERY",
        "DELIVERY_FAILED",
        "OUT_FOR_DELIVERY",
        "DELIVERY_FAILED",
        "OUT_FOR_DELIVERY",
        "DELIVERY_FAILED",
        "RETURNING",
        "RETURNED",
    ]
    failed = [m for moves in fake.moves for m in moves if m["toState"].endswith("FAILED")]
    assert {m["reason"] for m in failed} == {"PARCEL_REASON_NO_ANSWER"}


@pytest.mark.parametrize("status,delivers", [(SHIPPED, 1), (COMPLETED, 0)])
def test_a_return_delivers_a_shipped_order_first(monkeypatch, status, delivers):
    seen: list[str] = []

    def post(w, actor, service, method, body=None, headers=None):
        seen.append(method)
        return httpx.Response(200, json={"order": {"id": "a", "status": status}})

    monkeypatch.setattr(rma, "post", post)
    monkeypatch.setattr(rma.o, "post", post)
    monkeypatch.setattr(rma, "ship_if_paid", lambda *a: None)
    monkeypatch.setattr(ps, "deliver", lambda *orders: seen.append("deliver"))
    rma.request_return(OicWorld(), Actor("b", "t", "buyer"), "a", 1000)
    assert seen.count("deliver") == delivers
    assert seen[-1] == "CreateReturnRequest"
    if delivers:
        assert seen.index("deliver") < seen.index("CreateReturnRequest")


def test_a_return_stops_when_the_order_cannot_be_read(monkeypatch):
    def post(w, actor, service, method, body=None, headers=None):
        return httpx.Response(500, json={"code": "internal"})

    monkeypatch.setattr(rma.o, "post", post)
    monkeypatch.setattr(rma, "ship_if_paid", lambda *a: None)
    with pytest.raises(AssertionError, match="HTTP 500"):
        rma.request_return(OicWorld(), Actor("b", "t", "buyer"), "a", 1000)
