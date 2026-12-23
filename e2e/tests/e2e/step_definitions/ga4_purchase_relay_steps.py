"""GA4 purchase relay steps (tracking/ga4_purchase_relay.feature, change add-ga4-purchase-relay).

Black box: Kafka in (order.events, analytics.events), a GA4 MP mock out, the relay container's
logs / env / gRPC health port and the relay DLQ topic. Spec scenario names are echoed by the feature.
See support/ga4_relay_support.py for the stack knobs.
"""

from __future__ import annotations

import atexit
import time
import uuid

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import ga4_relay_support as ga
from tests.e2e.support.world import World

_MOCK = ga.Ga4Mock()
_STARTED = False
_QUIET_S = 10.0  # an "exactly N" check lets the topic go quiet this long first
_SECRET_MARK = "api_secret"


def _ensure_mock() -> None:
    global _STARTED
    if not _STARTED:
        _MOCK.start()
        atexit.register(_MOCK.stop)
        _STARTED = True


def _x(world: World) -> dict:
    return world.state.extra


def _rid(world: World) -> str:
    x = _x(world)
    return x.setdefault("ga4_rid", uuid.uuid4().hex[:8])


def _n(world: World, name: str) -> str:
    """Scenario-unique id for a feature-level name (o1, b1 ...)."""
    return f"{name}-{_rid(world)}"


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
@given("the GA4 MP mock is listening and the relay targets it")
def mock_and_relay(world: World) -> None:
    _ensure_mock()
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
    _x(world)["ga4_secret"] = env["GA4_API_SECRET"]
    _x(world)["ga4_mock_start"] = len(_MOCK.requests)


# ── mapping events ───────────────────────────────────────────────────────
@given(parsers.parse('buyer "{buyer}" emits consented events with GA client ids "{ids}"'))
def consented_events(world: World, buyer: str, ids: str) -> None:
    for cid in (i.strip() for i in ids.split(",")):
        ga.produce_tracking(_n(world, buyer), cid, True)
    ga.wait_mapping_caught_up()


# ── order events ─────────────────────────────────────────────────────────
def _items(spec: str) -> list[dict]:
    out = []
    for part in spec.split(","):
        listing, variant, qty, price = part.strip().split(":")
        out.append(
            {
                "listing_id": listing,
                "variant_id": variant,
                "quantity": int(qty),
                "unit_price": int(price),
            }
        )
    return out


def _send_paid(
    world: World, order: str, buyer: str, total: int, items: list[dict], paid: bool = True
) -> None:
    x = _x(world)
    oid, bid = _n(world, order), _n(world, buyer)
    payload = ga.order_paid(oid, bid, items, total, paid_at=int(time.time()) if paid else None)
    env = ga.envelope(ga.ORDER_PAID_TYPE, payload)
    x.setdefault("ga4_env", {})[order] = env
    x["ga4_t0"] = time.monotonic()
    ga.produce(ga.get_settings().kafka_order_topic, oid, env)


@when(
    parsers.parse(
        'order "{order}" for buyer "{buyer}" is paid with total {total:d} and items "{items}"'
    )
)
def order_paid(world: World, order: str, buyer: str, total: int, items: str) -> None:
    _send_paid(world, order, buyer, total, _items(items))


@when(
    parsers.parse(
        'an order.events record of type "{type_name}" with an undecodable payload for buyer '
        '"{buyer}" is produced'
    )
)
def undecodable(world: World, type_name: str, buyer: str) -> None:
    bid = _n(world, buyer)
    junk = b"\xff\xff\xff\xff" + bid.encode()
    ga.produce_order_paid(junk, key=bid, type_name=type_name)
    _x(world)["ga4_malformed"].append(bid)


# ── mock scripting ───────────────────────────────────────────────────────
# ── request-count assertions ─────────────────────────────────────────────
def _sentinel(world: World) -> None:
    """Relay one more order of a mapped buyer: proves the relay consumed past earlier records."""
    x = _x(world)
    if x.get("ga4_sentinel_ok"):
        return
    buyer = ga.uid("sent-b")
    ga.produce_tracking(buyer, "777.7", True)
    ga.wait_mapping_caught_up()
    oid = ga.uid("sent-o")
    payload = ga.order_paid(oid, buyer, _items("ls::1:1000"), 1000, paid_at=int(time.time()))
    ga.produce(ga.get_settings().kafka_order_topic, oid, ga.envelope(ga.ORDER_PAID_TYPE, payload))
    got = _MOCK.wait_for(oid, 1, 90)
    assert got, "relay did not relay a following order of a mapped buyer (consumption stalled)"
    x["ga4_sentinel_ok"] = True


@then(parsers.re(r'the GA4 mock receives 0 requests for order "(?P<order>[^"]+)"'))
def zero_requests(world: World, order: str) -> None:
    _sentinel(world)
    got = _MOCK.quiet_for(_n(world, order), 5)
    assert not got, f"expected 0 requests for {order}, got {len(got)}: {got[0]['raw'][:300]}"


@then(
    parsers.re(r'the GA4 mock receives exactly (?P<n>\d+) requests? for order "(?P<order>[^"]+)"')
)
def exact_requests(world: World, n: str, order: str) -> None:
    oid = _n(world, order)
    _MOCK.wait_for(oid, int(n), 120)
    got = _MOCK.quiet_for(oid, _QUIET_S)
    assert len(got) == int(n), f"expected exactly {n} requests for {order}, got {len(got)}"
    _x(world)["ga4_reqs"] = got


def _last(world: World, order: str) -> dict:
    got = _MOCK.for_order(_n(world, order))
    assert got, f"no request recorded for {order}"
    return got[-1]


# ── payload assertions ───────────────────────────────────────────────────
@then(parsers.parse('the request for order "{order}" has client id "{cid}"'))
def has_client_id(world: World, order: str, cid: str) -> None:
    body = _last(world, order)["body"]
    assert body.get("client_id") == cid, body


@then(
    parsers.parse(
        'the request for order "{order}" has one purchase event with transaction id "{tx}", '
        'currency "{cur}", value {value:d} and {n:d} items each with item id, quantity and price'
    )
)
def purchase_event(world: World, order: str, tx: str, cur: str, value: int, n: int) -> None:
    body = _last(world, order)["body"]
    events = body.get("events") or []
    assert len(events) == 1 and events[0].get("name") == "purchase", events
    p = events[0].get("params") or {}
    assert p.get("transaction_id") == _n(world, tx), p
    assert p.get("currency") == cur, p
    assert int(p.get("value")) == value, p
    items = p.get("items") or []
    assert len(items) == n, items
    for it in items:
        assert it.get("item_id") and int(it.get("quantity", 0)) >= 1 and "price" in it, it


@then(parsers.parse('the request for order "{order}" body and URL contain none of "{names}"'))
def no_personal_data(world: World, order: str, names: str) -> None:
    req = _last(world, order)
    text = (req["raw"] + " " + req["raw_url"]).lower()
    for name in (n.strip() for n in names.split(",")):
        assert name not in text, f"{name!r} found in request for {order}: {text[:400]}"
    assert _n(world, "b1") not in text


@then(
    parsers.parse(
        'the URL of the request for order "{order}" carries measurement_id and api_secret only'
    )
)
def url_params(world: World, order: str) -> None:
    keys = set(_last(world, order)["query"])
    assert keys == {"measurement_id", _SECRET_MARK}, keys


# ── DLQ ──────────────────────────────────────────────────────────────────
# ── timing ───────────────────────────────────────────────────────────────
# ── inbound surface / forged writer ──────────────────────────────────────
# ── disabled mode / secret / google ──────────────────────────────────────
