"""Steps of seller/seller_server_paging.feature (change seller-server-paging-ui, initiative seller-centre).

Black box in the browser on the seller app. Orders and listings are seeded through the gateway with
real checkouts, payments, status updates and CreateListing calls; outages stop the real service
container through the docker CLI and the container is started again in teardown.
"""

from __future__ import annotations

import base64
import json
import os
import re
import subprocess
import time
import urllib.parse
import uuid
from concurrent.futures import ThreadPoolExecutor
from typing import Any

import httpx
import pytest
from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import timeouts
from src.core.base_page import wait_streamed
from src.models import User
from src.pages import SellerPagingPage
from tests.e2e.flows import login_via_api
from tests.e2e.flows.stack_flow import stop_container
from tests.e2e.support import oic_inv_stack as stack
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support.world import World

DESKTOP = {"width": 1280, "height": 720}
SEED_WORKERS = 8
LIST_SELLER_ORDERS = s.ORDER + "/ListSellerOrders"
PROBE_ROUTE = "/platform.listing.v1.ListingService/ListCategories"
LOG_WAIT_S = 15.0
BASES = ["Áo thun", "Phụ kiện", "Giày", "Túi", "Mũ"]


@pytest.fixture
def ssp() -> s.OicWorld:
    w = s.OicWorld()
    w.data["ssp"] = {
        "orders": [],
        "listings": [],
        "tag": uuid.uuid4().hex[:6],
        "page1": [],
        "since": 0.0,
        "durations": [],
        "chosen": [],
    }
    return w


def _d(w: s.OicWorld) -> dict[str, Any]:
    return w.data["ssp"]


def _page(world: World) -> SellerPagingPage:
    return SellerPagingPage(world.page)


def _seller(w: s.OicWorld) -> s.Actor:
    if "seller" not in w.actors:
        s.register(w, "seller", "seller")
    return w.actors["seller"]


def _login(world: World, w: s.OicWorld) -> None:
    actor = _seller(w)
    user = User(username=actor.username, password=get_settings().seed_password, role="seller")
    world.page.set_viewport_size(DESKTOP)
    login_via_api(world, user)


def _listing_body(title: str, status: str, stock: int = 5) -> dict[str, Any]:
    return {
        "listing": {
            "title": title,
            "categoryId": "cat-electronics",
            "price": 100_000,
            "stock": stock,
            "status": status,
            "currency": "VND",
            "description": "seller server paging e2e",
        }
    }


def _create_listing(w: s.OicWorld, title: str, status: str = "LISTING_STATUS_PUBLISHED") -> str:
    resp = s.post(w, _seller(w), s.LISTING, "CreateListing", _listing_body(title, status))
    listing = s.ok(resp).get("listing") or {}
    assert listing.get("id"), resp.text
    return listing["id"]


def _buyer(w: s.OicWorld, idx: int) -> s.Actor:
    key = f"buyer-{idx}"
    if key not in w.actors:
        buyer = s.register(w, key, "buyer")
        s.ensure_address(w, buyer)
    return w.actors[key]


def _seed_orders(w: s.OicWorld, plan: list[str]) -> None:
    seller = _seller(w)
    tag = _d(w)["tag"]
    workers = min(SEED_WORKERS, max(1, len(plan)))
    buyers = [_buyer(w, i) for i in range(workers)]

    def place(args: tuple[int, int, str]) -> dict[str, str]:
        worker, n, status = args
        title = f"Hàng đơn {tag}{n:04d}"
        listing_id = _create_listing(w, title)
        buyer = buyers[worker]
        s.ok(s.post(w, buyer, s.CART, "AddToCart", {"listingId": listing_id, "quantity": 1}))
        orders = s.ok(s.checkout(w, buyer)).get("orders", [])
        assert len(orders) == 1, orders
        oid = orders[0]["id"]
        s.put_in_status(w, oid, buyer, seller, status)
        return {"id": oid, "status": status, "title": title}

    def run(worker: int) -> list[tuple[int, dict[str, str]]]:
        return [(n, place((worker, n, plan[n]))) for n in range(worker, len(plan), workers)]

    with ThreadPoolExecutor(workers) as pool:
        placed = [row for rows in pool.map(run, range(workers)) for row in rows]
    _d(w)["orders"].extend(order for _, order in sorted(placed, key=lambda x: x[0]))


