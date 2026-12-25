"""Steps for order-facts-corrections (order-facts, demand-forecast-job).

Black box: orders, cancels and returns go through the gateway with new users of this scenario; the
seller's figures are read with GetRevenueBreakdown and GetSellerFunnel as that seller. The forecast
scenario waits for the analytics export and runs the real job image on it (Redis DB 3).
"""

from __future__ import annotations

import json
import time
from datetime import timedelta

import pytest
from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import PageName, timeouts
from src.core.base_page import wait_streamed
from src.pages.seller_analytics_page import SellerAnalyticsPage
from tests.e2e.flows import fnj_job_flow as job
from tests.e2e.flows import ofb_flow as ofb
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.ofb_steps import EXPORT_WAIT_S, POLL_S
from tests.e2e.support import oic_order_support as o
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support.apps import app_url
from tests.e2e.support.oic_order_support import OicWorld, ok, post
from tests.e2e.support.vietnam_time import vietnam_today
from tests.e2e.support.world import World

ANALYTICS = "/platform.analytics.v1.AnalyticsQueryService"
FIGURES_WAIT_S = 60.0


@pytest.fixture
def nof():
    w = OicWorld()
    w.data.update(last="", paid=[], cancelled=[], forecast_keys=[])
    yield w
    if w.data["forecast_keys"]:
        cli = job.Redis()
        try:
            cli.delete(*w.data["forecast_keys"])
        finally:
            cli.close()


def _figures(w: OicWorld) -> tuple[int, int, int]:
    seller = w.actors["seller"]
    body = {"sellerId": seller.user_id}
    revenue = ok(post(w, seller, ANALYTICS, "GetRevenueBreakdown", body))
    funnel = ok(post(w, seller, ANALYTICS, "GetSellerFunnel", body))
    days, skus = revenue.get("days", []), revenue.get("topSkus", [])
    by_day = sum(int(d.get("revenue", 0)) for d in days)
    by_sku = sum(int(s.get("revenue", 0)) for s in skus)
    if by_day != by_sku:
        return -1, -1, -1
    return by_day, sum(int(s.get("unitsSold", 0)) for s in skus), int(funnel.get("orders", 0))


@given(parsers.parse('a new seller with a listing "{name}" priced {price:d}'))
def new_seller(nof, name, price):
    seller = o.register(nof, "seller", "seller")
    o.create_listing(nof, name, seller, 50, price=price)


@given(parsers.parse('the seller has another listing "{name}" priced {price:d}'))
def another_listing(nof, name, price):
    o.create_listing(nof, name, nof.actors["seller"], 50, price=price)


@given(parsers.re(r'"(?P<b>\w+)" pays an order of (?P<qty>\d+) units? of "(?P<name>\w+)"'))
@when(parsers.re(r'"(?P<b>\w+)" pays an order of (?P<qty>\d+) units? of "(?P<name>\w+)"'))
def pays(nof, b, qty, name):
    nof.data.setdefault("sale_day", vietnam_today())
    order_id, _ = p.place_and_pay(nof, p.buyer(nof, b), name, int(qty))
    nof.data["last_sale_day"] = vietnam_today()
    nof.orders[b] = nof.data["last"] = order_id
    nof.data["paid"].append(order_id)


@given(parsers.parse('"{b}" cancels that order'))
@when(parsers.parse('"{b}" cancels that order'))
def cancels(nof, b):
    order_id = nof.orders[b]
    ok(post(nof, nof.actors[b], o.ORDER, "CancelOrder", {"id": order_id, "reason": "e2e"}))
    nof.data["cancelled"].append(order_id)


@when(parsers.parse("a return of {amount:d} of that order is refunded"))
def return_refunded(nof, amount):
    ret = r.new_return(nof, nof.actors["b1"], nof.data["last"], amount)
    r.approve(nof, nof.actors["seller"], ret["id"])
    ok(r.set_return_status(nof, nof.actors["seller"], ret["id"], r.REFUNDED))


