"""Steps for seller/seller_forecast_card.feature (seller-forecast-card)."""

from __future__ import annotations

from pytest_bdd import then

from tests.e2e.support import oic_order_support as oic
from tests.e2e.support import rss_support as rss
from tests.e2e.support import tii_support as tii
from tests.e2e.support.world import World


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
