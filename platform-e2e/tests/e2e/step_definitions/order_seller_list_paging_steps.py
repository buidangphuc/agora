"""Steps of order/seller_list_paging.feature (change order-seller-list-paging).

Black box through the gateway: orders are seeded by real checkouts, payments and seller status
updates; ListSellerOrders is called with raw Connect JSON so error codes and absent fields stay
observable.
"""

from __future__ import annotations

import re
from concurrent.futures import ThreadPoolExecutor
from datetime import UTC, datetime
from typing import Any

import httpx
import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import oic_order_support as s

SEED_WORKERS = 8


@pytest.fixture
def slp() -> s.OicWorld:
    w = s.OicWorld()
    w.data["slp"] = {
        "req": {},
        "orders": {},
        "resp": None,
        "pages": [],
        "cursor": {},
        "durations": [],
        "since": 0.0,
        "buyers": {},
    }
    return w


def _d(w: s.OicWorld) -> dict[str, Any]:
    return w.data["slp"]


def _status(name: str) -> str:
    return name if name.startswith("ORDER_STATUS_") else f"ORDER_STATUS_{name}"


def _short(status: str) -> str:
    return status.removeprefix("ORDER_STATUS_")


def _seller(w: s.OicWorld, name: str) -> s.Actor:
    if name not in w.actors:
        s.register(w, name, "seller")
        _d(w)["orders"][name] = []
    return w.actors[name]


def _buyer(w: s.OicWorld, owner: str, idx: int = 0) -> s.Actor:
    key = f"{owner}-buyer-{idx}"
    if key not in w.actors:
        buyer = s.register(w, key, "buyer")
        s.ensure_address(w, buyer)
    return w.actors[key]


def _create_listing(w: s.OicWorld, seller: s.Actor, title: str, stock: int) -> str:
    resp = s.post(
        w,
        seller,
        s.LISTING,
        "CreateListing",
        {
            "listing": {
                "title": title,
                "categoryId": "cat-electronics",
                "price": 100_000,
                "stock": stock,
                "status": "LISTING_STATUS_PUBLISHED",
                "currency": "VND",
                "description": "seller list paging e2e",
            }
        },
    )
    listing = s.ok(resp).get("listing") or {}
    assert listing.get("id"), resp.text
    return listing["id"]


def _place(w: s.OicWorld, buyer: s.Actor, seller: s.Actor, listing_id: str, target: str) -> str:
    s.ok(s.post(w, buyer, s.CART, "AddToCart", {"listingId": listing_id, "quantity": 1}))
    orders = s.ok(s.checkout(w, buyer)).get("orders", [])
    assert len(orders) == 1, orders
    oid = orders[0]["id"]
    if target == s.CANCELLED:
        s.ok(s.post(w, buyer, s.ORDER, "CancelOrder", {"id": oid, "reason": "seed"}))
    else:
        s.put_in_status(w, oid, buyer, seller, target)
    return oid


def _seed_bulk(w: s.OicWorld, name: str, plan: list[str], title_prefix: str) -> None:
    """Place one order per entry of ``plan`` (a status each), spread over a pool of buyers."""
    seller = _seller(w, name)
    listing_id = _create_listing(w, seller, f"{title_prefix} bulk", len(plan) + 10)
    workers = min(SEED_WORKERS, max(1, len(plan)))
    buyers = [_buyer(w, name, i) for i in range(workers)]
    chunks = [plan[i::workers] for i in range(workers)]

    def run(i: int) -> list[dict[str, str]]:
        return [
            {
                "id": _place(w, buyers[i], seller, listing_id, st),
                "status": st,
                "title": title_prefix,
            }
            for st in chunks[i]
        ]

    with ThreadPoolExecutor(workers) as pool:
        for chunk in pool.map(run, range(workers)):
            _d(w)["orders"][name].extend(chunk)


# ── seeding steps ────────────────────────────────────────────────────────
@given(parsers.parse('a seller "{name}" owning {n:d} orders'))
def seller_n_orders(slp: s.OicWorld, name: str, n: int) -> None:
    _seed_bulk(slp, name, [s.PENDING] * n, "Seller paging item")


# ── request building ─────────────────────────────────────────────────────
@given(parsers.parse("the request has page_size {n:d}"))
def req_page_size(slp: s.OicWorld, n: int) -> None:
    _d(slp)["req"].setdefault("page", {})["pageSize"] = n


# ── calls ────────────────────────────────────────────────────────────────
def _call(w: s.OicWorld, actor: s.Actor | None, body: dict[str, Any]) -> httpx.Response:
    return s.post(w, actor, s.ORDER, "ListSellerOrders", body)


def _json(resp: httpx.Response) -> dict[str, Any]:
    return resp.json() if resp.content else {}


@when(parsers.parse('"{name}" follows next_cursor until it is empty'))
def follow_cursor(slp: s.OicWorld, name: str) -> None:
    d = _d(slp)
    body = {k: v for k, v in d["req"].items()}
    d["pages"] = []
    for _ in range(100):
        resp = _call(slp, slp.actors[name], body)
        data = s.ok(resp)
        d["pages"].append(data)
        cursor = (data.get("page") or {}).get("nextCursor", "")
        if not cursor:
            return
        body = {**d["req"], "page": {**d["req"]["page"], "cursor": cursor}}
    raise AssertionError("next_cursor never became empty")


# ── assertions ───────────────────────────────────────────────────────────
def _data(w: s.OicWorld) -> dict[str, Any]:
    return s.ok(_d(w)["resp"])


def _orders(w: s.OicWorld) -> list[dict[str, Any]]:
    return _data(w).get("orders", [])


def _total(data: dict[str, Any]) -> int:
    return int((data.get("page") or {}).get("total", 0) or 0)


@then("the call succeeds")
def call_succeeds(slp: s.OicWorld) -> None:
    resp = _d(slp)["resp"]
    assert resp.status_code == 200, f"HTTP {resp.status_code}: {resp.text[:300]}"


@then(parsers.parse("the call fails with {code}"))
def call_fails(slp: s.OicWorld, code: str) -> None:
    assert s.code_of(_d(slp)["resp"]) == code, _d(slp)["resp"].text[:300]


@then(parsers.parse("the pages hold {sizes}"))
def pages_hold(slp: s.OicWorld, sizes: str) -> None:
    expected = [int(x) for x in re.findall(r"\d+", sizes)]
    assert [len(p.get("orders", [])) for p in _d(slp)["pages"]] == expected


@then("no order id repeats across the pages")
def no_repeat(slp: s.OicWorld) -> None:
    ids = [o["id"] for p in _d(slp)["pages"] for o in p.get("orders", [])]
    assert len(ids) == len(set(ids)) and ids


def _created(order: dict[str, Any]) -> str:
    return order.get("createdAt", "")


def _instant(stamp: str) -> tuple[datetime, int]:
    base, _, frac = stamp.rstrip("Z").partition(".")
    nanos = int((frac + "000000000")[:9])
    return datetime.fromisoformat(base).replace(tzinfo=UTC), nanos


@then("created_at never increases across the pages")
def created_desc(slp: s.OicWorld) -> None:
    stamps = [_created(o) for p in _d(slp)["pages"] for o in p.get("orders", [])]
    assert stamps and all(stamps), "orders carry no createdAt"
    instants = [_instant(x) for x in stamps]
    assert all(a >= b for a, b in zip(instants, instants[1:], strict=False)), stamps


@then(parsers.parse("every page reports page.total {n:d}"))
def every_total(slp: s.OicWorld, n: int) -> None:
    assert [_total(p) for p in _d(slp)["pages"]] == [n] * len(_d(slp)["pages"])