@given(
    parsers.re(
        r"the seller's figures reach (?P<revenue>\d+) revenue, (?P<units>\d+) units? and (?P<orders>\d+) orders?"
    )
)
@then(
    parsers.re(
        r"the seller's figures reach (?P<revenue>\d+) revenue, (?P<units>\d+) units? and (?P<orders>\d+) orders?"
    )
)
def figures_reach(nof, revenue, units, orders):
    want = (int(revenue), int(units), int(orders))
    deadline = time.monotonic() + FIGURES_WAIT_S
    got = _figures(nof)
    while got != want and time.monotonic() < deadline:
        time.sleep(1)
        got = _figures(nof)
    assert (
        got == want
    ), f"(revenue, units, orders) is {got} after {FIGURES_WAIT_S:.0f}s, want {want}"


@when("the seller opens the revenue by day of the last 7 days")
def open_revenue_by_day(world: World, nof):
    seller = nof.actors["seller"]
    world.context.add_cookies(session_cookies(world.settings, seller.token))
    world.page.goto(app_url(world.settings, "/seller/analytics?range=7d"))
    wait_streamed(world.page, timeout=timeouts.NAVIGATION)


@then(
    parsers.parse(
        "the revenue table has one row, the Vietnam date of the sale, with {revenue:d} revenue "
        "and {orders:d} order"
    )
)
def revenue_row_of_the_sale(world: World, nof, revenue, orders):
    page: SellerAnalyticsPage = world.get_page(PageName.SELLER_ANALYTICS)  # type: ignore[assignment]
    rows = page.revenue_table.get_by_role("row").filter(has=world.page.get_by_role("cell"))
    expect(rows).to_have_count(1, timeout=timeouts.NAVIGATION)
    day, count, amount = rows.first.get_by_role("cell").all_inner_texts()
    sale_days = {nof.data["sale_day"].isoformat(), nof.data["last_sale_day"].isoformat()}
    assert day.strip() in sale_days, (day, sale_days)
    assert int(count) == orders, count
    assert int("".join(c for c in amount if c.isdigit())) == revenue, amount


@when("the export holds the sales and their corrections and the forecast job runs for the next day")
def forecast_after_export(nof):
    paid, cancelled = set(nof.data["paid"]), set(nof.data["cancelled"])
    deadline = time.monotonic() + EXPORT_WAIT_S
    rows: list[dict] = []
    while time.monotonic() < deadline:
        rows = ofb.inspect_orders(sorted(paid))["rows"]
        sold = {x["order_id"] for x in rows if x["status"] == "PAID"}
        undone = {x["order_id"] for x in rows if x["status"] == "CANCELLED"}
        if sold == paid and undone == cancelled:
            break
        time.sleep(POLL_S)
    else:
        raise AssertionError(f"the export misses a sale or a correction: {rows}")
    seller = nof.actors["seller"].user_id
    keys = {n: f"fc:v1:seller:{seller}:{x['id']}" for n, x in nof.listings.items()}
    nof.data["keys"], nof.data["forecast_keys"] = keys, list(keys.values())
    as_of = nof.data["sale_day"] + timedelta(days=1)
    result = job.run_job(as_of=f"{as_of.isoformat()}T02:45:00Z")
    assert result.exit_code == 0, f"exit {result.exit_code}: {result.stderr[-1500:]}"


def _forecast(w: OicWorld, name: str) -> str | None:
    cli = job.Redis()
    try:
        return cli.get(w.data["keys"][name])
    finally:
        cli.close()


@then(parsers.parse('the median forecast of "{name}" is {units:d} units a day'))
def median_forecast(nof, name, units):
    raw = _forecast(nof, name)
    assert raw, f"listing {name} has no forecast"
    days = json.loads(raw)["daily_forecasts"]
    assert days and {d["p50"] for d in days} == {float(units)}, days


@then(parsers.parse('"{name}" has no forecast'))
def no_forecast(nof, name):
    assert _forecast(nof, name) is None, f"listing {name} has a forecast"
