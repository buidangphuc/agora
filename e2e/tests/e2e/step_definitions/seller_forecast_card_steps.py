"""Steps for seller/seller_forecast_card.feature (seller-forecast-card).

Black box: keys `fc:v1:seller:<seller>:<listing>` are written to the stack Redis DB 3 in the layout the
nightly job documents (the job output itself is covered by forecast/nightly_forecast.feature); the
card is read in the browser and compared with what GetDemandForecast returns through the gateway.
"""

from __future__ import annotations


import pytest
from pytest_bdd import given, parsers, then

from src.constants import PageName
from src.pages.seller_analytics_page import SellerAnalyticsPage
from tests.e2e.step_definitions import fsv_steps as fsv
from tests.e2e.support import oic_order_support as oic
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support import rss_support as rss
from tests.e2e.support import tii_support as tii
from tests.e2e.support.world import World

UNAVAILABLE = "Dự báo tạm thời không khả dụng"


@pytest.fixture
def fcc():
    c = fsv.Ctx()
    yield c
    if c.keys:
        _start_forecast_store()
        r = fsv.job.Redis()
        try:
            r.delete(*c.keys)
        finally:
            r.close()


def _x(world: World) -> dict:
    return world.state.extra.setdefault("fcc", {})


def _page(world: World) -> SellerAnalyticsPage:
    return world.get_page(PageName.SELLER_ANALYTICS)  # type: ignore[return-value]


@given("another seller exists")
def another_seller(fcc: fsv.Ctx) -> None:
    fcc.other = oic.register(fcc.w, "other", "seller")


def _start_forecast_store() -> None:
    rss.compose("start", "redis")
    pe.wait_healthy(rss.REDIS_CONTAINER, 120)


@then(parsers.parse('the forecast call is denied with "{code}" and carries no forecast numbers'))
def denied(fcc: fsv.Ctx, code: str) -> None:
    assert oic.code_of(fcc.resp) == code, f"HTTP {fcc.resp.status_code}: {fcc.resp.text[:300]}"
    for name in ("dailyForecasts", "suggestedReorderPoint", "safetyStock", "modelVersion"):
        assert name not in fcc.resp.text, fcc.resp.text


@then(
    "the warehouse holds an ai_interaction event of that seller whose model_version is the one "
    "ai serves and whose impression_id is not empty"
)
def stored_provenance(world: World) -> None:
    seller = world.state.seeded_seller
    token = seller.token
    principal = _principal(token)
    w = oic.OicWorld()
    served = oic.post(
        w,
        oic.Actor(username=seller.username, token=token, role="seller", user_id=principal),
        "/platform.ai.v1.AIService",
        "MagicListing",
        {"titleHint": "Laptop Dell XPS 13 9340 Chính Hãng"},
    ).json()
    assert served.get("modelVersion"), served
    rows = tii.warehouse_rows(
        "SELECT model_version, impression_id FROM tracking_events "
        "WHERE event_type = 'ai_interaction' AND principal_id = ? AND impression_id <> ''",
        [principal],
        timeout_s=60.0,
    )
    assert rows, f"no ai_interaction event with an impression id for {seller.username}"
    assert all(r[0] == served["modelVersion"] for r in rows), (rows, served["modelVersion"])


def _principal(token: str) -> str:
    return rss.jwt_subject(token)
