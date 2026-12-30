"""Steps for shop/shop_on_orders_search.feature (change shop-on-orders-search)."""

from __future__ import annotations

from pytest_bdd import then, when

from src.constants import gateway_endpoints as ep
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.srm_support import eventually

PROPAGATION_S = 60.0


def _shop_of(seller_id: str) -> str:
    resp = ue.call(ep.SHOP_GET, {"ownerId": seller_id})
    assert resp.status_code == 200, f"GetShop {resp.status_code}: {resp.text[:300]}"
    return ue.body_of(resp)["shop"]["shopId"]


def _search(w: s.OicWorld, shop: str) -> list[dict]:
    shop_id = _shop_of(w.actors[f"shop-{shop}"].user_id)
    resp = ue.call(ep.SEARCH_LISTINGS, {"filters": {"shop_id": shop_id}})
    assert resp.status_code == 200, f"SearchListings {resp.status_code}: {resp.text[:300]}"
    return ue.body_of(resp).get("hits", [])


@then("there is one order per seller, each naming the shop of its seller")
def one_order_per_seller(msw: s.OicWorld) -> None:
    buyer = msw.actors["b1"]
    placed = msw.data["ms"]["placed"]["b1"]
    orders = [s.get_order(msw, buyer, o["id"]) for o in placed]
    sellers = {a.user_id for name, a in msw.actors.items() if name.startswith("shop-")}
    assert sorted(o["sellerId"] for o in orders) == sorted(sellers), orders
    for order in orders:
        assert order.get("shopId") == _shop_of(order["sellerId"]), order


@when('a visitor searches in shop "A" only')
def search_one_shop(msw: s.OicWorld) -> None:
    listing = msw.listings["shop-A"]["id"]
    eventually(
        lambda: listing in [h["listingId"] for h in _search(msw, "A")],
        "the listing of shop A in the search of its shop",
        PROPAGATION_S,
    )


@then('the listing of shop "A" is found and nothing of another shop is returned')
def only_shop_a(msw: s.OicWorld) -> None:
    hits = _search(msw, "A")
    assert msw.listings["shop-A"]["id"] in [h["listingId"] for h in hits], hits
    assert {h.get("sellerId") for h in hits} == {msw.actors["shop-A"].user_id}, hits