def _seed_sql_orders(w: s.OicWorld, count: int) -> None:
    seller = _seller(w)
    buyer = _buyer(w, 0)
    tag = _d(w)["tag"]
    sql = (
        "WITH o AS (INSERT INTO orders (id, buyer_id, seller_id, status, total_amount, items_subtotal,"
        " created_at, updated_at) SELECT gen_random_uuid()::text, "
        f"{_lit(buyer.user_id)}, {_lit(seller.user_id)}, 1, 100000, 100000,"
        " now() - g * interval '1 second', now() - g * interval '1 second'"
        f" FROM generate_series(1, {int(count)}) AS g RETURNING id)"
        " INSERT INTO order_items (id, order_id, listing_id, title, quantity, unit_price)"
        f" SELECT gen_random_uuid()::text, o.id, {_lit('ssp-bulk-' + tag)},"
        f" {_lit('Hàng đơn ' + tag)}, 1, 100000 FROM o"
    )
    proc = stack.docker(
        "exec", stack.postgres_container(), "psql", "-U", "postgres", "-d", "order_db",
        "-v", "ON_ERROR_STOP=1", "-Atq", "-c", sql,
        check=False,
    )  # fmt: skip
    assert proc.returncode == 0, proc.stderr[-400:]
    _d(w)["orders"].extend({"id": "", "status": s.PENDING, "title": "sql"} for _ in range(count))


def _lit(value: str) -> str:
    return "'" + value.replace("'", "''") + "'"


def _gateway_lines(since: int) -> list[dict[str, Any]]:
    proc = pe.docker("logs", "--since", str(since), pe.gateway_container(), check=False)
    lines = []
    for raw in (proc.stdout + proc.stderr).splitlines():
        if '"edge.request"' not in raw:
            continue
        try:
            line = json.loads(raw)
        except ValueError:
            continue
        if line.get("msg") == "edge.request":
            lines.append(line)
    return lines


def _seller_fingerprint(w: s.OicWorld) -> str:
    request_id = uuid.uuid4().hex
    since = int(time.time()) - 1
    resp = pe.post_json(
        PROBE_ROUTE,
        {},
        token=_seller(w).token,
        headers={"X-Request-Id": request_id},
    )
    assert resp.status_code == 200, resp.text[:300]
    deadline = time.monotonic() + LOG_WAIT_S
    while True:
        for line in _gateway_lines(since):
            if line.get("request_id") == request_id and line.get("principal_fp"):
                return line["principal_fp"]
        assert time.monotonic() < deadline, "no edge.request line for the seller probe"
        time.sleep(0.5)


def _list_calls(w: s.OicWorld) -> list[dict[str, Any]]:
    fp = _d(w)["fp"]
    return [
        line
        for line in _gateway_lines(_d(w)["log_since"])
        if line.get("method") == LIST_SELLER_ORDERS and line.get("principal_fp") == fp
    ]


def _cursor_id(href: str) -> str:
    query = urllib.parse.parse_qs(urllib.parse.urlsplit(href).query)
    raw = (query.get("cursor") or [""])[0]
    assert raw, href
    payload = base64.urlsafe_b64decode(raw + "=" * (-len(raw) % 4))
    return json.loads(payload)["id"]


def _title_for(index: int, tag: str) -> str:
    base = BASES[index % 5] if index % 5 == 0 else ("Quần" if index % 7 == 3 else "Phụ kiện")
    if base == "Áo thun" and index % 2:
        base = "ÁO THUN"
    return f"{base} {tag}{index:02d}"


def _seed_listings(w: s.OicWorld, published: int, drafts: int) -> None:
    _seller(w)
    total = published + drafts
    tag = _d(w)["tag"]
    pattern = [
        ("LISTING_STATUS_DRAFT" if i % 3 == 2 else "LISTING_STATUS_PUBLISHED") for i in range(total)
    ]
    assert pattern.count("LISTING_STATUS_DRAFT") == drafts

    def create(i: int) -> dict[str, Any]:
        title = _title_for(i, tag)
        return {
            "id": _create_listing(w, title, pattern[i]),
            "title": title,
            "status": pattern[i],
            "index": i,
        }

    with ThreadPoolExecutor(SEED_WORKERS) as pool:
        _d(w)["listings"].extend(pool.map(create, range(total)))


