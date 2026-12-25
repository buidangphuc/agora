"""GA4 purchase relay steps (tracking/ga4_purchase_relay.feature, change add-ga4-purchase-relay).

Black box: users, listings, tracking beacons, orders and payments go through the gateway; the relay's
requests are captured by a GA4 MP mock and compared with the order that the API returned.
See support/ga4_relay_support.py for the stack knobs.
"""

from __future__ import annotations

import atexit
import secrets
import time

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import ga4_relay_support as ga
from tests.e2e.support import oic_order_support as o
from tests.e2e.support import plp_stack as stack
from tests.e2e.support import plp_support as plp
from tests.e2e.support import tii_support as tii
from tests.e2e.support.world import World

_MOCK = ga.Ga4Mock()
_STARTED = False
_QUIET_S = 10.0  # an "exactly N" check lets the topic go quiet this long first
_LINES = {"L1": 2, "L2": 1}


def _ensure_mock() -> None:
    global _STARTED
    if not _STARTED:
        _MOCK.start()
        atexit.register(_MOCK.stop)
        _STARTED = True


def _x(world: World) -> dict:
    return world.state.extra


def _oic(world: World) -> o.OicWorld:
    return _x(world).setdefault("oic", o.OicWorld())


def _client_ids(world: World) -> dict[str, str]:
    return _x(world).setdefault("ga4_client_ids", {})


def _wait_ready(addr: str, timeout_s: float = 60.0) -> None:
    deadline = time.monotonic() + timeout_s
    last = None
    while time.monotonic() < deadline:
        last = ga.health_check(addr)
        if last == "SERVING":
            return
        time.sleep(1)
    raise AssertionError(
        f"relay grpc.health.v1.Health/Check on {addr} never returned SERVING: {last}"
    )


# ── background ───────────────────────────────────────────────────────────
@given("the GA4 relay is enabled and ready")
def relay_ready() -> None:
    name = ga.relay_container()
    state = ga.docker("inspect", name, "--format", "{{.State.Running}}", check=False)
    assert (
        state.stdout.strip() == "true"
    ), f"relay container {name!r} is not running (service missing): {state.stderr.strip()}"
    env = ga.container_env(name)
    assert env.get("GA4_API_SECRET"), "relay container has no GA4_API_SECRET"
    assert env.get("GA4_MEASUREMENT_ID"), "relay container has no GA4_MEASUREMENT_ID"
    endpoint = env.get("GA4_ENDPOINT", "")
    assert f":{ga.MOCK_PORT}{ga.MOCK_PATH}" in endpoint, f"relay GA4_ENDPOINT is {endpoint!r}"
    _wait_ready(ga.relay_grpc_addr())


@given("the GA4 MP mock is listening and the relay targets it")
def mock_and_relay() -> None:
    _ensure_mock()
    relay_ready()


@given("a seller with two published listings")
def seller_with_listings(world: World) -> None:
    for name in _LINES:
        plp.seller_with_listing(_oic(world), 200_000, name=name)


@given(parsers.parse('buyer "{buyer}" browses a listing with analytics consent and a GA client id'))
def browse_with_consent(world: World, buyer: str) -> None:
    w = _oic(world)
    actor = plp.buyer(w, buyer)
    now = int(time.time())
    client_id = f"{secrets.randbelow(10**9) + 1}.{now}"
    listing_id = w.listings["L1"]["id"]
    resp = tii.post_track(
        {
            "type": "view",
            "listingId": listing_id,
            "sessionId": ga.uid("sess"),
            "path": f"/listing/{listing_id}",
            "gaClientId": client_id,
        },
        token=actor.token,
        cookies={"agora_consent": f"v=1&a=1&m=0&p=0&ts={now}"},
    )
    assert resp.status_code == 202 and resp.json().get("accepted") == 1, resp.text[:300]
    _client_ids(world)[buyer] = client_id
    ga.wait_client_ids([actor.user_id], {actor.user_id: client_id})


