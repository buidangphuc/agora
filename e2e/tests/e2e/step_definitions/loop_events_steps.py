"""Steps for tracking/loop_events.feature (frontend-loop-events).

Black box: the UI is driven through the real pages; the outcome is read from analytics.events,
window.dataLayer and document.cookie (see support/loop_events_support.py).
"""

from __future__ import annotations

from pytest_bdd import given, parsers, then, when

from src.constants import PageName, timeouts
from src.pages import RegisterPage
from src.utils import data as fake
from tests.e2e.support import loop_events_support as lp
from tests.e2e.support.world import World

_EVENT_TYPES = {
    "favorite": lp.FAVORITE,
    "share": lp.SHARE,
    "sign_up": lp.SIGN_UP,
    "login": lp.LOGIN,
    "follow_seller": lp.FOLLOW_SELLER,
    "referral_redeem": lp.REFERRAL_REDEEM,
    "daily_check_in": lp.DAILY_CHECK_IN,
    "alert_subscribe": lp.ALERT_SUBSCRIBE,
}


def _x(world: World) -> dict:
    return world.state.extra


def _buyer(world: World):  # noqa: ANN202
    buyer = _x(world).get("seeded_buyer")
    assert buyer and buyer.token, "scenario must be tagged @needsBuyer"
    return buyer


def _principal(world: World) -> str:
    """The principal the scenario's events are attributed to."""
    return _x(world).get("loop_principal") or lp.jwt_subject(_buyer(world).token)


# ── Setup ────────────────────────────────────────────────────────────────
@given("the browser records tracking beacons")
def browser_records_beacons(world: World) -> None:
    lp.start_beacon_recording(world)


# ── Activation ───────────────────────────────────────────────────────────
@when("a visitor registers a new buyer account on the register page and lands on the home page")
def visitor_registers(world: World) -> None:
    username = fake.unique_username("buyer")
    page: RegisterPage = world.navigate_to(PageName.REGISTER)  # type: ignore[assignment]
    page.register(username, world.settings.seed_password, "buyer")
    world.page.wait_for_url(f"{world.settings.base_url}/", timeout=timeouts.NAVIGATION)
    token = lp.session_token(world)
    assert token, "registration did not start a session"
    _x(world)["loop_principal"] = lp.jwt_subject(token)


# ── Observation: analytics.events ────────────────────────────────────────
def _store(world: World, events: list[dict]) -> None:
    _x(world)["loop_events"] = events


@then(
    parsers.parse(
        'exactly {n:d} "{name}" event is on analytics.events for the principal within 10 seconds'
    )
)
@then(
    parsers.parse(
        'exactly {n:d} "{name}" events are on analytics.events for the principal within 10 seconds'
    )
)
def exact_events_for_principal(world: World, n: int, name: str) -> None:
    events = lp.settled_events(_principal(world), _EVENT_TYPES[name], n)
    assert len(events) == n, f"expected {n} {name} event(s) for {_principal(world)}, got {events}"
    _store(world, events)


@then(parsers.parse('the event property "{key}" equals "{value}"'))
def event_property_equals(world: World, key: str, value: str) -> None:
    (event,) = _x(world)["loop_events"]
    assert event["properties"].get(key) == value, event["properties"]


# ── Observation: window.dataLayer ────────────────────────────────────────
@then(parsers.parse('window.dataLayer holds exactly {n:d} "{name}" entry with method "{method}"'))
def datalayer_method(world: World, n: int, name: str, method: str) -> None:
    entries = lp.datalayer_entries(world.page, name)
    assert len(entries) == n, f"dataLayer {name} entries: {entries}"
    assert entries[0].get("properties") == {"method": method}, entries[0]