def _ids_on_page(world: World) -> list[str]:
    hrefs = _page(world).order_links.evaluate_all("els => els.map(e => e.getAttribute('href'))")
    return [h.rstrip("/").rsplit("/", 1)[-1].split("?")[0] for h in hrefs]


def _wait_orders_loaded(world: World) -> None:
    page = _page(world)
    wait_streamed(world.page, timeouts.NAVIGATION)
    expect(page.tabs.or_(page.orders_error).first).to_be_visible(timeout=timeouts.NAVIGATION)


def _wait_dashboard_loaded(world: World) -> None:
    page = _page(world)
    wait_streamed(world.page, timeouts.NAVIGATION)
    expect(page.kpi_row).to_be_visible(timeout=timeouts.NAVIGATION)


# ── seeding ──────────────────────────────────────────────────────────────


@given(parsers.parse("a logged-in seller owns {n:d} PENDING orders"))
def seller_with_pending(world: World, ssp: s.OicWorld, n: int) -> None:
    _seed_orders(ssp, [s.PENDING] * n)
    _login(world, ssp)


@given(parsers.parse("a logged-in seller owns {n:d} PENDING orders seeded in the order database"))
def seller_with_sql_orders(world: World, ssp: s.OicWorld, n: int) -> None:
    _seed_sql_orders(ssp, n)
    _d(ssp)["fp"] = _seller_fingerprint(ssp)
    _d(ssp)["log_since"] = int(time.time()) - 1
    _login(world, ssp)


@given(parsers.parse("a logged-in seller owns {pub:d} published and {dr:d} draft listings"))
def seller_with_listings(world: World, ssp: s.OicWorld, pub: int, dr: int) -> None:
    _seed_listings(ssp, pub, dr)
    _login(world, ssp)


# ── navigation ───────────────────────────────────────────────────────────


@when("the seller opens the orders page")
def open_orders(world: World) -> None:
    _page(world).open("/seller/orders")
    _wait_orders_loaded(world)


@when("the seller opens the dashboard")
def open_dashboard(world: World) -> None:
    _page(world).open("/seller")
    _wait_dashboard_loaded(world)


@when("the seller records the orders shown")
def record_page1(world: World, ssp: s.OicWorld) -> None:
    expect(_page(world).order_links.first).to_be_visible(timeout=timeouts.NAVIGATION)
    _d(ssp)["page1"] = _ids_on_page(world)


@when(parsers.parse('the seller clicks "{name}"'))
def click_link(world: World, name: str) -> None:
    link = world.page.get_by_role("link", name=name).first
    expect(link).to_be_visible(timeout=timeouts.NAVIGATION)
    link.click()


@when(parsers.parse('the seller starts the order search "{text}" and the browser storage is read'))
def search_and_capture(world: World, ssp: s.OicWorld, text: str) -> None:
    _d(ssp)["since"] = time.time() - 1
    _d(ssp)["needle"] = text
    _page(world).open("/seller/orders?q=" + urllib.parse.quote(text))
    _wait_orders_loaded(world)


# ── orders assertions ────────────────────────────────────────────────────
@then(parsers.parse("the orders table shows {n:d} rows"))
def rows_are(world: World, n: int) -> None:
    expect(_page(world).order_links).to_have_count(n, timeout=timeouts.NAVIGATION)


@then(parsers.parse('the "{label}" badge shows {n:d}'))
def badge_is(world: World, label: str, n: int) -> None:
    expect(_page(world).tab(label)).to_contain_text(str(n), timeout=timeouts.NAVIGATION)


@then(parsers.parse("the seller app issued exactly one ListSellerOrders call with page_size {n:d}"))
def one_list_call(world: World, ssp: s.OicWorld, n: int) -> None:
    page = _page(world)
    expect(page.order_links).to_have_count(n, timeout=timeouts.NAVIGATION)
    ids = _ids_on_page(world)
    expect(page.next_link).to_be_visible(timeout=timeouts.NAVIGATION)
    assert _cursor_id(page.next_link.get_attribute("href") or "") == ids[-1]
    deadline = time.monotonic() + LOG_WAIT_S
    while not _list_calls(ssp) and time.monotonic() < deadline:
        time.sleep(0.5)
    time.sleep(2)
    calls = _list_calls(ssp)
    assert len(calls) == 1, [c.get("request_id") for c in calls]


