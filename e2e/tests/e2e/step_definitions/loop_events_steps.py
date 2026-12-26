"""Steps for tracking/loop_events.feature (frontend-loop-events).

Black box: the UI is driven through the real pages; the outcome is read from the beacon requests,
window.dataLayer and the retention report (see support/loop_events_support.py).
"""

from __future__ import annotations

import time

from pytest_bdd import given, parsers, then, when

from src.constants import PageName, timeouts
from src.pages import RegisterPage
from src.utils import data as fake
from tests.e2e.support import audit_support as aud
from tests.e2e.support import beacon_cookies as bc
from tests.e2e.support import loop_events_support as lp
from tests.e2e.support import srm_support as srm
from tests.e2e.support.world import World


def _x(world: World) -> dict:
    return world.state.extra


# ── Setup ────────────────────────────────────────────────────────────────
@given("the browser records tracking beacons")
def browser_records_beacons(world: World) -> None:
    x = _x(world)
    x["beacons"] = lp.start_beacon_recording(world)
    x["requests"] = bc.record_requests(world)
    x["admin_token"] = aud.admin_token(world)
    x["signed_up_before"] = lp.signed_up(x["admin_token"])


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


# ── Observation: the beacon ──────────────────────────────────────────────
@then(parsers.parse('the browser sends exactly 1 "{name}" beacon with method "{method}"'))
def one_beacon(world: World, name: str, method: str) -> None:
    def sent() -> list[dict]:
        return [b for b in _x(world)["beacons"] if b.get("type") == name]

    deadline = time.monotonic() + 10
    while not sent() and time.monotonic() < deadline:
        world.page.wait_for_timeout(250)
    world.page.wait_for_timeout(2_500)
    assert len(sent()) == 1, f"{name} beacons: {sent()}"
    assert (sent()[0].get("properties") or {}).get("method") == method, sent()[0]


@then("the gateway gets the session of the new account with the beacons")
def beacon_has_session(world: World) -> None:
    sessions = [bc.cookies_of(r).get("session", "") for r in _x(world)["requests"]]
    principals = {lp.jwt_subject(token) for token in sessions if token}
    assert principals == {_x(world)["loop_principal"]}, (
        f"beacons of the buyer app reached the gateway for {principals or 'nobody'}, "
        f"want {_x(world)['loop_principal']}"
    )


@then("the retention report counts a new user more")
def report_counts(world: World) -> None:
    x = _x(world)
    srm.eventually(
        lambda: lp.signed_up(x["admin_token"]) > x["signed_up_before"],
        f"more than {x['signed_up_before']} new users in the retention report",
        60.0,
        2.0,
    )


# ── Observation: window.dataLayer ────────────────────────────────────────
@then(parsers.parse('window.dataLayer holds exactly {n:d} "{name}" entry with method "{method}"'))
def datalayer_method(world: World, n: int, name: str, method: str) -> None:
    entries = lp.datalayer_entries(world.page, name)
    assert len(entries) == n, f"dataLayer {name} entries: {entries}"
    assert entries[0].get("properties") == {"method": method}, entries[0]
