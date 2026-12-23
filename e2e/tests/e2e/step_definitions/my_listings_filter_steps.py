"""ListMyListings filter (domain-my-listings-filter) through the gateway. Listings are seeded
through the real API (rejected ones via the admin moderation path); nothing is inserted by SQL."""

from __future__ import annotations

import time
from concurrent.futures import ThreadPoolExecutor

import httpx
import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support.oic_order_support import (
    LISTING,
    Actor,
    OicWorld,
    code_of,
    login_admin,
    ok,
    post,
    register,
)
from tests.e2e.support.plan_support import set_seller_plan

FLAGGED = "Replica screen-review-marker"
ACTORS = {"seller": "seller", "buyer": "buyer", "other seller": "other"}


@pytest.fixture
def mlf():
    w = OicWorld()
    w.data.update(ids={"published": [], "draft": [], "rejected": []}, titles={}, calls=[])
    yield w


def _post_retry(w: OicWorld, actor: Actor, method: str, body: dict) -> httpx.Response:
    resp = post(w, actor, LISTING, method, body)
    for attempt in range(6):
        if resp.status_code not in (429, 502, 503, 504):
            break
        time.sleep(0.5 * (attempt + 1))
        resp = post(w, actor, LISTING, method, body)
    return resp


def _create(w: OicWorld, owner: Actor, title: str, status: str) -> str:
    resp = _post_retry(
        w, owner, "CreateListing",
        {"listing": {
            "title": title, "categoryId": "cat-electronics", "price": 100000, "stock": 5,
            "status": status, "currency": "VND", "description": "my listings filter e2e",
        }},
    )  # fmt: skip
    listing_id = (ok(resp).get("listing") or {}).get("id", "")
    assert listing_id, resp.text
    return listing_id


def _seed(w: OicWorld, owner: Actor, kind: str, titles: list[str]) -> list[str]:
    status = "LISTING_STATUS_DRAFT" if kind == "draft" else "LISTING_STATUS_PUBLISHED"
    if kind == "rejected":
        titles = [f"{t} {FLAGGED}" for t in titles]
    with ThreadPoolExecutor(max_workers=8) as pool:
        ids = list(pool.map(lambda t: _create(w, owner, t, status), titles))
    if kind == "rejected":
        admin = w.actors.get("admin") or login_admin(w)
        for lid in ids:
            got = ok(post(w, owner, LISTING, "GetListing", {"id": lid})).get("listing") or {}
            assert got.get("status") == "LISTING_STATUS_PENDING_REVIEW", got
            resp = post(
                w, admin, LISTING, "ModerateListing",
                {"listingId": lid, "decision": "MODERATION_DECISION_REJECT", "reasonCode": "counterfeit"},
            )  # fmt: skip
            ok(resp)
    for lid, t in zip(ids, titles, strict=True):
        w.data["titles"][lid] = t
    return ids


def _owner(w: OicWorld, name: str = "seller") -> Actor:
    if name in w.actors:
        return w.actors[name]
    owner = register(w, name, "seller")
    set_seller_plan(owner.token)
    return owner


@given(parsers.parse("a seller owns {p:d} published, {d:d} draft and {r:d} rejected listings"))
def seller_mixed(mlf: OicWorld, p: int, d: int, r: int) -> None:
    owner = _owner(mlf)
    for kind, n in (("published", p), ("draft", d), ("rejected", r)):
        mlf.data["ids"][kind] += _seed(mlf, owner, kind, [f"Item {kind} {i}" for i in range(n)])


def _statuses(spec: str) -> list[str]:
    out = []
    for s in (x.strip() for x in spec.split(",") if x.strip()):
        out.append(s if s.startswith("LISTING_STATUS_") else f"LISTING_STATUS_{s}")
    return out


def _list(w: OicWorld, actor: Actor, statuses=None, query=None, page_size=None, cursor=None):
    body: dict = {}
    page: dict = {}
    if page_size is not None:
        page["pageSize"] = page_size
    if cursor:
        page["cursor"] = cursor
    if page:
        body["page"] = page
    if statuses:
        body["statuses"] = statuses
    if query is not None:
        body["query"] = query
    w.data.setdefault("t0", int(time.time()) - 1)
    start = time.perf_counter()
    resp = post(w, actor, LISTING, "ListMyListings", body)
    elapsed = (time.perf_counter() - start) * 1000
    w.responses["last"] = resp
    w.data["calls"].append(resp)
    w.data.setdefault("durations", []).append(elapsed)
    return resp


def _actor(w: OicWorld, who: str) -> Actor:
    return w.actors[ACTORS[who]]


@when(parsers.parse('the {who} lists their listings with statuses "{spec}"'))
def list_statuses(mlf: OicWorld, who: str, spec: str) -> None:
    _list(mlf, _actor(mlf, who), statuses=_statuses(spec))


def _page(w: OicWorld, resp: httpx.Response | None = None) -> tuple[list[dict], int, str]:
    body = ok(resp or w.responses["last"])
    page = body.get("page") or {}
    return body.get("listings") or [], int(page.get("total", 0) or 0), page.get("nextCursor", "")


def _ids(listings: list[dict]) -> list[str]:
    return [item["id"] for item in listings]


@then(parsers.parse("the response holds exactly the {groups} listings and page total is {total:d}"))
def holds_groups(mlf: OicWorld, groups: str, total: int) -> None:
    listings, got_total, _ = _page(mlf)
    want = [i for g in groups.split(" and ") for i in mlf.data["ids"][g.strip()]]
    assert sorted(_ids(listings)) == sorted(want), (groups, listings)
    assert got_total == total, got_total


@then(parsers.parse("the call fails with {code}"))
def call_fails(mlf: OicWorld, code: str) -> None:
    resp = mlf.responses["last"]
    assert resp.status_code != 200, f"expected {code}, call succeeded: {resp.text[:300]}"
    assert code_of(resp).upper() == code, f"expected {code}, got {code_of(resp)}: {resp.text[:300]}"