@then("the URL holds a cursor and page 2")
def url_cursor_page2(world: World) -> None:
    expect(world.page).to_have_url(re.compile(r"[?&]cursor=[^&]+"), timeout=timeouts.NAVIGATION)
    expect(world.page).to_have_url(re.compile(r"[?&]page=2(&|$)"))


@then("the orders shown share no order with the recorded orders")
def disjoint_orders(world: World, ssp: s.OicWorld) -> None:
    expect(_page(world).order_links.first).to_be_visible(timeout=timeouts.NAVIGATION)
    now = _ids_on_page(world)
    assert _d(ssp)["page1"] and now
    assert not set(now) & set(_d(ssp)["page1"]), set(now) & set(_d(ssp)["page1"])


@then(parsers.parse('the page shows "{text}" with a "{link}" link to "{path}"'))
def empty_state(world: World, text: str, link: str, path: str) -> None:
    expect(world.page.get_by_text(text, exact=True)).to_be_visible(timeout=timeouts.NAVIGATION)
    target = world.page.get_by_role("link", name=link)
    expect(target).to_be_visible()
    href = target.get_attribute("href") or ""
    assert href.rstrip("/").endswith(path.rstrip("/")) and "?" not in href, href


# ── dashboard assertions ─────────────────────────────────────────────────
# ── outages ──────────────────────────────────────────────────────────────
def _wait_ready(w: s.OicWorld, timeout_s: float = 90.0) -> None:
    seller = _seller(w)
    probes = [
        lambda: s.post(w, seller, s.ORDER, "ListSellerOrders", {}).status_code == 200,
        lambda: s.post(w, seller, s.LISTING, "ListMyListings", {}).status_code == 200,
        lambda: (
            s.post(
                w, seller, s.CART, "AddToCart", {"listingId": str(uuid.uuid4()), "quantity": 1}
            ).status_code
            not in (502, 503, 504)
        ),
    ]
    deadline = time.monotonic() + timeout_s
    for probe in probes:
        while True:
            try:
                if probe():
                    break
            except httpx.HTTPError:
                pass
            if time.monotonic() >= deadline:
                raise TimeoutError("stopped service did not come back through the gateway")
            time.sleep(1)


def _container(env: str, service: str) -> str:
    key = service.upper().replace("-", "_")
    default = f"agora-{service}-svc" if service.startswith("team-") else f"agora-{service}-1"
    return os.getenv(env) or os.getenv(f"PLP_{key}_CONTAINER") or default


def _stop(world: World, w: s.OicWorld, env: str, service: str) -> None:
    restore = stop_container(_container(env, service))

    def back() -> None:
        restore()
        _wait_ready(w)

    world.add_cleanup(back)


@given("listing is stopped")
@when("listing is stopped")
def domain_down(world: World, ssp: s.OicWorld) -> None:
    _stop(world, ssp, "LISTING_CONTAINER", "listing")


# ── pickers ──────────────────────────────────────────────────────────────
@when(
    parsers.parse('the seller fills the bundle "{name}" priced {price:d} and presses "Tạo combo"')
)
def create_bundle(world: World, name: str, price: int) -> None:
    page = _page(world)
    page.bundle_name.fill(name)
    page.bundle_price.fill(str(price))
    page.create_bundle.click()


# ── logs and storage ─────────────────────────────────────────────────────
@then("the seller app server output since the request does not contain the search text")
def logs_clean(ssp: s.OicWorld) -> None:
    container = os.getenv("SELLER_CONTAINER") or os.getenv("PLP_SELLER_CONTAINER") or "agora-seller-1"
    proc = subprocess.run(
        ["docker", "logs", "--since", str(int(_d(ssp)["since"])), container],
        capture_output=True,
        text=True,
        timeout=60,
        check=True,
    )
    out = proc.stdout + proc.stderr
    assert _d(ssp)["needle"] not in out


@then("no cookie or browser storage of the seller app contains the search text")
def storage_clean(world: World, ssp: s.OicWorld) -> None:
    needle = _d(ssp)["needle"]
    cookies = world.context.cookies()
    assert not [c for c in cookies if needle in c["name"] or needle in c["value"]], cookies
    stored = world.page.evaluate(
        "() => JSON.stringify([Object.entries(localStorage), Object.entries(sessionStorage)])"
    )
    assert needle not in stored, stored


# ── NFR ──────────────────────────────────────────────────────────────────