@when(parsers.parse('buyer "{buyer}" places order "{order}" for both listings and pays it'))
def place_and_pay(world: World, buyer: str, order: str) -> None:
    w = _oic(world)
    actor = w.actors[buyer]
    stack.wait_settled("identity")
    for listing, quantity in _LINES.items():
        o.add_to_cart(w, actor, listing, quantity)
    ids = o.order_ids(o.checkout(w, actor, method=o.ONLINE))
    assert len(ids) == 1, f"one seller's cart gave {len(ids)} orders"
    plp.pay(w, actor, ids[0])
    o.wait_status(w, actor, ids[0], o.PAID)
    w.data.setdefault("ga4_orders", {})[order] = o.get_order(w, actor, ids[0])


def _order(world: World, name: str) -> dict:
    return _oic(world).data["ga4_orders"][name]


# ── request-count assertions ─────────────────────────────────────────────
@then(
    parsers.re(r'the GA4 mock receives exactly (?P<n>\d+) requests? for order "(?P<order>[^"]+)"')
)
def exact_requests(world: World, n: str, order: str) -> None:
    oid = _order(world, order)["id"]
    _MOCK.wait_for(oid, int(n), 120)
    got = _MOCK.quiet_for(oid, _QUIET_S)
    assert len(got) == int(n), f"expected exactly {n} requests for {order}, got {len(got)}"


def _last(world: World, order: str) -> dict:
    got = _MOCK.for_order(_order(world, order)["id"])
    assert got, f"no request recorded for {order}"
    return got[-1]


# ── payload assertions ───────────────────────────────────────────────────
@then(parsers.parse('the request for order "{order}" has the GA client id of buyer "{buyer}"'))
def has_client_id(world: World, order: str, buyer: str) -> None:
    body = _last(world, order)["body"]
    assert body.get("client_id") == _client_ids(world)[buyer], body


@then(
    parsers.parse(
        'the request for order "{order}" has one purchase event with the id, currency, total and '
        "items of the order that the API returned"
    )
)
def purchase_event(world: World, order: str) -> None:
    placed = _order(world, order)
    events = _last(world, order)["body"].get("events") or []
    assert len(events) == 1 and events[0].get("name") == "purchase", events
    p = events[0].get("params") or {}
    assert p.get("transaction_id") == placed["id"], p
    assert p.get("currency") == placed["currency"], p
    assert int(p["value"]) == int(placed["totalAmount"]), (p, placed["totalAmount"])
    sent = sorted((i["item_id"], int(i["quantity"]), int(i["price"])) for i in p["items"])
    bought = sorted(
        (
            ":".join(filter(None, (i["listingId"], i.get("variantId")))),
            int(i["quantity"]),
            int(i["unitPrice"]),
        )
        for i in placed["items"]
    )
    assert len(bought) == len(_LINES) and sent == bought, (sent, bought)


@then(
    parsers.parse(
        'the request for order "{order}" body and URL contain none of "{names}" and no account or '
        'contact data of buyer "{buyer}"'
    )
)
def no_personal_data(world: World, order: str, names: str, buyer: str) -> None:
    req = _last(world, order)
    text = (req["raw"] + " " + req["raw_url"]).lower()
    actor = _oic(world).actors[buyer]
    address = _order(world, order)["shippingAddress"]
    values = [actor.user_id, actor.username, address["recipientName"], address["phone"]]
    for needle in [*(n.strip() for n in names.split(",")), *values]:
        assert needle.lower() not in text, f"{needle!r} found in the request: {text[:400]}"


@then(
    parsers.parse(
        'the URL of the request for order "{order}" carries measurement_id and api_secret only'
    )
)
def url_params(world: World, order: str) -> None:
    keys = set(_last(world, order)["query"])
    assert keys == {"measurement_id", "api_secret"}, keys
